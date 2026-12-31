package mux

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestCollectProcessTreeCapturesDetachedDescendantsAndGuardsSelf(t *testing.T) {
	raw := `
    1     0     1
   10     1    10
   20    10    20
  500    20   500
  501   500   500
  502   501   502
  503   502   502
  504   502   504
  505     1   500
  506   505   506
  700    20   700
  701   700   701
`
	entries := parseProcessTable(raw)
	guard := processGuard{
		selfPID:    20,
		parentPID:  10,
		selfPGID:   20,
		parentPGID: 10,
	}

	tree := collectProcessTree(500, entries, guard)
	wantPIDs := []int{500, 501, 502, 503, 504, 505, 506}
	wantPGIDs := []int{500, 502, 504, 506}

	slices.Sort(tree.pids)
	slices.Sort(tree.pgids)
	if !slices.Equal(tree.pids, wantPIDs) {
		t.Fatalf("pids = %v, want %v", tree.pids, wantPIDs)
	}
	if !slices.Equal(tree.pgids, wantPGIDs) {
		t.Fatalf("pgids = %v, want %v", tree.pgids, wantPGIDs)
	}

	// Safety guard: never allow PID <= 1, self, parent, selfPGID, or parentPGID.
	for _, forbiddenRoot := range []int{-5, 0, 1, guard.selfPID, guard.parentPID} {
		if got := collectProcessTree(forbiddenRoot, entries, guard); !got.empty() {
			t.Errorf("collectProcessTree(%d) = %+v, want empty", forbiddenRoot, got)
		}
	}

	// Even if a child somehow shares selfPGID or parentPGID, never include those PGIDs.
	tricky := []processEntry{
		{pid: 600, ppid: 20, pgid: 20},
		{pid: 601, ppid: 600, pgid: 10},
		{pid: 602, ppid: 600, pgid: 602},
		{pid: 20, ppid: 10, pgid: 20},
		{pid: 999, ppid: 1, pgid: 20},
	}
	got := collectProcessTree(600, tricky, guard)
	for _, forbidden := range []int{0, 1, guard.selfPID, guard.parentPID} {
		if slices.Contains(got.pids, forbidden) {
			t.Errorf("pids leaked forbidden %d: %v", forbidden, got.pids)
		}
	}
	for _, forbidden := range []int{0, 1, guard.selfPID, guard.parentPID, guard.selfPGID, guard.parentPGID} {
		if slices.Contains(got.pgids, forbidden) {
			t.Errorf("pgids leaked forbidden %d: %v", forbidden, got.pgids)
		}
	}
	if slices.Contains(got.pids, 999) {
		t.Errorf("must not expand through forbidden selfPGID into unrelated pid 999: %v", got.pids)
	}
	if !slices.Contains(got.pids, 602) || !slices.Contains(got.pgids, 602) {
		t.Errorf("expected legitimate detached child 602 in %+v", got)
	}
}

type procPair struct {
	pid  int
	pgid int
}

func waitProcPairs(t *testing.T, path string, want int) []procPair {
	t.Helper()
	var out []procPair
	eventually(t, "detached child pids written to "+path, func() bool {
		raw, err := os.ReadFile(path)
		if err != nil {
			return false
		}
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		if len(lines) < want {
			return false
		}
		parsed := make([]procPair, 0, len(lines))
		for _, line := range lines {
			fields := strings.Fields(line)
			if len(fields) != 2 {
				return false
			}
			pid, err1 := strconv.Atoi(fields[0])
			pgid, err2 := strconv.Atoi(fields[1])
			if err1 != nil || err2 != nil || pid <= 1 || pgid <= 1 {
				return false
			}
			parsed = append(parsed, procPair{pid: pid, pgid: pgid})
		}
		out = parsed
		return true
	})
	return out
}

