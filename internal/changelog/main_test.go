package main

import (
	"os"
	"strings"
	"testing"
)

const old = "\n## [v0.1.0](" + releases + "v0.1.0) - 2026-12-19\n\nInitial release.\n" + ark + "\n## [v0.2.0]\n\nArk only.\n"
const empty = prefix + template + old

func TestRollover(t *testing.T) {
	pending := strings.Replace(empty, "### Fixed", "### Fixed\n\n- Fix stale handles.\n  Includes reset.", 1)
	l, err := parse(pending)
	if err != nil {
		t.Fatal(err)
	}
	text, err := l.release("v0.2.0", "2027-01-02")
	if err != nil {
		t.Fatal(err)
	}
	next, err := parse(text)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(text, old) || next.pending != template || next.notes["v0.1.0"] != "Initial release.\n" || next.notes["v0.2.0"] != "### Fixed\n\n- Fix stale handles.\n  Includes reset.\n" {
		t.Fatal(text)
	}
	t.Chdir(t.TempDir())
	write(t, "base", pending)
	if err := next.check("v0.2.0", "base"); err != nil {
		t.Fatal(err)
	}
	if err := next.check("v0.1.0", ""); err == nil {
		t.Fatal("accepted old tag")
	}
	write(t, "base", strings.Replace(pending, "- Fix", "- Another change.\n- Fix", 1))
	if err := next.check("v0.2.0", "base"); err == nil {
		t.Fatal("accepted stale release")
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidReleaseLeavesFileUnchanged(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, file, empty)
	if err := run("release", "v0.2.0", ""); err == nil {
		t.Fatal("empty release")
	}
	pending := strings.Replace(empty, "### Added", "### Added\n\n- Feature", 1)
	write(t, file, pending)
	for _, tag := range []string{"", "v0.1.0", "0.2.0", "v00.2.0", "v1.0.0/evil", "v1.0.0\n"} {
		if err := run("release", tag, ""); err == nil {
			t.Fatal(tag)
		}
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != pending {
		t.Fatal("file modified")
	}
	if err := run("notes", "v0.2.0", ""); err == nil {
		t.Fatal("used Ark release")
	}
	if err := run("release", "v0.2.0-rc.1", ""); err != nil {
		t.Fatal(err)
	}
	if err := run("check", "v0.2.0-rc.1", ""); err != nil {
		t.Fatal(err)
	}
}

func TestMalformedChangelog(t *testing.T) {
	for _, bad := range []string{
		strings.Replace(empty, "Unreleased", "Unreleased!", 1),
		strings.Replace(empty, ark, "", 1),
		strings.Replace(empty, "2026-12-19", "2026-02-30", 1),
		strings.Replace(empty, template, "\n- Orphan\n", 1),
		strings.Replace(empty, "### Fixed", "### Fixed\ntext", 1),
		strings.Replace(empty, ark, old, 1),
	} {
		if _, err := parse(bad); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestPRCheck(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "base", empty)
	for _, bad := range []string{empty, strings.Replace(empty, "### Fixed", "### Internal", 1), strings.Replace(empty, "Initial", "Edited", 1)} {
		write(t, file, bad)
		if err := run("check", "", "base"); err == nil {
			t.Fatal(bad)
		}
	}
	write(t, file, strings.Replace(empty, "### Changed", "### Changed\n\n- Change", 1))
	if err := run("check", "", "base"); err != nil {
		t.Fatal(err)
	}
}
