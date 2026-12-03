package agentsetup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func opencodeServerValue() map[string]any {
	return opencodeServer(raphCommandPath())
}

func TestRaphCommandPathResolves(t *testing.T) {
	path := raphCommandPath()
	if path == "" {
		t.Fatal("expected a non-empty command path")
	}
	if path == "raph" {
		t.Skip("no raph binary on PATH; nothing to verify on disk")
	}
	if inTempDir(path) {
		t.Fatalf("expected a non-temporary binary path, got %q", path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected the pinned binary to exist: %v", err)
	}
}

func TestInTempDir(t *testing.T) {
	if !inTempDir(filepath.Join(os.TempDir(), "go-build123", "b", "raph")) {
		t.Fatal("expected a path under the temp directory to be reported")
	}
	if inTempDir("/usr/local/bin/raph") {
		t.Fatal("expected a system path not to be reported as temp")
	}
}

func TestUpsertJSONServerWritesOpencodeEntryWithTimeout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.json")

	changed, err := upsertJSONServer(path, "$schema", "https://opencode.ai/config.json", []string{"mcp", "servers"}, "raph", opencodeServerValue(), false)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected first upsert to report a change")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	server, _ := root["mcp"].(map[string]any)["servers"].(map[string]any)["raph"].(map[string]any)
	if server == nil {
		t.Fatalf("expected mcp.servers.raph entry, got %s", data)
	}
	command, _ := server["command"].([]any)
	if len(command) != 2 || command[0] != raphCommandPath() || command[1] != "start" {
		t.Fatalf("expected command pinned to the running binary, got %v", server["command"])
	}
	timeout, _ := server["timeout"].(map[string]any)
	if timeout["startup"] != float64(30000) {
		t.Fatalf("expected timeout.startup 30000 in opencode entry, got %v", server["timeout"])
	}
	if _, stale := root["mcp"].(map[string]any)["raph"]; stale {
		t.Fatalf("expected no v1-era entry directly under mcp, got %s", data)
	}
}

func TestUpsertJSONServerRewritesStaleV2Entry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.json")
	stale := `{"$schema":"https://opencode.ai/config.json","mcp":{"servers":{"raph":{"type":"local","command":["raph","start"],"enabled":true}}}}`
	if err := os.WriteFile(path, []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}

	changed, err := upsertJSONServer(path, "$schema", "https://opencode.ai/config.json", []string{"mcp", "servers"}, "raph", opencodeServerValue(), false)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected a stale v2 entry to be rewritten")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	server, _ := root["mcp"].(map[string]any)["servers"].(map[string]any)["raph"].(map[string]any)
	if server == nil {
		t.Fatal("expected mcp.servers.raph present")
	}
	want, err := json.Marshal(opencodeServerValue())
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(server)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, got) {
		t.Fatalf("expected the entry rewritten to %s, got %s", want, got)
	}
}

func TestUpsertJSONServerMigratesV1Entry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.json")
	v1 := `{"$schema":"https://opencode.ai/config.json","mcp":{"raph":{"type":"local","command":["raph","start"],"enabled":true},"other":{"type":"remote","url":"https://example.com/mcp"}}}`
	if err := os.WriteFile(path, []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}

	changed, err := upsertJSONServer(path, "$schema", "https://opencode.ai/config.json", []string{"mcp", "servers"}, "raph", opencodeServerValue(), false)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected the v1 entry to be migrated")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	mcp := root["mcp"].(map[string]any)
	if _, stale := mcp["raph"]; stale {
		t.Fatalf("expected the v1 mcp.raph entry removed, got %s", data)
	}
	server, _ := mcp["servers"].(map[string]any)["raph"].(map[string]any)
	if server == nil {
		t.Fatalf("expected mcp.servers.raph installed, got %s", data)
	}
	timeout, _ := server["timeout"].(map[string]any)
	if timeout["startup"] != float64(30000) {
		t.Fatalf("expected timeout.startup 30000 in opencode entry, got %v", server["timeout"])
	}
	if _, ok := server["enabled"]; ok {
		t.Fatalf("expected v1 enabled field dropped, got %v", server)
	}
	if _, ok := mcp["other"]; !ok {
		t.Fatalf("expected unrelated mcp.other entry preserved, got %s", data)
	}

	// The migrated config is stable on a repeat upsert.
	changed, err = upsertJSONServer(path, "$schema", "https://opencode.ai/config.json", []string{"mcp", "servers"}, "raph", opencodeServerValue(), false)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("expected the migrated entry to be idempotent")
	}
}

func TestUpsertJSONServerIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.json")

	if _, err := upsertJSONServer(path, "$schema", "https://opencode.ai/config.json", []string{"mcp", "servers"}, "raph", opencodeServerValue(), false); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	changed, err := upsertJSONServer(path, "$schema", "https://opencode.ai/config.json", []string{"mcp", "servers"}, "raph", opencodeServerValue(), false)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("expected second upsert with identical values to report no change")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("expected file contents to be untouched on a no-op upsert")
	}
}

func TestUpsertJSONServerPreservesExistingConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.json")
	existing := `{"$schema":"https://opencode.ai/config.json","plugin":["./x.ts"],"mcp":{"other":{"type":"remote","url":"https://example.com/mcp"}}}`
	if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := upsertJSONServer(path, "$schema", "https://opencode.ai/config.json", []string{"mcp", "servers"}, "raph", opencodeServerValue(), false); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	if _, ok := root["plugin"]; !ok {
		t.Fatalf("expected existing plugin key preserved, got %s", data)
	}
	mcp, _ := root["mcp"].(map[string]any)
	if _, ok := mcp["other"]; !ok {
		t.Fatalf("expected existing mcp.other entry preserved, got %s", data)
	}
	servers, _ := mcp["servers"].(map[string]any)
	if _, ok := servers["raph"]; !ok {
		t.Fatalf("expected mcp.servers.raph entry added, got %s", data)
	}
}

func TestUpsertJSONServerDryRunDoesNotWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.json")

	changed, err := upsertJSONServer(path, "$schema", "https://opencode.ai/config.json", []string{"mcp", "servers"}, "raph", opencodeServerValue(), true)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected dry run to report a pending change")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected dry run to leave no file, stat err = %v", err)
	}
}

func TestUpsertJSONServerRejectsCorruptConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := upsertJSONServer(path, "$schema", "https://opencode.ai/config.json", []string{"mcp", "servers"}, "raph", opencodeServerValue(), false); err == nil {
		t.Fatal("expected corrupt config to surface a parse error, not be overwritten")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "{not json" {
		t.Fatal("expected corrupt config left untouched")
	}
}

func TestUpsertCodexServerLifecycle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".codex", "config.toml")

	changed, err := upsertCodexServer(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected dry run on missing file to report a pending change")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected dry run to leave no file, stat err = %v", err)
	}

	changed, err = upsertCodexServer(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected first write to report a change")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "[mcp_servers.raph]") {
		t.Fatalf("expected raph server section, got %s", data)
	}

	changed, err = upsertCodexServer(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("expected second write to be a no-op")
	}
}

func TestUpsertCodexServerAppendsToExistingConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	existing := "[model]\nname = \"gpt\"\n"
	if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	changed, err := upsertCodexServer(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected append to report a change")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "[model]") || !strings.Contains(string(data), "[mcp_servers.raph]") {
		t.Fatalf("expected existing content preserved and raph section appended, got %s", data)
	}
}

func TestSetupWritesEveryAgentConfigAndIsIdempotent(t *testing.T) {
	root := t.TempDir()

	result, err := Setup(Options{Root: root, Scope: ScopeLocal})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Outcomes) != 5 {
		t.Fatalf("expected 5 agent outcomes, got %d", len(result.Outcomes))
	}
	for _, rel := range []string{
		"opencode.json",
		".mcp.json",
		filepath.Join(".codex", "config.toml"),
		filepath.Join(".cursor", "mcp.json"),
		filepath.Join(".pi", "mcp.json"),
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Fatalf("expected %s to be written: %v", rel, err)
		}
	}
	for _, outcome := range result.Outcomes {
		if !outcome.Changed {
			t.Fatalf("expected first run to change %s config", outcome.Name)
		}
	}

	again, err := Setup(Options{Root: root, Scope: ScopeLocal})
	if err != nil {
		t.Fatal(err)
	}
	for _, outcome := range again.Outcomes {
		if outcome.Changed {
			t.Fatalf("expected second run to leave %s config untouched, got message %q", outcome.Name, outcome.Message)
		}
	}
}

