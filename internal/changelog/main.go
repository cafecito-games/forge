// Command changelog checks and rolls over Forge's changelog and extracts release notes.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	file     = "CHANGELOG.md"
	prefix   = "# Changelog\n\n## Unreleased\n"
	ark      = "\n# Ark release history\n"
	releases = "https://github.com/cafecito-games/forge/releases/tag/"
	template = "\n### Added\n\n### Changed\n\n### Fixed\n\n### Performance\n\n### Breaking Changes\n"
)

var (
	version = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)
	heading = regexp.MustCompile(`^\[([^]]+)\]\(([^)]+)\) - (\d{4}-\d{2}-\d{2})$`)
)

type logbook struct {
	pending string
	history string
	latest  string
	date    string
	notes   map[string]string
}

func parse(text string) (logbook, error) {
	var log logbook
	rest, ok := strings.CutPrefix(text, prefix)
	if !ok {
		return log, errors.New("expected # Changelog followed by ## Unreleased")
	}
	forge, _, ok := strings.Cut(rest, ark)
	if !ok {
		return log, errors.New("missing Ark history boundary")
	}
	parts := strings.Split(forge, "\n## ")
	if len(parts) < 2 {
		return log, errors.New("missing Forge releases")
	}
	log.pending = parts[0]
	if _, err := categories(log.pending); err != nil {
		return log, err
	}
	log.history = rest[len(log.pending):]
	log.notes = make(map[string]string)
	for _, section := range parts[1:] {
		title, body, _ := strings.Cut(section, "\n")
		m := heading.FindStringSubmatch(title)
		if m == nil || !version.MatchString(m[1]) || m[2] != releases+m[1] {
			return log, fmt.Errorf("invalid release heading %q", title)
		}
		if _, err := time.Parse(time.DateOnly, m[3]); err != nil {
			return log, err
		}
		if log.latest == "" {
			log.latest = m[1]
			log.date = m[3]
		}
		if log.notes[m[1]] != "" || strings.TrimSpace(body) == "" {
			return log, fmt.Errorf("empty or duplicate release %s", m[1])
		}
		log.notes[m[1]] = strings.TrimSpace(body) + "\n"
	}
	return log, nil
}

// Keep only populated categories when publishing the Unreleased template.
func (l logbook) release(tag, date string) (string, error) {
	if !version.MatchString(tag) || l.notes[tag] != "" {
		return "", fmt.Errorf("invalid or existing Forge version %q", tag)
	}
	groups, err := categories(l.pending)
	if err != nil {
		return "", err
	}
	if len(groups) == 0 {
		return "", errors.New("no unreleased entries")
	}
	return fmt.Sprintf("%s%s\n## [%s](%s%s) - %s\n\n%s\n%s", prefix, template, tag, releases, tag, date, strings.Join(groups, "\n\n"), l.history), nil
}

func categories(pending string) ([]string, error) {
	parts := strings.Split(pending, "\n### ")
	if len(parts) < 2 || strings.TrimSpace(parts[0]) != "" {
		return nil, errors.New("put Unreleased entries under ### category headings")
	}
	var groups []string
	for _, part := range parts[1:] {
		title, body, _ := strings.Cut(part, "\n")
		if strings.TrimSpace(title) == "" {
			return nil, errors.New("empty category heading")
		}
		body = strings.TrimSpace(body)
		if body == "" {
			continue
		}
		if !strings.HasPrefix(body, "- ") || !hasEntry(body, "") {
			return nil, fmt.Errorf("expected a bullet under %q", title)
		}
		groups = append(groups, "### "+title+"\n\n"+body)
	}
	return groups, nil
}

func hasEntry(current, previous string) bool {
	old := strings.Split(previous, "\n")
	for line := range strings.SplitSeq(current, "\n") {
		if strings.HasPrefix(line, "- ") && strings.TrimSpace(line[2:]) != "" && !slices.Contains(old, line) {
			return true
		}
	}
	return false
}

func read(path string) (logbook, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return logbook{}, err
	}
	return parse(string(data))
}

func (l logbook) check(tag, base string) error {
	if tag != "" && (tag != l.latest || l.pending != template) {
		return fmt.Errorf("expected %s first with a fresh Unreleased template", tag)
	}
	if base == "" {
		return nil
	}
	previous, err := read(base)
	if err != nil {
		return err
	}
	if tag != "" {
		expected, err := previous.release(tag, l.date)
		if err != nil {
			return err
		}
		if expected != prefix+l.pending+l.history {
			return errors.New("release does not match the base changelog, refresh the release PR")
		}
		return nil
	}
	if l.history != previous.history {
		return errors.New("published history changed")
	}
	if !hasEntry(l.pending, previous.pending) {
		return errors.New("add a new '- ' bullet under Unreleased or apply skip-changelog for internal work")
	}
	return nil
}

func run(command, tag, base string) error {
	log, err := read(file)
	if err != nil {
		return err
	}
	switch command {
	case "check":
		return log.check(tag, base)
	case "release":
		text, err := log.release(tag, time.Now().UTC().Format(time.DateOnly))
		if err != nil {
			return err
		}
		return os.WriteFile(file, []byte(text), 0644)
	case "notes":
		if log.notes[tag] == "" {
			return fmt.Errorf("no Forge notes for %q", tag)
		}
		fmt.Print(log.notes[tag])
	default:
		return fmt.Errorf("unknown command %q", command)
	}
	return nil
}

func main() {
	tag := flag.String("version", "", "Forge release tag")
	base := flag.String("base", "", "previous changelog to compare against")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: changelog [-version vX.Y.Z] [-base file] check|release|notes")
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *tag, *base); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
