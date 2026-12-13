package version

import (
	"strings"
	"testing"
)

func TestClassifyCommits(t *testing.T) {
	tests := []struct {
		name     string
		messages []string
		want     BumpLevel
		summary  CommitSummary
	}{
		{name: "no commits", messages: nil, want: BumpNone, summary: CommitSummary{}},
		{name: "feat", messages: []string{"feat: add thing"}, want: BumpMinor, summary: CommitSummary{Total: 1, Feat: 1}},
		{name: "scoped feat", messages: []string{"feat(api): add thing"}, want: BumpMinor, summary: CommitSummary{Total: 1, Feat: 1}},
		{name: "uppercase feat", messages: []string{"FEAT: add thing"}, want: BumpMinor, summary: CommitSummary{Total: 1, Feat: 1}},
		{name: "fix", messages: []string{"fix: repair thing"}, want: BumpPatch, summary: CommitSummary{Total: 1, Fix: 1}},
		{name: "perf", messages: []string{"perf: speed up thing"}, want: BumpPatch, summary: CommitSummary{Total: 1, Fix: 1}},
		{name: "breaking bang", messages: []string{"feat(api)!: replace thing"}, want: BumpMajor, summary: CommitSummary{Total: 1, Breaking: 1}},
		{name: "breaking footer", messages: []string{"fix: repair thing\n\nBREAKING CHANGE: remove old API"}, want: BumpMajor, summary: CommitSummary{Total: 1, Breaking: 1}},
		{name: "breaking hyphen footer", messages: []string{"chore: cleanup\n\nBREAKING-CHANGE: remove old API"}, want: BumpMajor, summary: CommitSummary{Total: 1, Breaking: 1}},
		{name: "breaking plural footer", messages: []string{"chore: cleanup\n\nBREAKING CHANGES: remove old API"}, want: BumpMajor, summary: CommitSummary{Total: 1, Breaking: 1}},
		{name: "highest wins", messages: []string{"fix: a", "feat: b", "chore: c"}, want: BumpMinor, summary: CommitSummary{Total: 3, Feat: 1, Fix: 1}},
		{name: "major wins", messages: []string{"fix: a", "refactor!: b"}, want: BumpMajor, summary: CommitSummary{Total: 2, Fix: 1, Breaking: 1}},
		{name: "ignored types", messages: []string{"docs: update", "chore: cleanup", "Merge branch 'main'"}, want: BumpNone, summary: CommitSummary{Total: 3}},
		{name: "revert ignored", messages: []string{"revert: feat: add thing"}, want: BumpNone, summary: CommitSummary{Total: 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			level, summary := ClassifyCommits(tt.messages)
			if level != tt.want {
				t.Errorf("ClassifyCommits() level = %s, want %s", level, tt.want)
			}
			if summary != tt.summary {
				t.Errorf("ClassifyCommits() summary = %+v, want %+v", summary, tt.summary)
			}
		})
	}
}

func TestAutoBaseUsesVersionCommit(t *testing.T) {
	root := fixtureRepo(t)
	initial := runTestGit(t, root, "rev-parse", "HEAD")
	commitEmpty(t, root, "feat: add thing")

	base, err := AutoBase(root)
	if err != nil {
		t.Fatalf("AutoBase() error = %v", err)
	}
	if base != initial {
		t.Errorf("AutoBase() = %q, want %q", base, initial)
	}
}

func TestAutoBaseUsesLatestTag(t *testing.T) {
	root := fixtureRepo(t)
	runTestGit(t, root, "tag", "-a", "v0.1.0", "-m", "v0.1.0")
	commitEmpty(t, root, "fix: repair thing")

	base, err := AutoBase(root)
	if err != nil {
		t.Fatalf("AutoBase() error = %v", err)
	}
	if base != "v0.1.0" {
		t.Errorf("AutoBase() = %q, want v0.1.0", base)
	}
}

