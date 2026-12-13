package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"contact-sheet-viewer/internal/version"
)

const usage = `Usage: bumpversion [--dry-run] [--check] [--no-git] <patch|minor|major|auto|X.Y.Z>

auto derives the bump from Conventional Commits:
  feat -> minor, fix/perf -> patch, ! or BREAKING CHANGE -> major.
It scans commits since the latest v* tag, or since the last VERSION change.
Commits since the latest release are summarized in a new CHANGELOG.md section.

Options:
  --dry-run  Show changes without writing, generating, committing, or tagging
  --check    Verify that all version declarations agree
  --no-git   Update files and generate code without committing or tagging
`

type options struct {
	dryRun bool
	check  bool
	noGit  bool
	help   bool
	part   string
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "bump-version:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	opts, err := parseArgs(args)
	if err != nil {
		return err
	}
	if opts.help {
		_, _ = fmt.Fprint(os.Stdout, usage)
		return nil
	}

	root := "."

	if opts.check {
		if err := version.Check(root); err != nil {
			return err
		}
		current, err := version.ReadCurrent(root)
		if err != nil {
			return err
		}
		fmt.Printf("version declarations agree: %s\n", current)
		return nil
	}

	current, err := version.ReadCurrent(root)
	if err != nil {
		return err
	}
	next, detail, err := resolveNext(root, current, opts.part)
	if err != nil {
		return err
	}
	if err := version.Check(root); err != nil {
		return err
	}
	if detail != "" {
		fmt.Println(detail)
	}

	if !opts.dryRun && !opts.noGit {
		if err := version.EnsureClean(root); err != nil {
			return err
		}
		if err := version.EnsureTagAbsent(root, version.TagName(next)); err != nil {
			return err
		}
		if err := version.EnsureGitIdentity(root); err != nil {
			return err
		}
	}

	changes, err := version.Plan(root, next)
	if err != nil {
		return err
	}

	changelog, err := version.PlanChangelog(root, next, time.Now().Format("2006-01-02"))
	if err != nil {
		return err
	}
	changes = append(changes, changelog.Change)

	if opts.dryRun {
		fmt.Printf("would bump %s -> %s\n", current, next)
		printChanges(changes)
		if opts.noGit {
			fmt.Println("would regenerate API clients and skip git commit/tag")
		} else {
			fmt.Printf("would regenerate API clients, commit, and tag %s\n", version.TagName(next))
		}
		return nil
	}

	if _, err := version.Apply(root, next); err != nil {
		return err
	}
	if err := version.ApplyChangelog(root, changelog); err != nil {
		return fmt.Errorf("write changelog: %w (version files were updated; add the CHANGELOG entry manually)", err)
	}
	fmt.Printf("bumped %s -> %s\n", current, next)
	printChanges(changes)

	if err := runTaskGen(root); err != nil {
		return fmt.Errorf("regenerate API clients: %w (version files were updated; fix the error, run 'task gen', then commit and tag manually)", err)
	}
	fmt.Println("regenerated API clients")

	if opts.noGit {
		fmt.Println("skipped git commit/tag; inspect and commit the changes when ready")
		return nil
	}

	if err := version.CommitAndTag(root, next); err != nil {
		return fmt.Errorf("commit and tag: %w (inspect 'git status' and 'git log' before retrying)", err)
	}
	fmt.Printf("created commit and annotated tag %s\n", version.TagName(next))
	fmt.Println("no remote push performed; run 'git push --follow-tags' when ready")
	return nil
}

func parseArgs(args []string) (options, error) {
	var opts options
	positional := make([]string, 0, 1)

	for _, arg := range args {
		switch arg {
		case "--dry-run":
			opts.dryRun = true
		case "--check":
			opts.check = true
		case "--no-git":
			opts.noGit = true
		case "-h", "--help":
			opts.help = true
		case "--":
			continue
		default:
			if strings.HasPrefix(arg, "-") {
				return options{}, fmt.Errorf("unknown flag %q\n%s", arg, usage)
			}
			positional = append(positional, arg)
		}
	}

	if opts.help {
		return opts, nil
	}
	if opts.check {
		if len(positional) > 0 {
			return options{}, errors.New("--check does not accept a version argument")
		}
		return opts, nil
	}
	if len(positional) != 1 {
		return options{}, fmt.Errorf("expected exactly one version argument\n%s", usage)
	}

	opts.part = positional[0]
	return opts, nil
}

func resolveNext(root string, current version.Version, arg string) (version.Version, string, error) {
	switch arg {
	case "patch", "minor", "major":
		next, err := current.Bump(arg)
		return next, "", err
	case "auto":
		result, err := version.AutoNext(root, current)
		if err != nil {
			return version.Version{}, "", err
		}
		base := result.Base
		if base == "" {
			base = "the start of history"
		}
		detail := fmt.Sprintf("auto: %s since %s -> %s", result.Summary, base, result.Level)
		return result.Next, detail, nil
	}

	next, err := version.Parse(arg)
	if err != nil {
		return version.Version{}, "", err
	}
	if current.Compare(next) >= 0 {
		return version.Version{}, "", fmt.Errorf("new version %s must be greater than current %s", next, current)
	}
	return next, "", nil
}

func printChanges(changes []version.Change) {
	for _, change := range changes {
		fmt.Printf("  %s: %s -> %s\n", change.Path, change.Old, change.New)
	}
}

func runTaskGen(root string) error {
	cmd := exec.Command("task", "gen")
	cmd.Dir = root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
