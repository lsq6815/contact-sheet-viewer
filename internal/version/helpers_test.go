package version

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureRoot(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	writeFixture(t, root, VersionFile, "0.1.0\n")
	writeFixture(t, root, "Taskfile.yml", `version: '3'

vars:
  VERSION: 0.1.0

tasks:
  build:
    cmds:
      - echo 0.1.0
`)
	writeFixture(t, root, "web/package.json", `{
  "name": "fixture",
  "version": "0.1.0",
  "dependencies": {
    "pkg": "0.1.0"
  }
}
`)
	writeFixture(t, root, "api/openapi.yaml", `openapi: 3.1.0
info:
  title: Fixture
  version: 0.1.0
components:
  schemas:
    Thing:
      type: object
      properties:
        version:
          type: string
`)
	return root
}

func fixtureRepo(t *testing.T) string {
	t.Helper()

	root := fixtureRoot(t)
	runTestGit(t, root, "init")
	runTestGit(t, root, "config", "user.name", "Test User")
	runTestGit(t, root, "config", "user.email", "test@example.com")
	runTestGit(t, root, "config", "commit.gpgsign", "false")
	runTestGit(t, root, "config", "tag.gpgSign", "false")
	runTestGit(t, root, "add", "-A")
	runTestGit(t, root, "commit", "-m", "initial")
	return root
}

func writeFixture(t *testing.T, root, path, content string) {
	t.Helper()

	full := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFixture(t *testing.T, root, path string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()

	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}
