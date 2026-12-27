package updates

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const installer = "MZ the installer"

// github answers instead of the internet.
type github struct {
	release string
	file    string
	isDown  bool
	checks  int
}

func (g *github) RoundTrip(request *http.Request) (*http.Response, error) {
	if g.isDown {
		return nil, errors.New("no internet")
	}
	recorder := httptest.NewRecorder()
	switch address := request.URL.String(); {
	case address == latestAddress:
		g.checks++
		if g.release == "" {
			recorder.WriteHeader(http.StatusNotFound)
		}
		io.WriteString(recorder, g.release)
	case strings.HasPrefix(address, pages+"/download/"):
		io.WriteString(recorder, g.file)
	default:
		return nil, fmt.Errorf("unexpected address %s", address)
	}
	return recorder.Result(), nil
}

func releaseOf(tag, installerURL string) string {
	return fmt.Sprintf(`{"tag_name":%q,"html_url":"https://example.com","assets":[`+
		`{"name":"pos.exe","browser_download_url":"https://example.com/pos.exe","digest":"sha256:00"},`+
		`{"name":"pos-installer.exe","browser_download_url":%q,"digest":"sha256:%x"}]}`, tag, installerURL, sha256.Sum256([]byte(installer)))
}

func newUpdater(t *testing.T, current string, web *github) *Updater {
	t.Helper()
	updater, err := New(current, &http.Client{Transport: web}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	updater.folder = t.TempDir()
	updater.isInstalled = true
	updater.run = func(string) error { t.Error("it ran the installer"); return nil }
	return updater
}

func TestFindsOnlyANewerVersion(t *testing.T) {
	const address = pages + "/download/v0.10.0/pos-installer.exe"
	for _, test := range []struct{ current, release, want string }{
		{"0.9.0", releaseOf("v0.10.0", address), "0.10.0"},
		{"0.9.0", releaseOf("0.9.1", address), "0.9.1"},
		{"0.9.0", releaseOf("v1.0.0", address), "1.0.0"},
		{"0.10.0", releaseOf("v0.10.0", address), ""},
		{"0.10.0", releaseOf("v0.9.9", address), ""},
		{"0.9.0", releaseOf("v0.10.0-beta", address), ""},
		{"0.9.0", releaseOf("latest", address), ""},
		{"0.9.0", `not JSON`, ""},
		// There is no release yet, or the repository is private.
		{"0.9.0", "", ""},
	} {
		found := newUpdater(t, test.current, &github{release: test.release}).Find(t.Context())
		got := ""
		if found != nil {
			got = found.Version
		}
		if got != test.want {
			t.Errorf("%s with %.40s: got %q, want %q", test.current, test.release, got, test.want)
		}
	}
}

func TestInstallsOnlyWhatCanBeChecked(t *testing.T) {
	good := releaseOf("v1.0.0", pages+"/download/v1.0.0/pos-installer.exe")
	for name, test := range map[string]struct {
		release     string
		isInstalled bool
		want        bool
	}{
		"installed":              {good, true, true},
		"portable":               {good, false, false},
		"from another place":     {releaseOf("v1.0.0", "https://example.com/pos-installer.exe"), true, false},
		"without its SHA-256":    {strings.ReplaceAll(good, "sha256:", ""), true, false},
		"without the installer":  {strings.ReplaceAll(good, `"pos-installer.exe"`, `"other.exe"`), true, false},
		"only with the portable": {`{"tag_name":"v1.0.0"}`, true, false},
	} {
		updater := newUpdater(t, "0.9.0", &github{release: test.release})
		updater.isInstalled = test.isInstalled
		found := updater.Find(t.Context())
		if found == nil || found.CanInstall != test.want || found.PageURL != pages+"/tag/v1.0.0" {
			t.Errorf("%s: got %+v", name, found)
		}
		if test.want {
			continue
		}
		if err := updater.Install(t.Context()); !errors.Is(err, ErrNone) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestRunsTheInstallerThatItDownloaded(t *testing.T) {
	web := &github{release: releaseOf("v1.0.0", pages+"/download/v1.0.0/pos-installer.exe"), file: installer}
	updater := newUpdater(t, "0.9.0", web)
	ran := ""
	updater.run = func(path string) error {
		content, err := os.ReadFile(path)
		ran = string(content)
		return err
	}
	if err := updater.Install(t.Context()); err != nil || ran != installer {
		t.Errorf("got %v, %q", err, ran)
	}
	updater.run = func(string) error { return ErrRefused }
	if err := updater.Install(t.Context()); !errors.Is(err, ErrRefused) {
		t.Errorf("got %v", err)
	}
}

func TestDoesNotRunAnotherFile(t *testing.T) {
	web := &github{release: releaseOf("v1.0.0", pages+"/download/v1.0.0/pos-installer.exe"), file: installer[:8]}
	updater := newUpdater(t, "0.9.0", web)
	if err := updater.Install(t.Context()); err == nil {
		t.Error("it accepted a file that is cut")
	}
	if files, err := os.ReadDir(updater.folder); err != nil || len(files) > 0 {
		t.Errorf("it left %v, %v", files, err)
	}
}

func TestAsksOnceADay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		web := &github{isDown: true}
		updater := newUpdater(t, "0.9.0", web)
		if found := updater.Find(t.Context()); found != nil {
			t.Errorf("got %+v without internet", found)
		}
		web.isDown = false
		web.release = releaseOf("v1.0.0", pages+"/download/v1.0.0/pos-installer.exe")
		if updater.Find(t.Context()); web.checks != 0 {
			t.Error("it tried again at once")
		}
		time.Sleep(retryEvery)
		for range 3 {
			if updater.Find(t.Context()) == nil {
				t.Error("it did not find the update")
			}
		}
		if web.checks != 1 {
			t.Errorf("it asked %d times", web.checks)
		}
		// What it knew is still true without internet.
		web.isDown = true
		time.Sleep(checkEvery)
		if updater.Find(t.Context()) == nil {
			t.Error("it forgot the update")
		}
	})
}
