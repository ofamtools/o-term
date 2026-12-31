package mux

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "oterm-shelltest-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// Without any startup file zsh runs zsh-newuser-install, which prompts interactively.
	if err := os.WriteFile(filepath.Join(dir, ".zshrc"), nil, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = os.Setenv("ZDOTDIR", dir)
	_ = os.Setenv("skip_global_compinit", "1")
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