func TestSetupDryRunWritesNothing(t *testing.T) {
	root := t.TempDir()

	result, err := Setup(Options{Root: root, DryRun: true, Scope: ScopeLocal})
	if err != nil {
		t.Fatal(err)
	}
	for _, outcome := range result.Outcomes {
		if !outcome.Changed {
			t.Fatalf("expected dry run to preview a change for %s", outcome.Name)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected dry run to leave the filesystem untouched, found %v", entries)
	}
}

func TestSetupGlobalDryRunLeavesHomeUntouched(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", "")

	if _, err := Setup(Options{Root: t.TempDir(), DryRun: true, Scope: ScopeGlobal}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected global dry run to create no directories under home, found %v", entries)
	}
}

func TestParseScope(t *testing.T) {
	cases := []struct {
		input string
		want  string
		fails bool
	}{
		{"", ScopeGlobal, false},
		{"g", ScopeGlobal, false},
		{"G", ScopeGlobal, false},
		{"global", ScopeGlobal, false},
		{" Global \n", ScopeGlobal, false},
		{"l", ScopeLocal, false},
		{"L", ScopeLocal, false},
		{"local", ScopeLocal, false},
		{"project", "", true},
		{"x", "", true},
	}
	for _, tc := range cases {
		got, err := ParseScope(tc.input)
		if tc.fails {
			if err == nil {
				t.Fatalf("ParseScope(%q): expected error, got %q", tc.input, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("ParseScope(%q) = %q, %v; want %q", tc.input, got, err, tc.want)
		}
	}
}

func TestSetupGlobalScopeWritesUserLevelConfigs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", "")

	// Scope defaults to global when unset.
	result, err := Setup(Options{Root: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if result.Scope != ScopeGlobal {
		t.Fatalf("expected default scope global, got %q", result.Scope)
	}

	for _, rel := range []string{
		filepath.Join(".config", "opencode", "opencode.json"),
		".claude.json",
		filepath.Join(".codex", "config.toml"),
		filepath.Join(".cursor", "mcp.json"),
		filepath.Join(".pi", "mcp.json"),
	} {
		if _, err := os.Stat(filepath.Join(home, rel)); err != nil {
			t.Fatalf("expected global config %s under temp home: %v", rel, err)
		}
	}

	// The claude user config carries far more than MCP entries; the upsert
	// must merge, not replace.
	claudePath := filepath.Join(home, ".claude.json")
	data, err := os.ReadFile(claudePath)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	if _, ok := root["mcpServers"].(map[string]any)["raph"]; !ok {
		t.Fatalf("expected mcpServers.raph in %s, got %s", claudePath, data)
	}

	again, err := Setup(Options{Root: t.TempDir(), Scope: ScopeGlobal})
	if err != nil {
		t.Fatal(err)
	}
	for _, outcome := range again.Outcomes {
		if outcome.Changed {
			t.Fatalf("expected global setup to be idempotent for %s, got %q", outcome.Name, outcome.Message)
		}
	}
}

func TestSetupGlobalScopeHonorsXDGConfigHomeForOpencode(t *testing.T) {
	home := t.TempDir()
	xdg := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", xdg)

	result, err := Setup(Options{Root: t.TempDir(), Scope: ScopeGlobal})
	if err != nil {
		t.Fatal(err)
	}
	for _, outcome := range result.Outcomes {
		if outcome.Name != "opencode" {
			continue
		}
		want := filepath.Join(xdg, "opencode", "opencode.json")
		if outcome.ConfigPath != want {
			t.Fatalf("expected opencode global config at %s, got %s", want, outcome.ConfigPath)
		}
		if _, err := os.Stat(want); err != nil {
			t.Fatalf("expected opencode config written to XDG path: %v", err)
		}
		return
	}
	t.Fatal("no opencode outcome in setup result")
}

func TestSetupRejectsUnknownScope(t *testing.T) {
	if _, err := Setup(Options{Root: t.TempDir(), Scope: "everywhere"}); err == nil {
		t.Fatal("expected unknown scope to be rejected")
	}
}

func TestSetupInstallsOpencodePluginLocalScope(t *testing.T) {
	root := t.TempDir()

	result, err := Setup(Options{Root: root, Scope: ScopeLocal})
	if err != nil {
		t.Fatal(err)
	}

	pluginPath := filepath.Join(root, ".opencode", "plugins", "raph.ts")
	for _, outcome := range result.Outcomes {
		if outcome.Name == "opencode" && outcome.PluginPath != pluginPath {
			t.Fatalf("expected opencode plugin path %s, got %s", pluginPath, outcome.PluginPath)
		}
	}
	data, err := os.ReadFile(pluginPath)
	if err != nil {
		t.Fatalf("expected opencode plugin written: %v", err)
	}
	if !strings.Contains(string(data), "raph_workflow") {
		t.Fatalf("expected embedded plugin source, got %q", string(data[:min(len(data), 120)]))
	}

	// A repeat install is a no-op and user edits must not be overwritten.
	again, err := Setup(Options{Root: root, Scope: ScopeLocal})
	if err != nil {
		t.Fatal(err)
	}
	for _, outcome := range again.Outcomes {
		if outcome.Changed {
			t.Fatalf("expected second run to be a no-op for %s", outcome.Name)
		}
	}
	if err := os.WriteFile(pluginPath, []byte("// local changes"), 0o644); err != nil {
		t.Fatal(err)
	}
	conflicted, err := Setup(Options{Root: root, Scope: ScopeLocal})
	if err != nil {
		t.Fatalf("expected setup to record the conflict per agent, got %v", err)
	}
	for _, outcome := range conflicted.Outcomes {
		if outcome.Name != "opencode" {
			continue
		}
		if outcome.Changed {
			t.Fatal("expected opencode outcome unchanged on conflict")
		}
		if !strings.Contains(outcome.Message, "local changes") {
			t.Fatalf("expected opencode outcome to report the conflict, got %q", outcome.Message)
		}
	}
	data, err = os.ReadFile(pluginPath)
	if err != nil || string(data) != "// local changes" {
		t.Fatalf("user changes not preserved: %s %v", data, err)
	}

}

func TestSetupInstallsOpencodePluginGlobalScope(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", "")

	if _, err := Setup(Options{Root: t.TempDir(), Scope: ScopeGlobal}); err != nil {
		t.Fatal(err)
	}
	pluginPath := filepath.Join(home, ".config", "opencode", "plugins", "raph.ts")
	if _, err := os.Stat(pluginPath); err != nil {
		t.Fatalf("expected global opencode plugin at %s: %v", pluginPath, err)
	}
}

func TestOpencodePluginUpgradePreservesUserFiles(t *testing.T) {
	// Every previously shipped variant upgrades in place.
	for _, variant := range legacyOpencodePluginSources {
		path := filepath.Join(t.TempDir(), "raph.ts")
		if err := os.WriteFile(path, variant, 0o644); err != nil {
			t.Fatal(err)
		}
		changed, err := writeFileIfChanged(path, opencodePluginSource, false, legacyOpencodePluginSources...)
		if err != nil || !changed {
			t.Fatalf("upgrade: changed=%v err=%v", changed, err)
		}
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(data, opencodePluginSource) {
			t.Fatalf("upgrade content: %v", err)
		}
	}
	// A genuinely user-modified plugin still conflicts.
	path := filepath.Join(t.TempDir(), "raph.ts")
	if err := os.WriteFile(path, []byte("// local changes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := writeFileIfChanged(path, opencodePluginSource, false, legacyOpencodePluginSources...); err == nil {
		t.Fatal("expected user-modified plugin to conflict")
	}
}

func TestRepositoryOpencodePluginMatchesEmbeddedSource(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".opencode", "plugins", "raph.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, opencodePluginSource) {
		t.Fatal("repository and embedded OpenCode plugins differ")
	}
}

// TestLegacyPluginVariantsArePinned pins the byte content of every previously
// shipped plugin variant. writeFileIfChanged recognizes existing installs only
// by exact bytes, so an accidental edit to one of these files — a formatter
// pass or an API rename — would silently turn managed upgrades into conflicts.
func TestLegacyPluginVariantsArePinned(t *testing.T) {
	pinned := map[string]string{
		"opencode_plugin_v05.ts": "ff3d930776bbc409e27f4c9c2289329f13fe90a33388e5dd0ab16ff7f5184cb1",
		"opencode_plugin_v07.ts": "8ca8fc98af95625cd6fd66da6304bb7785e1b9843190c616e63cd40893387326",
		"opencode_plugin_v09.ts": "22b7736f6a80c13d687d5150fec08a13c9edb2dcc5865552051d30cd901c2e46",
	}
	for name, want := range pinned {
		data, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Fatalf("%s changed (sha256 %s); previously shipped plugin bytes must stay pinned, add a new variant instead", name, got)
		}
	}
}

func TestPluginConflictSkipsOnlyOpencode(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".opencode", "plugins", "raph.ts")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("custom plugin"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Setup(Options{Root: root, Scope: ScopeLocal})
	if err != nil {
		t.Fatalf("expected other agents to proceed despite the opencode conflict: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "opencode.json")); !os.IsNotExist(err) {
		t.Fatalf("opencode config written despite conflict: %v", err)
	}
	var opencode *Outcome
	others := 0
	for i := range result.Outcomes {
		if result.Outcomes[i].Name == "opencode" {
			opencode = &result.Outcomes[i]
		} else {
			others++
		}
	}
	if opencode == nil || !strings.Contains(opencode.Message, "local changes") {
		t.Fatalf("expected opencode outcome to report the conflict, got %+v", opencode)
	}
	if opencode.Changed || !opencode.Skipped {
		t.Fatalf("expected opencode outcome skipped and unchanged, got %+v", opencode)
	}
	if others != 4 {
		t.Fatalf("expected 4 remaining agent outcomes, got %d", others)
	}
	for _, rel := range []string{".mcp.json", filepath.Join(".codex", "config.toml"), filepath.Join(".cursor", "mcp.json"), filepath.Join(".pi", "mcp.json")} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Fatalf("expected %s written despite opencode conflict: %v", rel, err)
		}
	}
}

func TestSetupDryRunDoesNotWritePlugin(t *testing.T) {
	root := t.TempDir()

	if _, err := Setup(Options{Root: root, DryRun: true, Scope: ScopeLocal}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".opencode")); !os.IsNotExist(err) {
		t.Fatalf("expected dry run to write no plugin directory, stat err = %v", err)
	}
}
