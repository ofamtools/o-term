package mux

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ResolveCwd turns a stored or typed folder into the path handed to a process:
// surrounding whitespace is trimmed and a leading `~` or `~/` becomes the user's
// home directory. Empty stays empty so callers keep their own defaults.
func ResolveCwd(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if dir == "~" {
				return home
			}
			return filepath.Join(home, dir[2:])
		}
	}
	return dir
}

// CheckCwd reports a resolved folder that a process cannot start in. Without it
// exec blames the binary ("fork/exec /bin/sh: no such file or directory").
func CheckCwd(dir string) error {
	if dir == "" {
		return nil
	}
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("folder does not exist: %s", dir)
	case err != nil:
		return fmt.Errorf("cannot open folder %s: %w", dir, err)
	case !info.IsDir():
		return fmt.Errorf("not a folder: %s", dir)
	}
	return nil
}
