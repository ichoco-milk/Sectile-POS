package network

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"math/big"
	"net/netip"
	"time"

	"pos/internal/devices"
)

// What a connection is for. TLS agrees on it.
const (
	forSync    = "pos-sync"
	forPairing = "pos-pairing"
	// forPairingBack is as forPairing, but the PC that shows the code is the one that connects.
	forPairingBack = "pos-pairing-back"
)

// newTLSConfig returns one with which both sides prove which PC they are, and nobody else can read what they say. The
// certificates are only a wrapping for the keys: who they belong to is checked against the network.
func newTLSConfig(identity devices.Identity) (*tls.Config, error) {
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		// Nobody looks at the dates, since the clocks may be wrong.
		NotBefore: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:  time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC),
	}
	signer := identity.Signer()
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, signer.Public(), signer)
	if err != nil {
		return nil, fmt.Errorf("create the certificate of this PC: %w", err)
	}
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{{Certificate: [][]byte{certificate}, PrivateKey: signer}},
		NextProtos:             []string{forSync, forPairing, forPairingBack},
		SessionTicketsDisabled: true,
		ClientAuth:             tls.RequireAnyClientCert,
		// There is no authority to verify the certificate with. TLS still checks that the other side has its key.
		InsecureSkipVerify: true,
		VerifyConnection: func(state tls.ConnectionState) error {
			_, err := idOf(state)
			return err
		},
	}, nil
}

// idOf returns the ID of the PC on the other side of a connection.
func idOf(state tls.ConnectionState) (string, error) {
	if len(state.PeerCertificates) == 0 {
		return "", errors.New("the other PC sent no certificate")
	}
	key, isRight := state.PeerCertificates[0].PublicKey.(ed25519.PublicKey)
	if !isRight {
		return "", errors.New("the other PC does not have the right type of key")
	}
	return devices.IDOf(key), nil
}

// errOtherPC means that an address is no longer that of the PC that was there.
var errOtherPC = errors.New("another PC answered")

// connect opens a connection to a PC, or fails if it is another one.
func (n *Node) connect(ctx context.Context, address netip.AddrPort, id, purpose string) (*tls.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, n.timing.handshake)
	defer cancel()
	config := n.tls.Clone()
	config.NextProtos = []string{purpose}
	plain, err := n.dial(ctx, "tcp4", address.String())
	if err != nil {
		return nil, err
	}
	conn := tls.Client(plain, config)
	if err := conn.HandshakeContext(ctx); err != nil {
		conn.Close()
		return nil, fmt.Errorf("agree on the encryption: %w", err)
	}
	if answered, err := idOf(conn.ConnectionState()); err != nil || answered != id {
		conn.Close()
		return nil, errors.Join(errOtherPC, err)
	}
	return conn, nil
}
