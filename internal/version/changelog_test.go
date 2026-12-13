package version

import (
	"strings"
	"testing"
)

func TestPlanChangelogCreatesRelease(t *testing.T) {
	root := fixtureRepo(t)
	commitEmpty(t, root, "feat: add thing")
	commitEmpty(t, root, "docs: update readme")
	commitEmpty(t, root, "fix: repair thing")

	plan, err := PlanChangelog(root, Version{Major: 1, Minor: 2, Patch: 3}, "2026-01-02")
	if err != nil {
		t.Fatalf("PlanChangelog() error = %v", err)
	}

	wantChange := Change{Path: ChangelogFile, Old: "(new)", New: "1.2.3"}
	if plan.Change != wantChange {
		t.Errorf("PlanChangelog() change = %+v, want %+v", plan.Change, wantChange)
	}

	content := string(plan.Content)
	for _, want := range []string{
		"# Changelog",
		"## [1.2.3] - 2026-01-02",
		"### Added\n\n- Add thing\n",
		"### Fixed\n\n- Repair thing\n",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("PlanChangelog() content missing %q:\n%s", want, content)
		}
	}
	if strings.Contains(content, "Update readme") {
		t.Errorf("PlanChangelog() included ignored docs commit:\n%s", content)
	}
	if strings.Index(content, "- Add thing") > strings.Index(content, "- Repair thing") {
		t.Errorf("PlanChangelog() entries are not oldest first:\n%s", content)
	}
}

func TestPlanChangelogWithoutUserFacingCommits(t *testing.T) {
	root := fixtureRepo(t)
	commitEmpty(t, root, "chore: cleanup")

	plan, err := PlanChangelog(root, Version{Major: 0, Minor: 2, Patch: 0}, "2026-01-02")
	if err != nil {
		t.Fatalf("PlanChangelog() error = %v", err)
	}
	if !strings.Contains(string(plan.Content), "No user-facing changes.") {
		t.Errorf("PlanChangelog() content = %s, want no-changes note", plan.Content)
	}
}

func TestPlanChangelogPrependsExistingRelease(t *testing.T) {
	root := fixtureRepo(t)
	commitEmpty(t, root, "feat: add thing")
	writeFixture(t, root, ChangelogFile, changelogHeader+`
## [0.1.0] - 2026-01-01

### Added

- Old thing
`)

	plan, err := PlanChangelog(root, Version{Major: 0, Minor: 2, Patch: 0}, "2026-01-02")
	if err != nil {
		t.Fatalf("PlanChangelog() error = %v", err)
	}
	if plan.Change.Old != "0.1.0" {
		t.Errorf("PlanChangelog() old = %q, want 0.1.0", plan.Change.Old)
	}

	content := string(plan.Content)
	newIdx := strings.Index(content, "## [0.2.0]")
	oldIdx := strings.Index(content, "## [0.1.0]")
	if newIdx < 0 || oldIdx < 0 || newIdx > oldIdx {
		t.Errorf("PlanChangelog() did not insert the new release before the old one:\n%s", content)
	}
	if !strings.Contains(content, "- Old thing") {
		t.Errorf("PlanChangelog() dropped the existing release:\n%s", content)
	}

	if err := ApplyChangelog(root, plan); err != nil {
		t.Fatalf("ApplyChangelog() error = %v", err)
	}
	if got := readFixture(t, root, ChangelogFile); got != content {
		t.Errorf("ApplyChangelog() wrote %q, want %q", got, content)
	}
}

func TestPlanChangelogMarksBreaking(t *testing.T) {
	root := fixtureRepo(t)
	commitEmpty(t, root, "feat(api)!: replace the API")

	plan, err := PlanChangelog(root, Version{Major: 0, Minor: 2, Patch: 0}, "2026-01-02")
	if err != nil {
		t.Fatalf("PlanChangelog() error = %v", err)
	}
	if !strings.Contains(string(plan.Content), "### Added\n\n- **BREAKING** Replace the API\n") {
		t.Errorf("PlanChangelog() content = %s, want breaking entry", plan.Content)
	}
}

func TestPlanChangelogRejectsExistingVersion(t *testing.T) {
	root := fixtureRepo(t)
	writeFixture(t, root, ChangelogFile, "# Changelog\n\n## [0.2.0] - 2026-01-02\n")

	_, err := PlanChangelog(root, Version{Major: 0, Minor: 2, Patch: 0}, "2026-01-03")
	if err == nil || !strings.Contains(err.Error(), "already has a section") {
		t.Fatalf("PlanChangelog() error = %v, want duplicate version error", err)
	}
}

func TestCheckChangelogMismatch(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, ChangelogFile, "# Changelog\n\n## [9.9.9] - 2026-01-02\n")

	err := Check(root)
	if err == nil {
		t.Fatal("Check() error = nil, want changelog mismatch")
	}
	if !strings.Contains(err.Error(), "CHANGELOG.md top release is 9.9.9") {
		t.Errorf("Check() error = %v, want changelog mismatch context", err)
	}
}

func TestCheckChangelogMissingHeading(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, ChangelogFile, "# Changelog\n")

	err := Check(root)
	if err == nil || !strings.Contains(err.Error(), "expected a released version heading") {
		t.Fatalf("Check() error = %v, want missing heading error", err)
	}
}
