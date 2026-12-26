package secrets

import (
	"bytes"
	"os"
	"path/filepath"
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

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret.key")
	check := func(want string) {
		t.Helper()
		if got, err := Load[string](path); err != nil || got != want {
			t.Errorf("got %q, %v; want %q", got, err, want)
		}
	}
	check("")
	for _, secret := range []string{"una", "otra"} {
		if err := Save(path, secret); err != nil {
			t.Fatal(err)
		}
		check(secret)
	}

	if err := os.WriteFile(path, []byte("de otra PC"), 0o600); err != nil {
		t.Fatal(err)
	}
	check("")
	if _, err := os.Stat(path + ".old"); err != nil {
		t.Errorf("it was not set aside: %v", err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	check("")
}
