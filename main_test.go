package main

import (
	"regexp"
	"strings"
	"testing"
)

// The single-instance ID becomes a D-Bus name on Linux: dot-separated
// elements of [A-Za-z0-9_-] that must not start with a digit. An invalid ID
// makes the app exit silently at startup.
func TestSingleInstanceIDIsValidDBusName(t *testing.T) {
	element := regexp.MustCompile(`^[A-Za-z_-][A-Za-z0-9_-]*$`)
	for _, path := range []string{"/home/u/.config/trackpf/trackpf.db", "/tmp/x.db", "C:\\\\Users\\\\u\\\\trackpf.db", ""} {
		id := "io.trackpf.app." + dbID(path)
		for _, el := range strings.Split(id, ".") {
			if !element.MatchString(el) {
				t.Errorf("dbID(%q) → %q: element %q is not a valid D-Bus name element", path, id, el)
			}
		}
	}
	if dbID("/a") == dbID("/b") {
		t.Error("different databases must get different IDs")
	}
}
