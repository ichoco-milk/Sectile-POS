// Command version has the steps of a release that are about its version. See the task release in Taskfile.yml:
//
//	go run ./build/version check 1.0.0  tells whether that version can be released now
//	go run ./build/version write 1.0.0  writes it in the files that Windows and the installer read it from
//	go run ./build/version tag 1.0.0    keeps what was released in a commit with its tag, only in this PC
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var version = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)

// places are the versions of the app in each file, and not those of what it uses.
var places = map[string]*regexp.Regexp{
	"build/windows/info.json":          regexp.MustCompile(`((?i:"(?:file|product)_?version"): ")[^"]*`),
	"build/windows/wails.exe.manifest": regexp.MustCompile(`(name="Sectile POS" version=")[^"]*`),
}

// written is what a release writes in the repository.
var written = []string{
	"build/windows/info.json", "build/windows/wails.exe.manifest", "internal/rebuild/testdata/releases/", "internal/replication/testdata/formats/",
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 2 || !version.MatchString(args[1]) {
		return fmt.Errorf("expected what to do and a version of three numbers, such as 1.0.0, and got %q", args)
	}
	switch args[0] {
	case "check":
		return check(args[1])
	case "write":
		return write(args[1])
	case "tag":
		return tag(args[1])
	default:
		return fmt.Errorf("unknown step %q", args[0])
	}
}

func check(wanted string) error {
	tags, err := git("tag", "--list")
	if err != nil {
		return err
	}
	if err := checkIsNewer(wanted, strings.Fields(tags)); err != nil {
		return err
	}
	return checkIsClean()
}

// checkIsNewer expects the tags of the versions that were released.
func checkIsNewer(wanted string, tags []string) error {
	for _, tag := range tags {
		released := strings.TrimPrefix(tag, "v")
		if version.MatchString(released) && slices.Compare(numbersOf(wanted), numbersOf(released)) <= 0 {
			return fmt.Errorf("there is already the version %s, so %s would not be offered as an update", released, wanted)
		}
	}
	return nil
}

func numbersOf(version string) (numbers []int) {
	for part := range strings.SplitSeq(version, ".") {
		number, _ := strconv.Atoi(part) // The regular expression already checked it.
		numbers = append(numbers, number)
	}
	return numbers
}

func checkIsClean() error {
	status, err := git("status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return err
	}
	if others := notWritten(status); len(others) > 0 {
		return fmt.Errorf("commit these files first, or the tag would not have what the installer has:\n%s", strings.Join(others, "\n"))
	}
	return nil
}

// notWritten returns the lines of git status that are not about what a release writes, which a release that failed leaves.
func notWritten(status string) (others []string) {
	for line := range strings.Lines(status) {
		line = strings.TrimRight(line, "\r\n")
		if len(line) < 4 {
			continue
		}
		path := strings.Trim(line[3:], `"`)
		if !slices.ContainsFunc(written, func(prefix string) bool { return strings.HasPrefix(path, prefix) }) {
			others = append(others, line)
		}
	}
	return others
}

func write(wanted string) error {
	contents := make(map[string][]byte)
	for path, place := range places {
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !place.Match(content) {
			return fmt.Errorf("%s has no version", path)
		}
		contents[path] = place.ReplaceAll(content, []byte("${1}"+wanted))
	}
	for path, content := range contents {
		if err := os.WriteFile(path, content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func tag(released string) error {
	// Something may have changed while the tests ran, and it would be in the installer.
	if err := checkIsClean(); err != nil {
		return err
	}
	if _, err := git(append([]string{"add", "--"}, written...)...); err != nil {
		return err
	}
	if _, err := git("commit", "--quiet", "--message", "v"+released); err != nil {
		return err
	}
	if _, err := git("tag", released); err != nil {
		return err
	}
	fmt.Printf("The version %s is in this PC, with its tag. To publish it: git push origin HEAD %s\n", released, released)
	fmt.Println("Then upload bin/pos-installer.exe and bin/pos.exe to a release of GitHub with that tag.")
	return nil
}

func git(args ...string) (string, error) {
	output, err := exec.Command("git", args...).Output()
	if err != nil {
		var failure *exec.ExitError
		if errors.As(err, &failure) {
			err = fmt.Errorf("%w: %s", err, failure.Stderr)
		}
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return string(output), nil
}
