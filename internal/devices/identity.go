package devices

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"pos/internal/secrets"
)

// Identity is what tells this PC from any other one.
type Identity struct {
	// ID is the public key, as IDOf writes it.
	ID  string
	key ed25519.PrivateKey
}

// IDOf returns the ID of the PC that has a public key.
func IDOf(key ed25519.PublicKey) string { return base64.RawURLEncoding.EncodeToString(key) }

func keyOf(id string) (ed25519.PublicKey, error) {
	key, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%q is not the ID of a PC", id)
	}
	return key, nil
}

func newIdentity(seed []byte) Identity {
	key := ed25519.NewKeyFromSeed(seed)
	return Identity{ID: IDOf(key.Public().(ed25519.PublicKey)), key: key}
}

// Signer proves that this PC is the one with its ID.
func (i Identity) Signer() crypto.Signer { return i.key }

// LoadIdentity returns the one whose key is in that folder. If there is none, or if this PC cannot read it,
// it makes another one.
//
// On Windows only the same user of the same PC can read the key. So whoever gets a copy of the folder cannot
// pass for this PC, and two PCs with the same folder are not taken for one.
//
// If there is an error the identity works too, but only until the app is closed.
func LoadIdentity(dir string) (Identity, error) {
	path := filepath.Join(dir, "device.key")
	protected, err := os.ReadFile(path)
	if err == nil {
		seed, problem := secrets.Unprotect(protected)
		if problem == nil && len(seed) == ed25519.SeedSize {
			return newIdentity(seed), nil
		}
		slog.Warn("the key of this PC cannot be read, so it gets another one", "error", problem)
		err = os.Rename(path, path+".old")
	}
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}

	seed := make([]byte, ed25519.SeedSize)
	rand.Read(seed)
	if err == nil {
		err = saveKey(path, seed)
	}
	if err != nil {
		err = fmt.Errorf("keep the key of this PC in %s: %w", path, err)
	}
	return newIdentity(seed), err
}

func saveKey(path string, seed []byte) error {
	protected, err := secrets.Protect(seed)
	if err != nil {
		return err
	}
	return os.WriteFile(path, protected, 0o600)
}
