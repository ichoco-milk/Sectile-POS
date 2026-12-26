package secrets

import (
	"bytes"
	"testing"
)

func TestWhatIsProtectedCanBeReadHere(t *testing.T) {
	secret := []byte("una clave")
	protected, err := Protect(secret)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Unprotect(protected)
	if err != nil || !bytes.Equal(got, secret) {
		t.Errorf("got %q, %v", got, err)
	}
}
