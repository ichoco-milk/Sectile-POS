package invoices

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"pos/internal/arca"
	"pos/internal/secrets"
)

// Keyring has what lets this PC invoice for the shop, in a file that only this user of this PC can read. It never goes to
// the database, whose copies and other PCs have no use for it, nor to the screen. If it is lost, ARCA gives another
// certificate.
type Keyring struct {
	path string

	mu      sync.Mutex
	content keyringContent
}

type keyringContent struct {
	// IsProduction is false until somebody says that the tests ended.
	IsProduction bool      `json:"isProduction"`
	Test         accessKey `json:"test"`
	Production   accessKey `json:"production"`
}

// accessKey is what an environment of ARCA needs.
type accessKey struct {
	// Key is in PKCS #8. The certificate is the one that ARCA made for it.
	Key         []byte      `json:"key,omitempty"`
	Certificate []byte      `json:"certificate,omitempty"`
	PointOfSale int64       `json:"pointOfSale"`
	Ticket      arca.Ticket `json:"ticket"`
}

func (c *keyringContent) of(isTest bool) *accessKey {
	if isTest {
		return &c.Test
	}
	return &c.Production
}

// AccessState is what can be told about the access to an environment.
type AccessState struct {
	HasCertificate bool
	// CertificateCUIT is the one that it was made for, and CertificateEndsAt until when it works.
	CertificateCUIT   string
	CertificateEndsAt time.Time
	// PointOfSale is 0 until somebody says it.
	PointOfSale int64
}

// OpenKeyring returns the one of that folder, or an empty one if there is none or this PC cannot read it. If there is an
// error it is empty too.
func OpenKeyring(dir string) (*Keyring, error) {
	keyring := &Keyring{path: filepath.Join(dir, "arca.key")}
	protected, err := os.ReadFile(keyring.path)
	if errors.Is(err, fs.ErrNotExist) {
		return keyring, nil
	}
	if err != nil {
		return keyring, fmt.Errorf("read the key of ARCA: %w", err)
	}
	content, problem := secrets.Unprotect(protected)
	if problem == nil {
		problem = json.Unmarshal(content, &keyring.content)
	}
	if problem != nil {
		// The folder came from another PC, for example.
		slog.Warn("the key of ARCA cannot be read, so this PC needs another certificate", "error", problem)
		keyring.content = keyringContent{}
		if err := os.Rename(keyring.path, keyring.path+".old"); err != nil {
			return keyring, fmt.Errorf("set the key of ARCA aside: %w", err)
		}
	}
	return keyring, nil
}

// change saves what edit does, or leaves everything as it was.
func (k *Keyring) change(edit func(*keyringContent) error) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	changed := k.content
	if err := edit(&changed); err != nil {
		return err
	}
	encoded, err := json.Marshal(changed)
	if err != nil {
		return fmt.Errorf("encode the key of ARCA: %w", err)
	}
	protected, err := secrets.Protect(encoded)
	if err != nil {
		return fmt.Errorf("encrypt the key of ARCA: %w", err)
	}
	// If the power goes off in the middle, the one that there was is still there.
	beside := k.path + ".new"
	if err := os.WriteFile(beside, protected, 0o600); err != nil {
		return fmt.Errorf("save the key of ARCA: %w", err)
	}
	if err := os.Rename(beside, k.path); err != nil {
		return fmt.Errorf("save the key of ARCA: %w", err)
	}
	k.content = changed
	return nil
}

func (k *Keyring) get(isTest bool) accessKey {
	k.mu.Lock()
	defer k.mu.Unlock()
	return *k.content.of(isTest)
}

// IsTest tells whether this PC invoices in the environment for tests.
func (k *Keyring) IsTest() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return !k.content.IsProduction
}

// SetTest chooses the environment.
func (k *Keyring) SetTest(isTest bool) error {
	return k.change(func(content *keyringContent) error {
		content.IsProduction = !isTest
		return nil
	})
}

