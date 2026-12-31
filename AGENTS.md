# o-term — Agent Instructions

Module: `ofam.dev/o-term` (Go 1.26+)

## 1. What This Package Owns (vs `mabuchii` & Sibling `o-*` Libraries)

`o-term` owns pure-Go terminal emulation, OSC 8 hyperlinks, Kitty Graphics Protocol image slots, and concurrent PTY multiplexing across its 4 packages:
- `ofam.dev/o-term/vt` — Thread-safe VT100/ANSI/TrueColor virtual terminal, immutable `Snapshot` grids, scrollback, CSI/SGR/OSC parsing, keyboard protocol state, lossless `State` export/restore
- `ofam.dev/o-term/vt/hyperlink` — OSC 8 hyperlink parsing, interning `Table`, compaction, and wire encoding
- `ofam.dev/o-term/kittyimage` — Kitty Graphics Protocol chunked PNG encoding, capability detection, and frame-synchronized `Slot` lifecycle
- `ofam.dev/o-term/mux` — Concurrent PTY `Multiplexer` & `Backend` with VT snapshots, zero-loss FD handoff across `syscall.Exec` upgrades, input-box/turn-state tracking, delivery/attendance, and keyboard forwarding

**Dependency & ownership boundaries:**
- May depend on `ofam.dev/o-agentkit`, `ofam.dev/o-archtest`, `github.com/creack/pty`, `github.com/mattn/go-runewidth`, and `golang.org/x/sys`.
- **Zero circular dependencies back to `mabuchii` or `o-tui`:** never import `mabuchii` or `o-tui`.
- **Keep domain work in its owner:** TUI layout/rendering/widgets belong in `o-tui`; harness specifications and transcript/quota parsing belong in `o-agentkit`; host process/disk/audio monitoring belongs in `o-hostkit`; Mabuchii daemon persistence, records, and UI belong in `mabuchii`. Reusable VT/PTY/mux work belongs HERE first, then gets bumped in `mabuchii` and `o-tui`.

## 2. Constitutional Laws & Architectural Principles (Zero Exceptions)

Every change in `o-term` MUST uphold the o-family foundations:
1. **Complete Transparency:** Zero hidden concepts, hidden fields, or hidden behavior. Never add hiding/omission props (`FormHidden`, `Hidden`, `OmitFrom*`, `HideIn*`, `SkipIn*`, `InternalOnly`).
2. **The Enabling Principle:** Expose terminal/PTY capabilities cleanly; never impose arbitrary restrictions, artificial read-only barriers, or gated access.
3. **The Only Exception Is No Exceptions (Instances Are Data, Code Is Only the System):** Drive harness-specific rules from data (`o-agentkit/harnesses` specs, config structs) rather than hardcoded per-agent special cases in Go.
4. **Stop Looking for Limitations:** Never invent limitations or workarounds out of assumptions. If you hit an apparent limitation, stop and document it for the owner before writing code.
- **Data-From-Behavior:** Emit immutable `vt.Snapshot` / value-object state from `vt` and `mux`; keep terminal rendering/policy separate from PTY I/O.
- **3-Bucket Rule:** Never hardcode magic policy numbers (timeouts, scrollback limits, polling intervals, buffer caps) without exposing configurable options/defaults; never embed UI key hints or app copy.
- **Strict Encapsulation:** Zero exported mutable state fields on stateful structs, zero cross-receiver private field access, method-only boundaries (enforced by `archtest_test.go`), and full race safety (`-race`).

## 3. Reviewer Mandate

Reviewers (human or agent) MUST actively audit every diff for:
- Constitutional Law violations (hidden fields/behavior, artificial restrictions, hardcoded harness special cases instead of data, unapproved limitations)
- Principle regressions (data races, mutable state leaking out of `Snapshot`/`mux`, magic policy constants without config hooks, Data-From-Behavior leaks)
- Encapsulation leaks or dependency-boundary violations (importing `mabuchii` or `o-tui`)
- Misplaced ownership (Mabuchii daemon/store logic pushed into `o-term`, or reusable VT/PTY/mux/kittyimage logic duplicated in `mabuchii/internal/`)

Flag any violation as **`REVISE`** with file, line, violated rule, and required fix.

## 4. Build, Test & Release Convention

```bash
gofmt -l .   # must print nothing
GOWORK=off GOFLAGS=-trimpath ~/bin/heavy bash -c 'go vet ./... && go test -race -count=1 ./...'
```

- Regenerate `API.md` when exported APIs change: `go run ofam.dev/o-archtest/cmd/apidoc@latest -root . -out API.md`.
- Commit cleanly on `main`, tag semver (`vX.Y.Z`), push `main` and the tag, then bump `ofam.dev/o-term` in `~/proj/mabuchii` (and `~/proj/o-tui` if needed).
