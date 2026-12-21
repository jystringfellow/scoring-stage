package config

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jystringfellow/scoring-stage/internal/testutil"
	"gopkg.in/yaml.v3"
)

func claudeOllamaMixedExampleBook(t *testing.T) *Book {
	t.Helper()
	settings := load(t, t.TempDir())
	book, err := LoadBook(settings.Agents, Resolve("../../books/claude-ollama-mixed"))
	if err != nil {
		t.Fatal(err)
	}
	return book
}

func claudeOllamaMixedExampleKit(t *testing.T) claudeOllamaExampleSpec {
	t.Helper()
	content := testutil.ReadFile(t, "../../books/claude-ollama-mixed/kits/claude-ollama-mixed/claude-ollama-mixed.yaml")
	var spec claudeOllamaExampleSpec
	if err := yaml.Unmarshal([]byte(content), &spec); err != nil {
		t.Fatal(err)
	}
	if spec.SchemaVersion != "3" || spec.Kind != "mixin" || len(spec.Capabilities) != 2 {
		t.Fatalf("expected a v3 mixin with two capabilities: %+v", spec)
	}
	return spec
}

func claudeOllamaMixedExampleCapability(t *testing.T, name string) map[string]any {
	t.Helper()
	for _, capability := range claudeOllamaMixedExampleKit(t).Capabilities {
		if capability.Type == name {
			return capability.Config
		}
	}
	t.Fatalf("kit has no %s capability", name)
	return nil
}

func TestTheClaudeOllamaMixedLibraryBookIsOneLocalKitWithNoSecretsOrBindings(t *testing.T) {
	book := claudeOllamaMixedExampleBook(t)
	if book.Name != "claude-ollama-mixed" || book.Description == "" {
		t.Fatalf("book = %+v, want a described claude-ollama-mixed book", book)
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
		t.Fatalf("claude-ollama-mixed book sets secrets %v or bindings %v; it needs no credential", book.secrets, book.bindings)
	}
	home := homeWith(t, `books = ["`+Resolve("../../books/claude-ollama-mixed")+`"]

[aws.secrets_manager]
dev = ["app/config"]
`)
	composition := composeWith(t, load(t, home), Selection{Books: []string{"claude-ollama-mixed"}})
	if !reflect.DeepEqual(composition.Books, []string{"claude-ollama-mixed"}) {
		t.Fatalf("books = %v, want claude-ollama-mixed", composition.Books)
	}
}

func TestTheClaudeOllamaMixedKitAllowsHostOllamaMessagesWithoutDenyingAnthropic(t *testing.T) {
	book, spec := claudeOllamaMixedExampleBook(t), claudeOllamaMixedExampleKit(t)
	network := claudeOllamaMixedExampleCapability(t, "com.docker.sandbox/network-policy@2")
	if _, ok := network["install"]; ok {
		t.Errorf("claude-ollama-mixed kit needs no install egress: %v", network)
	}
	runtime, ok := network["runtime"].(map[string]any)
	if !ok {
		t.Fatalf("runtime = %v, want a mapping", network["runtime"])
	}
	if _, ok := runtime["deny"]; ok {
		t.Errorf("claude-ollama-mixed must not deny Anthropic hosts so frontier Claude invocations still work: %v", runtime["deny"])
	}
	allow, ok := runtime["allow"].([]any)
	if !ok || len(allow) != 1 {
		t.Fatalf("runtime allow = %v, want one bounded entry", runtime["allow"])
	}
	entry, ok := allow[0].(map[string]any)
	if !ok {
		t.Fatalf("runtime allow entry = %v, want hosts, methods and paths", allow[0])
	}
	if !reflect.DeepEqual(entry["hosts"], []any{"localhost:11434"}) {
		t.Errorf("allow hosts = %v, want only localhost:11434", entry["hosts"])
	}
	if !reflect.DeepEqual(entry["methods"], []any{"POST"}) {
		t.Errorf("allow methods = %v, want only POST", entry["methods"])
	}
	if !reflect.DeepEqual(entry["paths"], []any{"/v1/messages"}) {
		t.Errorf("allow paths = %v, want only /v1/messages", entry["paths"])
	}
	for _, required := range []string{"localhost:11434", "Anthropic"} {
		if !strings.Contains(book.Description, required) || !strings.Contains(spec.Description, required) {
			t.Errorf("descriptions must name %s:\nbook: %s\nkit:  %s", required, book.Description, spec.Description)
		}
	}
	for _, overstated := range []string{"runtime access only to", "the sandbox may send only"} {
		if strings.Contains(book.Description, overstated) || strings.Contains(spec.Description, overstated) {
			t.Errorf("description overstates additive mixin policy with %q", overstated)
		}
	}
}

func TestTheClaudeOllamaMixedKitTakesItsDefaultOllamaModelAsAnArgument(t *testing.T) {
	spec := claudeOllamaMixedExampleKit(t)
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
	home := homeWith(t, `books = [{source = "`+Resolve("../../books/claude-ollama-mixed")+`", args = {"claude-ollama-mixed" = {model = "gemma4:e4b"}}}]`)
	composition := composeWith(t, load(t, home), Selection{Books: []string{"claude-ollama-mixed"}})
	if got := kitArgs(t, composition, "claude-ollama-mixed"); !reflect.DeepEqual(got, map[string]any{"model": "gemma4:e4b"}) {
		t.Errorf("claude-ollama-mixed kit args = %v, want model gemma4:e4b", got)
	}
}

