package secrets

import (
	"bytes"
	"errors"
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

func TestFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret.key")
	check := func(want string) *File[string] {
		t.Helper()
		file, err := Open[string](path)
		if got := file.Get(); err != nil || got != want {
			t.Errorf("got %q, %v; want %q", got, err, want)
		}
		return file
	}
	file := check("")
	for _, secret := range []string{"una", "otra"} {
		if err := set(file, secret); err != nil {
			t.Fatal(err)
		}
		check(secret)
	}

	// Neither of the ones that were set aside is lost.
	for _, content := range []string{"de otra PC", ""} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		check("")
	}
	for name, want := range map[string]string{path + ".old": "de otra PC", path + ".old2": ""} {
		if got, err := os.ReadFile(name); err != nil || string(got) != want {
			t.Errorf("%s has %q, %v; want %q", name, got, err, want)
		}
	}
}

func set(file *File[string], secret string) error {
	return file.Change(func(value *string) error {
		*value = secret
		return nil
	})
}

func TestAFileThatCannotBeReadForNowIsNotOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret.key")
	file, err := Open[string](path)
	if err != nil {
		t.Fatal(err)
	}
	if err := set(file, "una"); err != nil {
		t.Fatal(err)
	}
	// Nothing can read a folder as a file.
	hidden := path + ".hidden"
	if err := errors.Join(os.Rename(path, hidden), os.Mkdir(path, 0o700)); err != nil {
		t.Fatal(err)
	}
	file, err = Open[string](path)
	if err == nil {
		t.Fatal("it did not say that it cannot be read")
	}
	if got := file.Get(); got != "" {
		t.Errorf("got %q", got)
	}
	if err := set(file, "otra"); err == nil {
		t.Error("it was changed without knowing what it had")
	}

	if err := errors.Join(os.Remove(path), os.Rename(hidden, path)); err != nil {
		t.Fatal(err)
	}
	if got := file.Get(); got != "una" {
		t.Errorf("once it can be read, got %q", got)
	}
}
