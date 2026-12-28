package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestOnlyANewerVersionIsReleased(t *testing.T) {
	tags := []string{"1.0.0", "v1.0.9", "1.0.2", "before-the-tickets"}
	for wanted, isNewer := range map[string]bool{"1.0.10": true, "1.1.0": true, "2.0.0": true, "1.0.9": false, "1.0.3": false, "0.9.9": false} {
		if err := checkIsNewer(wanted, tags); (err == nil) != isNewer {
			t.Errorf("%s: got %v", wanted, err)
		}
	}
}

func TestWhatAReleaseWritesDoesNotStopTheNextTry(t *testing.T) {
	status := " M build/windows/info.json\n?? internal/replication/testdata/formats/1.0.3.json\n M main.go\n?? \"internal/a b.go\"\n"
	if got := notWritten(status); !slices.Equal(got, []string{" M main.go", `?? "internal/a b.go"`}) {
		t.Errorf("got %q", got)
	}
}

// The tag has to have the same as the installer.
func TestARelease(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("there is no git")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	for name, value := range map[string]string{
		"GIT_AUTHOR_NAME": "a", "GIT_AUTHOR_EMAIL": "a@example.com", "GIT_COMMITTER_NAME": "a", "GIT_COMMITTER_EMAIL": "a@example.com",
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
	} {
		t.Setenv(name, value)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"build/windows", "internal/rebuild/testdata/releases", "internal/replication/testdata/formats"} {
		must(os.MkdirAll(dir, 0o755))
	}
	for path := range places {
		content, err := os.ReadFile(filepath.Join(root, path))
		must(err)
		must(os.WriteFile(path, content, 0o644))
	}
	must(os.WriteFile("internal/rebuild/testdata/releases/a", []byte("a"), 0o644))
	must(os.WriteFile("internal/replication/testdata/formats/a", []byte("a"), 0o644))
	for _, args := range [][]string{{"init", "--quiet"}, {"add", "."}, {"commit", "--quiet", "--message", "first"}, {"tag", "1.0.0"}} {
		_, err := git(args...)
		must(err)
	}

	must(run([]string{"check", "9.8.7"}))
	must(run([]string{"write", "9.8.7"}))
	must(os.WriteFile("main.go", []byte("package main"), 0o644))
	if err := run([]string{"tag", "9.8.7"}); err == nil || !strings.Contains(err.Error(), "main.go") {
		t.Errorf("with a file that is not in the commit, got %v", err)
	}
	must(os.Remove("main.go"))
	must(run([]string{"tag", "9.8.7"}))
	info, err := git("show", "9.8.7:build/windows/info.json")
	must(err)
	if !strings.Contains(info, `"9.8.7"`) {
		t.Errorf("the tag has %s", info)
	}
	if err := run([]string{"check", "9.8.7"}); err == nil {
		t.Error("the same version can be released again")
	}
}
