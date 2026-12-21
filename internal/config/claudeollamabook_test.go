package config

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"

	"github.com/jystringfellow/scoring-stage/internal/testutil"
	"gopkg.in/yaml.v3"
)

type claudeOllamaExampleSpec struct {
	SchemaVersion string `yaml:"schemaVersion"`
	Kind          string `yaml:"kind"`
	Description   string `yaml:"description"`
	Args          map[string]struct {
		Default string `yaml:"default"`
		Pattern string `yaml:"pattern"`
		Env     string `yaml:"env"`
	} `yaml:"args"`
	Capabilities []kitCapability `yaml:"capabilities"`
}

func claudeOllamaExampleBook(t *testing.T) *Book {
	t.Helper()
	settings := load(t, t.TempDir())
	book, err := LoadBook(settings.Agents, Resolve("../../books/claude-ollama"))
	if err != nil {
		t.Fatal(err)
	}
	return book
}

func claudeOllamaExampleKit(t *testing.T) claudeOllamaExampleSpec {
	t.Helper()
	content := testutil.ReadFile(t, "../../books/claude-ollama/kits/claude-ollama/claude-ollama.yaml")
	var spec claudeOllamaExampleSpec
	if err := yaml.Unmarshal([]byte(content), &spec); err != nil {
		t.Fatal(err)
	}
	if spec.SchemaVersion != "3" || spec.Kind != "mixin" || len(spec.Capabilities) != 2 {
		t.Fatalf("expected a v3 mixin with two capabilities: %+v", spec)
	}
	return spec
}

func claudeOllamaExampleCapability(t *testing.T, name string) map[string]any {
	t.Helper()
	for _, capability := range claudeOllamaExampleKit(t).Capabilities {
		if capability.Type == name {
			return capability.Config
		}
	}
	t.Fatalf("kit has no %s capability", name)
	return nil
}

func TestTheClaudeOllamaLibraryBookIsOneLocalKitWithNoSecretsOrBindings(t *testing.T) {
	book := claudeOllamaExampleBook(t)
	if book.Name != "claude-ollama" || book.Description == "" {
		t.Fatalf("book = %+v, want a described claude-ollama book", book)
	}
	if len(book.kits) != 1 {
		t.Fatalf("book kits = %v, want one kit", book.kits)
	}
	kit, err := parseKit(book.kits[0], book.Path, "library book")
	if err != nil {
		t.Fatal(err)
	}
	if !kit.IsLocal() {
		t.Fatalf("kit is not local: %v", kit)
	}
	if len(book.secrets) != 0 || len(book.bindings) != 0 {
		t.Fatalf("claude-ollama book sets secrets %v or bindings %v; it needs no credential", book.secrets, book.bindings)
	}
}

func TestTheClaudeOllamaKitAllowsOnlyTheAnthropicMessagesEndpointOnTheHost(t *testing.T) {
	network := claudeOllamaExampleCapability(t, "com.docker.sandbox/network-policy@2")
	if _, ok := network["install"]; ok {
		t.Errorf("claude-ollama kit needs no install egress: %v", network)
	}
	if _, ok := network["runtime"].(map[string]any)["deny"]; ok {
		t.Errorf("claude-ollama kit must not deny Anthropic hosts: a deny blocks the claude mixin's own provisioning (VERIFICATION.md, 2026-12-21)")
	}
	runtime, ok := network["runtime"].(map[string]any)
	if !ok {
		t.Fatalf("runtime = %v, want a mapping", network["runtime"])
	}
	allow, ok := runtime["allow"].([]any)
	if !ok || len(allow) != 1 {
		t.Fatalf("runtime allow = %v, want one bounded entry", runtime["allow"])
	}
	entry, ok := allow[0].(map[string]any)
	if !ok {
		t.Fatalf("runtime allow entry = %v, want hosts, methods and paths", allow[0])
	}
	if got := entry["hosts"]; len(got.([]any)) != 1 || got.([]any)[0] != "localhost:11434" {
		t.Errorf("hosts = %v, want only localhost:11434", got)
	}
	if got := entry["methods"]; len(got.([]any)) != 1 || got.([]any)[0] != "POST" {
		t.Errorf("methods = %v, want only POST", got)
	}
	if got := entry["paths"]; len(got.([]any)) != 1 || got.([]any)[0] != "/v1/messages" {
		t.Errorf("paths = %v, want only /v1/messages", got)
	}
}

