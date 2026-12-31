package mux

import (
	"slices"
	"testing"
)

func TestAProgramWithANameOfItsOwnGetsItsPrompt(t *testing.T) {
	for _, c := range []struct {
		id, binary string
		want       []string
	}{
		{"mender", "/opt/mender", []string{"Mend it."}},
		{"my-shell", "/bin/zsh", []string{"-l"}}, // a shell gets it later, as a command
	} {
		props := map[string]string{"binary": c.binary}
		h := HarnessFromProps(c.id, func(k string) string { return props[k] })
		if bin, args := h.BuildCommand("", "Mend it."); bin != c.binary || !slices.Equal(args, c.want) {
			t.Errorf("%s is started as %s %q", c.id, bin, args)
		}
	}
}
