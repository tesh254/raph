package main

import (
	"strings"
	"testing"
)

func TestSelectBump(t *testing.T) {
	tests := []struct {
		name    string
		labels  []string
		want    string
		wantErr string
	}{
		{name: "major", labels: []string{"release:major"}, want: bumpMajor},
		{name: "minor", labels: []string{"release:minor"}, want: bumpMinor},
		{name: "patch", labels: []string{"release:patch"}, want: bumpPatch},
		{
			name:   "ignores unrelated labels",
			labels: []string{"bug", "release:minor", "documentation"},
			want:   bumpMinor,
		},
		{
			name:   "duplicate label counts once",
			labels: []string{"release:patch", "release:patch"},
			want:   bumpPatch,
		},
		{
			name:    "missing label",
			labels:  nil,
			wantErr: "found: none",
		},
		{
			name:    "conflicting labels",
			labels:  []string{"release:patch", "release:major"},
			wantErr: "found: release:major, release:patch",
		},
		{
			name:    "unknown release-like label is ignored",
			labels:  []string{"release:hotfix"},
			wantErr: "found: none",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectBump(tt.labels)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("selectBump(%v) error = %v, want containing %q", tt.labels, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("selectBump(%v) unexpected error: %v", tt.labels, err)
			}
			if got != tt.want {
				t.Fatalf("selectBump(%v) = %q, want %q", tt.labels, got, tt.want)
			}
		})
	}
}

func TestNextTag(t *testing.T) {
	tests := []struct {
		name    string
		tags    []string
		bump    string
		want    string
		wantErr bool
	}{
		{name: "first patch", tags: nil, bump: bumpPatch, want: "v0.0.1"},
		{name: "first minor", tags: nil, bump: bumpMinor, want: "v0.1.0"},
		{name: "first major", tags: nil, bump: bumpMajor, want: "v1.0.0"},
		{name: "patch from existing", tags: []string{"v0.9.1"}, bump: bumpPatch, want: "v0.9.2"},
		{name: "minor from existing", tags: []string{"v0.9.1"}, bump: bumpMinor, want: "v0.10.0"},
		{name: "major from existing", tags: []string{"v0.9.1"}, bump: bumpMajor, want: "v1.0.0"},
		{
			name: "numeric ordering not lexical",
			tags: []string{"v0.9.1", "v0.2.0", "v0.10.0"},
			bump: bumpPatch,
			want: "v0.10.1",
		},
		{
			name: "prerelease tags ignored",
			tags: []string{"v0.9.1", "v1.0.0-rc.1"},
			bump: bumpPatch,
			want: "v0.9.2",
		},
		{
			name: "non-semver tags ignored",
			tags: []string{"nightly", "v2", "v1.2.3.4", "v0.9.1"},
			bump: bumpMinor,
			want: "v0.10.0",
		},
		{name: "unknown bump", tags: []string{"v0.9.1"}, bump: "hotfix", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := nextTag(tt.tags, tt.bump)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("nextTag(%v, %q) = %q, want error", tt.tags, tt.bump, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("nextTag(%v, %q) unexpected error: %v", tt.tags, tt.bump, err)
			}
			if got != tt.want {
				t.Fatalf("nextTag(%v, %q) = %q, want %q", tt.tags, tt.bump, got, tt.want)
			}
		})
	}
}

func TestParseLabels(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    []string
		wantErr bool
	}{
		{name: "empty", value: ""},
		{name: "null from a non pull request event", value: "null"},
		{name: "array", value: `["release:minor","bug"]`, want: []string{"release:minor", "bug"}},
		{name: "label containing a comma stays intact", value: `["x,release:major"]`, want: []string{"x,release:major"}},
		{name: "invalid json", value: `release:major`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseLabels(tt.value)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseLabels(%q) = %v, want error", tt.value, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseLabels(%q) unexpected error: %v", tt.value, err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("parseLabels(%q) = %v, want %v", tt.value, got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("parseLabels(%q) = %v, want %v", tt.value, got, tt.want)
				}
			}
		})
	}
}

func TestResolveBump(t *testing.T) {
	tests := []struct {
		name      string
		labels    []string
		labelsSet bool
		bump      string
		bumpSet   bool
		want      string
		wantErr   string
	}{
		{name: "labels only", labels: []string{"release:minor"}, labelsSet: true, want: bumpMinor},
		{
			name:      "empty label list still reports the label error",
			labelsSet: true,
			wantErr:   "found: none",
		},
		{name: "manual bump only", bump: bumpPatch, bumpSet: true, want: bumpPatch},
		{name: "neither", wantErr: "provide exactly one"},
		{
			name:      "both",
			labels:    []string{"release:minor"},
			labelsSet: true,
			bump:      bumpPatch,
			bumpSet:   true,
			wantErr:   "provide exactly one",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveBump(tt.labels, tt.labelsSet, tt.bump, tt.bumpSet)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("resolveBump() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveBump() unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("resolveBump() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseTag(t *testing.T) {
	tests := []struct {
		tag  string
		want version
		ok   bool
	}{
		{tag: "v0.9.1", want: version{0, 9, 1}, ok: true},
		{tag: "v10.0.3", want: version{10, 0, 3}, ok: true},
		{tag: "0.9.1", ok: false},
		{tag: "v0.9", ok: false},
		{tag: "v0.9.1-rc.1", ok: false},
		{tag: "v01.2.3", ok: false},
		{tag: "v1.02.3", ok: false},
		{tag: "v1.2.03", ok: false},
		{tag: "v0.9.x", ok: false},
		{tag: "", ok: false},
	}
	for _, tt := range tests {
		got, ok := parseTag(tt.tag)
		if ok != tt.ok || got != tt.want {
			t.Fatalf("parseTag(%q) = (%v, %v), want (%v, %v)", tt.tag, got, ok, tt.want, tt.ok)
		}
	}
}
