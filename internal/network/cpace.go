package network

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha512"
	"encoding/binary"
	"errors"

	"github.com/gtank/ristretto255"
)

// This file is CPace (CPACE-RISTR255-SHA512), with which two PCs check that the user wrote in one of them the code
// that the other one shows. The code never travels, nor anything that helps to guess it: whoever is listening, or
// even in the middle, can only try one code for each time that the user does.
// https://datatracker.ietf.org/doc/draft-irtf-cfrg-cpace/21/

const cpaceName = "CPaceRistretto255"

// cpaceSession is what a try is tied to, so that what is said in it is of no use in another one.
type cpaceSession struct {
	// id is not that of any other try.
	id []byte
	// initiatorID and targetID are those of the PC where the code is written, and of the one that shows it.
	initiatorID, targetID []byte
}

// cpaceKey is the part of a try that only this PC knows.
type cpaceKey struct {
	secret *ristretto255.Scalar
	// share is what the other PC needs.
	share []byte
}

func newCPaceKey(code string, session cpaceSession) cpaceKey {
	random := make([]byte, 64)
	rand.Read(random)
	return cpaceKeyWith(ristretto255.NewScalar().FromUniformBytes(random), code, session)
}

func cpaceKeyWith(secret *ristretto255.Scalar, code string, session cpaceSession) cpaceKey {
	return cpaceKey{
		secret: secret,
		share:  ristretto255.NewIdentityElement().ScalarMult(secret, session.generator(code)).Bytes(),
	}
}

// generator is the starting point of a try. It cannot be the same with another code.
func (s cpaceSession) generator(code string) *ristretto255.Element {
	padding := max(0, sha512.BlockSize-1-len(withLengths([]byte(code)))-len(withLengths([]byte(cpaceName))))
	hash := sha512.Sum512(withLengths(
		[]byte(cpaceName), []byte(code), make([]byte, padding), withLengths(s.initiatorID, s.targetID), s.id,
	))
	return ristretto255.NewElement().FromUniformBytes(hash[:])
}

// secretWith returns the key that both PCs get if they used the same code.
func (k cpaceKey) secretWith(theirShare []byte, session cpaceSession, initiatorShare, targetShare []byte) ([]byte, error) {
	theirs, err := ristretto255.NewIdentityElement().SetCanonicalBytes(theirShare)
	if err != nil {
		return nil, errors.New("the other PC sent a share that is not valid")
	}
	shared := ristretto255.NewIdentityElement().ScalarMult(k.secret, theirs)
	if shared.Equal(ristretto255.NewIdentityElement()) == 1 {
		return nil, errors.New("the other PC sent a share that gives nothing away")
	}
	transcript := append(withLengths([]byte(cpaceName+"_ISK"), session.id, shared.Bytes()),
		withLengths(initiatorShare, session.initiatorID, targetShare, session.targetID)...)
	hash := sha512.Sum512(transcript)
	return hash[:], nil
}

// cpaceTags are the proofs that each PC has the same key.
func cpaceTags(secret []byte, session cpaceSession, initiatorShare, targetShare []byte) (initiator, target []byte) {
	key := sha512.Sum512(append(append([]byte("CPaceMac"), session.id...), secret...))
	tag := func(share, id []byte) []byte {
		mac := hmac.New(sha512.New, key[:])
		mac.Write(withLengths(share, id))
		return mac.Sum(nil)
	}
	return tag(initiatorShare, session.initiatorID), tag(targetShare, session.targetID)
}

// withLengths joins several texts so that no others give the same.
func withLengths(texts ...[]byte) []byte {
	var joined []byte
	for _, text := range texts {
		joined = append(binary.AppendUvarint(joined, uint64(len(text))), text...)
	}
	return joined
}
