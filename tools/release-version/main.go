// Command release-version selects the next semantic version tag for a release.
//
// The bump comes from exactly one release label on a merged pull request, or
// from an explicit bump for a manual dispatch. Existing tags are parsed
// numerically so v0.10.0 sorts after v0.9.1, and prerelease or non-semver tags
// do not influence the next stable version.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

const (
	bumpMajor = "major"
	bumpMinor = "minor"
	bumpPatch = "patch"
)

var releaseLabels = map[string]string{
	"release:major": bumpMajor,
	"release:minor": bumpMinor,
	"release:patch": bumpPatch,
}

type version struct {
	major int
	minor int
	patch int
}

func (v version) String() string {
	return fmt.Sprintf("v%d.%d.%d", v.major, v.minor, v.patch)
}

// selectBump returns the bump requested by exactly one release label.
// Labels outside release:major, release:minor and release:patch are ignored.
func selectBump(labels []string) (string, error) {
	selected := make([]string, 0, 1)
	seen := make(map[string]bool, len(labels))
	for _, label := range labels {
		label = strings.TrimSpace(label)
		if _, ok := releaseLabels[label]; !ok || seen[label] {
			continue
		}
		seen[label] = true
		selected = append(selected, label)
	}
	if len(selected) != 1 {
		found := "none"
		if len(selected) > 0 {
			sort.Strings(selected)
			found = strings.Join(selected, ", ")
		}
		return "", fmt.Errorf("merged pull request requires exactly one release label (release:major, release:minor, release:patch); found: %s", found)
	}
	return releaseLabels[selected[0]], nil
}

// parseTag parses a stable semantic version tag such as v1.2.3.
// Prerelease builds and any other tag shape are rejected.
func parseTag(tag string) (version, bool) {
	tag = strings.TrimSpace(tag)
	if !strings.HasPrefix(tag, "v") {
		return version{}, false
	}
	parts := strings.Split(strings.TrimPrefix(tag, "v"), ".")
	if len(parts) != 3 {
		return version{}, false
	}
	numbers := make([]int, 3)
	for i, part := range parts {
		if part == "" || (len(part) > 1 && part[0] == '0') || strings.Trim(part, "0123456789") != "" {
			return version{}, false
		}
		number, err := strconv.Atoi(part)
		if err != nil {
			return version{}, false
		}
		numbers[i] = number
	}
	return version{major: numbers[0], minor: numbers[1], patch: numbers[2]}, true
}

// latestVersion returns the highest stable semantic version among tags.
func latestVersion(tags []string) (version, bool) {
	var latest version
	found := false
	for _, tag := range tags {
		current, ok := parseTag(tag)
		if !ok {
			continue
		}
		if !found || compare(current, latest) > 0 {
			latest = current
			found = true
		}
	}
	return latest, found
}

func compare(a, b version) int {
	switch {
	case a.major != b.major:
		return a.major - b.major
	case a.minor != b.minor:
		return a.minor - b.minor
	default:
		return a.patch - b.patch
	}
}

// nextTag applies bump to the highest stable tag, starting from v0.0.0.
func nextTag(tags []string, bump string) (string, error) {
	current, _ := latestVersion(tags)
	switch bump {
	case bumpMajor:
		current = version{major: current.major + 1}
	case bumpMinor:
		current = version{major: current.major, minor: current.minor + 1}
	case bumpPatch:
		current = version{major: current.major, minor: current.minor, patch: current.patch + 1}
	default:
		return "", fmt.Errorf("unknown bump %q; want major, minor or patch", bump)
	}
	return current.String(), nil
}

func splitList(value string) []string {
	var items []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

// parseLabels reads the JSON array the workflow produces with toJSON, so
// label names containing commas or spaces stay intact.
func parseLabels(value string) ([]string, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "null" {
		return nil, nil
	}
	var labels []string
	if err := json.Unmarshal([]byte(value), &labels); err != nil {
		return nil, fmt.Errorf("invalid -labels JSON array: %w", err)
	}
	return labels, nil
}

// resolveBump decides between label-driven and manual bumps. The flags are
// tracked by presence, so an explicitly empty label list still reports the
// missing-label error instead of "no mode provided".
func resolveBump(labels []string, labelsSet bool, bump string, bumpSet bool) (string, error) {
	if labelsSet == bumpSet {
		return "", errors.New("provide exactly one of -labels or -bump")
	}
	if bumpSet {
		return strings.TrimSpace(bump), nil
	}
	return selectBump(labels)
}

func main() {
	labels := flag.String("labels", "", "JSON array of release labels from a merged pull request")
	bump := flag.String("bump", "", "explicit bump for a manual release: major, minor or patch")
	tags := flag.String("tags", "", "comma-separated existing tags")
	flag.Parse()

	labelsSet, bumpSet := false, false
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "labels":
			labelsSet = true
		case "bump":
			bumpSet = true
		}
	})

	labelList, err := parseLabels(*labels)
	if err != nil {
		fmt.Fprintf(os.Stderr, "release-version: %v\n", err)
		os.Exit(1)
	}
	bumpValue, err := resolveBump(labelList, labelsSet, *bump, bumpSet)
	if err != nil {
		fmt.Fprintf(os.Stderr, "release-version: %v\n", err)
		os.Exit(1)
	}
	tag, err := nextTag(splitList(*tags), bumpValue)
	if err != nil {
		fmt.Fprintf(os.Stderr, "release-version: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(tag)
}
