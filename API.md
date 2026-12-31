# ofam.dev/o-term — API Reference

Generated stripped-down Go API summary for agents (`apidoc`).

## `ofam.dev/o-term/kittyimage` (`package kittyimage`)

Package kittyimage encodes and tracks terminal images using the Kitty Graphics Protocol.

### Constants
```go
const ChunkLimit = 4096
```

### Functions
- `func EncodeDeleteImage(id uint32) string` — EncodeDeleteImage deletes all placements for id and frees the image data in the terminal.
- `func EncodeDeletePlacement(id, placement uint32) string` — EncodeDeletePlacement deletes one placement while keeping the transmitted image data cached.
- `func EncodePlace(id, placement uint32, r Rect) string` — EncodePlace encodes a cursor move and Kitty graphics placement sequence for image id in r.
- `func EncodeTransmit(id uint32, png []byte) string` — EncodeTransmit encodes PNG image bytes as chunked Kitty graphics transmit sequences for id.
- `func Supported(getenv func(string) string, extraBlockers ...string) bool` — Supported reports whether the terminal displays Kitty graphics without an intervening multiplexer swallowing them.
- `func Wanted(setting string, getenv func(string) string, extraBlockers ...string) bool` — Wanted reports whether a user image-mode setting asks for Kitty graphics in this terminal.

### Types
#### `type Rect`
Rect is a 0-based terminal cell rectangle where an image placement lives.
```go
type Rect struct {
	X, Y, W, H int
}
```

#### `type Slot`
Slot tracks the upload and placement lifecycle of one Kitty graphics image across frames.
```go
type Slot struct {
	// contains filtered or unexported fields
}
```
- `func NewSlot(imageID, placementID uint32, png []byte) Slot` — NewSlot returns a Slot configured for the given Kitty image ID, placement ID, and PNG bytes.
- `func (s *Slot) Active() bool` — Active reports whether the current frame enabled this slot via Begin(true).
- `func (s *Slot) Begin(active bool)` — Begin starts a frame, resetting any previously marked placement rectangle.
- `func (s *Slot) Clear(w io.Writer)` — Clear deletes the image and its placement from the terminal, freeing terminal memory.
- `func (s *Slot) Configure(imageID, placementID uint32, png []byte)` — Configure sets or updates the image identity and PNG payload on a Slot. It is a no-op when imageID, placementID, and png are unchanged.
- `func (s *Slot) Invalidate()` — Invalidate forces the next Sync to re-place the image even if its rect and cells are unchanged.
- `func (s *Slot) Mark(r Rect)` — Mark records the blank screen rectangle reserved for the image in this frame.
- `func (s *Slot) Sync(w io.Writer, surface Surface, flushed int)` — Sync brings the terminal in line with the current frame.

#### `type Surface`
Surface is the read-only screen buffer queried when syncing an image placement. Any screen exposing grid dimensions, hardware cursor state, and cells satisfies Surface.
```go
type Surface interface {
	Size() (int, int)
	Cursor() (int, int, bool)
	CellAt(x, y int) vt.Cell
}
```


## `ofam.dev/o-term/mux` (`package mux`)

### Constants
```go
const DefaultDirtyCoalesce = 16 * time.Millisecond
const ModelArgsProp = "modelArgs"
```

### Variables
```go
var ErrPlainKeysOnly = errors.New("the daemon only takes plain keys")
```

### Functions
- `func CheckCwd(dir string) error` — CheckCwd reports a resolved folder that a process cannot start in. Without it exec blames the binary ("fork/exec /bin/sh: no such file or directory").
- `func ClearCloseOnExec(fd uintptr) error` — ClearCloseOnExec clears FD_CLOEXEC on fd so it remains open across syscall.Exec.
- `func IsShellHarness(harness string) bool` — IsShellHarness reports whether harness names an interactive shell rather than an AI agent.
- `func ModelArguments(text, model string) ([]string, error)` — ModelArguments expands a model template such as "--model {model}" for model. Returns nil when model is empty or leaves selection to the program ("default", "auto", "none").
- `func ResolveCwd(dir string) string` — ResolveCwd turns a stored or typed folder into the path handed to a process: surrounding whitespace is trimmed and a leading `~` or `~/` becomes the user's home directory.
- `func SendKeys(b Backend, paneID string, raw []byte) error` — SendKeys types raw, which are keys as the host terminal sent them, into a pane. Without a KeyWriter the program gets the plain old bytes.
- `func SendPlainKeys(b Backend, paneID string, raw []byte) error` — SendPlainKeys types raw as the plain old bytes, whatever the program asked for.
- `func WithoutModel(args []string) []string` — WithoutModel strips existing model flags (--model, -m, -c model=...) from args so a requested model can replace them cleanly.

