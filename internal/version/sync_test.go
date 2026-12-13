package version

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckFixture(t *testing.T) {
	root := fixtureRoot(t)

	if err := Check(root); err != nil {
		t.Fatalf("Check() error = %v", err)
	}
}

func TestPlanDoesNotWrite(t *testing.T) {
	root := fixtureRoot(t)
	next := Version{Major: 1, Minor: 2, Patch: 3}

	changes, err := Plan(root, next)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if len(changes) != 4 {
		t.Fatalf("Plan() returned %d changes, want 4", len(changes))
	}
	for _, change := range changes {
		if change.Old != "0.1.0" {
			t.Errorf("change %s old = %q, want 0.1.0", change.Path, change.Old)
		}
		if change.New != "1.2.3" {
			t.Errorf("change %s new = %q, want 1.2.3", change.Path, change.New)
		}
	}

	if got := readFixture(t, root, VersionFile); got != "0.1.0\n" {
		t.Errorf("VERSION = %q after Plan, want unchanged", got)
	}
}

func TestApplyRewritesOnlyVersionDeclarations(t *testing.T) {
	root := fixtureRoot(t)
	next := Version{Major: 1, Minor: 2, Patch: 3}

	changes, err := Apply(root, next)
	if err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	if len(changes) != 4 {
		t.Fatalf("Apply() returned %d changes, want 4", len(changes))
	}

	if got := readFixture(t, root, VersionFile); got != "1.2.3\n" {
		t.Errorf("VERSION = %q, want 1.2.3", got)
	}

	taskfile := readFixture(t, root, "Taskfile.yml")
	if !strings.Contains(taskfile, "\n  VERSION: 1.2.3\n") {
		t.Errorf("Taskfile.yml missing updated VERSION var:\n%s", taskfile)
	}
	if !strings.Contains(taskfile, "- echo 0.1.0") {
		t.Errorf("Taskfile.yml unrelated version was rewritten:\n%s", taskfile)
	}

	packageJSON := readFixture(t, root, "web/package.json")
	if !strings.Contains(packageJSON, `"version": "1.2.3"`) {
		t.Errorf("web/package.json missing updated version:\n%s", packageJSON)
	}
	if !strings.Contains(packageJSON, `"pkg": "0.1.0"`) {
		t.Errorf("web/package.json dependency version was rewritten:\n%s", packageJSON)
	}

	openAPI := readFixture(t, root, "api/openapi.yaml")
	if !strings.Contains(openAPI, "\n  version: 1.2.3\n") {
		t.Errorf("api/openapi.yaml missing updated info.version:\n%s", openAPI)
	}
	if !strings.Contains(openAPI, "        version:\n") {
		t.Errorf("api/openapi.yaml schema property was rewritten:\n%s", openAPI)
	}

	if err := Check(root); err != nil {
		t.Errorf("Check() after Apply error = %v", err)
	}
}

func TestCheckDetectsMismatch(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "web/package.json", `{
  "name": "fixture",
  "version": "9.9.9"
}
`)

	err := Check(root)
	if err == nil {
		t.Fatal("Check() error = nil, want mismatch")
	}
	if !strings.Contains(err.Error(), "web/package.json has 9.9.9") {
		t.Errorf("Check() error = %v, want package.json mismatch", err)
	}
}

func TestReadCurrentMissingFile(t *testing.T) {
	root := t.TempDir()

	if _, err := ReadCurrent(root); err == nil {
		t.Fatal("ReadCurrent() error = nil, want missing file error")
	}
}

func TestCheckMissingSource(t *testing.T) {
	root := fixtureRoot(t)
	if err := os.Remove(filepath.Join(root, "Taskfile.yml")); err != nil {
		t.Fatal(err)
	}

	err := Check(root)
	if err == nil {
		t.Fatal("Check() error = nil, want missing source error")
	}
	if !strings.Contains(err.Error(), "read Taskfile.yml") {
		t.Errorf("Check() error = %v, want Taskfile.yml read error", err)
	}
}

func TestApplyRejectsNonIncreasingVersion(t *testing.T) {
	root := fixtureRoot(t)

	if _, err := Apply(root, Version{Major: 0, Minor: 1, Patch: 0}); err == nil {
		t.Fatal("Apply() error = nil, want same-version error")
	}
	if _, err := Apply(root, Version{Major: 0, Minor: 0, Patch: 9}); err == nil {
		t.Fatal("Apply() error = nil, want lower-version error")
	}
	if got := readFixture(t, root, VersionFile); got != "0.1.0\n" {
		t.Errorf("VERSION = %q after rejected Apply, want unchanged", got)
	}
}

func TestApplyValidatesBeforeWriting(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "api/openapi.yaml", `openapi: 3.1.0
info:
  title: Fixture
`)

	_, err := Apply(root, Version{Major: 1, Minor: 2, Patch: 3})
	if err == nil {
		t.Fatal("Apply() error = nil, want invalid OpenAPI error")
	}
	if !strings.Contains(err.Error(), "api/openapi.yaml") {
		t.Errorf("Apply() error = %v, want api/openapi.yaml context", err)
	}
	if got := readFixture(t, root, VersionFile); got != "0.1.0\n" {
		t.Errorf("VERSION = %q after failed Apply, want unchanged", got)
	}
}