func TestTheClaudeOllamaKitTakesItsModelAsAnArgument(t *testing.T) {
	spec := claudeOllamaExampleKit(t)
	if len(spec.Args) != 1 {
		t.Fatalf("args = %v, want only model", spec.Args)
	}
	argument, ok := spec.Args["model"]
	if !ok {
		t.Fatalf("args = %v, want model", spec.Args)
	}
	if argument.Default != "llama3.2" || argument.Env != "STAGE_CLAUDE_OLLAMA_MODEL" {
		t.Fatalf("model = %+v, want default llama3.2 in STAGE_CLAUDE_OLLAMA_MODEL", argument)
	}
	pattern, err := regexp.Compile(argument.Pattern)
	if err != nil {
		t.Fatal(err)
	}
	for _, model := range []string{argument.Default, "muse-local", "qwen2.5-coder:32b", "registry.example.com/team/model:1.0"} {
		if !pattern.MatchString(model) {
			t.Errorf("refused model %q", model)
		}
	}
	for _, model := range []string{"", "  llama3.2", "llama 3.2", "latest; id", "$(id)", "llama3.2\n"} {
		if pattern.MatchString(model) {
			t.Errorf("accepted invalid model %q", model)
		}
	}
}

func TestTheClaudeOllamaKitPointsClaudeCodeAtTheHostOllamaWithoutAnthropic(t *testing.T) {
	lifecycle := claudeOllamaExampleCapability(t, "com.docker.sandbox/lifecycle@1")
	if len(lifecycle) != 1 {
		t.Fatalf("lifecycle = %v, want only install", lifecycle)
	}
	steps, ok := lifecycle["install"].([]any)
	if !ok || len(steps) != 1 {
		t.Fatalf("install = %v, want one step", lifecycle["install"])
	}
	step, ok := steps[0].(map[string]any)
	if !ok {
		t.Fatalf("install step = %v, want a mapping", steps[0])
	}
	if step["user"] != "agent" {
		t.Errorf("install runs as %v, want agent", step["user"])
	}
	env, ok := step["env"].([]any)
	if !ok || len(env) != 1 || env[0] != "STAGE_CLAUDE_OLLAMA_MODEL" {
		t.Errorf("install env = %v, want only STAGE_CLAUDE_OLLAMA_MODEL", step["env"])
	}
	runClaudeOllamaInstall(t, "qwen-local", `{"theme": "dark", "env": {"KEEP_ME": "yes"}}`)
	runClaudeOllamaInstall(t, "muse-local", "")
}

