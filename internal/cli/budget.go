package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/jystringfellow/scoring-stage/internal/config"
	"github.com/jystringfellow/scoring-stage/internal/sbx"
)

var (
	budgetPollInterval = 5 * time.Second
	budgetLockPoll     = 10 * time.Millisecond
	budgetLockWait     = 5 * time.Second
)

type runningMemory struct {
	sandbox string
	bytes   int64
}

func (a *App) acquireMemoryBudget(home, slug, targetSandbox string, requestedBytes, budgetBytes int64, wait bool, waitTimeout time.Duration) (func(), error) {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(home, "budget.lock")
	var deadline time.Time
	if wait && waitTimeout > 0 {
		deadline = time.Now().Add(waitTimeout)
	}
	announced := false

	for {
		unlockLock, locked, err := acquireBudgetLock(lockPath, wait)
		if err != nil {
			return nil, err
		}
		var reason string
		if !locked {
			reason = "another stage up holds the memory budget lock; retry shortly or rerun with --wait"
		} else {
			var existing error
			reason, existing, err = checkMemoryHeadroom(home, slug, targetSandbox, requestedBytes, budgetBytes)
			if err != nil {
				unlockLock()
				return nil, err
			}
			if existing != nil {
				unlockLock()
				return nil, existing
			}
			if reason == "" {
				releaseReservation, err := createBudgetReservation(home, slug, requestedBytes)
				unlockLock()
				if err != nil {
					return nil, err
				}
				return releaseReservation, nil
			}
			unlockLock()
		}

		if !wait {
			return nil, errorf("%s", reason)
		}
		if !deadline.IsZero() && !time.Now().Before(deadline) {
			return nil, errorf("timed out waiting for memory headroom after %s: %s", waitTimeout, reason)
		}
		if !announced {
			fmt.Fprintf(a.Stderr, "stage: waiting for memory headroom: %s\n", reason)
			announced = true
		}
		sleep := budgetPollInterval
		if !deadline.IsZero() {
			if remaining := time.Until(deadline); remaining < sleep {
				sleep = remaining
			}
		}
		if sleep > 0 {
			time.Sleep(sleep)
		}
	}
}

func acquireBudgetLock(path string, wait bool) (func(), bool, error) {
	unlock, locked, err := lockBudgetFile(path)
	if err != nil || locked || wait {
		return unlock, locked, err
	}
	limit := time.Now().Add(budgetLockWait)
	for time.Now().Before(limit) {
		sleep := budgetLockPoll
		if remaining := time.Until(limit); remaining < sleep {
			sleep = remaining
		}
		if sleep > 0 {
			time.Sleep(sleep)
		}
		unlock, locked, err = lockBudgetFile(path)
		if err != nil || locked {
			return unlock, locked, err
		}
	}
	return nil, false, nil
}

func lockBudgetFile(path string) (func(), bool, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
			_ = file.Close()
		})
	}, true, nil
}

func createBudgetReservation(home, slug string, requestedBytes int64) (func(), error) {
	dir := filepath.Join(home, "reservations")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, slug+".lock")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, errorf("sandbox %s is already being created by another stage up", sandboxOf(slug))
		}
		return nil, err
	}
	if err := file.Truncate(0); err != nil {
		_ = os.Remove(path)
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		file.Close()
		return nil, err
	}
	if _, err := file.WriteString(config.FormatMemory(requestedBytes) + "\n"); err != nil {
		_ = os.Remove(path)
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		file.Close()
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			_ = os.Remove(path)
			_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
			_ = file.Close()
		})
	}, nil
}

func inspectReservation(path string) (active bool, content string, err error) {
	file, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		if os.IsNotExist(err) {
			return false, "", nil
		}
		return false, "", err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
		_ = os.Remove(path)
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
		return false, "", nil
	} else if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
		file.Close()
		return false, "", err
	}
	raw, readErr := io.ReadAll(io.LimitReader(file, 64))
	file.Close()
	if readErr != nil {
		return true, "", nil
	}
	return true, string(raw), nil
}

type reservationInfo struct {
	bytes int64
	valid bool
}

type uncappedSandbox struct {
	sandbox string
	slug    string
}