### Types
#### `type Backend`
Backend abstracts the live PTY multiplexer so TUI, CLI, MCP, and pipeline callers work identically against either an in-process *Multiplexer or a detached daemon client that sur...
```go
type Backend interface {
	SetDirtyCallback(fn func(paneID string))
	SetStateChangeCallback(fn StateChangeFunc)
	Spawn(opts SpawnOptions) (PaneInfo, error)
	Write(paneID string, data []byte) error
	SendLine(paneID, text string, submit bool) error
	Resize(paneID string, cols, rows int) error
	Stop(paneID string) error
	Close(paneID string) error
	StopAll()
	Detach() error
	IsRemote() bool
	List() []PaneInfo
	Get(paneID string) (PaneInfo, bool)
	SnapshotCells(paneID string, dst []vt.Cell) (vt.Snapshot, error)
	SnapshotText(paneID string) (string, error)
	RecentLines(paneID string, n int) ([]string, error)
}
```

#### `type BeforeStart`
BeforeStart hears of a program right before it starts in a folder, with the environment that it gets. The start waits for it, and nothing that it does can stop the start.
```go
type BeforeStart func(start ProgramStart, cwd string, env []string)
```

#### `type BoxState`
BoxState says what the input box of a pane's program holds, as far as the keys tell.
```go
type BoxState string
```

#### `type DecodedKey`
DecodedKey is one key event decoded from raw terminal bytes, ready to be encoded for a pane's active KeyProtocol or for legacy terminal input.
```go
type DecodedKey struct {
	Legacy	[]byte
	RawFor	func(KeyProtocol) []byte
	NewLine	bool
}
```
- `func DecodeKeys(buf []byte) []DecodedKey` — DecodeKeys parses raw terminal input bytes into DecodedKeys capable of translating between legacy VT sequences, Kitty CSI-u, and xterm modifyOtherKeys.

#### `type HandoffPane`
HandoffPane describes one multiplexed PTY pane passed across a zero-loss in-place daemon exec upgrade.
```go
type HandoffPane struct {
	ID		string		`json:"id"`
	Title		string		`json:"title"`
	Harness		string		`json:"harness"`
	Model		string		`json:"model"`
	Command		string		`json:"command"`
	Cwd		string		`json:"cwd"`
	TaskID		string		`json:"taskId"`
	LaneID		string		`json:"laneId,omitempty"`
	ProjectID	string		`json:"projectId,omitempty"`
	FD		int		`json:"fd"`
	PID		int		`json:"pid"`
	Alive		bool		`json:"alive"`
	Leaving		bool		`json:"leaving,omitempty"`
	ExitCode	int		`json:"exitCode"`
	Cols		int		`json:"cols"`
	Rows		int		`json:"rows"`
	StartedAt	time.Time	`json:"startedAt"`
	LastOutput	time.Time	`json:"lastOutput"`
	WorkOutput	time.Time	`json:"workOutput,omitempty"`
	NeedsInput	bool		`json:"needsInput,omitempty"`
	LastStatus	string		`json:"lastStatus,omitempty"`
	LastTermStatus	string		`json:"lastTermStatus,omitempty"`
	LastScanEp	uint64		`json:"lastScanEp,omitempty"`
	AgentHooked	bool		`json:"agentHooked,omitempty"`
	ReportsPrompts	bool		`json:"reportsPrompts,omitempty"`
	AgentStatus	string		`json:"agentStatus,omitempty"`
	AgentStatusAt	time.Time	`json:"agentStatusAt,omitempty"`
	InTurn		bool		`json:"inTurn,omitempty"`
	TurnOver	bool		`json:"turnOver,omitempty"`
	EverSubmitted	bool		`json:"everSubmitted,omitempty"`
	SubmittedAt	time.Time	`json:"submittedAt,omitempty"`
	HasOverrideCmd	bool		`json:"hasOverrideCmd,omitempty"`
	HasInitialTask	bool		`json:"hasInitialTask,omitempty"`
	Box		BoxState	`json:"box,omitempty"`
	Unsent		string		`json:"unsent,omitempty"`
	Exact		bool		`json:"exact,omitempty"`
	Typed		bool		`json:"typed,omitempty"`
	Told		string		`json:"told,omitempty"`
	KeysFor		int		`json:"keysFor,omitempty"`
	TermState	vt.State	`json:"termState"`
}
```

