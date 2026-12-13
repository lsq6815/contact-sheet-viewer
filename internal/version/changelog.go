package version

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// ChangelogFile is the release history maintained by bump-version.
const ChangelogFile = "CHANGELOG.md"

const changelogHeader = `# Changelog

All notable changes to this project are documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
`

var changelogRelease = regexp.MustCompile(`(?m)^## \[(\d+\.\d+\.\d+)\]`)

var changelogSections = []string{
	"Added",
	"Changed",
	"Deprecated",
	"Removed",
	"Fixed",
	"Security",
}

// ChangelogPlan describes the CHANGELOG.md update for a release.
type ChangelogPlan struct {
	Change  Change
	Content []byte
}

// PlanChangelog builds the CHANGELOG.md content that records next on date.
// Entries come from Conventional Commits since the latest release, matching
// the range used by automatic version calculation.
func PlanChangelog(root string, next Version, date string) (ChangelogPlan, error) {
	path := filepath.Join(root, ChangelogFile)
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return ChangelogPlan{}, fmt.Errorf("read %s: %w", ChangelogFile, err)
	}

	old := "(new)"
	if err == nil {
		top, topErr := changelogVersion(string(existing))
		if topErr != nil {
			return ChangelogPlan{}, topErr
		}
		if top == next.String() {
			return ChangelogPlan{}, fmt.Errorf("%s already has a section for %s", ChangelogFile, next)
		}
		old = top
	}

	base, err := AutoBase(root)
	if err != nil {
		return ChangelogPlan{}, err
	}
	messages, err := CommitsSince(root, base)
	if err != nil {
		return ChangelogPlan{}, err
	}

	content := prependRelease(string(existing), formatRelease(next, date, messages))
	return ChangelogPlan{
		Change:  Change{Path: ChangelogFile, Old: old, New: next.String()},
		Content: []byte(content),
	}, nil
}

// ApplyChangelog writes a planned CHANGELOG.md update.
func ApplyChangelog(root string, plan ChangelogPlan) error {
	path := filepath.Join(root, ChangelogFile)
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat %s: %w", ChangelogFile, err)
	}
	if err := os.WriteFile(path, plan.Content, mode); err != nil {
		return fmt.Errorf("write %s: %w", ChangelogFile, err)
	}
	return nil
}

func changelogVersion(content string) (string, error) {
	match := changelogRelease.FindStringSubmatch(content)
	if match == nil {
		return "", fmt.Errorf("%s: expected a released version heading like '## [1.0.0] - 2006-01-02'", ChangelogFile)
	}
	return match[1], nil
}

func prependRelease(existing, release string) string {
	existing = strings.TrimRight(existing, "\n")
	if existing == "" {
		return changelogHeader + "\n" + release
	}

	idx := strings.Index(existing, "\n## ")
	if idx < 0 {
		return existing + "\n\n" + release
	}
	return existing[:idx+1] + release + "\n" + existing[idx+1:]
}

func formatRelease(next Version, date string, messages []string) string {
	grouped := make(map[string][]string, len(changelogSections))
	for i := len(messages) - 1; i >= 0; i-- {
		section, entry := changelogEntry(messages[i])
		if section == "" {
			continue
		}
		grouped[section] = append(grouped[section], entry)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "## [%s] - %s\n", next, date)

	empty := true
	for _, section := range changelogSections {
		entries := grouped[section]
		if len(entries) == 0 {
			continue
		}
		empty = false
		fmt.Fprintf(&b, "\n### %s\n\n", section)
		for _, entry := range entries {
			fmt.Fprintf(&b, "- %s\n", entry)
		}
	}
	if empty {
		b.WriteString("\nNo user-facing changes.\n")
	}
	return b.String()
}

func changelogEntry(message string) (string, string) {
	subject := message
	if i := strings.IndexByte(message, '\n'); i >= 0 {
		subject = message[:i]
	}
	subject = strings.TrimSpace(subject)

	kind := ""
	breaking := false
	if match := conventionalSubject.FindStringSubmatch(subject); match != nil {
		kind = strings.ToLower(match[1])
		breaking = match[2] == "!"
		subject = strings.TrimSpace(subject[len(match[0]):])
	}
	if breakingFooter.MatchString(message) {
		breaking = true
	}

	section := changelogSection(kind)
	if section == "" {
		if !breaking {
			return "", ""
		}
		section = "Changed"
	}
	if subject == "" {
		subject = kind
	}

	entry := capitalize(subject)
	if breaking {
		entry = "**BREAKING** " + entry
	}
	return section, entry
}

func changelogSection(kind string) string {
	switch kind {
	case "feat":
		return "Added"
	case "fix":
		return "Fixed"
	case "perf", "refactor", "revert":
		return "Changed"
	case "security":
		return "Security"
	case "remove":
		return "Removed"
	default:
		return ""
	}
}

func capitalize(text string) string {
	runes := []rune(text)
	for i, r := range runes {
		if unicode.IsLetter(r) {
			runes[i] = unicode.ToUpper(r)
			return string(runes)
		}
		if !unicode.IsSpace(r) {
			return text
		}
	}
	return text
}
