package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jystringfellow/scoring-stage/internal/testutil"
)

func setBudgetPollForTest(t *testing.T, interval time.Duration) {
	t.Helper()
	previousPoll := budgetPollInterval
	previousLockWait := budgetLockWait
	budgetPollInterval = interval
	budgetLockWait = 40 * time.Millisecond
	t.Cleanup(func() {
		budgetPollInterval = previousPoll
		budgetLockWait = previousLockWait
	})
}

func atomicWriteFile(path, content string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func holdBudgetLockForTest(t *testing.T, home string) func() {
	t.Helper()
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(home, "budget.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		file.Close()
		t.Fatal(err)
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
			_ = file.Close()
		})
	}
	t.Cleanup(release)
	return release
}

func TestUpAppliesSandboxDefaultsFromUsersConfigAndLetsFlagsOverride(t *testing.T) {
	h := setup(t)
	writeGitHubSetup(t, h.home, "[sandbox]\ncpus = 4\nmemory = \"8g\"\ndisk = \"40g\"\n\n")

	h.expect(0, "up", h.remote.Checkout, "defaults")
	env := testutil.ReadFile(t, filepath.Join(h.task("defaults"), "sbxenv.yaml"))
	for _, want := range []string{"sandboxOptions:", "cpus: 4", `memory: "8g"`, `rootSize: "40g"`} {
		if !strings.Contains(env, want) {
			t.Errorf("defaults env lacks %s:\n%s", want, env)
		}
	}
	rawTask := testutil.ReadFile(t, filepath.Join(h.task("defaults"), "task.json"))
	if strings.Contains(rawTask, `"cpus"`) {
		t.Errorf("task.json should not persist unused cpus field:\n%s", rawTask)
	}
	var task Task
	if err := json.Unmarshal([]byte(rawTask), &task); err != nil {
		t.Fatal(err)
	}
	if task.Memory != "8g" {
		t.Errorf("task recorded memory=%q, want 8g", task.Memory)
	}

	h.expect(0, "up", h.remote.Checkout, "override", "--cpus", "2", "--memory", "4G", "--disk", "60g")
	overrideEnv := testutil.ReadFile(t, filepath.Join(h.task("override"), "sbxenv.yaml"))
	for _, want := range []string{"cpus: 2", `memory: "4G"`, `rootSize: "60g"`} {
		if !strings.Contains(overrideEnv, want) {
			t.Errorf("override env lacks %s:\n%s", want, overrideEnv)
		}
	}
	var overrideTask Task
	if err := json.Unmarshal([]byte(testutil.ReadFile(t, filepath.Join(h.task("override"), "task.json"))), &overrideTask); err != nil {
		t.Fatal(err)
	}
	if overrideTask.Memory != "4G" {
		t.Errorf("override task recorded memory=%q, want 4G", overrideTask.Memory)
	}

	h.expect(0, "up", h.remote.Checkout, "planned", "--plan")
	plannedEnv := testutil.ReadFile(t, filepath.Join(h.task("planned"), "sbxenv.yaml"))
	for _, want := range []string{"cpus: 4", `memory: "8g"`, `rootSize: "40g"`} {
		if !strings.Contains(plannedEnv, want) {
			t.Errorf("planned env lacks %s:\n%s", want, plannedEnv)
		}
	}
}

func TestUpPassesThroughCPUsAndMemoryWithoutBudgetAndValidatesMemoryWithBudget(t *testing.T) {
	t.Run("without max_total_memory flags pass through to sbx", func(t *testing.T) {
		h := setup(t)
		h.expect(0, "up", h.remote.Checkout, "passthrough", "--plan", "--cpus", "0", "--memory", "1.5g")
		env := testutil.ReadFile(t, filepath.Join(h.task("passthrough"), "sbxenv.yaml"))
		for _, want := range []string{"cpus: 0", `memory: "1.5g"`} {
			if !strings.Contains(env, want) {
				t.Errorf("passthrough env lacks %s:\n%s", want, env)
			}
		}
	})

	t.Run("with max_total_memory unparseable --memory fails closed", func(t *testing.T) {
		for _, mem := range []string{"0g", "1.5g", "8gb", "-4g"} {
			h := setup(t)
			writeGitHubSetup(t, h.home, "[sandbox]\nmax_total_memory = \"40g\"\n\n")
			h.expect(1, "up", h.remote.Checkout, "badmem", "--memory", mem)
			h.expectStderr("--memory")
			h.expectStderr("max_total_memory")
			if _, err := os.Stat(h.task("badmem")); !os.IsNotExist(err) {
				t.Errorf("--memory %q left a task directory behind", mem)
			}
		}
	})

	t.Run("invalid --wait-timeout flags exit 2", func(t *testing.T) {
		cases := [][]string{
			{"--wait-timeout", "10s"},
			{"--wait", "--wait-timeout", "0s"},
			{"--wait", "--wait-timeout", "-5s"},
			{"--wait", "--wait-timeout", "soon"},
		}
		for _, extra := range cases {
			h := setup(t)
			argv := append([]string{"up", h.remote.Checkout, "fix"}, extra...)
			h.expect(2, argv...)
			h.expectStderr("--wait-timeout")
			if _, err := os.Stat(h.task("fix")); !os.IsNotExist(err) {
				t.Errorf("args %v left a task directory behind", extra)
			}
		}
	})
}

