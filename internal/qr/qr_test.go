package qr

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// The sums are those of codes that OpenCV read right, one of each version. To change how they are drawn, read them again.
func TestTheCodesAreThoseThatAReaderUnderstood(t *testing.T) {
	for _, test := range []struct {
		length, size int
		sum          string
	}{
		{14, 21, "7a8dfd2a47fde4fd"},
		{345, 73, "6d9a2f4157bb818d"},
		{666, 97, "5b100e4fb361bc09"},
	} {
		code, err := New(strings.Repeat("aB3/x=?Z", 100)[:test.length])
		if err != nil {
			t.Fatal(err)
		}
		sum := fmt.Sprintf("%x", sha256.Sum256([]byte(code.Path())))[:16]
		if code.Size != test.size || sum != test.sum {
			t.Errorf("%d bytes: got a size of %d and the sum %s, want %d and %s", test.length, code.Size, sum, test.size, test.sum)
		}
	}
}

func TestThePathHasTheDarkModules(t *testing.T) {
	code, err := New("a")
	if err != nil {
		t.Fatal(err)
	}
	// The top of the square of the first corner.
	if path := code.Path(); !strings.HasPrefix(path, "M0 0h7v1h-7z") {
		t.Errorf("got %.40s", path)
	}
}

func TestATextThatDoesNotFitIsAnError(t *testing.T) {
	if _, err := New(strings.Repeat("a", 667)); !errors.Is(err, ErrTooLong) {
		t.Errorf("got %v, want ErrTooLong", err)
	}
}
