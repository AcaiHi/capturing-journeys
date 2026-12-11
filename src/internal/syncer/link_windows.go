//go:build windows

package syncer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// IsLink reports whether path is a symlink or a Windows directory junction (reparse point),
// including broken junctions whose target no longer exists.
func IsLink(path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return true
	}
	if attr, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		return attr.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
	}
	return false
}

// MakeLink creates a Windows directory junction without requiring administrator privileges.
func MakeLink(link, target string) error {
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return err
	}
	cmd := exec.Command("cmd", "/c", "mklink", "/J", link, target)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("mklink /J 失敗: %w (%s)", err, string(out))
	}
	return nil
}

// RemoveLink removes a Windows directory junction or symlink without touching its target.
func RemoveLink(link string) error {
	return os.Remove(link)
}
