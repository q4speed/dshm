package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var validEntry = regexp.MustCompile("^p-[a-f0-9]{32}$")

// ConsoleEntry persists one random segment per installation. Never regenerate damaged state.
func ConsoleEntry(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	target := filepath.Join(dir, "console-entry")
	read := func() (string, error) {
		data, err := os.ReadFile(target)
		if err != nil {
			return "", err
		}
		s := strings.TrimSpace(string(data))
		if !validEntry.MatchString(s) {
			return "", errors.New("invalid console-entry, restore instance configuration")
		}
		return "/" + s + "/", nil
	}
	existing, err := read()
	if !errors.Is(err, os.ErrNotExist) {
		return existing, err
	}
	var buf [16]byte
	if _, err = rand.Read(buf[:]); err != nil {
		return "", err
	}
	// Publish the complete file atomically even when two processes initialize concurrently.
	f, err := os.CreateTemp(dir, ".entry-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.WriteString("p-" + hex.EncodeToString(buf[:]) + "\n")
	if err = errors.Join(writeErr, f.Close()); err != nil {
		return "", err
	}
	if err = os.Link(f.Name(), target); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	return read()
}
