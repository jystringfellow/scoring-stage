package config

import (
	"regexp"
	"strings"
	"testing"

	"github.com/jystringfellow/scoring-stage/internal/testutil"
	"gopkg.in/yaml.v3"
)

type ollamaExampleSpec struct {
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

func ollamaExampleBook(t *testing.T) *Book {
	t.Helper()
	settings := load(t, t.TempDir())
	book, err := LoadBook(settings.Agents, Resolve("../../books/ollama"))
	if err != nil {
		t.Fatal(err)
	}
	return book
}

func ollamaExampleKit(t *testing.T) ollamaExampleSpec {
	t.Helper()
	content := testutil.ReadFile(t, "../../books/ollama/kits/ollama/ollama.yaml")
	var spec ollamaExampleSpec
	if err := yaml.Unmarshal([]byte(content), &spec); err != nil {
		t.Fatal(err)
	}
	if spec.SchemaVersion != "3" || spec.Kind != "mixin" || len(spec.Capabilities) != 2 {
		t.Fatalf("expected a v3 mixin with two capabilities: %+v", spec)
	}
	return spec
}

func ollamaExampleCapability(t *testing.T, name string) map[string]any {
	t.Helper()
	for _, capability := range ollamaExampleKit(t).Capabilities {
		if capability.Type == name {
			return capability.Config
		}
	}
	t.Fatalf("kit has no %s capability", name)
	return nil
}

func TestTheOllamaLibraryBookIsOneLocalKitWithNoSecretsOrBindings(t *testing.T) {
	book := ollamaExampleBook(t)
	if book.Name != "ollama" || book.Description == "" {
		t.Fatalf("book = %+v, want a described ollama book", book)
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
		t.Fatalf("ollama book sets secrets %v or bindings %v; it needs no credential", book.secrets, book.bindings)
	}
}

func TestTheOllamaKitAllowsOnlyTheAnthropicMessagesEndpointOnTheHost(t *testing.T) {
	network := ollamaExampleCapability(t, "com.docker.sandbox/network-policy@2")
	if _, ok := network["install"]; ok {
		t.Errorf("ollama kit needs no install egress: %v", network)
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

func TestTheOllamaKitTakesItsModelAsAnArgument(t *testing.T) {
	spec := ollamaExampleKit(t)
	if len(spec.Args) != 1 {
		t.Fatalf("args = %v, want only model", spec.Args)
	}
	argument, ok := spec.Args["model"]
	if !ok {
		t.Fatalf("args = %v, want model", spec.Args)
	}
	if argument.Default != "llama3.2" || argument.Env != "STAGE_OLLAMA_MODEL" {
		t.Fatalf("model = %+v, want default llama3.2 in STAGE_OLLAMA_MODEL", argument)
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

func TestTheOllamaKitPointsClaudeCodeAtTheHostOllamaWithoutAnthropic(t *testing.T) {
	lifecycle := ollamaExampleCapability(t, "com.docker.sandbox/lifecycle@1")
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
	if !ok || len(env) != 1 || env[0] != "STAGE_OLLAMA_MODEL" {
		t.Errorf("install env = %v, want only STAGE_OLLAMA_MODEL", step["env"])
	}
	command, _ := step["command"].(string)
	for _, required := range []string{
		"ANTHROPIC_BASE_URL",
		"http://host.docker.internal:11434",
		"ANTHROPIC_API_KEY",
		"ANTHROPIC_AUTH_TOKEN",
		"ANTHROPIC_DEFAULT_OPUS_MODEL",
		"ANTHROPIC_DEFAULT_SONNET_MODEL",
		"ANTHROPIC_DEFAULT_HAIKU_MODEL",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC",
		"STAGE_OLLAMA_MODEL",
		".claude/settings.json",
	} {
		if !strings.Contains(command, required) {
			t.Errorf("install lacks %q", required)
		}
	}
	if strings.Contains(command, "api.anthropic.com") {
		t.Errorf("install names api.anthropic.com; the kit must keep Claude Code off Anthropic")
	}
}