// runClaudeOllamaInstall runs the kit's install hook against a temporary HOME
// seeded with settings, and asserts the settings it writes.
func runClaudeOllamaInstall(t *testing.T, model, seed string) {
	t.Helper()
	lifecycle := claudeOllamaExampleCapability(t, "com.docker.sandbox/lifecycle@1")
	steps := lifecycle["install"].([]any)
	command, _ := steps[0].(map[string]any)["command"].(string)
	home := t.TempDir()
	if seed != "" {
		claudeDir := filepath.Join(home, ".claude")
		if err := os.MkdirAll(claudeDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(seed), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := exec.Command("sh", "-c", command)
	run.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "STAGE_CLAUDE_OLLAMA_MODEL=" + model}
	if output, err := run.CombinedOutput(); err != nil {
		t.Fatalf("install for %s: %v\n%s", model, err, output)
	}
	written, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err := json.Unmarshal(written, &settings); err != nil {
		t.Fatalf("install wrote unreadable settings: %v\n%s", err, written)
	}
	if settings["model"] != model {
		t.Errorf("model = %v, want %s", settings["model"], model)
	}
	env, _ := settings["env"].(map[string]any)
	for key, want := range map[string]string{
		"ANTHROPIC_BASE_URL":                       "http://host.docker.internal:11434",
		"ANTHROPIC_API_KEY":                        "ollama",
		"ANTHROPIC_AUTH_TOKEN":                     "ollama",
		"ANTHROPIC_DEFAULT_OPUS_MODEL":             model,
		"ANTHROPIC_DEFAULT_SONNET_MODEL":           model,
		"ANTHROPIC_DEFAULT_HAIKU_MODEL":            model,
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
	} {
		if env[key] != want {
			t.Errorf("env %s = %v, want %s", key, env[key], want)
		}
	}
	if seed != "" {
		if settings["theme"] != "dark" || env["KEEP_ME"] != "yes" {
			t.Errorf("install dropped existing settings: %s", written)
		}
	}
}

func claudeOllamaHome(t *testing.T, agents string) string {
	t.Helper()
	return homeWith(t, `agents = [`+agents+`]
books = ["`+Resolve("../../books/claude-ollama")+`"]

[agent.claude]
kit = "docker.io/sbx/claude-mixin:2.1.319"
bindings = {}
`)
}

// composedClaudeOllamaRuntime returns the network-policy runtime of the
// claude-ollama kit as composed into the sandbox.
func composedClaudeOllamaRuntime(t *testing.T, composition *Composition) map[string]any {
	t.Helper()
	for _, kit := range composition.Kits {
		if filepath.Base(kit.Source) != "claude-ollama" {
			continue
		}
		documents, err := loadKit(kit.Source)
		if err != nil {
			t.Fatal(err)
		}
		for _, document := range documents {
			for _, capability := range document.spec.Capabilities {
				if capabilityName(capability.Type) == "network-policy" {
					runtime, _ := capability.Config["runtime"].(map[string]any)
					return runtime
				}
			}
		}
	}
	t.Fatalf("composition has no claude-ollama kit: %v", sources(composition.Kits))
	return nil
}

func TestComposingClaudeOllamaWithClearedClaudeBindingsGrantsNoAnthropicCredential(t *testing.T) {
	settings := load(t, claudeOllamaHome(t, `"claude"`))
	composition := composeWith(t, settings, Selection{Books: []string{"claude-ollama"}})
	if !reflect.DeepEqual(composition.Books, []string{"claude-ollama"}) {
		t.Fatalf("books = %v, want claude-ollama", composition.Books)
	}
	if _, ok := composition.Bindings["anthropic"]; ok {
		t.Errorf("composition binds anthropic: %v", composition.Bindings)
	}
	if _, ok := composition.Secrets["anthropic"]; ok {
		t.Errorf("composition sets an anthropic secret: %v", composition.Secrets)
	}
	runtime := composedClaudeOllamaRuntime(t, composition)
	if _, ok := runtime["deny"]; ok {
		t.Errorf("composed kit denies hosts: %v; a deny blocks the claude mixin's provisioning", runtime["deny"])
	}
	allow, _ := runtime["allow"].([]any)
	if len(allow) != 1 {
		t.Fatalf("composed kit allow = %v, want only the host Ollama endpoint", runtime["allow"])
	}
}

func TestComposingClaudeOllamaWithCodexAndAntigravityLeavesTheirInferenceAlone(t *testing.T) {
	settings := load(t, claudeOllamaHome(t, `"claude", "codex", "agy"`))
	composition := composeWith(t, settings, Selection{Books: []string{"claude-ollama"}})
	if !reflect.DeepEqual(composition.Agents, []string{"claude", "codex", "agy"}) {
		t.Fatalf("agents = %v", composition.Agents)
	}
	if _, ok := composition.Bindings["openai"]; !ok {
		t.Errorf("composition lost the codex openai binding: %v", composition.Bindings)
	}
	if _, ok := composition.Bindings["anthropic"]; ok {
		t.Errorf("composition binds anthropic beside codex and agy: %v", composition.Bindings)
	}
	// The kit adds only the Ollama allow; it grants and refuses nothing of
	// codex's or agy's, so their kits keep their own inference endpoints.
	runtime := composedClaudeOllamaRuntime(t, composition)
	allow, _ := runtime["allow"].([]any)
	if len(allow) != 1 || allow[0].(map[string]any)["hosts"].([]any)[0] != "localhost:11434" {
		t.Errorf("composed kit allow = %v, want only localhost:11434", runtime["allow"])
	}
}
