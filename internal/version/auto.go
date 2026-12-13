package version

import (
	"fmt"
	"regexp"
	"strings"
)

// BumpLevel is the version component implied by a set of commits.
type BumpLevel int

const (
	BumpNone BumpLevel = iota
	BumpPatch
	BumpMinor
	BumpMajor
)

// String returns the bump selector used by Version.Bump.
func (l BumpLevel) String() string {
	switch l {
	case BumpPatch:
		return "patch"
	case BumpMinor:
		return "minor"
	case BumpMajor:
		return "major"
	default:
		return "none"
	}
}

// CommitSummary counts the commit categories that influence automatic bumps.
type CommitSummary struct {
	Total    int
	Feat     int
	Fix      int
	Breaking int
}

// String formats the summary for CLI output.
func (s CommitSummary) String() string {
	return fmt.Sprintf("%d commits: %d breaking, %d feat, %d fix/perf", s.Total, s.Breaking, s.Feat, s.Fix)
}

// AutoResult describes an automatic version calculation.
type AutoResult struct {
	Next    Version
	Level   BumpLevel
	Summary CommitSummary
	Base    string
}

var (
	conventionalSubject = regexp.MustCompile(`^([A-Za-z]+)(?:\([^)]*\))?(!)?:`)
	breakingFooter      = regexp.MustCompile(`(?mi)^BREAKING[ -]CHANGES?:`)
)

// ClassifyCommits returns the highest bump implied by Conventional Commits.
func ClassifyCommits(messages []string) (BumpLevel, CommitSummary) {
	summary := CommitSummary{Total: len(messages)}
	level := BumpNone

	for _, message := range messages {
		subject := message
		if i := strings.IndexByte(message, '\n'); i >= 0 {
			subject = message[:i]
		}

		kind := ""
		breaking := false
		if match := conventionalSubject.FindStringSubmatch(subject); match != nil {
			kind = strings.ToLower(match[1])
			breaking = match[2] == "!"
		}
		if breakingFooter.MatchString(message) {
			breaking = true
		}

		if breaking {
			summary.Breaking++
			level = BumpMajor
			continue
		}

		switch kind {
		case "feat":
			summary.Feat++
			level = higherLevel(level, BumpMinor)
		case "fix", "perf":
			summary.Fix++
			level = higherLevel(level, BumpPatch)
		}
	}

	return level, summary
}

// AutoBase returns the starting point for automatic version calculation.
// It prefers the latest vX.Y.Z tag and falls back to the last commit that
// changed VERSION.
func AutoBase(dir string) (string, error) {
	tag, err := gitOutput(dir, "describe", "--tags", "--abbrev=0", "--match", "v[0-9]*")
	if err == nil {
		if tag = strings.TrimSpace(tag); tag != "" {
			return tag, nil
		}
	}

	commit, err := gitOutput(dir, "log", "-1", "--format=%H", "--", VersionFile)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(commit), nil
}

// CommitsSince returns full commit messages after base, newest first.
// An empty base scans the entire history.
func CommitsSince(dir, base string) ([]string, error) {
	args := []string{"log", "--format=%B%x1e"}
	if base != "" {
		args = append(args, base+"..HEAD")
	} else {
		args = append(args, "HEAD")
	}

	out, err := gitOutput(dir, args...)
	if err != nil {
		return nil, err
	}

	records := strings.Split(out, "\x1e")
	messages := make([]string, 0, len(records))
	for _, record := range records {
		message := strings.Trim(record, "\r\n")
		if message != "" {
			messages = append(messages, message)
		}
	}
	return messages, nil
}

// AutoNext derives the next version from commits since the latest release.
func AutoNext(dir string, current Version) (AutoResult, error) {
	base, err := AutoBase(dir)
	if err != nil {
		return AutoResult{}, err
	}
	messages, err := CommitsSince(dir, base)
	if err != nil {
		return AutoResult{}, err
	}

	level, summary := ClassifyCommits(messages)
	if level == BumpNone {
		return AutoResult{Summary: summary, Base: base}, fmt.Errorf(
			"no version-changing commits found since %s; use patch/minor/major to override",
			describeBase(base),
		)
	}

	next, err := current.Bump(level.String())
	if err != nil {
		return AutoResult{}, err
	}
	return AutoResult{Next: next, Level: level, Summary: summary, Base: base}, nil
}

func higherLevel(a, b BumpLevel) BumpLevel {
	if a > b {
		return a
	}
	return b
}

func describeBase(base string) string {
	if base == "" {
		return "the start of history"
	}
	return base
}
