package herdrsetup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const layoutFixture = `{"id":"root","type":"row","theme":"keep","children":[{"id":"work","type":"column","children":[{"id":"tabs-row","type":"row","children":[{"id":"tabs","type":"block","content":{"mod":"tabs"}},{"id":"skillshare-toggle","type":"block","content":{"mod":"skillshare","props":{"role":"toggle"}}}]},{"id":"work-body","type":"row","children":[{"id":"main","type":"block","content":{"tab":"active"}},{"id":"skillshare-panel","type":"column","children":[{"id":"skillshare","type":"block","content":{"mod":"skillshare"}}]}]}]}]}`

func testHome(t *testing.T, name string) string {
	t.Helper()
	p := t.TempDir()
	if e := os.MkdirAll(filepath.Join(p, "layouts"), 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(p, "shared.json"), []byte(`{"layout":"`+name+`"}`), 0644); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(p, "layouts", name+".json"), []byte(layoutFixture), 0644); e != nil {
		t.Fatal(e)
	}
	return p
}
func setup(t *testing.T, h string, dry bool) (Result, error) {
	t.Helper()
	return Setup(Options{Home: h, DryRun: dry, Command: filepath.Join(h, "missing-herdr-app")})
}
func TestSetupPreservesSkillshareAndIsIdempotent(t *testing.T) {
	h := testHome(t, "custom")
	path := filepath.Join(h, "layouts", "custom.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := setup(t, h, true)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.LayoutChanged || !preview.ModChanged {
		t.Fatalf("bad preview: %+v", preview)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatal("dry run changed layout")
	}
	if _, err = os.Stat(filepath.Join(h, "mods")); !os.IsNotExist(err) {
		t.Fatal("dry run created files")
	}
	first, err := setup(t, h, false)
	if err != nil {
		t.Fatal(err)
	}
	if !first.LayoutChanged || !first.ModChanged {
		t.Fatalf("first setup: %+v", first)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var tree map[string]any
	if err = json.Unmarshal(data, &tree); err != nil {
		t.Fatal(err)
	}
	if tree["theme"] != "keep" || find(tree, func(n map[string]any) bool { return id(n) == "skillshare-toggle" && isMod(n, "skillshare") }) == nil || find(tree, func(n map[string]any) bool { return id(n) == "skillshare-panel" }) == nil {
		t.Fatal("unrelated layout was not preserved")
	}
	for _, name := range []string{"raph-toggle", "raph-panel", "raph"} {
		if find(tree, func(n map[string]any) bool { return id(n) == name }) == nil {
			t.Fatalf("missing %s", name)
		}
	}
	again, err := setup(t, h, false)
	if err != nil {
		t.Fatal(err)
	}
	if again.LayoutChanged || again.ModChanged {
		t.Fatalf("repeat is not a no-op: %+v", again)
	}
	same, _ := os.ReadFile(path)
	if !reflect.DeepEqual(data, same) {
		t.Fatal("repeat rewrote layout")
	}
}
func TestSetupRejectsModifiedModWithoutChangingLayout(t *testing.T) {
	h := testHome(t, "custom")
	if _, e := setup(t, h, false); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(h, "mods", "raph", "main.js")
	if e := os.WriteFile(p, []byte("local edit"), 0644); e != nil {
		t.Fatal(e)
	}
	layout := filepath.Join(h, "layouts", "custom.json")
	before, _ := os.ReadFile(layout)
	_, e := setup(t, h, false)
	if e == nil || !strings.Contains(e.Error(), "local changes") {
		t.Fatalf("expected conflict, got %v", e)
	}
	after, _ := os.ReadFile(layout)
	if string(before) != string(after) {
		t.Fatal("layout changed on conflict")
	}
	v, _ := os.ReadFile(p)
	if string(v) != "local edit" {
		t.Fatal("modified mod overwritten")
	}
}
func TestSetupRejectsForeignLayoutID(t *testing.T) {
	h := testHome(t, "custom")
	p := filepath.Join(h, "layouts", "custom.json")
	v := strings.Replace(layoutFixture, `"skillshare-toggle"`, `"raph-toggle"`, 1)
	if e := os.WriteFile(p, []byte(v), 0644); e != nil {
		t.Fatal(e)
	}
	if _, e := setup(t, h, false); e == nil || !strings.Contains(e.Error(), "belongs to another") {
		t.Fatalf("expected layout conflict: %v", e)
	}
	if _, e := os.Stat(filepath.Join(h, "mods")); !os.IsNotExist(e) {
		t.Fatal("files written on conflict")
	}
}
func TestShippedLayoutRequiresRunningHerdr(t *testing.T) {
	h := testHome(t, "main")
	if _, e := setup(t, h, false); e == nil || !strings.Contains(e.Error(), "start Herdr") {
		t.Fatalf("expected clone requirement: %v", e)
	}
}
func TestUpdateOnlyTouchesOwnedModFiles(t *testing.T) {
	h := testHome(t, "custom")
	if _, e := setup(t, h, false); e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(h, "mods", "raph")
	if e := os.WriteFile(filepath.Join(dir, "custom.txt"), []byte("keep"), 0644); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(dir, "model.js")
	old := []byte("old shipped content")
	if e := os.WriteFile(p, old, 0644); e != nil {
		t.Fatal(e)
	}
	m := manifest{Files: map[string]string{}}
	data, e := os.ReadFile(filepath.Join(dir, marker))
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(data, &m); e != nil {
		t.Fatal(e)
	}
	m.Files["model.js"] = hash(old)
	data, _ = json.Marshal(m)
	if e = os.WriteFile(filepath.Join(dir, marker), data, 0644); e != nil {
		t.Fatal(e)
	}
	res, e := setup(t, h, false)
	if e != nil {
		t.Fatal(e)
	}
	if !res.ModChanged || res.LayoutChanged {
		t.Fatalf("bad update: %+v", res)
	}
	if v, _ := os.ReadFile(filepath.Join(dir, "custom.txt")); string(v) != "keep" {
		t.Fatal("custom file altered")
	}
}