func checkMemoryHeadroom(home, slug, targetSandbox string, requestedBytes, budgetBytes int64) (reason string, existing error, err error) {
	activeReservations := map[string]reservationInfo{}
	resDir := filepath.Join(home, "reservations")
	resEntries, err := os.ReadDir(resDir)
	if err != nil && !os.IsNotExist(err) {
		return "", nil, err
	}
	for _, entry := range resEntries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".lock") {
			continue
		}
		resSlug := strings.TrimSuffix(entry.Name(), ".lock")
		active, raw, err := inspectReservation(filepath.Join(resDir, entry.Name()))
		if err != nil {
			return "", nil, err
		}
		if !active {
			continue
		}
		if resSlug == slug {
			return "", errorf("sandbox %s is already being created by another stage up", targetSandbox), nil
		}
		_, bytes, err := config.ParseMemory(strings.TrimSpace(raw))
		activeReservations[resSlug] = reservationInfo{bytes: bytes, valid: err == nil}
	}

	listed, err := sbx.List()
	if err != nil {
		return "", nil, err
	}
	var usedBytes int64
	var running []runningMemory
	var uncapped []uncappedSandbox
	listedSlugs := map[string]bool{}
	for _, entry := range listed {
		if entry.Name == targetSandbox {
			return "", existingSandboxError(targetSandbox, slug), nil
		}
		entrySlug, ok := strings.CutPrefix(entry.Name, sandboxPrefix)
		if !ok || entry.Status == "stopped" {
			continue
		}
		listedSlugs[entrySlug] = true
		display := config.Printable(entry.Name)
		_, bytes, found := recordedSandboxMemory(home, entrySlug)
		if !found {
			if res, ok := activeReservations[entrySlug]; ok && res.valid {
				bytes = res.bytes
				found = true
			}
		}
		if !found {
			uncapped = append(uncapped, uncappedSandbox{sandbox: display, slug: config.Printable(entrySlug)})
			continue
		}
		usedBytes += bytes
		running = append(running, runningMemory{sandbox: display, bytes: bytes})
	}

	for resSlug, res := range activeReservations {
		if listedSlugs[resSlug] {
			continue
		}
		display := config.Printable(sandboxOf(resSlug))
		if !res.valid {
			uncapped = append(uncapped, uncappedSandbox{sandbox: display, slug: config.Printable(resSlug)})
			continue
		}
		usedBytes += res.bytes
		running = append(running, runningMemory{sandbox: display, bytes: res.bytes})
	}

	sort.Slice(uncapped, func(i, j int) bool { return uncapped[i].sandbox < uncapped[j].sandbox })
	sort.Slice(running, func(i, j int) bool { return running[i].sandbox < running[j].sandbox })

	budgetText := config.FormatMemory(budgetBytes)
	if len(uncapped) > 0 {
		if len(uncapped) == 1 {
			one := uncapped[0]
			return fmt.Sprintf("running sandbox %s has no recorded memory cap, so stage cannot check [sandbox] max_total_memory (%s); stop it (sbx stop %s), remove it (stage down %s), or rerun with --wait to wait for it to stop",
				one.sandbox, budgetText, one.sandbox, one.slug), nil, nil
		}
		var names []string
		for _, item := range uncapped {
			names = append(names, item.sandbox)
		}
		return fmt.Sprintf("running sandboxes %s have no recorded memory cap, so stage cannot check [sandbox] max_total_memory (%s); stop them with sbx stop or remove them with stage down, or rerun with --wait to wait for them to stop",
			strings.Join(names, ", "), budgetText), nil, nil
	}
	if usedBytes+requestedBytes <= budgetBytes {
		return "", nil, nil
	}
	var detail []string
	for _, item := range running {
		detail = append(detail, fmt.Sprintf("%s (%s)", item.sandbox, config.FormatMemory(item.bytes)))
	}
	return fmt.Sprintf("running sandboxes use %s (%s); adding %s would exceed [sandbox] max_total_memory (%s). Stop a sandbox with stage down or rerun with --wait",
		config.FormatMemory(usedBytes), strings.Join(detail, ", "), config.FormatMemory(requestedBytes), budgetText), nil, nil
}

func recordedSandboxMemory(home, slug string) (string, int64, bool) {
	if _, err := checkSlug(slug); err != nil {
		return "", 0, false
	}
	if task, err := loadTask(home, slug); err == nil && task.Memory != "" {
		if normalized, bytes, err := config.ParseMemory(task.Memory); err == nil {
			return normalized, bytes, true
		}
	}
	raw, err := os.ReadFile(filepath.Join(taskDir(home, slug), "sbxenv.yaml"))
	if err != nil {
		return "", 0, false
	}
	var env struct {
		SandboxOptions struct {
			Memory string `yaml:"memory"`
		} `yaml:"sandboxOptions"`
	}
	if err := yaml.Unmarshal(raw, &env); err != nil || env.SandboxOptions.Memory == "" {
		return "", 0, false
	}
	normalized, bytes, err := config.ParseMemory(env.SandboxOptions.Memory)
	if err != nil {
		return "", 0, false
	}
	return normalized, bytes, true
}

func existingSandboxError(sandbox, slug string) error {
	return errorf("sandbox %s already exists. stage up does not change a sandbox that exists: it keeps the secrets, bindings, kits and gear it was created with, "+
		"so a changed login on your machine does not reach it by itself.\n"+
		"  For a changed login, `stage secrets refresh %s` has sbx run the sandbox's secret commands again; the sandbox keeps its files.\n"+
		"  For anything else, keep what you need with `stage take %s` and run `stage down %s`, then `stage up` again; "+
		"the new sandbox starts from your repository, not from this one's files", sandbox, slug, slug, slug)
}
