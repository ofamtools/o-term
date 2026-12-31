package mux

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	terminateGrace = 300 * time.Millisecond
	terminatePoll  = 25 * time.Millisecond
)

type processEntry struct {
	pid  int
	ppid int
	pgid int
}

type processGuard struct {
	selfPID    int
	parentPID  int
	selfPGID   int
	parentPGID int
}

func currentProcessGuard() processGuard {
	parentPID := os.Getppid()
	parentPGID := 0
	if parentPID > 1 {
		if pgid, err := syscall.Getpgid(parentPID); err == nil && pgid > 1 {
			parentPGID = pgid
		}
	}
	return processGuard{
		selfPID:    os.Getpid(),
		parentPID:  parentPID,
		selfPGID:   syscall.Getpgrp(),
		parentPGID: parentPGID,
	}
}

func (g processGuard) allowPID(pid int) bool {
	return pid > 1 && pid != g.selfPID && pid != g.parentPID
}

func (g processGuard) allowPGID(pgid int) bool {
	return pgid > 1 &&
		pgid != g.selfPGID &&
		pgid != g.parentPGID &&
		pgid != g.selfPID &&
		pgid != g.parentPID
}

// processTree holds the safe-filtered set of process groups and PIDs rooted at a pane process.
type processTree struct {
	pgids []int
	pids  []int
}

func newProcessTree(pgids, pids []int) processTree {
	return processTree{
		pgids: append([]int(nil), pgids...),
		pids:  append([]int(nil), pids...),
	}
}

func groupProcessTree(group int) processTree {
	if group <= 1 {
		return processTree{}
	}
	guard := currentProcessGuard()
	if !guard.allowPGID(group) {
		return processTree{}
	}
	return processTree{pgids: []int{group}}
}

func (t processTree) targetPGIDs() []int { return t.pgids }
func (t processTree) targetPIDs() []int  { return t.pids }

func (t processTree) empty() bool {
	return len(t.pgids) == 0 && len(t.pids) == 0
}

func (t processTree) merge(other processTree) processTree {
	return processTree{
		pgids: unionInts(t.pgids, other.pgids),
		pids:  unionInts(t.pids, other.pids),
	}
}

func (t processTree) signalGraceful() {
	for _, pgid := range t.pgids {
		_ = syscall.Kill(-pgid, syscall.SIGHUP)
		_ = syscall.Kill(-pgid, syscall.SIGTERM)
	}
	for _, pid := range t.pids {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
}

func (t processTree) signalKill() {
	for _, pgid := range t.pgids {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
	}
	for _, pid := range t.pids {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

func (t processTree) pruneDead() processTree {
	return processTree{
		pgids: filterAlivePGIDs(t.pgids),
		pids:  filterAlivePIDs(t.pids),
	}
}

// escalateAfterGrace polls until every tracked PID/PGID exits (ESRCH) or grace elapses,
// then sends SIGKILL to any survivors (and any last-moment descendants they spawned).
func (t processTree) escalateAfterGrace(grace, poll time.Duration) {
	if t.empty() {
		return
	}
	go func() {
		rem := t
		deadline := time.Now().Add(grace)
		ticker := time.NewTicker(poll)
		defer ticker.Stop()
		for {
			rem = rem.pruneDead()
			if rem.empty() {
				return
			}
			if !time.Now().Before(deadline) {
				rem = rem.expandFromSnapshot()
				rem.signalKill()
				return
			}
			<-ticker.C
		}
	}()
}

// expandFromSnapshot re-scans descendants of any still-live PIDs right before SIGKILL so
// processes spawned during the grace window are caught too.
func (t processTree) expandFromSnapshot() processTree {
	if len(t.pids) == 0 {
		return t
	}
	entries := listProcessEntries()
	if len(entries) == 0 {
		return t
	}
	guard := currentProcessGuard()
	expanded := t
	for _, pid := range t.pids {
		expanded = expanded.merge(collectProcessTree(pid, entries, guard))
	}
	return expanded
}

// snapshotProcessTree captures rootPID, its process group, and all descendant processes and
// distinct descendant process groups (including detached setsid/setpgid children) BEFORE any
// signal is sent to rootPID.
func snapshotProcessTree(rootPID int) processTree {
	guard := currentProcessGuard()
	if !guard.allowPID(rootPID) {
		return processTree{}
	}
	return collectProcessTree(rootPID, listProcessEntries(), guard)
}

func listProcessEntries() []processEntry {
	cmd := exec.Command("ps", "-e", "-o", "pid=,ppid=,pgid=")
	cmd.Env = []string{"LC_ALL=C", "PATH=/bin:/usr/bin"}
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseProcessTable(string(raw))
}

func parseProcessTable(raw string) []processEntry {
	var out []processEntry
	for line := range strings.Lines(raw) {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		pgid, err3 := strconv.Atoi(fields[2])
		if err1 != nil || err2 != nil || err3 != nil || pid <= 0 {
			continue
		}
		out = append(out, processEntry{pid: pid, ppid: ppid, pgid: pgid})
	}
	return out
}

func collectProcessTree(rootPID int, entries []processEntry, guard processGuard) processTree {
	if !guard.allowPID(rootPID) {
		return processTree{}
	}
	byPID := make(map[int]processEntry, len(entries))
	children := make(map[int][]int, len(entries))
	byPGID := make(map[int][]int, len(entries))
	for _, e := range entries {
		byPID[e.pid] = e
		if e.ppid > 0 {
			children[e.ppid] = append(children[e.ppid], e.pid)
		}
		if e.pgid > 1 {
			byPGID[e.pgid] = append(byPGID[e.pgid], e.pid)
		}
	}

	var out processTree
	seenPID := make(map[int]bool)
	seenPGID := make(map[int]bool)
	var queue []int

	addPID := func(pid int) {
		if !guard.allowPID(pid) || seenPID[pid] {
			return
		}
		seenPID[pid] = true
		out.pids = append(out.pids, pid)
		queue = append(queue, pid)
	}
	addPGID := func(pgid int) {
		if !guard.allowPGID(pgid) || seenPGID[pgid] {
			return
		}
		seenPGID[pgid] = true
		out.pgids = append(out.pgids, pgid)
		for _, member := range byPGID[pgid] {
			addPID(member)
		}
	}

	addPID(rootPID)
	if entry, ok := byPID[rootPID]; ok {
		addPGID(entry.pgid)
	}
	// PTY sessions start rootPID as its own process-group leader; keep rootPID as a fallback PGID
	// even if ps did not observe rootPID (e.g., it exited right before the scan).
	addPGID(rootPID)

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if entry, ok := byPID[cur]; ok {
			addPGID(entry.pgid)
		}
		for _, child := range children[cur] {
			addPID(child)
		}
	}
	return out
}

func unionInts(a, b []int) []int {
	if len(b) == 0 {
		return a
	}
	seen := make(map[int]bool, len(a)+len(b))
	out := make([]int, 0, len(a)+len(b))
	for _, v := range a {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for _, v := range b {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func filterAlivePGIDs(pgids []int) []int {
	if len(pgids) == 0 {
		return nil
	}
	alive := make([]int, 0, len(pgids))
	for _, pgid := range pgids {
		if pgid > 1 && !errors.Is(syscall.Kill(-pgid, 0), syscall.ESRCH) {
			alive = append(alive, pgid)
		}
	}
	return alive
}

func filterAlivePIDs(pids []int) []int {
	if len(pids) == 0 {
		return nil
	}
	alive := make([]int, 0, len(pids))
	for _, pid := range pids {
		if pid > 1 && !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			alive = append(alive, pid)
		}
	}
	return alive
}
