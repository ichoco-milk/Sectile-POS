package network

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/gtank/ristretto255"
)

func fromHex(t *testing.T, text string) []byte {
	t.Helper()
	decoded, err := hex.DecodeString(strings.Join(strings.Fields(text), ""))
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}

// The vectors are those of the standard, in its appendix for ristretto255 with SHA-512.
func TestCPaceFollowsTheStandard(t *testing.T) {
	check := func(what string, got []byte, want string) {
		t.Helper()
		if !bytes.Equal(got, fromHex(t, want)) {
			t.Errorf("%s: got %x", what, got)
		}
	}
	scalar := func(text string) *ristretto255.Scalar {
		t.Helper()
		read, err := ristretto255.NewScalar().SetCanonicalBytes(fromHex(t, text))
		if err != nil {
			t.Fatal(err)
		}
		return read
	}

	const code = "Password"
	session := cpaceSession{
		id: fromHex(t, "7e4b4791d6a8ef019b936c79fb7f2c57"), initiatorID: []byte("A_initiator"), targetID: []byte("B_responder"),
	}
	check("generator", session.generator(code).Bytes(), "222b6b195fe84b1652badb6f6a3ae3d24341e7306967f0b8115b40d5 698c7e56")
	initiator := cpaceKeyWith(scalar("da3d23700a9e5699258aef94dc060dfda5ebb61f02a5ea77fad53f4f f0976d08"), code, session)
	target := cpaceKeyWith(scalar("d2316b454718c35362d83d69df6320f38578ed5984651435e2949762 d900b80d"), code, session)
	check("share of A", initiator.share, "d6bac480f2c386c394efc7c47adb9925dcd2630b64f240c50f8d0eec 482b9157")
	check("share of B", target.share, "3ea7e0b19560d7c0b0f5734f63b955286dfa8232b5ebe63324e2d9e7 433f7258")

	// The standard gives here the PCs other names than in the generator.
	session.initiatorID, session.targetID = []byte("ADa"), []byte("ADb")
	for _, side := range []struct {
		key    cpaceKey
		theirs []byte
	}{{initiator, target.share}, {target, initiator.share}} {
		secret, err := side.key.secretWith(side.theirs, session, initiator.share, target.share)
		if err != nil {
			t.Fatal(err)
		}
		check("secret", secret, `
			b69effbf61b51d56401c0f65601abe428de8206feaaf0e32198896dc
			ae7b35cd2b38950a39dfd5d4a79164614c2984f7daa460b588c1e80c 3fa2068af7900447`)
	}

	// With any of these, the secret would be the same for any code.
	key := cpaceKey{secret: scalar("7cd0e075fa7955ba52c02759a6c90dbbfc10e6d40aea8d283e407d88 cf538a05")}
	for _, invalid := range []string{
		"2b3c6b8c4f3800e7aef6864025b4ed79bd599117e427c41bd47d93d6 54b4a51c", strings.Repeat("00", 32), "00", "",
	} {
		if secret, err := key.secretWith(fromHex(t, invalid), session, nil, nil); err == nil {
			t.Errorf("the share %q gave %x", invalid, secret)
		}
	}
}

func TestCPaceOnlyWorksWithTheSameCode(t *testing.T) {
	session := cpaceSession{id: []byte("1"), initiatorID: []byte("a"), targetID: []byte("b")}
	otherSession := session
	otherSession.id = []byte("2")
	for _, tt := range []struct {
		name, code string
		session    cpaceSession
		want       bool
	}{
		{"the same code", "012345", session, true},
		{"another code", "012346", session, false},
		{"another try", "012345", otherSession, false},
	} {
		initiator, target := newCPaceKey("012345", session), newCPaceKey(tt.code, tt.session)
		first, err := initiator.secretWith(target.share, session, initiator.share, target.share)
		if err != nil {
			t.Fatal(err)
		}
		second, err := target.secretWith(initiator.share, tt.session, initiator.share, target.share)
		if err != nil {
			t.Fatal(err)
		}
		tagA, tagB := cpaceTags(first, session, initiator.share, target.share)
		expectedA, expectedB := cpaceTags(second, tt.session, initiator.share, target.share)
		if got := bytes.Equal(tagA, expectedA) && bytes.Equal(tagB, expectedB); got != tt.want {
			t.Errorf("%s: got %t, want %t", tt.name, got, tt.want)
		}
	}
}
