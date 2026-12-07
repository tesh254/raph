// Package herdrsetup installs the bundled Raph mod into an existing Herdr layout.
package herdrsetup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	raphmod "raph/herdr/raph"
)

var files = []string{"main.js", "model.js", "mod.json"}

const marker = ".raph-install.json"

type manifest struct {
	Files map[string]string `json:"files"`
}
type Options struct {
	Home    string
	DryRun  bool
	Command string
}
type Result struct {
	Home, Layout, TargetLayout               string
	Clone, ModChanged, LayoutChanged, DryRun bool
}

func hash(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }
func regular(path string) error {
	s, e := os.Lstat(path)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	if !s.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	return nil
}
func appHome() (string, error) {
	if v := strings.TrimSpace(os.Getenv("HERDR_APP_HOME")); v != "" {
		return filepath.Abs(v)
	}
	h, e := os.UserHomeDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(h, ".config", "herdr-app"), nil
}
func currentLayout(home, command string) (string, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, command, "status")
	cmd.Env = append(os.Environ(), "HERDR_APP_HOME="+home)
	out, err := cmd.Output()
	// A successful status command means Herdr is running, even when it does
	// not include the layout name in its response; the layout then comes from
	// shared.json below.
	running := err == nil
	if running {
		var v struct {
			Layout string `json:"layout"`
		}
		if json.Unmarshal(out, &v) == nil && v.Layout != "" {
			return v.Layout, true, nil
		}
	}
	data, err := os.ReadFile(filepath.Join(home, "shared.json"))
	if err != nil {
		return "", false, fmt.Errorf("cannot determine current Herdr layout: %w", err)
	}
	var v struct {
		Layout string `json:"layout"`
	}
	if err = json.Unmarshal(data, &v); err != nil || v.Layout == "" {
		return "", false, fmt.Errorf("cannot determine current Herdr layout from shared.json")
	}
	return v.Layout, running, nil
}
func validName(n string) bool {
	return n != "" && n != "." && n != ".." && filepath.Base(n) == n && !strings.ContainsAny(n, `/\\`)
}
func readLayout(path string) (map[string]any, []byte, error) {
	if err := regular(path); err != nil {
		return nil, nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var v map[string]any
	if err = json.Unmarshal(data, &v); err != nil {
		return nil, nil, fmt.Errorf("invalid layout %s: %w", path, err)
	}
	return v, data, nil
}
func find(n map[string]any, pred func(map[string]any) bool) map[string]any {
	if pred(n) {
		return n
	}
	for _, v := range children(n) {
		if c, ok := v.(map[string]any); ok {
			if x := find(c, pred); x != nil {
				return x
			}
		}
	}
	return nil
}
func children(n map[string]any) []any { v, _ := n["children"].([]any); return v }
func countID(n map[string]any, want string) int {
	count := 0
	if id(n) == want {
		count++
	}
	for _, child := range children(n) {
		if c, ok := child.(map[string]any); ok {
			count += countID(c, want)
		}
	}
	return count
}
func isMod(n map[string]any, mod string) bool {
	c, _ := n["content"].(map[string]any)
	return c["mod"] == mod
}
func id(n map[string]any) string { s, _ := n["id"].(string); return s }
func hasOwned(n map[string]any, role string) bool {
	if n == nil {
		return false
	}
	if role == "toggle" {
		c, _ := n["content"].(map[string]any)
		p, _ := c["props"].(map[string]any)
		return isMod(n, "raph") && p["role"] == "toggle"
	}
	return find(n, func(c map[string]any) bool { return isMod(c, "raph") && id(c) == "raph" }) != nil
}
func place(root map[string]any) (bool, error) {
	for _, name := range []string{"raph-toggle", "raph-panel", "raph"} {
		if countID(root, name) > 1 {
			return false, fmt.Errorf("layout has duplicate %s IDs; resolve the conflict before installing", name)
		}
	}
	toggle := find(root, func(n map[string]any) bool { return id(n) == "raph-toggle" })
	panel := find(root, func(n map[string]any) bool { return id(n) == "raph-panel" })
	if toggle != nil && !hasOwned(toggle, "toggle") {
		return false, fmt.Errorf("layout ID raph-toggle belongs to another component")
	}
	if panel != nil && !hasOwned(panel, "panel") {
		return false, fmt.Errorf("layout ID raph-panel belongs to another component")
	}
	if x := find(root, func(n map[string]any) bool { return id(n) == "raph" }); x != nil && (panel == nil || find(panel, func(n map[string]any) bool { return id(n) == "raph" }) == nil) {
		return false, fmt.Errorf("layout ID raph belongs to another component")
	}
	if toggle != nil && panel != nil {
		return false, nil
	}
	// Locate the existing tab bar and a row containing the work area, outside the per-space panel stack.
	tabs := find(root, func(n map[string]any) bool { return isMod(n, "tabs") || isMod(n, "sheet-tabs") })
	if tabs == nil {
		return false, fmt.Errorf("cannot find a supported Herdr tab bar in this layout")
	}
	tabsID := id(tabs)
	if tabsID == "" {
		return false, fmt.Errorf("tab bar must have an ID")
	}
	parent := find(root, func(n map[string]any) bool {
		for _, v := range children(n) {
			if c, ok := v.(map[string]any); ok && id(c) == tabsID {
				return true
			}
		}
		return false
	})
	work := find(root, func(n map[string]any) bool { return id(n) == "work-body" && n["type"] == "row" })
	if work == nil {
		work = find(root, func(n map[string]any) bool {
			if n["type"] != "row" {
				return false
			}
			for _, v := range children(n) {
				if c, ok := v.(map[string]any); ok && id(c) == "main" {
					return true
				}
			}
			return false
		})
	}
	if work == nil || parent == nil {
		return false, fmt.Errorf("cannot find a safe work-area row for the Raph panel")
	}
	if toggle == nil {
		props := map[string]any{"role": "toggle"}
		before := runtime.GOOS != "darwin" && root["titlebar"] == "none"
		if before {
			props["side"] = "left"
		}
		node := map[string]any{"id": "raph-toggle", "type": "block", "content": map[string]any{"mod": "raph", "props": props}, "size": map[string]any{"px": 80}}
		if parent["type"] == "row" {
			arr := children(parent)
			next := make([]any, 0, len(arr)+1)
			for _, v := range arr {
				c, _ := v.(map[string]any)
				if id(c) == tabsID && before {
					next = append(next, node)
				}
				next = append(next, v)
				if id(c) == tabsID && !before {
					next = append(next, node)
				}
			}
			parent["children"] = next
		} else {
			if find(root, func(n map[string]any) bool { return id(n) == "raph-tab-row" }) != nil {
				return false, fmt.Errorf("layout ID raph-tab-row already exists")
			}
			wrapper := map[string]any{"id": "raph-tab-row", "type": "row", "resizable": false}
			if size, ok := tabs["size"]; ok {
				wrapper["size"] = size
				delete(tabs, "size")
			}
			arr := []any{tabs, node}
			if before {
				arr = []any{node, tabs}
			}
			wrapper["children"] = arr
			list := children(parent)
			for i, v := range list {
				if c, ok := v.(map[string]any); ok && id(c) == tabsID {
					list[i] = wrapper
					break
				}
			}
			parent["children"] = list
		}
	}
	if panel == nil {
		work["children"] = append(children(work), map[string]any{"id": "raph-panel", "type": "column", "children": []any{map[string]any{"id": "raph", "type": "block", "content": map[string]any{"mod": "raph"}}}, "size": map[string]any{"px": 400}, "min": 320, "max": 720})
	}
	return true, nil
}
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".raph-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0644); err == nil {
		_, err = f.Write(data)
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(name, path)
}

