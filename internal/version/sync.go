package version

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// VersionFile is the authoritative version source at the repository root.
const VersionFile = "VERSION"

type sourceFile struct {
	path string
	re   *regexp.Regexp
}

var sourceFiles = []sourceFile{
	{path: "Taskfile.yml", re: regexp.MustCompile(`(?m)^(  VERSION: )(\S+)$`)},
	{path: "web/package.json", re: regexp.MustCompile(`(?m)^(  "version": ")([^"]*)(",?)$`)},
	{path: "api/openapi.yaml", re: regexp.MustCompile(`(?m)^(  version: )(\S+)$`)},
}

// Change describes one version declaration that will be rewritten.
type Change struct {
	Path string
	Old  string
	New  string
}

type pendingWrite struct {
	path    string
	content []byte
	mode    os.FileMode
}

type plan struct {
	changes []Change
	writes  []pendingWrite
}

// ReadCurrent reads the authoritative version from root/VERSION.
func ReadCurrent(root string) (Version, error) {
	path := filepath.Join(root, VersionFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return Version{}, fmt.Errorf("read %s: %w", VersionFile, err)
	}
	current, err := Parse(string(data))
	if err != nil {
		return Version{}, fmt.Errorf("%s: %w", VersionFile, err)
	}
	return current, nil
}

// Check verifies that every declared version matches root/VERSION.
func Check(root string) error {
	current, err := ReadCurrent(root)
	if err != nil {
		return err
	}

	mismatches := make([]string, 0)
	for _, source := range sourceFiles {
		declared, err := readDeclared(root, source)
		if err != nil {
			return err
		}
		if declared.Compare(current) != 0 {
			mismatches = append(mismatches, fmt.Sprintf("%s has %s", source.path, declared))
		}
	}

	changelogMismatch, err := checkChangelog(root, current)
	if err != nil {
		return err
	}
	if changelogMismatch != "" {
		mismatches = append(mismatches, changelogMismatch)
	}

	if len(mismatches) > 0 {
		return fmt.Errorf("version mismatch: %s is %s; %s", VersionFile, current, strings.Join(mismatches, ", "))
	}
	return nil
}

// checkChangelog verifies that the newest CHANGELOG.md release matches VERSION.
// A missing file is allowed so releases from before the changelog existed can
// still run the full verification when they are backfilled.
func checkChangelog(root string, current Version) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, ChangelogFile))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", ChangelogFile, err)
	}

	top, err := changelogVersion(string(data))
	if err != nil {
		return "", err
	}
	if top != current.String() {
		return fmt.Sprintf("%s top release is %s", ChangelogFile, top), nil
	}
	return "", nil
}

// Plan validates all version declarations and returns the changes Apply would make.
func Plan(root string, next Version) ([]Change, error) {
	p, err := buildPlan(root, next)
	if err != nil {
		return nil, err
	}
	return p.changes, nil
}

// Apply validates all version declarations, then rewrites them to next.
func Apply(root string, next Version) ([]Change, error) {
	p, err := buildPlan(root, next)
	if err != nil {
		return nil, err
	}
	for _, write := range p.writes {
		if err := os.WriteFile(write.path, write.content, write.mode); err != nil {
			return nil, fmt.Errorf("write %s: %w", write.path, err)
		}
	}
	return p.changes, nil
}

func buildPlan(root string, next Version) (plan, error) {
	current, err := ReadCurrent(root)
	if err != nil {
		return plan{}, err
	}
	if current.Compare(next) >= 0 {
		return plan{}, fmt.Errorf("new version %s must be greater than current %s", next, current)
	}

	versionPath := filepath.Join(root, VersionFile)
	mode := os.FileMode(0o644)
	if info, err := os.Stat(versionPath); err == nil {
		mode = info.Mode().Perm()
	} else if !os.IsNotExist(err) {
		return plan{}, fmt.Errorf("stat %s: %w", VersionFile, err)
	}

	p := plan{
		changes: []Change{{Path: VersionFile, Old: current.String(), New: next.String()}},
		writes: []pendingWrite{{
			path:    versionPath,
			content: []byte(next.String() + "\n"),
			mode:    mode,
		}},
	}

	for _, source := range sourceFiles {
		path := filepath.Join(root, filepath.FromSlash(source.path))
		info, err := os.Stat(path)
		if err != nil {
			return plan{}, fmt.Errorf("stat %s: %w", source.path, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return plan{}, fmt.Errorf("read %s: %w", source.path, err)
		}

		updated, old, err := replaceVersion(string(data), source.re, next.String())
		if err != nil {
			return plan{}, fmt.Errorf("%s: %w", source.path, err)
		}

		p.changes = append(p.changes, Change{Path: source.path, Old: old, New: next.String()})
		p.writes = append(p.writes, pendingWrite{
			path:    path,
			content: []byte(updated),
			mode:    info.Mode().Perm(),
		})
	}

	return p, nil
}

func readDeclared(root string, source sourceFile) (Version, error) {
	path := filepath.Join(root, filepath.FromSlash(source.path))
	data, err := os.ReadFile(path)
	if err != nil {
		return Version{}, fmt.Errorf("read %s: %w", source.path, err)
	}

	old, _, _, err := findVersion(string(data), source.re)
	if err != nil {
		return Version{}, fmt.Errorf("%s: %w", source.path, err)
	}
	declared, err := Parse(old)
	if err != nil {
		return Version{}, fmt.Errorf("%s: %w", source.path, err)
	}
	return declared, nil
}

func replaceVersion(content string, re *regexp.Regexp, next string) (string, string, error) {
	old, start, end, err := findVersion(content, re)
	if err != nil {
		return "", "", err
	}
	return content[:start] + next + content[end:], old, nil
}

func findVersion(content string, re *regexp.Regexp) (string, int, int, error) {
	indexes := re.FindAllStringSubmatchIndex(content, -1)
	if len(indexes) != 1 {
		return "", 0, 0, fmt.Errorf("expected exactly one version declaration, found %d", len(indexes))
	}
	groups := indexes[0]
	if len(groups) < 6 {
		return "", 0, 0, fmt.Errorf("version pattern must have two capture groups")
	}
	return content[groups[4]:groups[5]], groups[4], groups[5], nil
}
