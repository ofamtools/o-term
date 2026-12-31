package archtest_test

import (
	"testing"

	"ofam.dev/o-archtest"
)

func TestEncapsulation(t *testing.T) {
	registry := map[string][]string{
		"vt/terminal.go":     {"Terminal"},
		"kittyimage/slot.go": {"Slot"},
		"mux/mux.go":         {"Multiplexer", "paneSession"},
		"mux/dirty.go":       {"dirtyCoalescer"},
		"mux/input_box.go":   {"inputBox"},
		"mux/keyboard.go":    {"paneKeys"},
		"mux/gone.go":        {"leaving"},
		"mux/deliver.go":     {"attendance"},
		"mux/reading.go":     {"reading"},
		"mux/question.go":    {"questionSeen"},
	}
	v1, err := archtest.CheckStatefulStructs(".", registry)
	if err != nil {
		t.Fatal(err)
	}
	v2, err := archtest.CheckPrivateAccess(".", registry)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range append(v1, v2...) {
		t.Errorf("%s:%d [%s] %s", v.File, v.Line, v.Rule, v.Message)
	}
}