// cloneCandidate returns the n-th candidate clone name for a shipped layout:
// "<layout>-raph" for n == 0, then "<layout>-raph-2", "<layout>-raph-3", ...
func cloneCandidate(layout string, n int) string {
	base := layout + "-raph"
	if n == 0 {
		return base
	}
	return fmt.Sprintf("%s-%d", base, n+1)
}

// freeCloneCandidate returns the first candidate clone name at or after index
// from whose layout file does not exist, along with that index.
func freeCloneCandidate(home, layout string, from int) (string, int, error) {
	for n := from; ; n++ {
		name := cloneCandidate(layout, n)
		_, e := os.Lstat(filepath.Join(home, "layouts", name+".json"))
		if errors.Is(e, os.ErrNotExist) {
			return name, n, nil
		}
		if e != nil {
			return "", 0, e
		}
	}
}

// Setup installs or updates the bundled files and adds only Raph's layout nodes.
func Setup(opt Options) (Result, error) {
	home := opt.Home
	var err error
	if home == "" {
		home, err = appHome()
	} else {
		home, err = filepath.Abs(home)
	}
	if err != nil {
		return Result{}, err
	}
	info, err := os.Stat(home)
	if err != nil || !info.IsDir() {
		return Result{}, fmt.Errorf("Herdr home %s is unavailable; install or start Herdr first", home)
	}
	command := opt.Command
	if command == "" {
		command = "herdr-app"
	}
	layout, running, err := currentLayout(home, command)
	if err != nil {
		return Result{}, err
	}
	if !validName(layout) {
		return Result{}, fmt.Errorf("invalid Herdr layout name %q", layout)
	}
	path := filepath.Join(home, "layouts", layout+".json")
	tree, original, err := readLayout(path)
	if err != nil {
		return Result{}, err
	}
	changed, err := place(tree)
	if err != nil {
		return Result{}, err
	}
	clone := changed && (layout == "main" || layout == "terminals" || layout == "win98")
	target := layout
	var candidate int
	if clone {
		if !running && !opt.DryRun {
			return Result{}, fmt.Errorf("layout %q is shipped by Herdr; start Herdr so it can be safely cloned", layout)
		}
		target, candidate, err = freeCloneCandidate(home, layout, 0)
		if err != nil {
			return Result{}, err
		}
	}
	dir := filepath.Join(home, "mods", "raph")
	if s, e := os.Lstat(dir); e == nil && !s.IsDir() {
		return Result{}, fmt.Errorf("%s is not a directory", dir)
	} else if e != nil && !errors.Is(e, os.ErrNotExist) {
		return Result{}, e
	}
	old := manifest{}
	markerPath := filepath.Join(dir, marker)
	if err = regular(markerPath); err != nil {
		return Result{}, err
	}
	md, err := os.ReadFile(markerPath)
	if err == nil {
		if json.Unmarshal(md, &old) != nil || old.Files == nil {
			return Result{}, fmt.Errorf("invalid Raph installation record %s", markerPath)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Result{}, err
	}
	wanted := manifest{Files: map[string]string{}}
	payload := map[string][]byte{}
	previous := map[string][]byte{}
	modChanged := false
	for _, name := range files {
		data, e := raphmod.Files.ReadFile("mods/raph/" + name)
		if e != nil {
			return Result{}, e
		}
		payload[name] = data
		wanted.Files[name] = hash(data)
		dst := filepath.Join(dir, name)
		if e = regular(dst); e != nil {
			return Result{}, e
		}
		existing, e := os.ReadFile(dst)
		if errors.Is(e, os.ErrNotExist) {
			previous[name] = nil
			modChanged = true
			continue
		}
		if e != nil {
			return Result{}, e
		}
		previous[name] = existing
		if bytes.Equal(existing, data) {
			continue
		}
		if old.Files[name] == "" || hash(existing) != old.Files[name] {
			return Result{}, fmt.Errorf("%s has local changes or belongs to another mod; preserve it and resolve the conflict before retrying", dst)
		}
		modChanged = true
	}
	if old.Files == nil {
		entries, e := os.ReadDir(dir)
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return Result{}, e
		}
		for _, entry := range entries {
			known := false
			for _, name := range files {
				if entry.Name() == name {
					known = true
				}
			}
			if !known {
				return Result{}, fmt.Errorf("%s already contains an unrecognized mod; preserve it and resolve the conflict", dir)
			}
		}
		modChanged = true
	}
	// A stale record must be repaired even when every payload already matches
	// the bundle: otherwise a later upgrade compares on-disk payloads against
	// the outdated hashes and reports Raph's own files as local changes. This
	// also covers a crashed upgrade whose payload writes landed but whose
	// record write did not.
	recordChanged := false
	if old.Files != nil {
		if len(old.Files) != len(wanted.Files) {
			recordChanged = true
		} else {
			for name, want := range wanted.Files {
				if old.Files[name] != want {
					recordChanged = true
					break
				}
			}
		}
	}
	result := Result{Home: home, Layout: layout, TargetLayout: target, Clone: clone, ModChanged: modChanged, LayoutChanged: changed, DryRun: opt.DryRun}
	if opt.DryRun || (!changed && !modChanged && !recordChanged) {
		return result, nil
	}
	// Refuse to overwrite a layout changed since the preview was constructed.
	now, e := os.ReadFile(path)
	if e != nil {
		return Result{}, e
	}
	if !bytes.Equal(now, original) {
		return Result{}, fmt.Errorf("layout changed while preparing the install; retry")
	}
	if current, _, e := currentLayout(home, command); e != nil || current != layout {
		return Result{}, fmt.Errorf("active Herdr layout changed while preparing the install; retry")
	}
	if clone {
		// Herdr can know layout names that no longer have a layout file, so a
		// name the file probe found free may still be rejected. Advance to the
		// next candidate name and retry; attempts are bounded so a real error
		// still surfaces instead of setup stalling on one target.
		for attempt := 0; ; attempt++ {
			arg, _ := json.Marshal(map[string]string{"name": layout, "as": target})
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			cmd := exec.CommandContext(ctx, command, "do", "layout.clone", string(arg))
			cmd.Env = append(os.Environ(), "HERDR_APP_HOME="+home)
			out, e := cmd.CombinedOutput()
			cancel()
			if e == nil {
				// A retry may have settled on a different name than the
				// preview; report the layout Herdr actually created.
				result.TargetLayout = target
				break
			}
			// Only a failure that mentions the target name is plausibly a
			// name collision; any other Herdr failure returns immediately
			// instead of burning the remaining attempts on it.
			if attempt == 4 || !strings.Contains(strings.ToLower(string(out)), strings.ToLower(target)) {
				return Result{}, fmt.Errorf("clone Herdr layout: %w: %s", e, strings.TrimSpace(string(out)))
			}
			target, candidate, e = freeCloneCandidate(home, layout, candidate+1)
			if e != nil {
				return Result{}, e
			}
		}
		path = filepath.Join(home, "layouts", target+".json")
		tree, original, err = readLayout(path)
		if err != nil {
			return Result{}, fmt.Errorf("read cloned layout %q: %w", target, err)
		}
		changed, err = place(tree)
		if err != nil {
			return Result{}, err
		}
	}
	// The mod payloads and install record are committed before the layout. If
	// any later commit step fails, restore the previous mod state so a partial
	// install cannot linger and make the next upgrade report Raph's own files
	// as local changes.
	rollback := func() {
		for _, name := range files {
			dst := filepath.Join(dir, name)
			if previous[name] == nil {
				_ = os.Remove(dst)
				continue
			}
			_ = writeAtomic(dst, previous[name])
		}
		if md == nil {
			_ = os.Remove(markerPath)
			return
		}
		_ = writeAtomic(markerPath, md)
	}
	fail := func(err error) (Result, error) {
		if modChanged {
			rollback()
		}
		return Result{}, err
	}
	if modChanged {
		for _, name := range []string{"model.js", "mod.json", "main.js"} {
			if err = writeAtomic(filepath.Join(dir, name), payload[name]); err != nil {
				return fail(err)
			}
		}
	}
	if modChanged || recordChanged {
		b, _ := json.MarshalIndent(wanted, "", "  ")
		if err = writeAtomic(markerPath, append(b, '\n')); err != nil {
			return fail(err)
		}
	}
	if changed {
		current, e := os.ReadFile(path)
		if e != nil {
			return fail(e)
		}
		if !bytes.Equal(current, original) {
			return fail(fmt.Errorf("layout changed while installing the mod; retry"))
		}
		b, e := json.MarshalIndent(tree, "", "  ")
		if e != nil {
			return fail(e)
		}
		if err = writeAtomic(path, append(b, '\n')); err != nil {
			return fail(err)
		}
	}
	return result, nil
}
