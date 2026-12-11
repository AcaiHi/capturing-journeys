//go:build !windows

package syncer

import (
	"os"
	"path/filepath"
)

// IsLink reports whether path is a symlink (including broken symlinks).
func IsLink(path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeSymlink != 0
}

// MakeLink creates a directory symlink on Unix systems.
func MakeLink(link, target string) error {
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return err
	}
	return os.Symlink(target, link)
}

// RemoveLink unlinks a symlink without touching its target.
func RemoveLink(link string) error {
	return os.Remove(link)
}
