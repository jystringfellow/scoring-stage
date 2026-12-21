package envfile

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jystringfellow/scoring-stage/internal/config"
)

func TestAcceptanceFailsInsteadOfSkippingWhenAnOllamaBooksArtifactsAreMissingInTheSandbox(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not installed")
	}

	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}

	fakeSbx := `#!/bin/sh
cmd="$9"
z="0000000000000000000000000000000000000000000000000000000000000000"
case "$cmd" in
  *"/run/sandbox/source"*)
    printf 'absent\n'
    exit 0
    ;;
  *"STAGE_SCAN_CANARY="*)
    for label in env home repo tmp bin end; do
      printf 'canary %s %s\n' "$label" "$z"
    done
    printf '%s\nscanned 1\n' "$z"
    exit 0
    ;;
  *settings.json*|*claude-ollama-mixed*|*host.docker.internal:11434*|*api.anthropic.com*|*platform.claude.com*|*STAGE_CLAUDE_OLLAMA_MODEL*|*"--model"*)
    exit 1
    ;;
  *)
    exit 0
    ;;
esac
`
	if err := os.WriteFile(filepath.Join(binDir, "sbx"), []byte(fakeSbx), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "gh"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	runAcceptance := func(slug string, extraKit *config.Kit) (string, error) {
		t.Helper()
		taskDir := filepath.Join(root, "home", "tasks", slug)
		srcDir := filepath.Join(taskDir, "src")
		for _, sub := range []string{"objects", "refs"} {
			if err := os.MkdirAll(filepath.Join(srcDir, ".git", sub), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(srcDir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(srcDir, ".git", "config"), []byte("[core]\n\trepositoryformatversion = 0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		taskJSON := `{"slug":"` + slug + `","sandbox":"stage-` + slug + `","repo_dir":"` + srcDir + `","github_repo":"acme/api","source_repo":"` + srcDir + `","agents":["claude"]}` + "\n"
		if err := os.WriteFile(filepath.Join(taskDir, "task.json"), []byte(taskJSON), 0o644); err != nil {
			t.Fatal(err)
		}
		comp := &config.Composition{
			Base: config.Kit{Source: "docker.io/sbx/shell:1.1.0"},
			Kits: []config.Kit{
				{Source: "docker.io/sbx/claude-mixin:2.1.319"},
				{Source: config.Resolve("../../kits/stage")},
			},
		}
		if extraKit != nil {
			comp.Kits = append(comp.Kits, *extraKit)
		}
		if _, err := Write(Build(comp, "stage-"+slug, taskDir, Options{}), taskDir); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", config.Resolve("../../tests/acceptance.sh"), slug)
		cmd.Env = []string{
			"HOME=" + root,
			"GIT_CONFIG_GLOBAL=/dev/null",
			"STAGE_HOME=" + filepath.Join(root, "home"),
			"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		}
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	plainOut, plainErr := runAcceptance("plain", nil)
	if plainErr != nil {
		t.Fatalf("plain sandbox failed unexpectedly: %v\n%s", plainErr, plainOut)
	}
	if !strings.Contains(plainOut, "skip the claude-ollama checks") {
		t.Fatalf("plain sandbox did not skip claude-ollama checks:\n%s", plainOut)
	}

	for _, tc := range []struct {
		slug     string
		kit      config.Kit
		wantFail string
	}{
		{
			slug:     "ollama-default",
			kit:      config.Kit{Source: config.Resolve("../../books/claude-ollama/kits/claude-ollama")},
			wantFail: "FAIL claude-ollama settings point Claude Code at the host Ollama",
		},
		{
			slug:     "ollama-args",
			kit:      config.Kit{Source: config.Resolve("../../books/claude-ollama/kits/claude-ollama"), Args: map[string]any{"model": "gemma4:e4b"}},
			wantFail: "FAIL claude-ollama settings point Claude Code at the host Ollama",
		},
		{
			slug:     "mixed-default",
			kit:      config.Kit{Source: config.Resolve("../../books/claude-ollama-mixed/kits/claude-ollama-mixed")},
			wantFail: "FAIL claude-ollama-mixed installs its root-owned wrapper",
		},
		{
			slug:     "mixed-args",
			kit:      config.Kit{Source: config.Resolve("../../books/claude-ollama-mixed/kits/claude-ollama-mixed"), Args: map[string]any{"model": "gemma4:e4b"}},
			wantFail: "FAIL claude-ollama-mixed installs its root-owned wrapper",
		},
	} {
		out, err := runAcceptance(tc.slug, &tc.kit)
		if err == nil {
			t.Errorf("%s exited 0 when book artifacts were missing:\n%s", tc.slug, out)
		}
		if strings.Contains(out, "skip the claude-ollama checks") {
			t.Errorf("%s silently skipped missing book artifacts:\n%s", tc.slug, out)
		}
		if !strings.Contains(out, tc.wantFail) {
			t.Errorf("%s missing expected failure %q:\n%s", tc.slug, tc.wantFail, out)
		}
	}
}
