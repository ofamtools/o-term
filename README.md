# o-term

Terminal emulation and PTY multiplexing primitives for the o-family:

- `vt` — thread-safe VT100/ANSI virtual terminal with immutable cell snapshots, scrollback, CSI/SGR/OSC, and keyboard encoding
- `vt/hyperlink` — OSC 8 terminal hyperlink parsing, interning, compaction, and sparse wire encoding
- `kittyimage` — Kitty Graphics Protocol PNG encoding, terminal capability detection, and frame-synchronized image slot lifecycle
- `mux` — concurrent PTY multiplexer with VT100 snapshots, zero-loss FD handoff across exec upgrades, agent input-box & turn-state tracking, delivery/attendance, and keyboard protocol forwarding

See [API.md](API.md) for the stripped-down agent-readable API reference.
