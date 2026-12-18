//go:build darwin

package icu

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ReadClipboard reads plain UTF-8 text from the macOS system pasteboard.
func ReadClipboard() (string, error) {
	cmd := exec.Command("/usr/bin/pbpaste")
	cmd.Env = append(os.Environ(), "LC_CTYPE=UTF-8", "LANG=en_US.UTF-8")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("pbpaste failed: %w", err)
	}
	return string(out), nil
}

// WriteClipboard writes plain UTF-8 text to the macOS system pasteboard.
func WriteClipboard(text string) error {
	cmd := exec.Command("/usr/bin/pbcopy")
	cmd.Env = append(os.Environ(), "LC_CTYPE=UTF-8", "LANG=en_US.UTF-8")
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("pbcopy failed: %w", err)
	}
	return nil
}
