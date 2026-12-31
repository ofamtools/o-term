package mux

import "strings"

// ProgramStart describes a program that is about to be started: which agent
// harness was requested, the resolved binary and arguments, the model, and any
// shell command text that will run.
type ProgramStart struct {
	Harness string
	Binary  string
	Args    []string
	Model   string
	Text    string
}

// BeforeStart hears of a program right before it starts in a folder, with the environment that
// it gets. The start waits for it, and nothing that it does can stop the start.
type BeforeStart func(start ProgramStart, cwd string, env []string)

// SetBeforeStart registers a callback invoked right before each new pane starts.
func (m *Multiplexer) SetBeforeStart(fn BeforeStart) {
	m.mu.Lock()
	m.beforeStart = fn
	m.mu.Unlock()
}

func (m *Multiplexer) aboutToStart(opts SpawnOptions, h HarnessSpec, bin string, args, env []string) {
	m.mu.RLock()
	fn := m.beforeStart
	m.mu.RUnlock()
	if fn == nil {
		return
	}
	start := ProgramStart{Harness: h.ID, Binary: bin, Args: args, Text: opts.Command}
	if strings.TrimSpace(opts.Command) != "" {
		start.Harness = "" // the command runs instead of the program
	} else if h.ID == "shell" || strings.EqualFold(strings.TrimSpace(opts.Harness), "shell") {
		start.Text = opts.InitialPrompt // the shell runs it
	}
	fn(start, opts.Cwd, env)
}
