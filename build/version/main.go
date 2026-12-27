// Command version writes the version of the app in the files that Windows and the installer read it from:
// go run ./build/version 1.0.0
package main

import (
	"fmt"
	"os"
	"regexp"
)

var version = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)

// places are the versions of the app in each file, and not those of what it uses.
var places = map[string]*regexp.Regexp{
	"build/windows/info.json":          regexp.MustCompile(`((?i:"(?:file|product)_?version"): ")[^"]*`),
	"build/windows/wails.exe.manifest": regexp.MustCompile(`(name="Sectile POS" version=")[^"]*`),
}

func main() {
	if len(os.Args) != 2 || !version.MatchString(os.Args[1]) {
		fail(fmt.Errorf("expected a version of three numbers, such as 1.0.0, and got %q", os.Args[1:]))
	}
	written := make(map[string][]byte)
	for path, place := range places {
		content, err := os.ReadFile(path)
		if err != nil {
			fail(err)
		}
		if !place.Match(content) {
			fail(fmt.Errorf("%s has no version", path))
		}
		written[path] = place.ReplaceAll(content, []byte("${1}"+os.Args[1]))
	}
	for path, content := range written {
		if err := os.WriteFile(path, content, 0o644); err != nil {
			fail(err)
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
