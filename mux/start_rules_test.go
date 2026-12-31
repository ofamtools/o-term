package mux

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type blockedError struct{ entry string }

func (e *blockedError) Error() string { return "blocked: " + e.entry }

type testRules struct {
	blocked atomic.Pointer[string]
}

func (r *testRules) set(entry string) {
	r.blocked.Store(&entry)
}

func (r *testRules) current() string {
	if p := r.blocked.Load(); p != nil {
		return *p
	}
	return ""
}

func (r *testRules) MayStart(start ProgramStart) error {
	entry := r.current()
	if entry == "" {
		return nil
	}
	kind, name, ok := strings.Cut(entry, ":")
	if !ok {
		kind, name = "", entry
	}
	if kind == "" || kind == "program" {
		if strings.EqualFold(start.Harness, name) ||
			strings.EqualFold(filepath.Base(start.Binary), name) ||
			strings.Contains(start.Text, name) ||
			strings.Contains(strings.Join(start.Args, " "), name) {
			return &blockedError{entry: entry}
		}
	}
	if kind == "model" && strings.EqualFold(start.Model, name) {
		return &blockedError{entry: entry}
	}
	return nil
}

func (r *testRules) NoteFor(told string) (note, now string) {
	now = r.current()
	if now == told {
		return "", now
	}
	if now == "" {
		return "[Nothing is blocked any more.]", now
	}
	_, name, ok := strings.Cut(now, ":")
	if !ok {
		name = now
	}
	return "[Off limits on this machine: the model " + name + ".]", now
}

func TestPanesFollowTheListOfWhatIsOffLimits(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "claude")
	got := filepath.Join(dir, "got")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >> "+got+"\ncat >> "+got+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	rules := &testRules{}
	rules.set("program:claude")
	m := New(nil)
	defer m.StopAll()
	m.SetStartRules(rules)
	spec := &HarnessSpec{ID: "claude", Title: "Claude", Binary: program}
	for name, opts := range map[string]SpawnOptions{
		"program": {Harness: "claude", HarnessSpec: spec, InitialPrompt: "Fix it"},
		"command": {Harness: "shell", Command: "cd / && " + program},
		"shell":   {Harness: "shell", InitialPrompt: program + " hello"},
	} {
		var blocked *blockedError
		if _, err := m.Spawn(opts); !errors.As(err, &blocked) || blocked.entry != "program:claude" || len(m.List()) != 0 {
			t.Errorf("%s: %v, %d panes", name, err, len(m.List()))
		}
	}
	reads := func(want string, times int) string {
		t.Helper()
		var text string
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			raw, _ := os.ReadFile(got)
			if text = string(raw); strings.Count(text, want) == times {
				return text
			}
		}
		t.Fatalf("%q is not there %d times:\n%s", want, times, text)
		return ""
	}
	rules.set("model:opus")
	info, err := m.Spawn(SpawnOptions{Harness: "claude", HarnessSpec: spec, InitialPrompt: "Fix it"})
	if err != nil {
		t.Fatal(err)
	}
	if text := reads("the model opus", 1); !strings.HasPrefix(text, "Fix it\n\n[Off limits on this machine: ") || info.Prompt != strings.TrimSpace(text) {
		t.Errorf("the first prompt is %q, told as %q", text, info.Prompt)
	}
	send := func(text string) {
		t.Helper()
		if err := m.SendLine(info.ID, text, true); err != nil {
			t.Fatal(err)
		}
	}
	send("and the tests")
	reads("and the tests", 1)
	reads("the model opus", 1)
	rules.set("model:sonnet")
	send("/clear all")
	reads("/clear all", 1)
	send("now the docs")
	reads("the model sonnet", 1)
}

func TestTheModelOfAPaneReachesTheProgramAndTheRules(t *testing.T) {
	spec := HarnessSpec{ID: "mine", Title: "Mine", Model: "opus", InteractiveArgs: "--model opus --fast", TakesModel: "--model {model}"}
	m, rules := New(nil), &testRules{}
	defer m.StopAll()
	m.SetStartRules(rules)
	for _, tc := range []struct{ list, model, args string }{
		{"", "", "--model opus --fast Go"},
		{"", "default", "--model opus --fast Go"},
		{"", "sonnet", "--fast --model sonnet Go"},
		{"mine", "sonnet", ""},
	} {
		rules.set(tc.list)
		opts := SpawnOptions{Harness: "mine", Model: tc.model, InitialPrompt: "Go"}
		_, args, _, err := m.mayStart(&opts, spec)
		if (err != nil) != (tc.args == "") || tc.args != "" && strings.Join(args, " ") != tc.args {
			t.Errorf("%+v: %q %v", tc, args, err)
		}
	}
	rules.set("")
	if _, _, _, err := m.mayStart(&SpawnOptions{Harness: "shell", Model: "small"}, BuiltinHarness("shell")); err == nil {
		t.Error("a program that takes no model starts without a word")
	}
}
