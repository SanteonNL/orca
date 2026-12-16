// Package browser opens a URL in the user's default web browser.
package browser

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

// Open hands url to the system's default browser and returns once the request was made;
// it does not wait for the browser.
func Open(url string) error {
	name, args := command(runtime.GOOS, os.Getenv("WSL_DISTRO_NAME") != "", url)
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not start %s: %w", name, err)
	}
	go cmd.Wait() // do not leave a zombie behind
	return nil
}

// command picks the program that opens a URL on this system.
func command(goos string, wsl bool, url string) (string, []string) {
	switch {
	case goos == "windows", wsl:
		// Under WSL the browser is the Windows one; Linux openers there usually lead nowhere.
		return "rundll32.exe", []string{"url.dll,FileProtocolHandler", url}
	case goos == "darwin":
		return "open", []string{url}
	default:
		return "xdg-open", []string{url}
	}
}
