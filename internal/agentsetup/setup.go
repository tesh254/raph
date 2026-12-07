package agentsetup

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"

	"raph/internal/verbose"
)

// opencodePluginSource is the raph opencode plugin, installed alongside the
// MCP entry. opencode auto-loads .ts files from .opencode/plugins/ (project)
// and ~/.config/opencode/plugins/ (global), so no config entry is needed.
//
//go:embed opencode_plugin.ts
var opencodePluginSource []byte

// The files below are the plugin byte sequences that released raph builds
// installed: v0.5.0-v0.6.0, v0.7.0-v0.8.0, and v0.9.0 respectively. A plugin
// file matching one of them was written by a previous release, so it is
// managed rather than user-modified, and setup upgrades it in place.
//
//go:embed opencode_plugin_v05.ts
var opencodePluginSourceV05 []byte

//go:embed opencode_plugin_v07.ts
var opencodePluginSourceV07 []byte

//go:embed opencode_plugin_v09.ts
var opencodePluginSourceV09 []byte

// legacyOpencodePluginSources lists every previously shipped plugin variant.
var legacyOpencodePluginSources = [][]byte{opencodePluginSourceV05, opencodePluginSourceV07, opencodePluginSourceV09}

const (
	// ScopeGlobal installs the raph MCP entry into each agent's user-level
	// config, so every project picks it up. This is the default.
	ScopeGlobal = "global"
	// ScopeLocal installs into project files under the chosen root.
	ScopeLocal = "local"
)

// ParseScope normalizes a user-supplied scope answer. Empty input means the
// default (global); a leading "g" or "l" is enough, so prompt answers like
// "G" or "l" work.
func ParseScope(input string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(input)) {
	case "", "g", ScopeGlobal:
		return ScopeGlobal, nil
	case "l", ScopeLocal:
		return ScopeLocal, nil
	default:
		return "", fmt.Errorf("invalid scope %q: use %q or %q", input, ScopeGlobal, ScopeLocal)
	}
}

type Options struct {
	Root   string
	DryRun bool
	Scope  string
}

type Outcome struct {
	Name       string
	Binary     string
	Installed  bool
	ConfigPath string
	PluginPath string
	Changed    bool
	Skipped    bool
	Message    string
}

type Result struct {
	Root     string
	Scope    string
	Outcomes []Outcome
}

type agentSpec struct {
	Name             string
	Binary           string
	LocalConfigPath  func(root string) string
	GlobalConfigPath func() (string, error)
	Write            func(path string, dryRun bool) (bool, error)
	// Plugin paths are optional; agents that support a raph plugin get the
	// embedded source installed next to their MCP entry.
	PluginLocalPath  func(root string) string
	PluginGlobalPath func() (string, error)
	PluginSource     []byte
}

// raphCommandPath returns the command OpenCode should launch for the Raph MCP
// server: the path of the raph binary performing the setup. `raph update`
// replaces that binary in place, so the pinned path keeps launching the newest
// build — unlike a bare `raph`, which resolves through OpenCode's own PATH and
// can still land on an older install that cannot serve the v2 plugin.
//
// The preferred candidate is the path raph was invoked through: on Linux
// os.Executable() resolves symlinks to the real, often versioned binary, which
// a later package upgrade can remove, while the invoked path (a stable
// /usr/local/bin/raph symlink, say) survives version swaps. Candidates living
// in the system temporary directory (a `go run` build, deleted when the run
// ends) or paths that no longer resolve are skipped, with a bare `raph` as
// the last resort.
func raphCommandPath() string {
	var candidates []string
	if len(os.Args) > 0 && os.Args[0] != "" {
		invoked := os.Args[0]
		if filepath.IsAbs(invoked) || strings.ContainsRune(invoked, '/') || strings.ContainsRune(invoked, filepath.Separator) {
			if abs, err := filepath.Abs(invoked); err == nil {
				candidates = append(candidates, abs)
			}
		} else if found, err := exec.LookPath(invoked); err == nil {
			// Invoked as a bare name: the PATH entry is the stable path.
			candidates = append(candidates, found)
		}
	}
	if self, err := os.Executable(); err == nil {
		candidates = append(candidates, self)
	}
	if found, err := exec.LookPath("raph"); err == nil {
		candidates = append(candidates, found)
	}
	for _, candidate := range candidates {
		if inTempDir(candidate) {
			continue
		}
		if _, err := os.Stat(candidate); err != nil {
			continue
		}
		return candidate
	}
	return "raph"
}