func TestUpRefusesUncappedOrOversizedSandboxWhenMaxTotalMemoryIsSet(t *testing.T) {
	t.Run("missing memory cap", func(t *testing.T) {
		h := setup(t)
		writeGitHubSetup(t, h.home, "[sandbox]\nmax_total_memory = \"40g\"\n\n")
		for _, extra := range [][]string{{}, {"--wait"}, {"--plan"}} {
			argv := append([]string{"up", h.remote.Checkout, "uncapped"}, extra...)
			h.expect(1, argv...)
			h.expectStderr("max_total_memory")
			h.expectStderr("--memory")
			if h.anyCall("env create") {
				t.Fatalf("args %v created an uncapped sandbox", extra)
			}
		}
	})

	t.Run("requested memory exceeds budget", func(t *testing.T) {
		h := setup(t)
		writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"8g\"\nmax_total_memory = \"16g\"\n\n")
		for _, extra := range [][]string{{"--memory", "24g"}, {"--memory", "24g", "--wait"}, {"--memory", "24g", "--plan"}} {
			argv := append([]string{"up", h.remote.Checkout, "huge"}, extra...)
			h.expect(1, argv...)
			h.expectStderr("24g")
			h.expectStderr("16g")
			if h.anyCall("env create") {
				t.Fatalf("args %v created an oversized sandbox", extra)
			}
		}
	})
}

func TestUpEnforcesMaxTotalMemoryAcrossRunningStageSandboxesOnly(t *testing.T) {
	h := setup(t)
	writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"8g\"\nmax_total_memory = \"16g\"\n\n")

	h.expect(0, "up", h.remote.Checkout, "alpha", "--memory", "6g")
	h.expect(0, "up", h.remote.Checkout, "beta", "--memory", "2048m")
	h.expect(0, "up", h.remote.Checkout, "stopped-big", "--memory", "16g")

	h.sbx.SetSandboxes("stage-alpha\nstage-beta\nplain-sandbox\n")
	h.sbx.SetStopped("stage-stopped-big\n")

	h.expect(0, "up", h.remote.Checkout, "gamma")

	h.sbx.SetSandboxes("stage-alpha\nstage-beta\nstage-gamma\n")
	callsBefore := len(h.sbx.Calls())
	h.expect(1, "up", h.remote.Checkout, "delta", "--memory", "4g")
	for _, want := range []string{"16g", "4g", "stage-alpha (6g)", "stage-beta (2g)", "stage-gamma (8g)", "--wait"} {
		h.expectStderr(want)
	}
	for _, call := range h.sbx.Calls()[callsBefore:] {
		if strings.HasPrefix(call, "env create") {
			t.Fatalf("over-budget up called %q", call)
		}
	}
	if _, err := os.Stat(filepath.Join(h.task("delta"), "task.json")); !os.IsNotExist(err) {
		t.Error("over-budget up wrote task.json")
	}
}

func TestUpCountsNonStoppedStageSandboxesTowardMaxTotalMemory(t *testing.T) {
	h := setup(t)
	writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"8g\"\nmax_total_memory = \"16g\"\n\n")
	h.expect(0, "up", h.remote.Checkout, "booting", "--memory", "12g")
	h.expect(0, "up", h.remote.Checkout, "idle", "--memory", "16g")

	h.sbx.SetListing(`[{"name":"stage-booting","status":"starting"},{"name":"stage-idle","status":"stopped"}]`)
	h.expect(1, "up", h.remote.Checkout, "next", "--memory", "8g")
	h.expectStderr("stage-booting (12g)")
	h.expectStderr("16g")
}

