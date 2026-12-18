//go:build !darwin && !linux && !windows

package icu

import "errors"

func ReadClipboard() (string, error) {
	return "", errors.New("clipboard unsupported on this platform")
}

func WriteClipboard(string) error {
	return errors.New("clipboard unsupported on this platform")
}
