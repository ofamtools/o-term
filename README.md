<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner-dark.svg">
    <img alt="o-term" src="assets/banner-light.svg" width="760">
  </picture>
  <br>
  <a href="https://github.com/ofamtools/o-term/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/ofamtools/o-term"></a>
  <a href="https://pkg.go.dev/ofam.dev/o-term"><img alt="Go Reference" src="https://pkg.go.dev/badge/ofam.dev/o-term.svg"></a>
  <a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/ofamtools/o-term"></a>
  <a href="https://ofam.dev/o-term/"><img alt="ofam.dev" src="https://img.shields.io/badge/ofam.dev-o--term-ffb43a?labelColor=2a1a12"></a>
</p>

<p align="center">
  <strong>o-term</strong> provides pure-Go terminal emulation, OSC 8 hyperlinks, Kitty Graphics Protocol image slots, and concurrent PTY multiplexing with zero-loss FD handoff across exec upgrades.
</p>

Built to host live interactive shells and CLI coding agents inside terminal workspaces with immutable cell snapshots and exact keyboard protocol forwarding.

Module `ofam.dev/o-term` · requires Go 1.26.0 or newer · [API Reference](API.md).

## Install

```sh
go get ofam.dev/o-term@latest
```

## Package Map

`o-term` ships **4** focused Go packages:

| Package | Responsibility |
| --- | --- |
| `ofam.dev/o-term/vt` | Thread-safe VT100/ANSI/TrueColor virtual terminal with immutable `Snapshot` grids, alternate screen, ring scrollback, CSI/SGR/OSC parsing, keyboard protocol state, and lossless `State` export/restore |
| `ofam.dev/o-term/vt/hyperlink` | OSC 8 terminal hyperlink parsing, 1-based interning `Table`, compaction, and sparse run-length wire encoding |
| `ofam.dev/o-term/kittyimage` | Kitty Graphics Protocol chunked PNG encoding, terminal capability detection (`Supported`/`Wanted`), and frame-synchronized `Slot` placement lifecycle |
| `ofam.dev/o-term/mux` | Concurrent PTY `Multiplexer` and `Backend` interface with VT snapshots, zero-loss FD handoff across `syscall.Exec` upgrades, agent input-box & turn-state tracking, delivery/attendance, and keyboard protocol forwarding |

## Architecture

```mermaid
flowchart LR
  PTY["Live PTYs and Harnesses"] --> MUX["mux (Multiplexer and Backend)"]
  MUX --> VT["vt (Terminal and Snapshot)"]
  VT --> HL["vt/hyperlink (OSC 8 Table)"]
  VT --> KI["kittyimage (Slot Surface)"]
```

## Quick Start

```go
package main

import (
	"fmt"

	"ofam.dev/o-term/mux"
	"ofam.dev/o-term/vt"
)

func main() {
	// 1. Feed ANSI/TrueColor bytes into an in-memory VT100 terminal.
	term := vt.New(80, 24)
	_, _ = term.Write([]byte("\x1b[1;38;2;255;180;58mhello o-term\x1b[0m\r\n"))
	snap := term.Snapshot(nil)
	fmt.Printf("grid=%dx%d text=%q\n", snap.Cols, snap.Rows, term.PlainText())

	// 2. Spawn a live PTY session inside the concurrent multiplexer.
	m := mux.New(func(paneID string) {})
	defer m.StopAll()

	info, err := m.Spawn(mux.SpawnOptions{
		Title:   "shell",
		Harness: "shell",
		Cols:    80,
		Rows:    24,
	})
	if err != nil {
		panic(err)
	}
	fmt.Printf("spawned pane=%s pid=%d alive=%v\n", info.ID, info.PID, info.Alive)
}
```

## Design Principles & Testing

- **Thread-safe & zero-loss:** `vt.Terminal` and `mux.Multiplexer` expose strictly encapsulated state, immutable `vt.Snapshot` copies for lock-free blitting, and lossless `ExportForUpgrade` / `AdoptFromUpgrade` FD handoff across in-place daemon restarts.
- **Property-tested & race-verified:** Includes `rapid` property tests for VT parsing and architecture/encapsulation gates via [`ofam.dev/o-archtest`](https://ofam.dev/o-archtest/).
- **Run the test suite:**

```sh
go test -race ./...
```

## In the o-family

Part of the [ofam.dev](https://ofam.dev/) stack powering [mabuchii](https://ofam.dev/mabuchii/) — alongside [`o-tui`](https://ofam.dev/o-tui/), [`o-edit`](https://ofam.dev/o-edit/), [`o-agentkit`](https://ofam.dev/o-agentkit/), [`o-hostkit`](https://ofam.dev/o-hostkit/), and [`o-archtest`](https://ofam.dev/o-archtest/).