func TestUpFallsBackToEnvFileMemoryAndRefusesUncappedRunningStageSandboxes(t *testing.T) {
	t.Run("reads memory from sbxenv.yaml when older task.json lacks memory", func(t *testing.T) {
		h := setup(t)
		writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"8g\"\nmax_total_memory = \"16g\"\n\n")
		testutil.WriteFile(t, filepath.Join(h.task("legacy"), "task.json"), `{"slug":"legacy","sandbox":"stage-legacy","repo_dir":"/tmp/src","github_repo":"acme/api","source_repo":"/tmp/repo"}`+"\n")
		testutil.WriteFile(t, filepath.Join(h.task("legacy"), "sbxenv.yaml"), "schemaVersion: \"1\"\nname: \"stage-legacy\"\nsandboxOptions:\n  memory: \"12g\"\n")
		h.sbx.SetSandboxes("stage-legacy\n")

		h.expect(1, "up", h.remote.Checkout, "next", "--memory", "8g")
		h.expectStderr("stage-legacy (12g)")
		h.expectStderr("16g")
	})

	t.Run("fails closed when a running stage sandbox has no recorded memory cap", func(t *testing.T) {
		h := setup(t)
		writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"4g\"\nmax_total_memory = \"16g\"\n\n")
		testutil.WriteFile(t, filepath.Join(h.task("unknown"), "task.json"), `{"slug":"unknown","sandbox":"stage-unknown","repo_dir":"/tmp/src","github_repo":"acme/api","source_repo":"/tmp/repo"}`+"\n")
		testutil.WriteFile(t, filepath.Join(h.task("unknown"), "sbxenv.yaml"), "schemaVersion: \"1\"\nname: \"stage-unknown\"\n")
		h.sbx.SetSandboxes("stage-unknown\n")

		h.expect(1, "up", h.remote.Checkout, "next")
		h.expectStderr("stage-unknown")
		h.expectStderr("no recorded memory cap")
		h.expectStderr("sbx stop stage-unknown")
		h.expectStderr("stage down unknown")
		h.expectStderr("to wait for it to stop")
	})

	t.Run("names stop and down remedies when multiple running stage sandboxes are uncapped", func(t *testing.T) {
		h := setup(t)
		writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"4g\"\nmax_total_memory = \"16g\"\n\n")
		h.sbx.SetSandboxes("stage-one\nstage-two\n")

		h.expect(1, "up", h.remote.Checkout, "next")
		h.expectStderr("stage-one, stage-two")
		h.expectStderr("sbx stop")
		h.expectStderr("stage down")
	})

	t.Run("escapes control characters in untrusted sandbox names", func(t *testing.T) {
		h := setup(t)
		writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"4g\"\nmax_total_memory = \"16g\"\n\n")
		h.sbx.SetListing(`[{"name":"stage-bad\u001b[31m","status":"running"}]`)

		h.expect(1, "up", h.remote.Checkout, "next")
		if strings.Contains(h.stderr.String(), "\x1b") {
			t.Fatalf("stderr contains raw escape sequence: %q", h.stderr.String())
		}
		h.expectStderr(`\x1b`)
	})
}

type notifyWriter struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	needle   string
	notified bool
	ch       chan struct{}
}

func (w *notifyWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(p)
	if !w.notified && strings.Contains(w.buf.String(), w.needle) {
		w.notified = true
		close(w.ch)
	}
	return n, err
}