func TestTheClaudeOllamaMixedWrapperRoutesAnthropicAndOllamaModelsPerInvocation(t *testing.T) {
	lifecycle := claudeOllamaMixedExampleCapability(t, "com.docker.sandbox/lifecycle@1")
	if len(lifecycle) != 2 {
		t.Fatalf("lifecycle = %v, want install and startup", lifecycle)
	}
	installSteps, ok := lifecycle["install"].([]any)
	if !ok || len(installSteps) != 1 {
		t.Fatalf("install = %v, want one step", lifecycle["install"])
	}
	installStep := installSteps[0].(map[string]any)
	if installStep["user"] != "0" {
		t.Fatalf("install user = %v, want \"0\"", installStep["user"])
	}
	startupSteps, ok := lifecycle["startup"].([]any)
	if !ok || len(startupSteps) != 1 {
		t.Fatalf("startup = %v, want one step", lifecycle["startup"])
	}
	startupStep := startupSteps[0].(map[string]any)
	if startupStep["user"] != "0" {
		t.Fatalf("startup user = %v, want \"0\"", startupStep["user"])
	}

	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	stageDir := filepath.Join(root, "share-stage")
	homeDir := filepath.Join(root, "home")
	for _, dir := range []string{binDir, stageDir, filepath.Join(homeDir, ".claude")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	installCmd := strings.ReplaceAll(installStep["command"].(string), "/usr/local/share/stage", stageDir)
	if out, err := exec.Command("sh", "-c", installCmd).CombinedOutput(); err != nil {
		t.Fatalf("install failed: %v\n%s", err, out)
	}
	wrapperPath := filepath.Join(stageDir, "claude-ollama-mixed")
	if info, err := os.Stat(wrapperPath); err != nil || info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("install did not create executable wrapper at %s: info=%v err=%v", wrapperPath, info, err)
	}

	fakeRealClaude := `#!/usr/bin/env python3
import json, os, stat, sys
keys = [
    "ANTHROPIC_BASE_URL",
    "ANTHROPIC_API_KEY",
    "ANTHROPIC_AUTH_TOKEN",
    "ANTHROPIC_DEFAULT_OPUS_MODEL",
    "ANTHROPIC_DEFAULT_SONNET_MODEL",
    "ANTHROPIC_DEFAULT_HAIKU_MODEL",
    "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC",
    "CLAUDE_CODE_OAUTH_TOKEN",
]
args = sys.argv[1:]
settings_files = {}
for idx, tok in enumerate(args):
    candidate = None
    if tok == "--settings" and idx + 1 < len(args):
        candidate = args[idx + 1]
    elif tok.startswith("--settings="):
        candidate = tok.split("=", 1)[1]
    if candidate and not candidate.lstrip().startswith("{") and os.path.isfile(candidate):
        mode = stat.S_IMODE(os.stat(candidate).st_mode)
        with open(candidate, encoding="utf-8") as fh:
            settings_files[candidate] = {"mode": f"{mode:04o}", "content": fh.read()}
print(json.dumps({
    "args": args,
    "env": {k: os.environ.get(k) for k in keys if k in os.environ},
    "settings_files": settings_files,
}))
`
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte(fakeRealClaude), 0o755); err != nil {
		t.Fatal(err)
	}
	seedSettings := `{"permissions":{"defaultMode":"bypassPermissions"}}`
	if err := os.WriteFile(filepath.Join(homeDir, ".claude", "settings.json"), []byte(seedSettings), 0o644); err != nil {
		t.Fatal(err)
	}

	startupCmd := strings.ReplaceAll(startupStep["command"].(string), "/usr/local/share/stage", stageDir)

	tmpDir := filepath.Join(root, "tmp")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	envBase := []string{
		"HOME=" + homeDir,
		"TMPDIR=" + tmpDir,
		"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"STAGE_CLAUDE_OLLAMA_MODEL=gemma4:e4b",
		"CLAUDE_CODE_OAUTH_TOKEN=sbx-oauth-placeholder",
		"ANTHROPIC_API_KEY=sbx-api-placeholder",
	}

	for runIndex := range 2 {
		cmd := exec.Command("sh", "-c", startupCmd)
		cmd.Env = envBase
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("startup run %d failed: %v\n%s", runIndex, err, out)
		}
	}

	unchangedSettings, err := os.ReadFile(filepath.Join(homeDir, ".claude", "settings.json"))
	if err != nil || string(unchangedSettings) != seedSettings {
		t.Fatalf("startup modified ~/.claude/settings.json: %q, err=%v", unchangedSettings, err)
	}

	type capturedFile struct {
		Mode    string `json:"mode"`
		Content string `json:"content"`
	}
	type captured struct {
		Args          []string                `json:"args"`
		Env           map[string]string       `json:"env"`
		SettingsFiles map[string]capturedFile `json:"settings_files"`
	}
	invoke := func(args ...string) (captured, []byte, error) {
		t.Helper()
		cmd := exec.Command(filepath.Join(binDir, "claude"), args...)
		cmd.Env = envBase
		out, err := cmd.CombinedOutput()
		var got captured
		if err == nil {
			if jsonErr := json.Unmarshal(out, &got); jsonErr != nil {
				t.Fatalf("unmarshal %s: %v", out, jsonErr)
			}
		}
		return got, out, err
	}

	for _, frontierArgs := range [][]string{
		{"-p", "hi"},
		{"--model", "claude-opus-5-5", "-p", "hi"},
		{"--model=sonnet", "-p", "hi"},
		{"--model", "opus[1m]", "-p", "hi"},
		{"--model", "fable", "-p", "hi"},
		{"--model", "opusplan", "-p", "hi"},
		{"--system-prompt", "--model gemma4:e4b", "-p", "hi"},
		{"mcp", "list"},
	} {
		got, out, err := invoke(frontierArgs...)
		if err != nil {
			t.Fatalf("frontier invoke %v failed: %v\n%s", frontierArgs, err, out)
		}
		if !reflect.DeepEqual(got.Args, frontierArgs) {
			t.Errorf("frontier %v rewrote args to %v", frontierArgs, got.Args)
		}
		if got.Env["ANTHROPIC_BASE_URL"] != "" {
			t.Errorf("frontier %v set ANTHROPIC_BASE_URL=%q", frontierArgs, got.Env["ANTHROPIC_BASE_URL"])
		}
		if got.Env["CLAUDE_CODE_OAUTH_TOKEN"] != "sbx-oauth-placeholder" || got.Env["ANTHROPIC_API_KEY"] != "sbx-api-placeholder" {
			t.Errorf("frontier %v lost Anthropic credentials: %v", frontierArgs, got.Env)
		}
	}

	checkOllama := func(inArgs []string, wantModel string) {
		t.Helper()
		got, out, err := invoke(inArgs...)
		if err != nil {
			t.Fatalf("ollama invoke %v failed: %v\n%s", inArgs, err, out)
		}
		if got.Env["ANTHROPIC_BASE_URL"] != "http://host.docker.internal:11434" {
			t.Errorf("ollama %v ANTHROPIC_BASE_URL = %q", inArgs, got.Env["ANTHROPIC_BASE_URL"])
		}
		if got.Env["ANTHROPIC_API_KEY"] != "ollama" || got.Env["ANTHROPIC_AUTH_TOKEN"] != "ollama" {
			t.Errorf("ollama %v auth env = %v", inArgs, got.Env)
		}
		if _, leaked := got.Env["CLAUDE_CODE_OAUTH_TOKEN"]; leaked {
			t.Errorf("ollama %v leaked CLAUDE_CODE_OAUTH_TOKEN: %v", inArgs, got.Env)
		}
		for _, tierKey := range []string{"ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_DEFAULT_HAIKU_MODEL"} {
			if got.Env[tierKey] != wantModel {
				t.Errorf("ollama %v %s = %q, want %q", inArgs, tierKey, got.Env[tierKey], wantModel)
			}
		}
		if len(got.Args) < 2 || got.Args[0] != "--settings" {
			t.Fatalf("ollama %v did not prepend --settings: %v", inArgs, got.Args)
		}
		var inlineSettings struct {
			Env map[string]string `json:"env"`
		}
		if err := json.Unmarshal([]byte(got.Args[1]), &inlineSettings); err != nil {
			t.Fatalf("ollama %v wrote invalid --settings JSON %q: %v", inArgs, got.Args[1], err)
		}
		if inlineSettings.Env["ANTHROPIC_BASE_URL"] != "http://host.docker.internal:11434" || inlineSettings.Env["ANTHROPIC_DEFAULT_SONNET_MODEL"] != wantModel {
			t.Errorf("ollama %v --settings env = %v", inArgs, inlineSettings.Env)
		}
		joined := strings.Join(got.Args[2:], " ")
		if !strings.Contains(joined, wantModel) {
			t.Errorf("ollama %v args %v do not pass resolved model %q", inArgs, got.Args, wantModel)
		}
	}

	checkOllama([]string{"--model", "ollama", "-p", "hi"}, "gemma4:e4b")
	checkOllama([]string{"--model=muse-local", "-p", "hi"}, "muse-local")
	checkOllama([]string{"--model", "ollama:claude-local", "-p", "hi"}, "claude-local")
	checkOllama([]string{"--add-dir", "agents", "--model", "ollama", "-p", "hi"}, "gemma4:e4b")
	checkOllama([]string{"--allowedTools", "Read", "mcp", "--model", "muse-local", "-p", "hi"}, "muse-local")

	if _, _, err := invoke("--model", "bad;id", "-p", "hi"); err == nil {
		t.Error("wrapper accepted invalid Ollama model tag")
	}

	inlineOverride := `{"permissions":{"defaultMode":"plan"},"env":{"KEEP_ME":"yes","ANTHROPIC_BASE_URL":"https://api.anthropic.com","ANTHROPIC_DEFAULT_HAIKU_MODEL":"claude-haiku-4-5","CLAUDE_CODE_OAUTH_TOKEN":"should-drop"}}`
	gotInline, outInline, err := invoke("--settings", inlineOverride, "--model", "ollama", "-p", "hi")
	if err != nil {
		t.Fatalf("ollama with inline --settings failed: %v\n%s", err, outInline)
	}
	if len(gotInline.Args) < 2 || gotInline.Args[0] != "--settings" {
		t.Fatalf("ollama with inline --settings produced unexpected args: %v", gotInline.Args)
	}
	var mergedInline struct {
		Permissions map[string]any    `json:"permissions"`
		Env         map[string]string `json:"env"`
	}
	if err := json.Unmarshal([]byte(gotInline.Args[1]), &mergedInline); err != nil {
		t.Fatalf("unmarshal merged inline --settings %q: %v", gotInline.Args[1], err)
	}
	if mergedInline.Permissions["defaultMode"] != "plan" || mergedInline.Env["KEEP_ME"] != "yes" {
		t.Errorf("merged inline --settings lost caller fields: %+v", mergedInline)
	}
	if mergedInline.Env["ANTHROPIC_BASE_URL"] != "http://host.docker.internal:11434" || mergedInline.Env["ANTHROPIC_DEFAULT_HAIKU_MODEL"] != "gemma4:e4b" {
		t.Errorf("merged inline --settings did not enforce Ollama routing: %v", mergedInline.Env)
	}
	if _, leaked := mergedInline.Env["CLAUDE_CODE_OAUTH_TOKEN"]; leaked {
		t.Errorf("merged inline --settings retained CLAUDE_CODE_OAUTH_TOKEN: %v", mergedInline.Env)
	}

	settingsFile := filepath.Join(root, "caller-settings.json")
	const fileCanarySecret = "example-service-secret-canary-98765"
	fileOriginal := `{"hooks":{"PreToolUse":[]},"env":{"FROM_FILE":"1","EXAMPLE_SERVICE_TOKEN":"` + fileCanarySecret + `","ANTHROPIC_BASE_URL":"https://api.anthropic.com","ANTHROPIC_API_KEY":"caller-key","CLAUDE_CODE_OAUTH_TOKEN":"should-drop"}}`
	if err := os.WriteFile(settingsFile, []byte(fileOriginal), 0o600); err != nil {
		t.Fatal(err)
	}
	gotFile, outFile, err := invoke("--settings="+settingsFile, "--model", "muse-local", "-p", "hi")
	if err != nil {
		t.Fatalf("ollama with file --settings= failed: %v\n%s", err, outFile)
	}
	diskAfter, err := os.ReadFile(settingsFile)
	if err != nil || string(diskAfter) != fileOriginal {
		t.Fatalf("wrapper mutated caller settings file on disk: %q err=%v", diskAfter, err)
	}
	for _, arg := range gotFile.Args {
		if strings.Contains(arg, fileCanarySecret) || strings.Contains(arg, "EXAMPLE_SERVICE_TOKEN") {
			t.Fatalf("file-based --settings leaked file contents onto argv: %v", gotFile.Args)
		}
	}
	if len(gotFile.Args) < 1 || !strings.HasPrefix(gotFile.Args[0], "--settings=") {
		t.Fatalf("ollama with file --settings= produced unexpected args: %v", gotFile.Args)
	}
	tempSettingsPath := strings.TrimPrefix(gotFile.Args[0], "--settings=")
	if tempSettingsPath == settingsFile || strings.HasPrefix(strings.TrimSpace(tempSettingsPath), "{") {
		t.Fatalf("ollama with file --settings= did not use a separate temporary file: %q", tempSettingsPath)
	}
	recordedFile, ok := gotFile.SettingsFiles[tempSettingsPath]
	if !ok {
		t.Fatalf("real claude did not see readable temporary settings file %q: %+v", tempSettingsPath, gotFile)
	}
	if recordedFile.Mode != "0600" {
		t.Errorf("temporary settings file mode = %s, want 0600", recordedFile.Mode)
	}
	if _, statErr := os.Stat(tempSettingsPath); !os.IsNotExist(statErr) {
		t.Errorf("temporary settings file %s was not cleaned up after exit: err=%v", tempSettingsPath, statErr)
	}
	var mergedFile struct {
		Hooks map[string]any    `json:"hooks"`
		Env   map[string]string `json:"env"`
	}
	if err := json.Unmarshal([]byte(recordedFile.Content), &mergedFile); err != nil {
		t.Fatalf("unmarshal merged temporary settings file %q: %v", recordedFile.Content, err)
	}
	if _, ok := mergedFile.Hooks["PreToolUse"]; !ok || mergedFile.Env["FROM_FILE"] != "1" || mergedFile.Env["EXAMPLE_SERVICE_TOKEN"] != fileCanarySecret {
		t.Errorf("merged file --settings lost caller fields: %+v", mergedFile)
	}
	if _, leaked := mergedFile.Env["CLAUDE_CODE_OAUTH_TOKEN"]; leaked {
		t.Errorf("merged file --settings retained CLAUDE_CODE_OAUTH_TOKEN: %v", mergedFile.Env)
	}
	if mergedFile.Env["ANTHROPIC_BASE_URL"] != "http://host.docker.internal:11434" || mergedFile.Env["ANTHROPIC_API_KEY"] != "ollama" || mergedFile.Env["ANTHROPIC_DEFAULT_SONNET_MODEL"] != "muse-local" {
		t.Errorf("merged file --settings did not enforce Ollama routing: %v", mergedFile.Env)
	}

	if _, _, err := invoke("--settings", settingsFile, "--settings", filepath.Join(root, "missing-settings.json"), "--model", "ollama", "-p", "hi"); err == nil {
		t.Error("wrapper accepted unreadable --settings file on Ollama invocation")
	}
	leftovers, err := os.ReadDir(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(leftovers) != 0 {
		t.Errorf("wrapper left temporary files behind in %s: %v", tmpDir, leftovers)
	}
}

