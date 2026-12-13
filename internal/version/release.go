package version

import (
	"fmt"
	"os/exec"
	"strings"
)

// TagName returns the Git tag name for a version.
func TagName(v Version) string {
	return "v" + v.String()
}

// EnsureClean rejects a working tree with uncommitted or untracked changes.
func EnsureClean(dir string) error {
	out, err := gitOutput(dir, "status", "--porcelain")
	if err != nil {
		return err
	}
	status := strings.TrimSpace(out)
	if status != "" {
		return fmt.Errorf("working tree is not clean; commit or stash changes before bumping:\n%s", status)
	}
	return nil
}

// EnsureTagAbsent rejects a tag that already exists.
func EnsureTagAbsent(dir string, tag string) error {
	out, err := gitOutput(dir, "tag", "--list", tag)
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) != "" {
		return fmt.Errorf("tag %s already exists", tag)
	}
	return nil
}

// EnsureGitIdentity verifies that Git can author a commit.
func EnsureGitIdentity(dir string) error {
	for _, key := range []string{"user.name", "user.email"} {
		cmd := exec.Command("git", "config", "--get", key)
		cmd.Dir = dir
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("git %s is not configured; set it before bumping", key)
		}
	}
	return nil
}

// CommitAndTag stages all changes, commits them, and creates an annotated tag.
func CommitAndTag(dir string, next Version) error {
	tag := TagName(next)
	if _, err := gitOutput(dir, "add", "-A"); err != nil {
		return err
	}
	if _, err := gitOutput(dir, "commit", "-m", "chore: bump version to "+next.String()); err != nil {
		return err
	}
	if _, err := gitOutput(dir, "tag", "-a", tag, "-m", tag); err != nil {
		return err
	}
	return nil
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}