func (w *notifyWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func TestUpWithWaitQueuesUntilRunningSandboxFreesHeadroom(t *testing.T) {
	setBudgetPollForTest(t, 15*time.Millisecond)
	h := setup(t)
	writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"8g\"\nmax_total_memory = \"12g\"\n\n")
	h.expect(0, "up", h.remote.Checkout, "busy")
	h.sbx.SetSandboxes("stage-busy\n")

	stderr := &notifyWriter{needle: "waiting for memory headroom", ch: make(chan struct{})}
	var stdout bytes.Buffer
	writeErr := make(chan error, 1)
	go func() {
		<-stderr.ch
		time.Sleep(45 * time.Millisecond)
		if err := atomicWriteFile(filepath.Join(h.sbx.State, "stopped"), "stage-busy\n"); err != nil {
			writeErr <- err
			return
		}
		writeErr <- atomicWriteFile(filepath.Join(h.sbx.State, "sandboxes"), "")
	}()

	app := &App{
		Stdin:                 strings.NewReader(""),
		Stdout:                &stdout,
		Stderr:                stderr,
		FindGh:                func() string { return h.gh },
		BrokerPID:             func(string) int { return h.brokerPID },
		SecretsManagerAnswers: func() bool { return h.brokerServesSM },
		BrokerStart:           func(string) error { return nil },
		IsTerminal:            func() bool { return false },
		StdinIsTerminal:       func() bool { return false },
		ReadSecret:            func() ([]byte, error) { return nil, nil },
		GitHubAPI:             h.github.api(),
		HostAWSProfiles:       func() ([]string, error) { return nil, nil },
	}
	if code := app.Main([]string{"up", h.remote.Checkout, "queued", "--wait", "--wait-timeout", "5s"}); code != 0 {
		t.Fatalf("stage up --wait = %d, want 0\nstdout: %s\nstderr: %s", code, stdout.String(), stderr.String())
	}
	if err := <-writeErr; err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(stderr.String(), "waiting for memory headroom"); count != 1 {
		t.Errorf("expected 1 waiting notice on stderr, got %d:\n%s", count, stderr.String())
	}
	if !strings.HasPrefix(h.sbx.LastCall(), "env create") {
		t.Errorf("last call = %q, want env create", h.sbx.LastCall())
	}
}

func TestUpFailsFastAndHonoursWaitTimeoutWhenAnotherUpHoldsTheBudgetLock(t *testing.T) {
	setBudgetPollForTest(t, 15*time.Millisecond)

	t.Run("fail fast without --wait", func(t *testing.T) {
		h := setup(t)
		writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"8g\"\nmax_total_memory = \"40g\"\n\n")
		holdBudgetLockForTest(t, h.home)

		h.expect(1, "up", h.remote.Checkout, "blocked")
		h.expectStderr("another stage up holds the memory budget lock")
		h.expectStderr("--wait")
	})

	t.Run("--wait-timeout expires while lock is held", func(t *testing.T) {
		h := setup(t)
		writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"8g\"\nmax_total_memory = \"40g\"\n\n")
		holdBudgetLockForTest(t, h.home)

		h.expect(1, "up", h.remote.Checkout, "timedout", "--wait", "--wait-timeout", "60ms")
		h.expectStderr("timed out waiting for memory headroom")
		h.expectStderr("another stage up holds the memory budget lock")
	})

	t.Run("--wait proceeds once lock is released", func(t *testing.T) {
		h := setup(t)
		writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"8g\"\nmax_total_memory = \"40g\"\n\n")
		release := holdBudgetLockForTest(t, h.home)

		stderr := &notifyWriter{needle: "waiting for memory headroom", ch: make(chan struct{})}
		var stdout bytes.Buffer
		go func() {
			<-stderr.ch
			time.Sleep(30 * time.Millisecond)
			release()
		}()

		app := &App{
			Stdin:                 strings.NewReader(""),
			Stdout:                &stdout,
			Stderr:                stderr,
			FindGh:                func() string { return h.gh },
			BrokerPID:             func(string) int { return h.brokerPID },
			SecretsManagerAnswers: func() bool { return h.brokerServesSM },
			BrokerStart:           func(string) error { return nil },
			IsTerminal:            func() bool { return false },
			StdinIsTerminal:       func() bool { return false },
			ReadSecret:            func() ([]byte, error) { return nil, nil },
			GitHubAPI:             h.github.api(),
			HostAWSProfiles:       func() ([]string, error) { return nil, nil },
		}
		if code := app.Main([]string{"up", h.remote.Checkout, "queued", "--wait", "--wait-timeout", "5s"}); code != 0 {
			t.Fatalf("stage up --wait = %d, want 0\nstdout: %s\nstderr: %s", code, stdout.String(), stderr.String())
		}
		if count := strings.Count(stderr.String(), "waiting for memory headroom"); count != 1 {
			t.Errorf("expected 1 waiting notice on stderr, got %d:\n%s", count, stderr.String())
		}
	})
}