// inTempDir reports whether the path lives under the system temporary
// directory, where ephemeral builds such as `go run` binaries live.
func inTempDir(path string) bool {
	tmp := os.TempDir()
	if tmp == "" {
		return false
	}
	rel, err := filepath.Rel(tmp, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// opencodeServer returns the desired OpenCode v2 MCP server entry for raph.
// v2 places server names under mcp.servers, uses `disabled` (default false,
// so omitted) instead of v1's `enabled`, and takes a per-server timeout
// object. The startup timeout is pinned explicitly so a default change
// cannot reintroduce the handshake failures a cold raph start can hit while
// brain.db is contended.
func opencodeServer(commandPath string) map[string]any {
	return map[string]any{
		"type":    "local",
		"command": []string{commandPath, "start"},
		"timeout": map[string]any{"startup": 30000},
	}
}

func Setup(opts Options) (Result, error) {
	root := strings.TrimSpace(opts.Root)
	if root == "" {
		root = "."
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return Result{}, fmt.Errorf("resolve project root: %w", err)
	}
	scope, err := ParseScope(opts.Scope)
	if err != nil {
		return Result{}, err
	}
	commandPath := raphCommandPath()
	verbose.Printf("agents mcp setup root=%s scope=%s dryRun=%t command=%s", absRoot, scope, opts.DryRun, commandPath)

	specs := []agentSpec{
		{
			Name:   "opencode",
			Binary: "opencode",
			LocalConfigPath: func(root string) string {
				return filepath.Join(root, "opencode.json")
			},
			GlobalConfigPath: func() (string, error) {
				dir, err := opencodeGlobalDir()
				if err != nil {
					return "", err
				}
				return filepath.Join(dir, "opencode.json"), nil
			},
			PluginLocalPath: func(root string) string {
				return filepath.Join(root, ".opencode", "plugins", "raph.ts")
			},
			PluginGlobalPath: func() (string, error) {
				dir, err := opencodeGlobalDir()
				if err != nil {
					return "", err
				}
				return filepath.Join(dir, "plugins", "raph.ts"), nil
			},
			PluginSource: opencodePluginSource,
			Write: func(path string, dryRun bool) (bool, error) {
				return upsertJSONServer(path, "$schema", "https://opencode.ai/config.json",
					[]string{"mcp", "servers"}, "raph", opencodeServer(commandPath), dryRun)
			},
		},
		{
			Name:   "claude code",
			Binary: "claude",
			LocalConfigPath: func(root string) string {
				return filepath.Join(root, ".mcp.json")
			},
			// User-scope MCP servers live in ~/.claude.json under the same
			// mcpServers key the project .mcp.json uses.
			GlobalConfigPath: homeConfigPath(".claude.json"),
			Write: func(path string, dryRun bool) (bool, error) {
				return upsertJSONServer(path, "", "", []string{"mcpServers"}, "raph", map[string]any{
					"type":    "stdio",
					"command": "raph",
					"args":    []string{"start"},
					"env":     map[string]any{},
				}, dryRun)
			},
		},
		{
			Name:   "codex",
			Binary: "codex",
			LocalConfigPath: func(root string) string {
				return filepath.Join(root, ".codex", "config.toml")
			},
			GlobalConfigPath: homeConfigPath(".codex", "config.toml"),
			Write: func(path string, dryRun bool) (bool, error) {
				return upsertCodexServer(path, dryRun)
			},
		},
		{
			Name:   "cursor",
			Binary: "cursor",
			LocalConfigPath: func(root string) string {
				return filepath.Join(root, ".cursor", "mcp.json")
			},
			GlobalConfigPath: homeConfigPath(".cursor", "mcp.json"),
			Write: func(path string, dryRun bool) (bool, error) {
				return upsertJSONServer(path, "", "", []string{"mcpServers"}, "raph", map[string]any{
					"type":    "stdio",
					"command": "raph",
					"args":    []string{"start"},
					"env":     map[string]any{},
				}, dryRun)
			},
		},
		{
			Name:   "pi",
			Binary: "pi",
			LocalConfigPath: func(root string) string {
				return filepath.Join(root, ".pi", "mcp.json")
			},
			GlobalConfigPath: homeConfigPath(".pi", "mcp.json"),
			Write: func(path string, dryRun bool) (bool, error) {
				return upsertJSONServer(path, "", "", []string{"mcpServers"}, "raph", map[string]any{
					"type":    "stdio",
					"command": "raph",
					"args":    []string{"start"},
					"env":     map[string]any{},
				}, dryRun)
			},
		},
	}

	result := Result{Root: absRoot, Scope: scope}
	for _, spec := range specs {
		binaryPath, err := exec.LookPath(spec.Binary)
		installed := err == nil
		configPath := spec.LocalConfigPath(absRoot)
		if scope == ScopeGlobal {
			configPath, err = spec.GlobalConfigPath()
			if err != nil {
				return Result{}, fmt.Errorf("%s global config path: %w", spec.Name, err)
			}
		}

		pluginPath := ""
		if spec.PluginLocalPath != nil {
			pluginPath = spec.PluginLocalPath(absRoot)
			if scope == ScopeGlobal {
				if spec.PluginGlobalPath == nil {
					return Result{}, fmt.Errorf("%s global plugin path: not configured", spec.Name)
				}
				pluginPath, err = spec.PluginGlobalPath()
				if err != nil {
					return Result{}, fmt.Errorf("%s global plugin path: %w", spec.Name, err)
				}
			}
			// Detect a conflicting plugin before changing this agent's MCP
			// config. A user-modified plugin conflicts for this agent alone,
			// so the remaining agents still receive their MCP entries; other
			// failures (unreadable path, permissions) abort the run.
			if _, pluginErr := writeFileIfChanged(pluginPath, spec.PluginSource, true, legacyOpencodePluginSources...); pluginErr != nil {
				if !errors.Is(pluginErr, errPluginConflict) {
					return Result{}, fmt.Errorf("%s plugin: %w", spec.Name, pluginErr)
				}
				result.Outcomes = append(result.Outcomes, Outcome{
					Name:       spec.Name,
					Binary:     binaryPath,
					Installed:  installed,
					ConfigPath: configPath,
					PluginPath: pluginPath,
					Skipped:    true,
					Message:    "skipped: " + pluginErr.Error(),
				})
				continue
			}
		}

		verbose.Printf("agent=%s installed=%t scope=%s configPath=%s", spec.Name, installed, scope, configPath)
		changed, writeErr := spec.Write(configPath, opts.DryRun)
		if writeErr != nil {
			return Result{}, fmt.Errorf("%s config: %w", spec.Name, writeErr)
		}
		if pluginPath != "" {
			verbose.Printf("agent=%s pluginPath=%s", spec.Name, pluginPath)
			pluginChanged, pluginErr := writeFileIfChanged(pluginPath, spec.PluginSource, opts.DryRun, legacyOpencodePluginSources...)
			if pluginErr != nil {
				return Result{}, fmt.Errorf("%s plugin: %w", spec.Name, pluginErr)
			}
			changed = changed || pluginChanged
		}

		message := "updated"
		if opts.DryRun {
			message = "previewed"
		}
		if !changed {
			message = "already current"
		}
		if !installed {
			message += "; binary missing"
		} else {
			message += "; binary at " + binaryPath
		}

		result.Outcomes = append(result.Outcomes, Outcome{
			Name:       spec.Name,
			Binary:     binaryPath,
			Installed:  installed,
			ConfigPath: configPath,
			PluginPath: pluginPath,
			Changed:    changed,
			Message:    message,
		})
	}

	return result, nil
}

// opencodeGlobalDir returns opencode's user-level config directory. opencode
// reads from the XDG config directory on every platform, not the OS-native
// one.
func opencodeGlobalDir() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "opencode"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "opencode"), nil
}

