package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/jystringfellow/scoring-stage/internal/testutil"
)

func sandboxSettings(t *testing.T, content string) (*Settings, error) {
	t.Helper()
	home := filepath.Join(userHome(t), ".scoring-stage")
	testutil.WriteFile(t, filepath.Join(home, "config.toml"), content)
	return LoadSettings(home)
}

func TestSandboxSettingsAreReadFromTheUsersConfig(t *testing.T) {
	settings, err := sandboxSettings(t, `[sandbox]
cpus = 4
memory = "8G"
disk = "40g"
max_total_memory = "40G"
`)
	if err != nil {
		t.Fatal(err)
	}
	got := settings.Sandbox
	if got.CPUs == nil || *got.CPUs != 4 {
		t.Fatalf("cpus = %v, want 4", got.CPUs)
	}
	if got.Memory != "8g" || got.MemoryBytes != 8<<30 {
		t.Errorf("memory = %q (%d), want 8g (%d)", got.Memory, got.MemoryBytes, int64(8<<30))
	}
	if got.Disk != "40g" {
		t.Errorf("disk = %q, want 40g", got.Disk)
	}
	if got.MaxTotalMemory != "40g" || got.MaxTotalMemoryBytes != 40<<30 {
		t.Errorf("max_total_memory = %q (%d), want 40g (%d)", got.MaxTotalMemory, got.MaxTotalMemoryBytes, int64(40<<30))
	}

	megabytes, err := sandboxSettings(t, "[sandbox]\nmemory = \"1536M\"\nmax_total_memory = \"4g\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if megabytes.Sandbox.Memory != "1536m" || megabytes.Sandbox.MemoryBytes != 1536<<20 {
		t.Errorf("megabytes memory = %q (%d)", megabytes.Sandbox.Memory, megabytes.Sandbox.MemoryBytes)
	}
	if got := FormatMemory(1536 << 20); got != "1536m" {
		t.Errorf("FormatMemory(1536m) = %q", got)
	}
	if got := FormatMemory(8 << 30); got != "8g" {
		t.Errorf("FormatMemory(8g) = %q", got)
	}

	empty, err := sandboxSettings(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if empty.Sandbox.CPUs != nil || empty.Sandbox.Memory != "" || empty.Sandbox.Disk != "" || empty.Sandbox.MaxTotalMemory != "" {
		t.Errorf("empty config sandbox = %+v", empty.Sandbox)
	}
}

func TestOnlyTheUsersConfigMaySetSandbox(t *testing.T) {
	userHome(t)
	const reason = "only ~/.scoring-stage/config.toml may set them"
	snippet := "[sandbox]\nmemory = \"8g\"\n"
	for where, load := range map[string]func(t *testing.T) error{
		"a repository cannot set [sandbox]": func(t *testing.T) error {
			repoDir := filepath.Join(t.TempDir(), "repo")
			testutil.WriteFile(t, filepath.Join(repoDir, RepoConfigPath), snippet)
			_, err := LoadRepoConfig(repoDir)
			return err
		},
		"a book cannot set [sandbox]": func(t *testing.T) error {
			_, err := LoadBook(BuiltinAgents(), book(t, t.TempDir(), "carrier", snippet))
			return err
		},
		"a [[repos]] rule cannot set [sandbox]": func(t *testing.T) error {
			_, err := LoadBook(BuiltinAgents(), book(t, t.TempDir(), "carrier", "[[repos]]\nmatch = \"acme/*\"\nsandbox = {}\n"))
			return err
		},
	} {
		err := load(t)
		if err == nil || !strings.Contains(err.Error(), where) || !strings.Contains(err.Error(), reason) {
			t.Errorf("error %v, want %q and %q", err, where, reason)
		}
	}
}

func TestSandboxRefusesInvalidValuesAndUnknownKeys(t *testing.T) {
	for input, fragment := range map[string]string{
		"sandbox = 1\n":                                              "[sandbox] must be a table",
		"[sandbox]\nlimit = \"8g\"\n":                                "unknown keys limit",
		"[sandbox]\ncpus = 0\n":                                      "cpus",
		"[sandbox]\ncpus = -2\n":                                     "cpus",
		"[sandbox]\ncpus = 1025\n":                                   "cpus",
		"[sandbox]\ncpus = \"4\"\n":                                  "cpus",
		"[sandbox]\ncpus = 2.5\n":                                    "cpus",
		"[sandbox]\nmemory = \"\"\n":                                 "memory",
		"[sandbox]\nmemory = \"0g\"\n":                               "memory",
		"[sandbox]\nmemory = \"-4g\"\n":                              "memory",
		"[sandbox]\nmemory = \"8gb\"\n":                              "memory",
		"[sandbox]\nmemory = \"8.5g\"\n":                             "memory",
		"[sandbox]\nmemory = \"8192\"\n":                             "memory",
		"[sandbox]\nmemory = \"9999999g\"\n":                         "memory",
		"[sandbox]\nmemory = 8\n":                                    "memory",
		"[sandbox]\nmax_total_memory = \"\"\n":                       "max_total_memory",
		"[sandbox]\nmax_total_memory = \"0g\"\n":                     "max_total_memory",
		"[sandbox]\nmax_total_memory = \"40gb\"\n":                   "max_total_memory",
		"[sandbox]\nmax_total_memory = 40\n":                         "max_total_memory",
		"[sandbox]\ndisk = \"0g\"\n":                                 "disk",
		"[sandbox]\ndisk = \"512m\"\n":                               "disk",
		"[sandbox]\ndisk = \"40gb\"\n":                               "disk",
		"[sandbox]\ndisk = 40\n":                                     "disk",
		"[sandbox]\nmemory = \"16g\"\nmax_total_memory = \"8g\"\n":   "exceeds max_total_memory",
		"[sandbox]\nmemory = \"4096m\"\nmax_total_memory = \"2g\"\n": "exceeds max_total_memory",
	} {
		_, err := sandboxSettings(t, input)
		if err == nil || !strings.Contains(err.Error(), "[sandbox]") || !strings.Contains(err.Error(), fragment) {
			t.Errorf("%q: error %v, want a [sandbox] error containing %q", input, err, fragment)
		}
	}
}