func TestBudgetLockCreatesStageHomeWithOwnerOnlyPermissions(t *testing.T) {
	home := filepath.Join(t.TempDir(), "fresh-home")
	app := &App{Stderr: &bytes.Buffer{}}
	testutil.NewFakeSbx(t)

	unlock, err := app.acquireMemoryBudget(home, "fix", "stage-fix", 8<<30, 16<<30, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	unlock()

	info, err := os.Stat(home)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Errorf("stage home permissions = %#o, want 0700", perm)
	}
}

func TestUpWithWaitTimeoutFailsWhenHeadroomDoesNotFreeInTime(t *testing.T) {
	setBudgetPollForTest(t, 15*time.Millisecond)
	h := setup(t)
	writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"8g\"\nmax_total_memory = \"12g\"\n\n")
	h.expect(0, "up", h.remote.Checkout, "busy")
	h.sbx.SetSandboxes("stage-busy\n")

	h.expect(1, "up", h.remote.Checkout, "queued", "--wait", "--wait-timeout", "60ms")
	h.expectStderr("timed out waiting for memory headroom")
	h.expectStderr("stage-busy (8g)")
}

func holdReservationForTest(t *testing.T, home, slug, memory string) func() {
	t.Helper()
	dir := filepath.Join(home, "reservations")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, slug+".lock")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if _, err := file.WriteString(memory + "\n"); err != nil {
		file.Close()
		t.Fatal(err)
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			_ = os.Remove(path)
			_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
			_ = file.Close()
		})
	}
	t.Cleanup(release)
	return release
}

func TestConcurrentUpCallsSucceedInParallelWhenBudgetHasRoom(t *testing.T) {
	h := setup(t)
	writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"8g\"\nmax_total_memory = \"64g\"\n\n")
	h.expect(0, "up", h.remote.Checkout, "existing")
	h.sbx.SetSandboxes("stage-existing\n")
	h.sbx.TrackCreated()
	h.sbx.SlowCreate()

	runUp := func(slug string) (int, string) {
		var stdout, stderr bytes.Buffer
		app := &App{
			Stdin:                 strings.NewReader(""),
			Stdout:                &stdout,
			Stderr:                &stderr,
			FindGh:                func() string { return h.gh },
			BrokerPID:             func(string) int { return h.brokerPID },
			SecretsManagerAnswers: func() bool { return h.brokerServesSM },
			BrokerStart:           func(string) error { return nil },
			IsTerminal:            func() bool { return false },
			StdinIsTerminal:       func() bool { return false },
			ReadSecret:            func() ([]byte, error) { return nil, nil },
			GitHubAPI:             h.github.api(),
			HostAWSProfiles:       func() ([]string, error) { return nil, nil },
		}
		code := app.Main([]string{"up", h.remote.Checkout, slug})
		return code, stderr.String()
	}

	var wg sync.WaitGroup
	codes := make([]int, 2)
	stderrs := make([]string, 2)
	slugs := []string{"alpha", "beta"}
	for i, slug := range slugs {
		wg.Add(1)
		go func(idx int, name string) {
			defer wg.Done()
			codes[idx], stderrs[idx] = runUp(name)
		}(i, slug)
	}
	wg.Wait()

	for i, code := range codes {
		if code != 0 {
			t.Errorf("%s exited %d, want 0:\n%s", slugs[i], code, stderrs[i])
		}
	}
}

func TestUpCountsActiveReservationsAndCleansStaleOnes(t *testing.T) {
	setBudgetPollForTest(t, 15*time.Millisecond)

	t.Run("active reservation counts toward budget and respects --wait-timeout", func(t *testing.T) {
		h := setup(t)
		writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"8g\"\nmax_total_memory = \"16g\"\n\n")
		holdReservationForTest(t, h.home, "creating", "12g")

		h.expect(1, "up", h.remote.Checkout, "next")
		h.expectStderr("stage-creating (12g)")
		h.expectStderr("max_total_memory (16g)")

		h.expect(1, "up", h.remote.Checkout, "timedout", "--wait", "--wait-timeout", "60ms")
		h.expectStderr("timed out waiting for memory headroom")
		h.expectStderr("stage-creating (12g)")
	})

	t.Run("active reservation for same slug is refused", func(t *testing.T) {
		h := setup(t)
		writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"8g\"\nmax_total_memory = \"40g\"\n\n")
		holdReservationForTest(t, h.home, "dup", "8g")

		h.expect(1, "up", h.remote.Checkout, "dup")
		h.expectStderr("already being created")
	})

	t.Run("listed sandbox without task record yet uses its active reservation cap", func(t *testing.T) {
		h := setup(t)
		writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"4g\"\nmax_total_memory = \"16g\"\n\n")
		holdReservationForTest(t, h.home, "creating", "8g")
		h.sbx.SetSandboxes("stage-creating\n")

		h.expect(0, "up", h.remote.Checkout, "fits", "--memory", "4g")

		h.expect(1, "up", h.remote.Checkout, "over", "--memory", "12g")
		h.expectStderr("stage-creating (8g)")
		h.expectStderr("max_total_memory (16g)")
	})

	t.Run("unlocked stale reservation from crashed up is removed", func(t *testing.T) {
		h := setup(t)
		writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"16g\"\nmax_total_memory = \"32g\"\n\n")
		stale := filepath.Join(h.home, "reservations", "crashed.lock")
		testutil.WriteFile(t, stale, "24g\n")

		h.expect(0, "up", h.remote.Checkout, "fresh")
		if _, err := os.Stat(stale); !os.IsNotExist(err) {
			t.Errorf("stale reservation %s was not removed", stale)
		}
	})
}