// errPluginConflict marks a managed plugin file that a user modified. Setup
// reports it as a skipped agent and continues with the remaining agents.
var errPluginConflict = errors.New("has local changes; preserve it and remove or rename it before installing the Raph plugin")

// writeFileIfChanged writes content to path unless the file already matches.
// A file with different bytes is treated as a user modification and reported
// as errPluginConflict, unless the bytes match one of the optional previous
// variants — files an earlier release of this installer shipped — which are
// upgraded in place. Directories are created only when a write is certain, so
// dry runs and no-op runs leave the filesystem untouched.
func writeFileIfChanged(path string, content []byte, dryRun bool, previous ...[]byte) (bool, error) {
	existing, err := os.ReadFile(path)
	if err == nil && bytes.Equal(existing, content) {
		return false, nil
	}
	if err == nil {
		managed := false
		for _, prior := range previous {
			if bytes.Equal(existing, prior) {
				managed = true
				break
			}
		}
		if !managed {
			return false, fmt.Errorf("%s %w", path, errPluginConflict)
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("read %s: %w", path, err)
	}
	if dryRun {
		return true, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, fmt.Errorf("create plugin directory: %w", err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return false, fmt.Errorf("write %s: %w", path, err)
	}
	return true, nil
}

// upsertJSONServer writes serverValue under the container path (for example
// ["mcp", "servers"] or ["mcpServers"]) in the JSON file at path. When the
// container is nested, a same-named entry directly under the first container
// key is a v1-era placement and is removed, so the v2 entry fully replaces
// it. Directories are created only when a write is certain, so dry runs and
// no-op runs leave the filesystem untouched.
func upsertJSONServer(path string, schemaKey string, schemaValue string, containerPath []string, serverName string, serverValue map[string]any, dryRun bool) (bool, error) {
	// Round-trip the desired value through JSON so the DeepEqual below compares
	// like with like: values parsed from disk are map[string]any/[]any/float64,
	// while literals here carry Go types ([]string, int). Without this the
	// comparison never matches and every run reports "updated".
	normalized, err := normalizeJSONValue(serverValue)
	if err != nil {
		return false, fmt.Errorf("normalize %s server entry: %w", serverName, err)
	}
	serverValue, _ = normalized.(map[string]any)

	root := map[string]any{}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &root); err != nil {
			return false, fmt.Errorf("parse %s: %w", path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("read %s: %w", path, err)
	}

	changed := false
	if schemaKey != "" {
		if existing, ok := root[schemaKey]; !ok || existing != schemaValue {
			root[schemaKey] = schemaValue
			changed = true
		}
	}

	current := root
	for i, key := range containerPath {
		// Migrate a v1-era entry (server names placed directly under the
		// first container key) out of the way before installing the v2 one.
		if i == 0 && len(containerPath) > 1 {
			if parent, ok := current[key].(map[string]any); ok {
				if _, stale := parent[serverName]; stale {
					delete(parent, serverName)
					changed = true
				}
			}
		}
		child, _ := current[key].(map[string]any)
		if child == nil {
			child = map[string]any{}
			current[key] = child
			changed = true
		}
		current = child
	}

	if existing, ok := current[serverName]; !ok || !reflect.DeepEqual(existing, serverValue) {
		current[serverName] = serverValue
		changed = true
	}

	if !changed {
		return false, nil
	}
	if dryRun {
		return true, nil
	}

	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return false, fmt.Errorf("encode %s: %w", path, err)
	}
	data = append(data, '\n')
	// Create the directory only once a write is certain, so dry runs and
	// no-op runs leave the filesystem untouched.
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, fmt.Errorf("create config directory: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return false, fmt.Errorf("write %s: %w", path, err)
	}
	return true, nil
}

// homeConfigPath returns a resolver for a config file rooted at the user's
// home directory, e.g. homeConfigPath(".cursor", "mcp.json").
func homeConfigPath(elem ...string) func() (string, error) {
	return func() (string, error) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		return filepath.Join(append([]string{home}, elem...)...), nil
	}
}

func normalizeJSONValue(value any) (any, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func upsertCodexServer(path string, dryRun bool) (bool, error) {
	section := strings.Join([]string{
		"[mcp_servers.raph]",
		`command = "raph"`,
		`args = ["start"]`,
		"",
	}, "\n")

	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("read %s: %w", path, err)
	}
	if err == nil && (strings.Contains(string(data), "[mcp_servers.raph]") || strings.Contains(string(data), "[mcp_servers.\"raph\"]")) {
		return false, nil
	}

	if dryRun {
		return true, nil
	}

	var next []byte
	if len(data) == 0 {
		next = []byte(section)
	} else {
		next = append(append(append([]byte(strings.TrimRight(string(data), "\n")), '\n'), []byte(section)...), '\n')
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, fmt.Errorf("create config directory: %w", err)
	}
	if err := os.WriteFile(path, next, 0o644); err != nil {
		return false, fmt.Errorf("write %s: %w", path, err)
	}
	return true, nil
}
