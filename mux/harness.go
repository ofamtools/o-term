package mux

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"unicode"

	"ofam.dev/o-agentkit/harnesses"
)

// ModelArgsProp is the property name holding a harness's model CLI template
// (for example, "--model {model}").
const ModelArgsProp = "modelArgs"

// HarnessSpec describes how to launch one of the supported CLI AI agents or shell.
type HarnessSpec struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Binary          string `json:"binary"`
	Model           string `json:"model"`
	Effort          string `json:"effort"`
	InteractiveArgs string `json:"interactiveArgs"`
	BatchArgs       string `json:"batchArgs"`
	TakesModel      string `json:"modelArgs,omitempty"` // how it is given a model, such as --model {model}
	Installed       bool   `json:"installed"`
}

// BuiltinHarness returns the default HarnessSpec for claude, codex, antigravity, omp, or shell,
// loaded from the embedded JSON harness catalog.
func BuiltinHarness(id string) HarnessSpec {
	def, ok := harnesses.Lookup(id)
	if !ok || !def.Runnable {
		def, _ = harnesses.Lookup("shell")
	}
	bin := def.Binary
	if len(def.FallbackBinaries) > 0 {
		if _, err := exec.LookPath(bin); err != nil {
			for _, fallback := range def.FallbackBinaries {
				if _, ferr := exec.LookPath(fallback); ferr == nil {
					bin = fallback
					break
				}
			}
		}
	}
	spec := HarnessSpec{
		ID:              def.ID,
		Title:           def.Title,
		Binary:          bin,
		Model:           def.Model,
		Effort:          def.Effort,
		InteractiveArgs: def.InteractiveArgs,
		BatchArgs:       def.BatchArgs,
		TakesModel:      def.ModelArgs,
	}
	_, err := exec.LookPath(spec.Binary)
	spec.Installed = err == nil
	return spec
}

// HarnessFromProps builds a HarnessSpec from a harness ID and a string property
// lookup function (such as a store record's StringProp method).
func HarnessFromProps(id string, prop func(string) string) HarnessSpec {
	get := func(key string) string {
		if prop == nil {
			return ""
		}
		return prop(key)
	}
	base := BuiltinHarness(id)
	if binary := get("binary"); base.ID == "shell" && id != base.ID && binary != "" && !onlyShell(binary) {
		base = HarnessSpec{ID: id, Title: id, Model: "default"} // an unrecognized custom program
	}
	if v := get("title"); v != "" {
		base.Title = v
	}
	if v := get("binary"); v != "" {
		base.Binary = v
	}
	if v := get("model"); v != "" {
		base.Model = v
	}
	if v := get("effort"); v != "" {
		base.Effort = v
	}
	if v := get("interactiveArgs"); v != "" {
		base.InteractiveArgs = v
	}
	if v := get("batchArgs"); v != "" {
		base.BatchArgs = v
	}
	if v := get(ModelArgsProp); v != "" {
		base.TakesModel = v
	}
	_, err := exec.LookPath(base.Binary)
	base.Installed = err == nil
	return base
}

// SupportedHarnesses returns the runnable CLI AI agents plus interactive shell.
func SupportedHarnesses() []HarnessSpec {
	defs := harnesses.Runnable()
	out := make([]HarnessSpec, len(defs))
	for i, d := range defs {
		out[i] = BuiltinHarness(d.ID)
	}
	return out
}

// ModelArgs returns the arguments that start this program with model.
// Empty/default/auto/none leaves the choice to the program.
func (h HarnessSpec) ModelArgs(model string) ([]string, error) {
	takes := h.TakesModel
	if takes == "" {
		takes = BuiltinHarness(h.ID).TakesModel // an older client may not send it
	}
	args, err := ModelArguments(takes, model)
	if err != nil {
		return nil, fmt.Errorf("unknown how %s takes a model, so it cannot be started with %s (%s): %w", h.Title, model, ModelArgsProp, err)
	}
	return args, nil
}

// ModelArguments expands a model template such as "--model {model}" for model.
// Returns nil when model is empty or leaves selection to the program ("default", "auto", "none").
func ModelArguments(text, model string) ([]string, error) {
	model = strings.TrimSpace(model)
	if !namesModel(model) {
		return nil, nil
	}
	args, ok := splitShellWords(text)
	if !ok {
		return nil, fmt.Errorf("its arguments cannot be read: %s", text)
	}
	if !slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, "{model}") }) {
		return nil, errors.New("it does not say how it takes a model")
	}
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = strings.ReplaceAll(arg, "{model}", model)
	}
	return out, nil
}