func TestConcurrentUpCallsRespectMaxTotalMemoryUnderTheHostLock(t *testing.T) {
	h := setup(t)
	writeGitHubSetup(t, h.home, "[sandbox]\nmemory = \"24g\"\nmax_total_memory = \"40g\"\n\n")
	h.sbx.TrackCreated()
	h.sbx.SlowCreate()

	runUp := func(slug string) (int, string) {
		var stdout, stderr bytes.Buffer
		app := &App{
			Stdin:                 strings.NewReader(""),
			Stdout:                &stdout,
			Stderr:                &stderr,
			FindGh:                func() string { return h.gh },
			BrokerPID:             func(string) int { return h.brokerPID },
			SecretsManagerAnswers: func() bool { return h.brokerServesSM },
			BrokerStart:           func(string) error { return nil },
			IsTerminal:            func() bool { return false },
			StdinIsTerminal:       func() bool { return false },
			ReadSecret:            func() ([]byte, error) { return nil, nil },
			GitHubAPI:             h.github.api(),
			HostAWSProfiles:       func() ([]string, error) { return nil, nil },
		}
		code := app.Main([]string{"up", h.remote.Checkout, slug})
		return code, stderr.String()
	}

	var wg sync.WaitGroup
	codes := make([]int, 2)
	stderrs := make([]string, 2)
	slugs := []string{"first", "second"}
	for i, slug := range slugs {
		wg.Add(1)
		go func(idx int, name string) {
			defer wg.Done()
			codes[idx], stderrs[idx] = runUp(name)
		}(i, slug)
	}
	wg.Wait()

	succeeded, failed := 0, 0
	for i, code := range codes {
		switch code {
		case 0:
			succeeded++
		case 1:
			failed++
			if !strings.Contains(stderrs[i], "max_total_memory") {
				t.Errorf("%s failed without budget message: %s", slugs[i], stderrs[i])
			}
		default:
			t.Errorf("%s exited %d: %s", slugs[i], code, stderrs[i])
		}
	}
	if succeeded != 1 || failed != 1 {
		t.Fatalf("concurrent ups: succeeded=%d failed=%d\nfirst (%d): %s\nsecond (%d): %s",
			succeeded, failed, codes[0], stderrs[0], codes[1], stderrs[1])
	}
}

func TestMcpUpInheritsSandboxDefaultsAndFailsFastOverMaxTotalMemory(t *testing.T) {
	h := setup(t)
	writeGitHubSetup(t, h.home, "[sandbox]\ncpus = 4\nmemory = \"8g\"\nmax_total_memory = \"12g\"\n\n")
	d := readyMcp(t, h)

	toolData(t, d.tool("up", map[string]any{"repo": h.remote.Checkout, "slug": "one"}))
	env := testutil.ReadFile(t, filepath.Join(h.task("one"), "sbxenv.yaml"))
	if !strings.Contains(env, "cpus: 4") || !strings.Contains(env, `memory: "8g"`) {
		t.Fatalf("mcp up env lacked [sandbox] defaults:\n%s", env)
	}

	h.sbx.SetSandboxes("stage-one\n")
	toolError(t, d.tool("up", map[string]any{"repo": h.remote.Checkout, "slug": "two"}), "max_total_memory")
}