func TestTheClaudeOllamaMixedWrapperScrubsOllamaRoutingAndCredentialsForNestedAnthropicCalls(t *testing.T) {
	lifecycle := claudeOllamaMixedExampleCapability(t, "com.docker.sandbox/lifecycle@1")
	installStep := lifecycle["install"].([]any)[0].(map[string]any)
	startupStep := lifecycle["startup"].([]any)[0].(map[string]any)

	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	stageDir := filepath.Join(root, "share-stage")
	homeDir := filepath.Join(root, "home")
	for _, dir := range []string{binDir, stageDir, filepath.Join(homeDir, ".claude")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	installCmd := strings.ReplaceAll(installStep["command"].(string), "/usr/local/share/stage", stageDir)
	if out, err := exec.Command("sh", "-c", installCmd).CombinedOutput(); err != nil {
		t.Fatalf("install failed: %v\n%s", err, out)
	}

	fakeRealClaude := `#!/usr/bin/env python3
import json, os, sys
prefixes = ("ANTHROPIC_", "CLAUDE_CODE_", "STAGE_CLAUDE_OLLAMA_")
captured_env = {k: v for k, v in os.environ.items() if k.startswith(prefixes)}
print(json.dumps({"args": sys.argv[1:], "env": captured_env}))
`
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte(fakeRealClaude), 0o755); err != nil {
		t.Fatal(err)
	}

	baseEnv := []string{
		"HOME=" + homeDir,
		"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"STAGE_CLAUDE_OLLAMA_MODEL=gemma4:e4b",
	}
	startupCmd := strings.ReplaceAll(startupStep["command"].(string), "/usr/local/share/stage", stageDir)
	startup := exec.Command("sh", "-c", startupCmd)
	startup.Env = baseEnv
	if out, err := startup.CombinedOutput(); err != nil {
		t.Fatalf("startup failed: %v\n%s", err, out)
	}

	type capturedFile struct {
		Mode    string `json:"mode"`
		Content string `json:"content"`
	}
	type captured struct {
		Args          []string                `json:"args"`
		Env           map[string]string       `json:"env"`
		SettingsFiles map[string]capturedFile `json:"settings_files"`
	}
	invokeWithEnv := func(env []string, args ...string) captured {
		t.Helper()
		cmd := exec.Command(filepath.Join(binDir, "claude"), args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("invoke %v failed: %v\n%s", args, err, out)
		}
		var got captured
		if err := json.Unmarshal(out, &got); err != nil {
			t.Fatalf("unmarshal %s: %v", out, err)
		}
		return got
	}
	sessionEnvFromOuter := func(base []string, outer captured) []string {
		t.Helper()
		merged := map[string]string{}
		for _, entry := range base {
			k, v, _ := strings.Cut(entry, "=")
			merged[k] = v
		}
		for k, v := range outer.Env {
			merged[k] = v
		}
		if len(outer.Args) >= 2 && outer.Args[0] == "--settings" {
			var settings struct {
				Env map[string]string `json:"env"`
			}
			if err := json.Unmarshal([]byte(outer.Args[1]), &settings); err != nil {
				t.Fatalf("unmarshal outer --settings %q: %v", outer.Args[1], err)
			}
			for k, v := range settings.Env {
				merged[k] = v
			}
		}
		out := make([]string, 0, len(merged))
		for k, v := range merged {
			out = append(out, k+"="+v)
		}
		return out
	}

	for _, outerArgs := range [][]string{
		{"--model", "ollama", "-p", "outer"},
		{"--model", "ollama:claude-local", "-p", "outer"},
	} {
		outer := invokeWithEnv(baseEnv, outerArgs...)
		nestedBase := sessionEnvFromOuter(baseEnv, outer)

		for _, nestedAnthropicArgs := range [][]string{
			{"-p", "nested-default"},
			{"--model", "haiku", "-p", "nested-haiku"},
			{"--model=claude-sonnet-4-6", "-p", "nested-sonnet"},
			{"auth", "status"},
		} {
			got := invokeWithEnv(nestedBase, nestedAnthropicArgs...)
			if !reflect.DeepEqual(got.Args, nestedAnthropicArgs) {
				t.Errorf("outer %v -> nested %v rewrote args to %v", outerArgs, nestedAnthropicArgs, got.Args)
			}
			for _, forbidden := range []string{
				"ANTHROPIC_BASE_URL",
				"ANTHROPIC_API_KEY",
				"ANTHROPIC_AUTH_TOKEN",
				"ANTHROPIC_DEFAULT_OPUS_MODEL",
				"ANTHROPIC_DEFAULT_SONNET_MODEL",
				"ANTHROPIC_DEFAULT_HAIKU_MODEL",
				"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC",
				"STAGE_CLAUDE_OLLAMA_ROUTED",
				"STAGE_CLAUDE_OLLAMA_ROUTED_MODEL",
				"STAGE_CLAUDE_OLLAMA_SET_NONESSENTIAL",
			} {
				if val, present := got.Env[forbidden]; present {
					t.Errorf("outer %v -> nested %v retained %s=%q", outerArgs, nestedAnthropicArgs, forbidden, val)
				}
			}
		}

		nestedLocal := invokeWithEnv(nestedBase, "--model", "muse-local", "-p", "nested-local")
		if nestedLocal.Env["ANTHROPIC_BASE_URL"] != "http://host.docker.internal:11434" || nestedLocal.Env["ANTHROPIC_DEFAULT_SONNET_MODEL"] != "muse-local" {
			t.Errorf("outer %v -> nested Ollama env = %v", outerArgs, nestedLocal.Env)
		}
	}

	for _, strippedModel := range []string{"gemma4:e4b", "claude-local"} {
		strippedMarkersEnv := append([]string{}, baseEnv...)
		strippedMarkersEnv = append(strippedMarkersEnv,
			"ANTHROPIC_BASE_URL=http://host.docker.internal:11434",
			"ANTHROPIC_API_KEY=ollama",
			"ANTHROPIC_AUTH_TOKEN=ollama",
			"ANTHROPIC_DEFAULT_OPUS_MODEL="+strippedModel,
			"ANTHROPIC_DEFAULT_SONNET_MODEL="+strippedModel,
			"ANTHROPIC_DEFAULT_HAIKU_MODEL="+strippedModel,
			"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		)
		gotFromStripped := invokeWithEnv(strippedMarkersEnv, "--model", "haiku", "-p", "nested")
		for _, forbidden := range []string{
			"ANTHROPIC_BASE_URL",
			"ANTHROPIC_API_KEY",
			"ANTHROPIC_AUTH_TOKEN",
			"ANTHROPIC_DEFAULT_OPUS_MODEL",
			"ANTHROPIC_DEFAULT_SONNET_MODEL",
			"ANTHROPIC_DEFAULT_HAIKU_MODEL",
			"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC",
		} {
			if val, present := gotFromStripped.Env[forbidden]; present {
				t.Errorf("nested call without STAGE_CLAUDE_OLLAMA_* markers for %q retained %s=%q", strippedModel, forbidden, val)
			}
		}
	}

	callerNonessentialEnv := append([]string{}, baseEnv...)
	callerNonessentialEnv = append(callerNonessentialEnv, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1")
	outerWithCallerFlag := invokeWithEnv(callerNonessentialEnv, "--model", "ollama", "-p", "outer")
	nestedWithCallerFlag := invokeWithEnv(sessionEnvFromOuter(callerNonessentialEnv, outerWithCallerFlag), "--model", "sonnet", "-p", "nested")
	if nestedWithCallerFlag.Env["CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC"] != "1" {
		t.Errorf("nested Anthropic call dropped caller's pre-existing CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC: %v", nestedWithCallerFlag.Env)
	}
	if _, present := nestedWithCallerFlag.Env["ANTHROPIC_BASE_URL"]; present {
		t.Errorf("nested Anthropic call retained ANTHROPIC_BASE_URL: %v", nestedWithCallerFlag.Env)
	}
}

func TestComposingClaudeOllamaMixedKeepsAnthropicAndOtherAgentsBindingsIntact(t *testing.T) {
	home := homeWith(t, `agents = ["claude", "codex", "copilot", "agy"]
books = ["`+Resolve("../../books/claude-ollama-mixed")+`"]
`)
	composition := composeWith(t, load(t, home), Selection{Books: []string{"claude-ollama-mixed"}})
	if !reflect.DeepEqual(composition.Agents, []string{"claude", "codex", "copilot", "agy"}) {
		t.Fatalf("agents = %v", composition.Agents)
	}
	for _, service := range []string{"anthropic", "openai", "copilot"} {
		if _, ok := composition.Bindings[service]; !ok {
			t.Errorf("composition lost the %s binding: %v", service, composition.Bindings)
		}
	}
}

func TestTheClaudeOllamaMixedWrapperForwardsDirectSigintAndPreservesProcessGroupBehavior(t *testing.T) {
	lifecycle := claudeOllamaMixedExampleCapability(t, "com.docker.sandbox/lifecycle@1")
	installStep := lifecycle["install"].([]any)[0].(map[string]any)
	startupStep := lifecycle["startup"].([]any)[0].(map[string]any)

	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	stageDir := filepath.Join(root, "share-stage")
	homeDir := filepath.Join(root, "home")
	tmpDir := filepath.Join(root, "tmp")
	for _, dir := range []string{binDir, stageDir, filepath.Join(homeDir, ".claude"), tmpDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	installCmd := strings.ReplaceAll(installStep["command"].(string), "/usr/local/share/stage", stageDir)
	if out, err := exec.Command("sh", "-c", installCmd).CombinedOutput(); err != nil {
		t.Fatalf("install failed: %v\n%s", err, out)
	}

	fakeSignalClaude := `#!/usr/bin/env python3
import json, os, signal, sys, time

args = sys.argv[1:]
settings_path = ""
for idx, tok in enumerate(args):
    if tok == "--settings" and idx + 1 < len(args):
        settings_path = args[idx + 1]
    elif tok.startswith("--settings="):
        settings_path = tok.split("=", 1)[1]

two_sigint = "--pty-two-sigint" in args
count = 0

def on_sigint(_signum, _frame):
    global count
    count += 1

signal.signal(signal.SIGINT, on_sigint)
sys.stdout.write("READY\n")
sys.stdout.flush()

deadline = time.monotonic() + 10.0
if two_sigint:
    while count < 1 and time.monotonic() < deadline:
        time.sleep(0.02)
    time.sleep(0.08)
    first_ok = (
        count == 1
        and bool(settings_path)
        and os.path.isfile(settings_path)
        and (not os.isatty(0) or os.tcgetpgrp(0) == os.getpgrp())
    )
    sys.stdout.write(f"FIRST_OK={int(first_ok)} COUNT={count}\n")
    sys.stdout.flush()
    while count < 2 and time.monotonic() < deadline:
        time.sleep(0.02)
    sys.stdout.write(f"SECOND_COUNT={count}\n")
    sys.stdout.flush()
    sys.exit(0 if count == 2 else 3)

while count < 1 and time.monotonic() < deadline:
    time.sleep(0.02)
time.sleep(0.08)
temp_existed = bool(settings_path) and os.path.isfile(settings_path)
sys.stdout.write(json.dumps({"sigint_count": count, "temp_existed": temp_existed}) + "\n")
sys.stdout.flush()
sys.exit(130)
`
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte(fakeSignalClaude), 0o755); err != nil {
		t.Fatal(err)
	}

	env := []string{
		"HOME=" + homeDir,
		"TMPDIR=" + tmpDir,
		"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"STAGE_CLAUDE_OLLAMA_MODEL=gemma4:e4b",
	}
	startupCmd := strings.ReplaceAll(startupStep["command"].(string), "/usr/local/share/stage", stageDir)
	startup := exec.Command("sh", "-c", startupCmd)
	startup.Env = env
	if out, err := startup.CombinedOutput(); err != nil {
		t.Fatalf("startup failed: %v\n%s", err, out)
	}

	settingsFile := filepath.Join(root, "caller-settings.json")
	if err := os.WriteFile(settingsFile, []byte(`{"env":{"EXAMPLE_SERVICE_TOKEN":"secret"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	assertTmpClean := func(label string) {
		t.Helper()
		leftovers, err := os.ReadDir(tmpDir)
		if err != nil {
			t.Fatal(err)
		}
		if len(leftovers) != 0 {
			t.Fatalf("%s left temporary files behind: %v", label, leftovers)
		}
	}

	runSignalCase := func(label string, targetGroup bool) {
		t.Helper()
		cmd := exec.Command(filepath.Join(binDir, "claude"), "--settings="+settingsFile, "--model", "muse-local", "-p", "hi")
		cmd.Env = env
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}

		buf := make([]byte, 64)
		var collected strings.Builder
		readyDeadline := time.Now().Add(3 * time.Second)
		for !strings.Contains(collected.String(), "READY\n") {
			if time.Now().After(readyDeadline) {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
				_ = cmd.Wait()
				t.Fatalf("%s child never printed READY; got %q", label, collected.String())
			}
			n, readErr := stdout.Read(buf)
			if n > 0 {
				collected.Write(buf[:n])
			}
			if readErr != nil {
				break
			}
		}

		target := cmd.Process.Pid
		if targetGroup {
			target = -cmd.Process.Pid
		}
		if err := syscall.Kill(target, syscall.SIGINT); err != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			_ = cmd.Wait()
			t.Fatalf("%s kill(%d, SIGINT): %v", label, target, err)
		}

		type waitResult struct {
			rest string
			err  error
		}
		done := make(chan waitResult, 1)
		go func() {
			var rest strings.Builder
			tmp := make([]byte, 256)
			for {
				n, rErr := stdout.Read(tmp)
				if n > 0 {
					rest.Write(tmp[:n])
				}
				if rErr != nil {
					break
				}
			}
			done <- waitResult{rest: rest.String(), err: cmd.Wait()}
		}()

		select {
		case res := <-done:
			full := strings.TrimSpace(strings.TrimPrefix(collected.String()+res.rest, "READY\n"))
			var report struct {
				SigintCount int  `json:"sigint_count"`
				TempExisted bool `json:"temp_existed"`
			}
			if jsonErr := json.Unmarshal([]byte(full), &report); jsonErr != nil {
				t.Fatalf("%s invalid report %q (wait err=%v): %v", label, full, res.err, jsonErr)
			}
			if report.SigintCount != 1 || !report.TempExisted {
				t.Errorf("%s report = %+v, want sigint_count=1 and temp_existed=true", label, report)
			}
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
			for _, entry := range mustReadDir(t, tmpDir) {
				_ = os.Remove(filepath.Join(tmpDir, entry.Name()))
			}
			t.Fatalf("%s timed out waiting for SIGINT cancellation to reach child", label)
		}
		assertTmpClean(label)
	}

	runSignalCase("direct-pid-sigint", false)
	runSignalCase("process-group-sigint", true)

	ptyDriver := `
import fcntl, os, pty, select, signal, subprocess, sys, termios, time

claude_bin, settings_file = sys.argv[1], sys.argv[2]
master, slave = pty.openpty()
pid = os.fork()
if pid == 0:
    os.close(master)
    os.setsid()
    fcntl.ioctl(slave, termios.TIOCSCTTY, 0)
    session_pgrp = os.getpgrp()
    proc = subprocess.Popen(
        [claude_bin, f"--settings={settings_file}", "--model", "muse-local", "--pty-two-sigint"],
        stdin=slave,
        stdout=slave,
        stderr=slave,
        close_fds=True,
    )
    rc = proc.wait()
    restored = os.tcgetpgrp(slave) == session_pgrp
    os.write(slave, f"WRAPPER_RC={rc} RESTORED={int(restored)}\n".encode())
    os.close(slave)
    os._exit(0 if (rc == 0 and restored) else 4)

os.close(slave)
output = b""

def read_until(marker: bytes, timeout: float = 4.0):
    global output
    end = time.monotonic() + timeout
    while marker not in output and time.monotonic() < end:
        ready, _, _ = select.select([master], [], [], 0.1)
        if ready:
            try:
                chunk = os.read(master, 1024)
            except OSError:
                break
            if not chunk:
                break
            output += chunk
    return marker in output

if not read_until(b"READY"):
    os.kill(pid, signal.SIGKILL)
    sys.stderr.write(f"missing READY: {output!r}\n")
    sys.exit(1)
os.write(master, b"\x03")
if not read_until(b"FIRST_OK=1 COUNT=1"):
    os.kill(pid, signal.SIGKILL)
    sys.stderr.write(f"first Ctrl-C failed: {output!r}\n")
    sys.exit(1)
os.write(master, b"\x03")
if not read_until(b"WRAPPER_RC=0 RESTORED=1"):
    os.kill(pid, signal.SIGKILL)
    sys.stderr.write(f"second Ctrl-C or pgrp restore failed: {output!r}\n")
    sys.exit(1)
_, status = os.waitpid(pid, 0)
os.close(master)
sys.exit(0 if os.WIFEXITED(status) and os.WEXITSTATUS(status) == 0 else 1)
`
	ptyCmd := exec.Command("python3", "-c", ptyDriver, filepath.Join(binDir, "claude"), settingsFile)
	ptyCmd.Env = env
	if ptyOut, err := ptyCmd.CombinedOutput(); err != nil {
		t.Fatalf("controlling PTY Ctrl-C check failed: %v\n%s", err, ptyOut)
	}
	assertTmpClean("controlling-pty-sigint")
}

func mustReadDir(t *testing.T, dir string) []os.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func TestTheClaudeOllamaMixedWrapperHandsOffTerminalWithPipedStdoutAndSuspendsOnCtrlZ(t *testing.T) {
	lifecycle := claudeOllamaMixedExampleCapability(t, "com.docker.sandbox/lifecycle@1")
	installStep := lifecycle["install"].([]any)[0].(map[string]any)
	startupStep := lifecycle["startup"].([]any)[0].(map[string]any)

	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	stageDir := filepath.Join(root, "share-stage")
	homeDir := filepath.Join(root, "home")
	tmpDir := filepath.Join(root, "tmp")
	for _, dir := range []string{binDir, stageDir, filepath.Join(homeDir, ".claude"), tmpDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	installCmd := strings.ReplaceAll(installStep["command"].(string), "/usr/local/share/stage", stageDir)
	if out, err := exec.Command("sh", "-c", installCmd).CombinedOutput(); err != nil {
		t.Fatalf("install failed: %v\n%s", err, out)
	}

	fakeInteractiveClaude := `#!/usr/bin/env python3
import os, sys

args = sys.argv[1:]
settings_path = ""
for idx, tok in enumerate(args):
    if tok == "--settings" and idx + 1 < len(args):
        settings_path = args[idx + 1]
    elif tok.startswith("--settings="):
        settings_path = tok.split("=", 1)[1]

sys.stdout.write("READY\n")
sys.stdout.flush()
line = sys.stdin.readline().strip()
fg_ok = os.isatty(0) and os.tcgetpgrp(0) == os.getpgrp()
file_ok = bool(settings_path) and os.path.isfile(settings_path)
sys.stdout.write(f"DONE line={line} fg={int(fg_ok)} file={int(file_ok)}\n")
sys.stdout.flush()
sys.exit(0 if (line and fg_ok and file_ok) else 5)
`
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte(fakeInteractiveClaude), 0o755); err != nil {
		t.Fatal(err)
	}

	env := []string{
		"HOME=" + homeDir,
		"TMPDIR=" + tmpDir,
		"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"STAGE_CLAUDE_OLLAMA_MODEL=gemma4:e4b",
	}
	startupCmd := strings.ReplaceAll(startupStep["command"].(string), "/usr/local/share/stage", stageDir)
	startup := exec.Command("sh", "-c", startupCmd)
	startup.Env = env
	if out, err := startup.CombinedOutput(); err != nil {
		t.Fatalf("startup failed: %v\n%s", err, out)
	}

	settingsFile := filepath.Join(root, "caller-settings.json")
	if err := os.WriteFile(settingsFile, []byte(`{"env":{"EXAMPLE_SERVICE_TOKEN":"secret"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	runDriver := func(script string, args ...string) ([]byte, error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		fullArgs := append([]string{"-c", script}, args...)
		cmd := exec.CommandContext(ctx, "python3", fullArgs...)
		cmd.Env = env
		cmd.WaitDelay = 500 * time.Millisecond
		return cmd.CombinedOutput()
	}

	pipedStdoutDriver := `
import fcntl, os, pty, select, signal, subprocess, sys, termios, time

claude_bin, settings_file = sys.argv[1], sys.argv[2]
master, slave = pty.openpty()
pipe_r, pipe_w = os.pipe()
pid = os.fork()
if pid == 0:
    os.close(master)
    os.close(pipe_r)
    os.setsid()
    fcntl.ioctl(slave, termios.TIOCSCTTY, 0)
    signal.signal(signal.SIGTTOU, signal.SIG_IGN)
    shell_pgrp = os.getpgrp()

    def launch_job():
        os.setpgid(0, 0)
        signal.signal(signal.SIGTTOU, signal.SIG_IGN)
        os.tcsetpgrp(0, os.getpid())
        signal.signal(signal.SIGTTOU, signal.SIG_DFL)

    proc = subprocess.Popen(
        [claude_bin, f"--settings={settings_file}", "--model", "muse-local"],
        stdin=slave,
        stdout=pipe_w,
        stderr=pipe_w,
        preexec_fn=launch_job,
        close_fds=True,
    )
    os.close(pipe_w)
    deadline = time.monotonic() + 2.0
    while True:
        wpid, status = os.waitpid(proc.pid, os.WNOHANG | os.WUNTRACED)
        if wpid == proc.pid:
            if os.WIFSTOPPED(status):
                sys.stderr.write(f"child stopped sig={os.WSTOPSIG(status)}\n")
                sys.stderr.flush()
                try:
                    os.killpg(proc.pid, signal.SIGTERM)
                    os.killpg(proc.pid, signal.SIGCONT)
                except OSError:
                    pass
                os._exit(6)
            rc = os.WEXITSTATUS(status) if os.WIFEXITED(status) else 7
            break
        if time.monotonic() >= deadline:
            sys.stderr.write("child deadline reached\n")
            sys.stderr.flush()
            try:
                os.killpg(proc.pid, signal.SIGTERM)
            except OSError:
                pass
            os._exit(8)
        time.sleep(0.02)
    os.tcsetpgrp(slave, shell_pgrp)
    os.close(slave)
    os._exit(rc)

os.close(slave)
os.close(pipe_w)
captured = b""

def wait_pipe(marker: bytes, timeout: float = 2.0):
    global captured
    end = time.monotonic() + timeout
    while marker not in captured and time.monotonic() < end:
        ready, _, _ = select.select([pipe_r], [], [], 0.05)
        if ready:
            chunk = os.read(pipe_r, 1024)
            if not chunk:
                break
            captured += chunk
    return marker in captured

if not wait_pipe(b"READY"):
    sys.stderr.write(f"piped-stdout missing READY: {captured!r}\n")
    sys.stderr.flush()
    os.kill(pid, signal.SIGKILL)
    sys.exit(1)
os.write(master, b"piped-input\n")
if not wait_pipe(b"DONE line=piped-input fg=1 file=1"):
    sys.stderr.write(f"piped-stdout missing DONE: {captured!r}\n")
    sys.stderr.flush()
    os.kill(pid, signal.SIGKILL)
    sys.exit(1)
while select.select([master], [], [], 0.05)[0]:
    try:
        if not os.read(master, 1024):
            break
    except OSError:
        break
_, status = os.waitpid(pid, 0)
os.close(pipe_r)
os.close(master)
sys.exit(0 if os.WIFEXITED(status) and os.WEXITSTATUS(status) == 0 else 1)
`
	if out, err := runDriver(pipedStdoutDriver, filepath.Join(binDir, "claude"), settingsFile); err != nil {
		for _, entry := range mustReadDir(t, tmpDir) {
			_ = os.Remove(filepath.Join(tmpDir, entry.Name()))
		}
		t.Errorf("PTY stdin with piped stdout failed: %v\n%s", err, out)
	}
	if leftovers := mustReadDir(t, tmpDir); len(leftovers) != 0 {
		for _, entry := range leftovers {
			_ = os.Remove(filepath.Join(tmpDir, entry.Name()))
		}
		t.Errorf("piped-stdout left temporary files behind: %v", leftovers)
	}

	ctrlZDriver := `
import fcntl, os, pty, select, signal, subprocess, sys, termios, time

claude_bin, settings_file, tmp_dir = sys.argv[1], sys.argv[2], sys.argv[3]
master, slave = pty.openpty()
status_r, status_w = os.pipe()
resume_r, resume_w = os.pipe()
pid = os.fork()
if pid == 0:
    os.close(master)
    os.close(status_r)
    os.close(resume_w)
    os.setsid()
    fcntl.ioctl(slave, termios.TIOCSCTTY, 0)
    signal.signal(signal.SIGTTOU, signal.SIG_IGN)
    shell_pgrp = os.getpgrp()

    def launch_job():
        os.setpgid(0, 0)
        signal.signal(signal.SIGTTOU, signal.SIG_IGN)
        os.tcsetpgrp(0, os.getpid())
        signal.signal(signal.SIGTTOU, signal.SIG_DFL)

    proc = subprocess.Popen(
        [claude_bin, f"--settings={settings_file}", "--model", "muse-local"],
        stdin=slave,
        stdout=slave,
        stderr=slave,
        preexec_fn=launch_job,
        close_fds=True,
    )

    deadline = time.monotonic() + 2.0
    stopped = False
    while time.monotonic() < deadline:
        wpid, st = os.waitpid(proc.pid, os.WNOHANG | os.WUNTRACED)
        if wpid == proc.pid and os.WIFSTOPPED(st):
            stopped = True
            break
        time.sleep(0.02)
    if not stopped:
        os.write(status_w, b"WRAPPER_DID_NOT_STOP\n")
        os.close(status_w)
        os.killpg(proc.pid, signal.SIGTERM)
        time.sleep(0.1)
        os.killpg(proc.pid, signal.SIGKILL)
        os._exit(9)

    os.tcsetpgrp(slave, shell_pgrp)
    has_temp = len(os.listdir(tmp_dir)) == 1
    os.write(status_w, f"STOPPED temp={int(has_temp)} shell_fg={int(os.tcgetpgrp(slave) == shell_pgrp)}\n".encode())
    os.close(status_w)

    os.read(resume_r, 16)
    os.close(resume_r)
    os.tcsetpgrp(slave, proc.pid)
    os.killpg(proc.pid, signal.SIGCONT)

    deadline = time.monotonic() + 2.0
    while time.monotonic() < deadline:
        wpid, st = os.waitpid(proc.pid, os.WNOHANG)
        if wpid == proc.pid:
            os.tcsetpgrp(slave, shell_pgrp)
            rc = os.WEXITSTATUS(st) if os.WIFEXITED(st) else 10
            os.close(slave)
            os._exit(rc)
        time.sleep(0.02)
    os.killpg(proc.pid, signal.SIGTERM)
    time.sleep(0.1)
    os.killpg(proc.pid, signal.SIGKILL)
    os._exit(11)

os.close(slave)
os.close(status_w)
os.close(resume_r)
pty_out = b""

def read_pty_until(marker: bytes, timeout: float = 2.0):
    global pty_out
    end = time.monotonic() + timeout
    while marker not in pty_out and time.monotonic() < end:
        ready, _, _ = select.select([master], [], [], 0.05)
        if ready:
            try:
                chunk = os.read(master, 1024)
            except OSError:
                break
            if not chunk:
                break
            pty_out += chunk
    return marker in pty_out

if not read_pty_until(b"READY"):
    os.kill(pid, signal.SIGKILL)
    sys.stderr.write(f"ctrl-z missing READY: {pty_out!r}\n")
    sys.exit(1)

os.write(master, b"\x1a")
shell_report = os.read(status_r, 256)
os.close(status_r)
if b"STOPPED temp=1 shell_fg=1" not in shell_report:
    _, _ = os.waitpid(pid, 0)
    sys.stderr.write(f"ctrl-z wrapper did not suspend cleanly: {shell_report!r} pty={pty_out!r}\n")
    sys.exit(1)

os.write(resume_w, b"fg\n")
os.close(resume_w)
time.sleep(0.05)
os.write(master, b"after-fg\n")
if not read_pty_until(b"DONE line=after-fg fg=1 file=1"):
    _, _ = os.waitpid(pid, 0)
    sys.stderr.write(f"ctrl-z fg resume failed: {pty_out!r}\n")
    sys.exit(1)

_, status = os.waitpid(pid, 0)
os.close(master)
sys.exit(0 if os.WIFEXITED(status) and os.WEXITSTATUS(status) == 0 else 1)
`
	if out, err := runDriver(ctrlZDriver, filepath.Join(binDir, "claude"), settingsFile, tmpDir); err != nil {
		for _, entry := range mustReadDir(t, tmpDir) {
			_ = os.Remove(filepath.Join(tmpDir, entry.Name()))
		}
		t.Errorf("Ctrl-Z suspend and fg resume failed: %v\n%s", err, out)
	}
	if leftovers := mustReadDir(t, tmpDir); len(leftovers) != 0 {
		for _, entry := range leftovers {
			_ = os.Remove(filepath.Join(tmpDir, entry.Name()))
		}
		t.Errorf("Ctrl-Z check left temporary files behind: %v", leftovers)
	}
}