// WithoutModel strips existing model flags (--model, -m, -c model=...) from args
// so a requested model can replace them cleanly. Special-case flags such as
// --fallback-model are preserved.
func WithoutModel(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			return append(out, args[i:]...)
		}
		_, words := modelAt(args[i:])
		if words == 0 || strings.HasPrefix(args[i], "--") && !strings.HasPrefix(args[i], "--model") && !strings.HasPrefix(args[i], "--config") {
			words = 0
			out = append(out, args[i])
		}
		i += max(0, words-1)
	}
	return out
}

func modelAt(args []string) (model string, words int) {
	flag, value, joined := strings.Cut(args[0], "=")
	words = 1
	if !joined && len(args) > 1 {
		value, words = args[1], 2
	}
	switch {
	case flag == "-m" || strings.HasPrefix(flag, "--") && strings.HasSuffix(flag, "model") && !strings.ContainsAny(flag, " \n"):
		return value, words
	case !joined && (flag == "-c" || flag == "--config"):
		if model, ok := strings.CutPrefix(strings.ReplaceAll(value, " ", ""), "model="); ok {
			return model, words
		}
	}
	return "", 0
}

func namesModel(model string) bool {
	switch strings.ToLower(strings.TrimSpace(model)) {
	case "", "default", "auto", "none":
		return false
	}
	return true
}

func splitShellWords(text string) ([]string, bool) {
	var words []string
	var cur strings.Builder
	inWord := false
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch {
		case c == '\\':
			i++
			if i < len(runes) && runes[i] != '\n' {
				cur.WriteRune(runes[i])
				inWord = true
			}
		case c == '\'':
			end := slices.Index(runes[i+1:], '\'')
			if end < 0 {
				return nil, false
			}
			cur.WriteString(string(runes[i+1 : i+1+end]))
			inWord = true
			i += end + 1
		case c == '"':
			i++
			closed := false
			for i < len(runes) {
				if runes[i] == '"' {
					closed = true
					break
				}
				if runes[i] == '\\' && i+1 < len(runes) && strings.ContainsRune(`"$\`+"`", runes[i+1]) {
					i++
				}
				cur.WriteRune(runes[i])
				i++
			}
			if !closed {
				return nil, false
			}
			inWord = true
		case unicode.IsSpace(c):
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(c)
			inWord = true
		}
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words, true
}

// start is the command of a new pane, with the model that it asks for: that takes the place of
// one in the arguments of the program. A pane that asks for none shows the one of the harness.
func (h HarnessSpec) start(opts *SpawnOptions) (bin string, args []string, err error) {
	asked := opts.Model
	if opts.Model == "" {
		opts.Model = h.Model
	}
	bin, args = h.BuildCommand(opts.Command, opts.InitialPrompt)
	if strings.TrimSpace(opts.Command) != "" {
		return bin, args, nil // the command runs instead of the program
	}
	model, err := h.ModelArgs(asked)
	if err != nil || len(model) == 0 {
		return bin, args, err
	}
	own := len(strings.Fields(h.InteractiveArgs))
	return bin, slices.Concat(WithoutModel(args[:own]), model, args[own:]), nil
}

// BuildCommand constructs the argv slice for launching a harness interactively in a PTY.
func (h HarnessSpec) BuildCommand(overrideCmd string, initialPrompt string) (string, []string) {
	if strings.TrimSpace(overrideCmd) != "" {
		return "sh", []string{"-c", overrideCmd}
	}
	var args []string
	if strings.TrimSpace(h.InteractiveArgs) != "" {
		args = append(args, strings.Fields(h.InteractiveArgs)...)
	}
	prompt := strings.TrimSpace(initialPrompt)
	if prompt != "" && h.ID != "shell" {
		if def, ok := harnesses.Lookup(h.ID); ok && def.PromptFlag != "" {
			args = append(args, def.PromptFlag, prompt)
		} else {
			args = append(args, prompt)
		}
	}
	return h.Binary, args
}