#### `type HarnessSpec`
HarnessSpec describes how to launch one of the supported CLI AI agents or shell.
```go
type HarnessSpec struct {
	ID		string	`json:"id"`
	Title		string	`json:"title"`
	Binary		string	`json:"binary"`
	Model		string	`json:"model"`
	Effort		string	`json:"effort"`
	InteractiveArgs	string	`json:"interactiveArgs"`
	BatchArgs	string	`json:"batchArgs"`
	TakesModel	string	`json:"modelArgs,omitempty"`
	Installed	bool	`json:"installed"`
}
```
- `func BuiltinHarness(id string) HarnessSpec` — BuiltinHarness returns the default HarnessSpec for claude, codex, antigravity, omp, or shell, loaded from the embedded JSON harness catalog.
- `func HarnessFromProps(id string, prop func(string) string) HarnessSpec` — HarnessFromProps builds a HarnessSpec from a harness ID and a string property lookup function (such as a store record's StringProp method).
- `func SupportedHarnesses() []HarnessSpec` — SupportedHarnesses returns the runnable CLI AI agents plus interactive shell.
- `func (h HarnessSpec) BuildCommand(overrideCmd string, initialPrompt string) (string, []string)` — BuildCommand constructs the argv slice for launching a harness interactively in a PTY.
- `func (h HarnessSpec) ModelArgs(model string) ([]string, error)` — ModelArgs returns the arguments that start this program with model. Empty/default/auto/none leaves the choice to the program.

#### `type KeyDecoder`
KeyDecoder splits raw terminal input bytes into individual DecodedKeys.
```go
type KeyDecoder func(raw []byte) []DecodedKey
```

#### `type KeyProtocol`
KeyProtocol is the form in which a program asked for its keys: flags of the Kitty keyboard protocol, or a level of xterm's modifyOtherKeys.
```go
type KeyProtocol struct {
	Kitty	int
	Modify	int
}
```

#### `type KeyWriter`
KeyWriter is a multiplexer that sends keys in the form that the program in the pane asked for.
```go
type KeyWriter interface {
	WriteKeys(paneID string, raw []byte) error
}
```

#### `type Multiplexer`
Multiplexer manages multiple concurrent PTY agent/shell sessions with zero-lag background I/O readers, coalesced dirty notifications, and active agent state tracking.
```go
type Multiplexer struct {
	// contains filtered or unexported fields
}
```
- `func New(onDirty func(paneID string)) *Multiplexer` — New creates a new Multiplexer. onDirty is called (non-blocking) whenever a pane produces output or changes lifecycle state.
- `func (m *Multiplexer) AdoptFromUpgrade(items []HandoffPane) error` — AdoptFromUpgrade reattaches inherited PTY master FDs and lossless VT screen state exported by ExportForUpgrade before syscall.Exec.
- `func (m *Multiplexer) Asking(paneID string) bool` — Asking reports whether a pane's program waits for an answer of the user.
- `func (m *Multiplexer) Attend(paneID string) error` — Attend notes that the user is in a pane, or with no pane, only in the app. It has to be repeated.
- `func (m *Multiplexer) Attended(paneID string) bool` — Attended reports whether the user is in a pane.
- `func (m *Multiplexer) AwayFor() time.Duration` — AwayFor is how long the user has not been in the app.
- `func (m *Multiplexer) BoxEmpty(paneID string) bool` — BoxEmpty reports whether a pane's input box has no unsent text for sure.
- `func (m *Multiplexer) ClearAndDeliver(paneID, text string, submit bool) (bool, error)` — ClearAndDeliver atomically clears any unsent text currently in paneID's input box and optionally types and submits text.
- `func (m *Multiplexer) ClearDraft(paneID, want string) bool` — ClearDraft erases a draft and reports whether the screen shows an empty box then. Whoever calls it has saved the draft before.
- `func (m *Multiplexer) Close(paneID string) error` — Close kills the pane's process tree (process group and all descendant processes/groups), closes its PTY, and removes it from the multiplexer so it disappears immediately from al...
- `func (m *Multiplexer) Deliver(paneID, text string, submit, force bool) (bool, error)` — Deliver types a whole message into a pane, unless its input box may hold unsent text: then it returns false.
- `func (m *Multiplexer) DeliverAtWork(paneID, text string) (bool, error)` — DeliverAtWork types a whole message into the box of an agent that works, and sends it.
- `func (m *Multiplexer) Detach() error` — Detach is a no-op for an in-process Multiplexer (used by remote daemon clients).
- `func (m *Multiplexer) DirtyCoalesce() time.Duration` — DirtyCoalesce returns the active per-pane dirty coalescing interval.
- `func (m *Multiplexer) Draft(paneID string) (string, bool)` — Draft returns the unsent text of an agent's input box, if it is known exactly: the keys and the screen must tell the same.
- `func (m *Multiplexer) ExportForUpgrade() ([]HandoffPane, []*os.File, error)` — ExportForUpgrade snapshots all panes in creation order and duplicates every live PTY master FD so the replacement daemon binary launched via syscall.Exec can adopt them without ...
- `func (m *Multiplexer) Get(paneID string) (PaneInfo, bool)` — Get returns immutable PaneInfo for one pane.
- `func (m *Multiplexer) Gone(paneID string) bool` — Gone reports whether no program of a pane is left, including detached descendants tracked when the pane was stopped or closed.
- `func (m *Multiplexer) HoldOutput(limit time.Duration) (late int)` — HoldOutput stops the reading of all panes until Resume.
- `func (m *Multiplexer) IsRemote() bool` — IsRemote reports false for an in-process Multiplexer.
- `func (m *Multiplexer) List() []PaneInfo` — List returns immutable PaneInfo snapshots for all managed panes in creation order.
- `func (m *Multiplexer) Offspring(paneID string) []Program` — Offspring are the programs that the program of a pane started, and those that they started.
- `func (m *Multiplexer) PromptTaken(paneID string)` — PromptTaken notes that the pane's tool took in a prompt, which emptied its box.
- `func (m *Multiplexer) PutDraft(paneID, text string) bool` — PutDraft types a draft into an empty box again, without enter.
- `func (m *Multiplexer) Ready(paneID string) bool` — Ready reports whether a pane's agent has finished its turn and asks nothing.
- `func (m *Multiplexer) RecentLines(paneID string, n int) ([]string, error)` — RecentLines returns the last n non-empty lines for compact Feed/Focus cards.
- `func (m *Multiplexer) Resize(paneID string, cols, rows int) error` — Resize updates both the VT100 grid and the kernel PTY window size (TIOCSWINSZ).
- `func (m *Multiplexer) Resume()` — Resume goes on after StopMonitorOnly and HoldOutput, because the exec failed.
- `func (m *Multiplexer) SendLine(paneID, text string, submit bool) error` — SendLine writes text to a pane and optionally presses Enter (\r) after a brief settle pause so interactive agent TUIs (claude, codex, agy, omp) submit cleanly instead of treatin...
- `func (m *Multiplexer) SessionEnded(paneID string)` — SessionEnded notes that the pane's tool is gone. In a shell another command can follow it, and what the tool said last does not hold for that one.
- `func (m *Multiplexer) SetAgentStatus(paneID, status string)` — SetAgentStatus records a lifecycle status reported by the pane's agent hook ("running", "idle", "needs_input"; "done"/"failed" map to "idle", "working" to "running").
- `func (m *Multiplexer) SetBeforeStart(fn BeforeStart)` — SetBeforeStart registers a callback invoked right before each new pane starts.
- `func (m *Multiplexer) SetDirtyCallback(fn func(paneID string))` — SetDirtyCallback updates the dirty notification handler.
- `func (m *Multiplexer) SetDirtyCoalesce(d time.Duration)` — SetDirtyCoalesce configures the per-pane trailing-edge coalescing window for bursty PTY dirty notifications.
- `func (m *Multiplexer) SetKeyDecoder(fn KeyDecoder)` — SetKeyDecoder replaces the default key decoder used by WriteKeys. Passing nil restores the built-in DecodeKeys decoder.
- `func (m *Multiplexer) SetPaneEnv(fn func(env []string) []string)` — SetPaneEnv registers a function that adds variables to the environment of each new pane. It gets the environment the pane would have without it.
- `func (m *Multiplexer) SetPaneIDSource(src PaneIDSource)` — SetPaneIDSource replaces the default source, which knows only this multiplexer's panes. A multiplexer whose panes are stored needs the store's.
- `func (m *Multiplexer) SetSpawnEnv(fn func(opts SpawnOptions, env []string) []string)` — SetSpawnEnv registers a function that adds pane-scoped environment variables (such as host pane/task/lane/project IDs) before SpawnOptions.Env and SetPaneEnv.
- `func (m *Multiplexer) SetStartRules(rules StartRules)` — SetStartRules puts the rules in front of every new pane.
- `func (m *Multiplexer) SetStateChangeCallback(fn StateChangeFunc)` — SetStateChangeCallback registers a handler invoked off-thread when a pane transitions state (running -> idle / needs_input / exited) or emits new scannable output.
- `func (m *Multiplexer) SnapshotCells(paneID string, dst []vt.Cell) (vt.Snapshot, error)` — SnapshotCells captures the visible VT100 cells for zero-lag blitting into the framebuffer.
- `func (m *Multiplexer) SnapshotCellsAt(paneID string, scrollOffset int, dst []vt.Cell) (vt.Snapshot, error)` — SnapshotCellsAt captures VT100 cells scrolled back by scrollOffset lines into scrollback history.
- `func (m *Multiplexer) SnapshotHistory(paneID string) (PaneHistory, error)` — SnapshotHistory returns the full scrollback + visible screen lines for copy mode.
- `func (m *Multiplexer) SnapshotStyledHistory(paneID string) (StyledPaneHistory, error)` — SnapshotStyledHistory returns an atomic styled + plain-text history snapshot including cursor coordinates and scrollback count.
- `func (m *Multiplexer) SnapshotStyledLines(paneID string) ([][]vt.Cell, error)` — SnapshotStyledLines returns a deep copy of all scrollback rows followed by the pane's active screen rows with full VT cell styling preserved.
- `func (m *Multiplexer) SnapshotText(paneID string) (string, error)` — SnapshotText captures trimmed plain text from a live pane.
- `func (m *Multiplexer) Spawn(opts SpawnOptions) (PaneInfo, error)` — Spawn launches a new live PTY process managed by the multiplexer.
- `func (m *Multiplexer) StillRun(some []Program) []Program` — StillRun are those of some programs that have not ended.
- `func (m *Multiplexer) Stop(paneID string) error` — Stop terminates a running pane cleanly (SIGHUP/SIGTERM -> SIGKILL fallback across the pane's process group and all descendant processes/groups) and closes its PTY.
- `func (m *Multiplexer) StopAll()` — StopAll cleanly shuts down every active PTY pane and the background state monitor.
- `func (m *Multiplexer) StopMonitorOnly()` — StopMonitorOnly halts the background state monitor and clears callbacks without terminating any live PTY sessions (used right before in-place daemon exec).
- `func (m *Multiplexer) TurnEnded(paneID string)` — TurnEnded notes that the pane's tool said its turn is over.
- `func (m *Multiplexer) Write(paneID string, data []byte) error` — Write forwards raw keystrokes directly into the pane's PTY with zero buffering delay.
- `func (m *Multiplexer) WriteKeys(paneID string, raw []byte) error` — WriteKeys sends the user's keys as a terminal would: in the form the program asked for.

#### `type PaneHistory`
PaneHistory holds a frozen copy-mode snapshot of a pane's full scrollback buffer followed by its visible screen grid.
```go
type PaneHistory struct {
	Lines		[]string	`json:"lines"`
	Cols		int		`json:"cols"`
	Rows		int		`json:"rows"`
	CurX		int		`json:"curX"`
	CurY		int		`json:"curY"`
	Scrollback	int		`json:"scrollback"`
}
```

#### `type PaneIDSource`
PaneIDSource makes IDs for new panes, such as a store's pane ID generator.
```go
type PaneIDSource func(ctx context.Context) (string, error)
```

#### `type PaneInfo`
PaneInfo is an immutable snapshot of a live multiplexed pane's metadata.
```go
type PaneInfo struct {
	ID		string		`json:"id"`
	Title		string		`json:"title"`
	Harness		string		`json:"harness"`
	Model		string		`json:"model"`
	Command		string		`json:"command"`
	Cwd		string		`json:"cwd"`
	TaskID		string		`json:"taskId"`
	LaneID		string		`json:"laneId,omitempty"`
	ProjectID	string		`json:"projectId,omitempty"`
	Status		string		`json:"runStatus"`
	TermStatus	string		`json:"termStatus"`
	Alive		bool		`json:"alive"`
	ExitCode	int		`json:"exitCode"`
	PID		int		`json:"pid,omitempty"`
	Cols		int		`json:"cols"`
	Rows		int		`json:"rows"`
	StartedAt	time.Time	`json:"startedAt"`
	LastOutput	time.Time	`json:"lastOutput"`
	Epoch		uint64		`json:"epoch"`
	Box		BoxState	`json:"box,omitempty"`
	Unsent		string		`json:"unsent,omitempty"`
	Shell		ShellState	`json:"shell,omitempty"`
	Typed		bool		`json:"typed,omitempty"`
	ChildFront	bool		`json:"childFront,omitempty"`
	AltEpoch	uint64		`json:"altEpoch,omitempty"`
	Prompt		string		`json:"prompt,omitempty"`
}
```

#### `type Program`
Program is one that runs on this Mac.
```go
type Program struct {
	// contains filtered or unexported fields
}
```
- `func (p Program) String() string` — String is what a person or an agent needs to find it.

#### `type ProgramStart`
ProgramStart describes a program that is about to be started: which agent harness was requested, the resolved binary and arguments, the model, and any shell command text that wi...
```go
type ProgramStart struct {
	Harness	string
	Binary	string
	Args	[]string
	Model	string
	Text	string
}
```

#### `type ShellState`
ShellState says what a pane that was started as a shell runs now. It is empty for agents.
```go
type ShellState string
```

#### `type SpawnOptions`
SpawnOptions configures a new multiplexed PTY session.
```go
type SpawnOptions struct {
	ID		string
	Title		string
	Harness		string
	HarnessSpec	*HarnessSpec
	Model		string
	Command		string
	Cwd		string
	TaskID		string
	LaneID		string
	ProjectID	string
	InitialPrompt	string
	Cols		int
	Rows		int
	Env		[]string
}
```

#### `type StartRules`
StartRules decide whether a program may be started, and what its agent is told about that.
```go
type StartRules interface {
	MayStart(start ProgramStart) error
	// NoteFor is the news for an agent that knows the list told, and the list as it is now.
	NoteFor(told string) (note, now string)
}
```

#### `type StateChangeFunc`
StateChangeFunc is notified off-thread whenever a live pane changes lifecycle state (running -> idle / needs_input / exited) or produces new screen text to scan.
```go
type StateChangeFunc func(info PaneInfo, plainText string)
```

#### `type StyledPaneHistory`
StyledPaneHistory holds an atomic copy-mode snapshot of a pane's full scrollback and active screen with both styled VT cells and matching plain-text lines.
```go
type StyledPaneHistory struct {
	Styled		[][]vt.Cell
	Lines		[]string
	Links		[]vt.Link
	Cols		int
	Rows		int
	CurX		int
	CurY		int
	Scrollback	int
}
```
- `func SnapshotCopyHistory(b Backend, paneID string) (StyledPaneHistory, bool)` — SnapshotCopyHistory captures the richest available copy-mode history for paneID from any Backend via optional capability interfaces, preserving full VT cell styling whenever sup...


## `ofam.dev/o-term/vt` (`package vt`)

### Functions
- `func DecodeCellLinks(b64 string, cells []Cell) error` — DecodeCellLinks unpacks a sparse base64 link string encoded by EncodeCellLinks onto cells.
- `func EncodeCellLinks(cells []Cell) string` — EncodeCellLinks packs non-zero Cell.Link IDs into a compact sparse base64 string.
- `func EncodeCells(cells []Cell) string` — EncodeCells packs a slice of Cell into a compact binary base64 string (14 bytes/cell).
- `func RowPlainText(cells []Cell) string` — RowPlainText converts a terminal cell row into a plain string trimmed of trailing spaces, skipping wide-character continuation cells (Width == 0).
- `func SnapshotRows(snap Snapshot, limit int) ([][]Cell, []string)` — SnapshotRows splits a flat Snapshot grid into deep-copied styled cell rows and matching plain-text lines (taking up to limit rows when limit > 0).

### Types
#### `type Attr`
Attr is a compact bitmask of SGR text styling attributes.
```go
type Attr uint8
```

#### `type Cell`
Cell is a compact, comparable terminal character cell.
```go
type Cell struct {
	Rune	rune
	FG	Color
	BG	Color
	Attrs	Attr
	Width	uint8
	Link	uint32
}
```
- `func BlankCell(fg, bg Color, attrs Attr) Cell` — BlankCell returns a space cell with the specified colors/attrs.
- `func DecodeCells(b64 string, dst []Cell) ([]Cell, error)` — DecodeCells unpacks a base64 binary cell slice into dst (reusing capacity when possible).

#### `type Color`
Color encodes either Default, 256-color indexed, or 24-bit TrueColor in a single uint32. Bit layout:
```go
type Color uint32
```
- `func Indexed(idx uint8) Color` — Indexed constructs an ANSI 256-color palette index value.
- `func RGB(r, g, b uint8) Color` — RGB constructs a 24-bit TrueColor value.
- `func (c Color) Components() (uint8, uint8, uint8)` — Components extracts R, G, B channels from an RGB Color.
- `func (c Color) Index() uint8` — Index returns the 256-color palette index.
- `func (c Color) IsDefault() bool` — IsDefault reports whether the color is the terminal default.
- `func (c Color) IsIndexed() bool` — IsIndexed reports whether the color is a 256-color index.
- `func (c Color) IsRGB() bool` — IsRGB reports whether the color is a 24-bit RGB color.

#### `type KeyboardState`
KeyboardState is what the programs of a terminal asked for: the kitty keyboard flags of each screen, the ones in force last, and the level of xterm's modifyOtherKeys, which is o...
```go
type KeyboardState struct {
	Main	[]int	`json:"main,omitempty"`
	Alt	[]int	`json:"alt,omitempty"`
	Modify	int	`json:"modify,omitempty"`
}
```

#### `type Link`
Link is an immutable OSC 8 terminal hyperlink attached to one or more cells.
```go
type Link = hyperlink.Link
```

#### `type Snapshot`
Snapshot is an immutable point-in-time view of a Terminal's visible grid.
```go
type Snapshot struct {
	Cols		int
	Rows		int
	CursorX		int
	CursorY		int
	CursorVisible	bool
	Title		string
	Epoch		uint64
	Scrollback	int
	ScrollOffset	int
	Cells		[]Cell
	Links		[]Link
}
```
- `func (s Snapshot) LinkAt(x, y int) (Link, bool)` — LinkAt returns the OSC 8 hyperlink attached to cell (x, y) in the snapshot, if any.

#### `type State`
State is a serializable lossless snapshot of a Terminal's full screen state, alternate screen buffer, cursor, SGR state, and scrollback ring for zero-loss daemon exec handoff.
```go
type State struct {
	Cols		int		`json:"cols"`
	Rows		int		`json:"rows"`
	CellsB64	string		`json:"cellsB64,omitempty"`
	AltCellsB64	string		`json:"altCellsB64,omitempty"`
	InAlt		bool		`json:"inAlt,omitempty"`
	CurX		int		`json:"curX"`
	CurY		int		`json:"curY"`
	SavedX		int		`json:"savedX,omitempty"`
	SavedY		int		`json:"savedY,omitempty"`
	ScrollTop	int		`json:"scrollTop,omitempty"`
	ScrollBot	int		`json:"scrollBot,omitempty"`
	FG		Color		`json:"fg,omitempty"`
	BG		Color		`json:"bg,omitempty"`
	Attrs		Attr		`json:"attrs,omitempty"`
	CursorVisible	bool		`json:"cursorVisible"`
	WrapPending	bool		`json:"wrapPending,omitempty"`
	Title		string		`json:"title,omitempty"`
	Epoch		uint64		`json:"epoch,omitempty"`
	ScrollbackB64	[]string	`json:"scrollbackB64,omitempty"`

	Parse		int	`json:"parse,omitempty"`
	CSI		[]byte	`json:"csi,omitempty"`
	OSC		[]byte	`json:"osc,omitempty"`
	OSCOverflow	bool	`json:"oscOverflow,omitempty"`
	UTF8		[]byte	`json:"utf8,omitempty"`

	Keyboard	*KeyboardState		`json:"keyboard,omitempty"`
	Hyperlinks	*hyperlink.State	`json:"hyperlinks,omitempty"`
}
```

#### `type Terminal`
Terminal is a fast, thread-safe, strictly encapsulated VT100/ANSI virtual terminal emulator with alternate screen buffer and bounded ring scrollback. Zero exported fields.
```go
type Terminal struct {
	// contains filtered or unexported fields
}
```
- `func New(cols, rows int) *Terminal` — New creates a new VT100 Terminal with the given dimensions.
- `func Restore(st State) *Terminal` — Restore reconstructs a Terminal from a previously exported State.
- `func (t *Terminal) ApplyState(st State)` — ApplyState replaces the Terminal's grids, cursor, SGR state, and scrollback with the values from st.
- `func (t *Terminal) Epoch() uint64` — Epoch returns the atomic mutation counter for dirty-checking without locking.
- `func (t *Terminal) ExportState() State` — ExportState captures the Terminal's complete screen state for zero-loss handoff.
- `func (t *Terminal) HistoryLines() (lines []string, cols, rows, curX, curY, scrollback int)` — HistoryLines returns all scrollback lines followed by the current visible grid lines (each trimmed of trailing spaces), plus terminal dimensions and cursor coordinates (curY off...
- `func (t *Terminal) Keyboard() (kitty, modify int, asked uint64)` — Keyboard returns the kitty flags in force on the shown screen, the level of modifyOtherKeys, and a count that grows with every request.
- `func (t *Terminal) PlainText() string` — PlainText returns trimmed visible lines from the terminal for snapshots, Feed cards, and MCP.
- `func (t *Terminal) RecentLines(n int) []string` — RecentLines returns the last n non-empty lines from scrollback + screen.
- `func (t *Terminal) Resize(cols, rows int)` — Resize resizes the virtual terminal grid while preserving existing visible content.
- `func (t *Terminal) ScrollbackLen() int` — ScrollbackLen returns the number of lines currently retained in scrollback history.
- `func (t *Terminal) SetKeyboard(st KeyboardState)` — SetKeyboard replaces what the programs asked for.
- `func (t *Terminal) SetReplyHandler(fn func([]byte))` — SetReplyHandler registers a callback used to answer terminal capability queries (DSR CSI 6n, DA CSI c, OSC 10/11 color queries) back to the PTY master fd.
- `func (t *Terminal) Snapshot(dst []Cell) Snapshot` — Snapshot copies the visible cell grid into a Snapshot (reusing dst if large enough).
- `func (t *Terminal) SnapshotAt(scrollOffset int, dst []Cell) Snapshot` — SnapshotAt captures the terminal grid scrolled back by scrollOffset lines into scrollback history (0 = live bottom). ScrollOffset is clamped to [0, len(scrollback)].
- `func (t *Terminal) StyledHistoryLines() (styled [][]Cell, lines []string, cols, rows, curX, curY, scrollback int)` — StyledHistoryLines returns deep-copied styled cell rows and matching plain-text lines for all scrollback rows followed by the active visible grid, along with terminal dimensions...
- `func (t *Terminal) StyledHistoryWithLinks() (styled [][]Cell, lines []string, links []Link, cols, rows, curX, curY, scrollback int)` — StyledHistoryWithLinks returns deep-copied styled cell rows, plain-text lines, and the compact 1-based OSC 8 link table referenced by those rows.
- `func (t *Terminal) StyledLines() [][]Cell` — StyledLines returns a deep copy of all scrollback rows followed by active screen rows, preserving every cell's Rune, FG, BG, Attrs, and Width.
- `func (t *Terminal) Write(p []byte) (int, error)` — Write ingests raw PTY output bytes into the VT100 state machine.


## `ofam.dev/o-term/vt/hyperlink` (`package hyperlink`)

Package hyperlink implements OSC 8 terminal hyperlink parsing, formatting, interning, compaction, and compact sparse wire encoding.

### Functions
- `func DecodeRuns(b64 string, n int, setLink func(i int, id uint32)) error` — DecodeRuns unpacks base64 link runs encoded by EncodeRuns and applies them via setLink.
- `func EncodeRuns(n int, linkAt func(i int) uint32) string` — EncodeRuns packs contiguous runs of non-zero link IDs over 0..n-1 into a compact base64 string (12 bytes per run: start, count, linkID). Returns "" when all IDs are 0.
- `func WriteOSC8(b *bytes.Buffer, l Link)` — WriteOSC8 writes an OSC 8 open or close sequence (using ST ESC \) into b. An empty or invalid Link writes the OSC 8 close sequence.

### Types
#### `type Link`
Link is an immutable OSC 8 terminal hyperlink attached to one or more cells.
```go
type Link struct {
	URI	string	`json:"uri"`
	Params	string	`json:"params,omitempty"`
}
```
- `func ParseOSC8(payload string) (Link, bool)` — ParseOSC8 parses the payload after "8;" in an OSC 8 sequence ("params;uri").
- `func (l Link) Empty() bool` — Empty reports whether the link carries no URI.
- `func (l Link) Valid() bool` — Valid reports whether the link has a non-empty URI and contains nothing that could break OSC 8 framing: no control characters, no invalid UTF-8, and no ';' in its params.

#### `type State`
State is a compact serializable snapshot of all OSC 8 hyperlinks across a terminal's primary grid, alternate grid, scrollback ring, and active pen.
```go
type State struct {
	Links		[]Link		`json:"links,omitempty"`
	Active		uint32		`json:"active,omitempty"`
	Cells		string		`json:"cells,omitempty"`
	AltCells	string		`json:"altCells,omitempty"`
	Scrollback	map[int]string	`json:"scrollback,omitempty"`
}
```

#### `type Table`
Table interns Link values to compact 1-based uint32 IDs (0 means no link). Zero exported fields.
```go
type Table struct {
	// contains filtered or unexported fields
}
```
- `func (t *Table) All() []Link` — All returns a shallow copy of all interned links in 1-based ID order, or nil if empty.
- `func (t *Table) Compact(visit func(remap func(uint32) uint32))` — Compact drops unreferenced links and rewrites visited IDs in place.
- `func (t *Table) Export( active uint32, cellsN int, cellAt func(int) uint32, altN int, altAt func(int) uint32, sbRows int, sbRowLen func(int) int, sbAt func(row, col int) uint32, ) *State` — Export captures referenced links from active, primary, alt, and scrollback grids without mutating t. Returns nil when no links are present.
- `func (t *Table) Extract(visit func(remap func(uint32) uint32)) []Link` — Extract gathers only the links referenced during visit in deterministic first-seen order and passes a remap function that converts each source ID into a compact 1-based ID.
- `func (t *Table) Intern(l Link) uint32` — Intern returns a stable 1-based ID for l, or 0 if l is empty or invalid.
- `func (t *Table) Len() int` — Len returns the number of interned links currently held by the table.
- `func (t *Table) Load(links []Link)` — Load replaces the table with links, preserving their 1-based positional IDs.
- `func (t *Table) Lookup(id uint32) (Link, bool)` — Lookup resolves a 1-based link ID.
- `func (t *Table) RemapInto(dst []uint32, src []Link) []uint32` — RemapInto interns every link in src and writes the 1-based mapping into dst (dst[0] == 0, dst[i+1] == t.Intern(src[i])), reusing dst's capacity when possible.
- `func (t *Table) Reset()` — Reset clears all entries while retaining backing storage for reuse.
- `func (t *Table) Restore( st *State, cellsN int, setCell func(int, uint32), altN int, setAlt func(int, uint32), sbStart, sbCount int, sbRowLen func(int) int, setSB func(row, col int, id uint32), ) uint32` — Restore loads st into t, populates primary/alt/scrollback cell links, and returns the restored active link ID (0 if none or invalid).

