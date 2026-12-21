package config

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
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
	home := homeWith(t, `books = ["`+Resolve("../../books/claude-ollama")+`"]

[aws.secrets_manager]
dev = ["app/config"]
`)
	composition := composeWith(t, load(t, home), Selection{Books: []string{"claude-ollama"}})
	if !reflect.DeepEqual(composition.Books, []string{"claude-ollama"}) {
		t.Fatalf("books = %v, want claude-ollama", composition.Books)
	}
}

func TestTheClaudeOllamaKitAllowsOnlyMessagesOnHostOllamaAndDeniesAnthropicV1(t *testing.T) {
	book, spec := claudeOllamaExampleBook(t), claudeOllamaExampleKit(t)
	network := claudeOllamaExampleCapability(t, "com.docker.sandbox/network-policy@2")
	if _, ok := network["install"]; ok {
		t.Errorf("claude-ollama kit needs no install egress: %v", network)
	}
	runtime, ok := network["runtime"].(map[string]any)
	if !ok {
		t.Fatalf("runtime = %v, want a mapping", network["runtime"])
	}
	allow, ok := runtime["allow"].([]any)
	if !ok || len(allow) != 1 {
		t.Fatalf("runtime allow = %v, want one bounded entry", runtime["allow"])
	}
	allowEntry, ok := allow[0].(map[string]any)
	if !ok {
		t.Fatalf("runtime allow entry = %v, want hosts, methods and paths", allow[0])
	}
	if !reflect.DeepEqual(allowEntry["hosts"], []any{"localhost:11434"}) {
		t.Errorf("allow hosts = %v, want only localhost:11434", allowEntry["hosts"])
	}
	if !reflect.DeepEqual(allowEntry["methods"], []any{"POST"}) {
		t.Errorf("allow methods = %v, want only POST", allowEntry["methods"])
	}
	if !reflect.DeepEqual(allowEntry["paths"], []any{"/v1/messages"}) {
		t.Errorf("allow paths = %v, want only /v1/messages", allowEntry["paths"])
	}

	deny, ok := runtime["deny"].([]any)
	if !ok || len(deny) != 1 {
		t.Fatalf("runtime deny = %v, want one bounded entry refusing Anthropic /v1/**", runtime["deny"])
	}
	denyEntry, ok := deny[0].(map[string]any)
	if !ok {
		t.Fatalf("runtime deny entry = %v, want bounded hosts, methods and paths so claude-mixin provisioning still succeeds", deny[0])
	}
	if !reflect.DeepEqual(denyEntry["hosts"], []any{"api.anthropic.com:443", "platform.claude.com:443"}) {
		t.Errorf("deny hosts = %v, want api.anthropic.com:443 and platform.claude.com:443", denyEntry["hosts"])
	}
	if !reflect.DeepEqual(denyEntry["methods"], []any{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"}) {
		t.Errorf("deny methods = %v, want GET, HEAD, POST, PUT, PATCH and DELETE", denyEntry["methods"])
	}
	if !reflect.DeepEqual(denyEntry["paths"], []any{"/v1/**"}) {
		t.Errorf("deny paths = %v, want only /v1/**", denyEntry["paths"])
	}

	for _, host := range []string{"localhost:11434", "api.anthropic.com", "platform.claude.com"} {
		if !strings.Contains(book.Description, host) || !strings.Contains(spec.Description, host) {
			t.Errorf("descriptions must name %s:\nbook: %s\nkit:  %s", host, book.Description, spec.Description)
		}
	}
	for _, overstated := range []string{"runtime access only to", "the sandbox may send only"} {
		if strings.Contains(book.Description, overstated) || strings.Contains(spec.Description, overstated) {
			t.Errorf("description overstates additive mixin policy with %q", overstated)
		}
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
	for _, model := range []string{argument.Default, "muse-local", "gemma4:e4b", "registry.example.com/team/model:1.0"} {
		if !pattern.MatchString(model) {
			t.Errorf("refused model %q", model)
		}
	}
	for _, model := range []string{"", "  llama3.2", "llama 3.2", "latest; id", "$(id)", "llama3.2\n"} {
		if pattern.MatchString(model) {
			t.Errorf("accepted invalid model %q", model)
		}
	}
	home := homeWith(t, `books = [{source = "`+Resolve("../../books/claude-ollama")+`", args = {"claude-ollama" = {model = "gemma4:e4b"}}}]`)
	composition := composeWith(t, load(t, home), Selection{Books: []string{"claude-ollama"}})
	if got := kitArgs(t, composition, "claude-ollama"); !reflect.DeepEqual(got, map[string]any{"model": "gemma4:e4b"}) {
		t.Errorf("claude-ollama kit args = %v, want model gemma4:e4b", got)
	}
}

func TestTheClaudeOllamaKitMergesHostOllamaSettingsAtStartupAfterChowningClaudeDir(t *testing.T) {
	lifecycle := claudeOllamaExampleCapability(t, "com.docker.sandbox/lifecycle@1")
	if len(lifecycle) != 2 {
		t.Fatalf("lifecycle = %v, want install and startup", lifecycle)
	}
	installSteps, ok := lifecycle["install"].([]any)
	if !ok || len(installSteps) != 1 {
		t.Fatalf("install = %v, want one root ownership step", lifecycle["install"])
	}
	installStep, ok := installSteps[0].(map[string]any)
	if !ok || installStep["user"] != "0" {
		t.Fatalf("install step = %v, want user \"0\"", installSteps[0])
	}
	installCmd, _ := installStep["command"].(string)
	if !strings.Contains(installCmd, "chown agent:agent /home/agent/.claude") || strings.Contains(installCmd, "chown -R") {
		t.Errorf("install command = %q, want non-recursive chown of /home/agent/.claude", installCmd)
	}

	startupSteps, ok := lifecycle["startup"].([]any)
	if !ok || len(startupSteps) != 1 {
		t.Fatalf("startup = %v, want one settings merge step", lifecycle["startup"])
	}
	startupStep, ok := startupSteps[0].(map[string]any)
	if !ok {
		t.Fatalf("startup step = %v, want a mapping", startupSteps[0])
	}
	if startupStep["user"] != "agent" {
		t.Errorf("startup runs as %v, want agent", startupStep["user"])
	}
	env, ok := startupStep["env"].([]any)
	if !ok || len(env) != 1 || env[0] != "STAGE_CLAUDE_OLLAMA_MODEL" {
		t.Errorf("startup env = %v, want only STAGE_CLAUDE_OLLAMA_MODEL", startupStep["env"])
	}
	runClaudeOllamaStartup(t, "gemma4:e4b", `{"themeId": 1, "permissions": {"defaultMode": "bypassPermissions"}, "env": {"KEEP_ME": "yes"}}`)
	runClaudeOllamaStartup(t, "muse-local", "")
}

func runClaudeOllamaStartup(t *testing.T, model, seed string) {
	t.Helper()
	lifecycle := claudeOllamaExampleCapability(t, "com.docker.sandbox/lifecycle@1")
	steps := lifecycle["startup"].([]any)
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
		t.Fatalf("startup for %s: %v\n%s", model, err, output)
	}
	written, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err := json.Unmarshal(written, &settings); err != nil {
		t.Fatalf("startup wrote unreadable settings: %v\n%s", err, written)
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
		permissions, _ := settings["permissions"].(map[string]any)
		if settings["themeId"] != float64(1) || permissions["defaultMode"] != "bypassPermissions" || env["KEEP_ME"] != "yes" {
			t.Errorf("startup dropped claude-mixin or existing settings: %s", written)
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

func TestComposingClaudeOllamaDeniesAnthropicV1AndGrantsNoAnthropicCredentialWhenCleared(t *testing.T) {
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
	allow, _ := runtime["allow"].([]any)
	if len(allow) != 1 {
		t.Fatalf("composed kit allow = %v, want only the host Ollama endpoint", runtime["allow"])
	}
	deny, _ := runtime["deny"].([]any)
	if len(deny) != 1 || !reflect.DeepEqual(deny[0].(map[string]any)["paths"], []any{"/v1/**"}) {
		t.Fatalf("composed kit deny = %v, want bounded /v1/** deny on Anthropic hosts", runtime["deny"])
	}
}

func TestComposingClaudeOllamaWithCodexCopilotAndAntigravityLeavesTheirInferenceAlone(t *testing.T) {
	settings := load(t, claudeOllamaHome(t, `"claude", "codex", "copilot", "agy"`))
	composition := composeWith(t, settings, Selection{Books: []string{"claude-ollama"}})
	if !reflect.DeepEqual(composition.Agents, []string{"claude", "codex", "copilot", "agy"}) {
		t.Fatalf("agents = %v", composition.Agents)
	}
	for _, service := range []string{"openai", "copilot"} {
		if _, ok := composition.Bindings[service]; !ok {
			t.Errorf("composition lost the %s binding: %v", service, composition.Bindings)
		}
	}
	if _, ok := composition.Bindings["anthropic"]; ok {
		t.Errorf("composition binds anthropic beside codex, copilot and agy: %v", composition.Bindings)
	}
	runtime := composedClaudeOllamaRuntime(t, composition)
	allow, _ := runtime["allow"].([]any)
	if len(allow) != 1 || allow[0].(map[string]any)["hosts"].([]any)[0] != "localhost:11434" {
		t.Errorf("composed kit allow = %v, want only localhost:11434", runtime["allow"])
	}
	deny, _ := runtime["deny"].([]any)
	if len(deny) != 1 || !reflect.DeepEqual(deny[0].(map[string]any)["hosts"], []any{"api.anthropic.com:443", "platform.claude.com:443"}) {
		t.Errorf("composed kit deny = %v, want only Anthropic hosts", runtime["deny"])
	}
}
