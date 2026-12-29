# ofam.dev/o-term — API Reference

Generated stripped-down Go API summary for agents (`apidoc`).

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

