# o-term

Terminal emulation primitives for the o-family:

- `vt` — thread-safe VT100/ANSI virtual terminal with immutable cell snapshots, scrollback, CSI/SGR/OSC, and keyboard encoding
- `vt/hyperlink` — OSC 8 terminal hyperlink parsing, interning, compaction, and sparse wire encoding
- `kittyimage` — Kitty Graphics Protocol PNG encoding, terminal capability detection, and frame-synchronized image slot lifecycle

See [API.md](API.md) for the stripped-down agent-readable API reference.
