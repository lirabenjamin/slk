package main

import (
	"os/exec"
	"runtime"
)

// launchOS starts the platform's default handler for target (a URL or
// file path): open (macOS), rundll32 (Windows), xdg-open (Linux).
func launchOS(target string) error {
	name, args := launchCommand(runtime.GOOS, target)
	return exec.Command(name, args...).Start()
}

// launchCommand is the command launchOS runs for target on goos.
func launchCommand(goos, target string) (string, []string) {
	switch goos {
	case "darwin":
		return "open", []string{target}
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", target}
	default:
		return "xdg-open", []string{target}
	}
}
