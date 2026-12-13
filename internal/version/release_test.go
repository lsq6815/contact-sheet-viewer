package version

import (
	"strings"
	"testing"
)

func TestEnsureClean(t *testing.T) {
	root := fixtureRepo(t)

	if err := EnsureClean(root); err != nil {
		t.Fatalf("EnsureClean() error = %v", err)
	}

	writeFixture(t, root, "scratch.txt", "untracked")
	err := EnsureClean(root)
	if err == nil {
		t.Fatal("EnsureClean() error = nil, want dirty tree error")
	}
	if !strings.Contains(err.Error(), "not clean") {
		t.Errorf("EnsureClean() error = %v, want not clean", err)
	}
}

func TestEnsureTagAbsent(t *testing.T) {
	root := fixtureRepo(t)
	runTestGit(t, root, "tag", "-a", "v0.1.1", "-m", "v0.1.1")

	if err := EnsureTagAbsent(root, "v0.1.1"); err == nil {
		t.Fatal("EnsureTagAbsent() error = nil, want existing tag error")
	}
	if err := EnsureTagAbsent(root, "v0.2.0"); err != nil {
		t.Errorf("EnsureTagAbsent() for unused tag error = %v", err)
	}
}

func TestEnsureGitIdentity(t *testing.T) {
	root := fixtureRepo(t)

	if err := EnsureGitIdentity(root); err != nil {
		t.Errorf("EnsureGitIdentity() error = %v", err)
	}
}

func TestCommitAndTag(t *testing.T) {
	root := fixtureRepo(t)
	next := Version{Major: 1, Minor: 2, Patch: 3}

	if _, err := Apply(root, next); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	if err := CommitAndTag(root, next); err != nil {
		t.Fatalf("CommitAndTag() error = %v", err)
	}

	subject := runTestGit(t, root, "log", "-1", "--pretty=%s")
	if subject != "chore: bump version to 1.2.3" {
		t.Errorf("commit subject = %q, want chore: bump version to 1.2.3", subject)
	}

	tags := runTestGit(t, root, "tag", "--list", "v1.2.3")
	if tags != "v1.2.3" {
		t.Errorf("tags = %q, want v1.2.3", tags)
	}

	if kind := runTestGit(t, root, "cat-file", "-t", "v1.2.3"); kind != "tag" {
		t.Errorf("tag type = %q, want annotated tag", kind)
	}
	if err := EnsureClean(root); err != nil {
		t.Errorf("working tree after commit error = %v", err)
	}
}