func TestCloseKillsDetachedDescendantProcessGroup(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not installed")
	}
	dir := t.TempDir()
	launcher := filepath.Join(dir, "launcher.py")
	worker := filepath.Join(dir, "worker.py")
	pidFile := filepath.Join(dir, "pids.txt")

	// Detached worker script modeling a background server (e.g. codex app-server) that
	// runs in its own session or process group, optionally ignoring SIGHUP/SIGTERM.
	workerSrc := `import os, signal, sys, time
mode = sys.argv[1]
out = sys.argv[2]
if mode == "setpgid":
    os.setpgid(0, 0)
if mode == "ignore_term":
    signal.signal(signal.SIGTERM, signal.SIG_IGN)
    signal.signal(signal.SIGHUP, signal.SIG_IGN)
with open(out, "a") as f:
    f.write(f"{os.getpid()} {os.getpgrp()}\n")
    f.flush()
time.sleep(60)
`
	launcherSrc := `import subprocess, sys, time
py, worker, out = sys.argv[1], sys.argv[2], sys.argv[3]
# 1) New session (setsid), normal signal handling
subprocess.Popen([py, "-I", worker, "setsid", out], start_new_session=True)
# 2) New process group (setpgid), normal signal handling
subprocess.Popen([py, "-I", worker, "setpgid", out])
# 3) New session (setsid) ignoring SIGHUP+SIGTERM to verify SIGKILL escalation
subprocess.Popen([py, "-I", worker, "ignore_term", out], start_new_session=True)
time.sleep(60)
`
	if err := os.WriteFile(worker, []byte(workerSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(launcher, []byte(launcherSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	m := newMux(t)
	info, err := m.Spawn(SpawnOptions{
		ID:      "codex-close",
		Command: "exec " + py + " -I " + launcher + " " + py + " " + worker + " " + pidFile,
		Cols:    80,
		Rows:    20,
	})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}

	pairs := waitProcPairs(t, pidFile, 3)
	t.Cleanup(func() {
		for _, p := range pairs {
			_ = syscall.Kill(-p.pgid, syscall.SIGKILL)
			_ = syscall.Kill(p.pid, syscall.SIGKILL)
		}
	})

	for _, p := range pairs {
		if p.pgid == info.PID {
			t.Fatalf("expected detached grandchild pgid != pane pid %d, got %+v", info.PID, p)
		}
		if err := syscall.Kill(p.pid, 0); err != nil {
			t.Fatalf("detached grandchild %d not alive before Close: %v", p.pid, err)
		}
	}

	if err := m.Close("codex-close"); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, ok := m.Get("codex-close"); ok {
		t.Fatal("closed pane still present in multiplexer")
	}

	eventually(t, "pane root process exit", func() bool {
		return errors.Is(syscall.Kill(info.PID, 0), syscall.ESRCH)
	})
	for _, p := range pairs {
		eventually(t, "detached grandchild exit", func() bool {
			return errors.Is(syscall.Kill(p.pid, 0), syscall.ESRCH) &&
				errors.Is(syscall.Kill(-p.pgid, 0), syscall.ESRCH)
		})
	}
}

func TestStopKillsDetachedGrandchildSession(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not installed")
	}
	dir := t.TempDir()
	launcher := filepath.Join(dir, "launcher.py")
	server := filepath.Join(dir, "server.py")
	pidFile := filepath.Join(dir, "server.pid")

	// Parent exits immediately on SIGTERM (reparenting the detached server to PID 1),
	// while the detached setsid server ignores SIGHUP/SIGTERM so it can only be killed
	// if its PID/PGID were snapshotted BEFORE the parent died and then SIGKILL'd!
	serverSrc := `import os, signal, sys, time
signal.signal(signal.SIGTERM, signal.SIG_IGN)
signal.signal(signal.SIGHUP, signal.SIG_IGN)
with open(sys.argv[1], "w") as f:
    f.write(f"{os.getpid()} {os.getpgrp()}\n")
    f.flush()
time.sleep(60)
`
	launcherSrc := `import subprocess, sys, time
py, server, out = sys.argv[1], sys.argv[2], sys.argv[3]
subprocess.Popen([py, "-I", server, out], start_new_session=True)
time.sleep(60)
`
	if err := os.WriteFile(server, []byte(serverSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(launcher, []byte(launcherSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	m := newMux(t)
	info, err := m.Spawn(SpawnOptions{
		ID:      "codex-stop",
		Command: "exec " + py + " -I " + launcher + " " + py + " " + server + " " + pidFile,
		Cols:    80,
		Rows:    20,
	})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}

	pairs := waitProcPairs(t, pidFile, 1)
	srv := pairs[0]
	t.Cleanup(func() {
		_ = syscall.Kill(-srv.pgid, syscall.SIGKILL)
		_ = syscall.Kill(srv.pid, syscall.SIGKILL)
	})
	if srv.pgid == info.PID {
		t.Fatalf("expected detached server pgid != pane pid %d, got %+v", info.PID, srv)
	}

	if err := m.Stop("codex-stop"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if got, ok := m.Get("codex-stop"); !ok || got.Alive {
		t.Fatalf("stopped pane must stay inspectable with Alive=false, got ok=%v %+v", ok, got)
	}
	// Right after Stop, the detached SIGTERM-ignoring server is still alive until SIGKILL fires,
	// so Gone must remain false until the detached server is also gone.
	if m.Gone("codex-stop") {
		t.Fatal("Gone returned true while detached server was still alive")
	}

	eventually(t, "pane and detached server gone", func() bool {
		return m.Gone("codex-stop")
	})
	if err := syscall.Kill(info.PID, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("pane root pid %d still alive after Gone: %v", info.PID, err)
	}
	if err := syscall.Kill(srv.pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("detached server pid %d still alive after Gone: %v", srv.pid, err)
	}
	if err := syscall.Kill(-srv.pgid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("detached server pgid %d still alive after Gone: %v", srv.pgid, err)
	}
}

func TestStopAllKillsDetachedDescendants(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not installed")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "spawn_detached.py")
	src := `import os, subprocess, sys, time
out = sys.argv[1]
subprocess.Popen(
    [sys.executable, "-c", "import os,sys,time; open(sys.argv[1],'w').write(f'{os.getpid()} {os.getpgrp()}\\n'); time.sleep(60)", out],
    start_new_session=True,
)
time.sleep(60)
`
	if err := os.WriteFile(script, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	m := New(nil)
	var all []procPair
	t.Cleanup(func() {
		for _, p := range all {
			_ = syscall.Kill(-p.pgid, syscall.SIGKILL)
			_ = syscall.Kill(p.pid, syscall.SIGKILL)
		}
	})

	for _, id := range []string{"p1", "p2"} {
		pidFile := filepath.Join(dir, id+".pid")
		if _, err := m.Spawn(SpawnOptions{
			ID:      id,
			Command: "exec " + py + " -I " + script + " " + pidFile,
			Cols:    80,
			Rows:    20,
		}); err != nil {
			t.Fatalf("spawn %s: %v", id, err)
		}
		all = append(all, waitProcPairs(t, pidFile, 1)...)
	}

	m.StopAll()

	for _, p := range all {
		eventually(t, "detached child killed by StopAll", func() bool {
			return errors.Is(syscall.Kill(p.pid, 0), syscall.ESRCH) &&
				errors.Is(syscall.Kill(-p.pgid, 0), syscall.ESRCH)
		})
	}
}
