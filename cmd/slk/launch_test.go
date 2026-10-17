package main

import (
	"reflect"
	"testing"
)

// TestLaunchCommandPerOS pins the OS default-handler dispatch that
// launchOS (DesktopService.Open) uses for `d` downloads and `p`
// PDF/HTML previews, without starting anything.
func TestLaunchCommandPerOS(t *testing.T) {
	const target = "/tmp/cache/slk/previews/F1/doc.pdf"
	cases := []struct {
		goos     string
		wantName string
		wantArgs []string
	}{
		{"darwin", "open", []string{target}},
		{"windows", "rundll32", []string{"url.dll,FileProtocolHandler", target}},
		{"linux", "xdg-open", []string{target}},
		{"freebsd", "xdg-open", []string{target}},
	}
	for _, c := range cases {
		name, args := launchCommand(c.goos, target)
		if name != c.wantName || !reflect.DeepEqual(args, c.wantArgs) {
			t.Errorf("launchCommand(%q) = %q %q, want %q %q", c.goos, name, args, c.wantName, c.wantArgs)
		}
	}
}