// State returns that of an environment.
func (k *Keyring) State(isTest bool) AccessState {
	key := k.get(isTest)
	state := AccessState{PointOfSale: key.PointOfSale}
	if certificate, err := x509.ParseCertificate(key.Certificate); err == nil {
		state.HasCertificate, state.CertificateCUIT, state.CertificateEndsAt = true, arca.CUITOf(certificate), certificate.NotAfter
	}
	return state
}

// NewRequest returns the file with which ARCA makes a certificate for this PC. The key stays here, and is always the same:
// the certificate of an older request works too.
func (k *Keyring) NewRequest(isTest bool, issuer Issuer) ([]byte, error) {
	if issuer.CUIT == "" || issuer.Name == "" {
		return nil, fmt.Errorf("ask for a certificate: %w", ErrNotReady)
	}
	var key *rsa.PrivateKey
	err := k.change(func(content *keyringContent) error {
		access := content.of(isTest)
		if len(access.Key) > 0 {
			var err error
			key, err = parseKey(access.Key)
			return err
		}
		var err error
		if key, err = arca.NewKey(); err != nil {
			return fmt.Errorf("make a key for ARCA: %w", err)
		}
		access.Key, err = x509.MarshalPKCS8PrivateKey(key)
		return err
	})
	if err != nil {
		return nil, err
	}
	return arca.NewCertificateRequest(key, issuer.CUIT, issuer.Name, "pos")
}

func parseKey(encoded []byte) (*rsa.PrivateKey, error) {
	parsed, err := x509.ParsePKCS8PrivateKey(encoded)
	if err != nil {
		return nil, fmt.Errorf("read the key of ARCA: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("the key of ARCA is a %T", parsed)
	}
	return key, nil
}

// SetCertificate keeps the one that ARCA gave. It returns ErrWrongCertificate if it is not for the key of this PC, or if it
// is of another CUIT.
func (k *Keyring) SetCertificate(isTest bool, file []byte, cuit string) error {
	certificate, err := arca.ParseCertificate(file)
	if err != nil {
		return err
	}
	return k.change(func(content *keyringContent) error {
		access := content.of(isTest)
		if len(access.Key) == 0 {
			return fmt.Errorf("%w: this PC has not asked for one", ErrWrongCertificate)
		}
		key, err := parseKey(access.Key)
		if err != nil {
			return err
		}
		if !arca.IsFor(certificate, key) {
			return fmt.Errorf("%w: it was made for another key", ErrWrongCertificate)
		}
		if owner := arca.CUITOf(certificate); owner != "" && owner != cuit {
			return fmt.Errorf("%w: it is of the CUIT %s", ErrWrongCertificate, owner)
		}
		access.Certificate, access.Ticket = certificate.Raw, arca.Ticket{}
		return nil
	})
}

func (k *Keyring) setPointOfSale(isTest bool, pointOfSale int64) error {
	return k.change(func(content *keyringContent) error {
		content.of(isTest).PointOfSale = pointOfSale
		return nil
	})
}

func (k *Keyring) setTicket(isTest bool, ticket arca.Ticket) error {
	return k.change(func(content *keyringContent) error {
		content.of(isTest).Ticket = ticket
		return nil
	})
}

// credentials returns ErrNotReady if there is no certificate.
func (a accessKey) credentials() (arca.Credentials, error) {
	if len(a.Certificate) == 0 {
		return arca.Credentials{}, fmt.Errorf("this PC has no certificate of ARCA: %w", ErrNotReady)
	}
	key, err := parseKey(a.Key)
	if err != nil {
		return arca.Credentials{}, err
	}
	certificate, err := x509.ParseCertificate(a.Certificate)
	if err != nil {
		return arca.Credentials{}, fmt.Errorf("read the certificate of ARCA: %w", err)
	}
	return arca.Credentials{Key: key, Certificate: certificate}, nil
}