func TestCommitsSince(t *testing.T) {
	root := fixtureRepo(t)
	initial := runTestGit(t, root, "rev-parse", "HEAD")
	commitEmpty(t, root, "feat: add thing")
	commitEmpty(t, root, "fix: repair thing")

	messages, err := CommitsSince(root, initial)
	if err != nil {
		t.Fatalf("CommitsSince() error = %v", err)
	}
	if len(messages) != 2 {
		t.Fatalf("CommitsSince() returned %d messages, want 2: %v", len(messages), messages)
	}
	joined := strings.Join(messages, "\n")
	if !strings.Contains(joined, "feat: add thing") || !strings.Contains(joined, "fix: repair thing") {
		t.Errorf("CommitsSince() messages = %v", messages)
	}

	all, err := CommitsSince(root, "")
	if err != nil {
		t.Fatalf("CommitsSince(all) error = %v", err)
	}
	if len(all) != 3 {
		t.Errorf("CommitsSince(all) returned %d messages, want 3", len(all))
	}
}

func TestAutoNext(t *testing.T) {
	root := fixtureRepo(t)
	commitEmpty(t, root, "feat: add thing")
	commitEmpty(t, root, "fix: repair thing")

	result, err := AutoNext(root, Version{Major: 0, Minor: 1, Patch: 0})
	if err != nil {
		t.Fatalf("AutoNext() error = %v", err)
	}
	if result.Next != (Version{Major: 0, Minor: 2, Patch: 0}) {
		t.Errorf("AutoNext() next = %s, want 0.2.0", result.Next)
	}
	if result.Level != BumpMinor {
		t.Errorf("AutoNext() level = %s, want minor", result.Level)
	}
	wantSummary := CommitSummary{Total: 2, Feat: 1, Fix: 1}
	if result.Summary != wantSummary {
		t.Errorf("AutoNext() summary = %+v, want %+v", result.Summary, wantSummary)
	}
}

func TestAutoNextBreakingFromZero(t *testing.T) {
	root := fixtureRepo(t)
	commitEmpty(t, root, "feat!: replace the API")

	result, err := AutoNext(root, Version{Major: 0, Minor: 1, Patch: 0})
	if err != nil {
		t.Fatalf("AutoNext() error = %v", err)
	}
	if result.Next != (Version{Major: 1, Minor: 0, Patch: 0}) {
		t.Errorf("AutoNext() next = %s, want 1.0.0", result.Next)
	}
	if result.Level != BumpMajor {
		t.Errorf("AutoNext() level = %s, want major", result.Level)
	}
}

func TestAutoNextUsesLatestTag(t *testing.T) {
	root := fixtureRepo(t)
	runTestGit(t, root, "tag", "-a", "v0.1.0", "-m", "v0.1.0")
	commitEmpty(t, root, "fix: repair thing")

	result, err := AutoNext(root, Version{Major: 0, Minor: 1, Patch: 0})
	if err != nil {
		t.Fatalf("AutoNext() error = %v", err)
	}
	if result.Next != (Version{Major: 0, Minor: 1, Patch: 1}) {
		t.Errorf("AutoNext() next = %s, want 0.1.1", result.Next)
	}
	if result.Base != "v0.1.0" {
		t.Errorf("AutoNext() base = %q, want v0.1.0", result.Base)
	}
}

func TestAutoNextNoChanges(t *testing.T) {
	root := fixtureRepo(t)

	_, err := AutoNext(root, Version{Major: 0, Minor: 1, Patch: 0})
	if err == nil {
		t.Fatal("AutoNext() error = nil, want no-changes error")
	}
	if !strings.Contains(err.Error(), "no version-changing commits") {
		t.Errorf("AutoNext() error = %v", err)
	}
}

func TestAutoNextIgnoresNonVersionCommits(t *testing.T) {
	root := fixtureRepo(t)
	commitEmpty(t, root, "docs: update the README")

	_, err := AutoNext(root, Version{Major: 0, Minor: 1, Patch: 0})
	if err == nil {
		t.Fatal("AutoNext() error = nil, want no-changes error")
	}
	if !strings.Contains(err.Error(), "no version-changing commits") {
		t.Errorf("AutoNext() error = %v", err)
	}
}

func commitEmpty(t *testing.T, dir, message string) {
	t.Helper()
	runTestGit(t, dir, "commit", "--allow-empty", "-m", message)
}
