# Working on Forge

These instructions apply throughout the repository. Forge is an independent fork of Ark.
Use Go 1.26 or later and keep the core library dependency-free. See
[CONTRIBUTING.md](CONTRIBUTING.md) for the development and release workflows.

## Changelog

For every user-facing change, add a new Markdown bullet beginning with `- ` under
[Unreleased](CHANGELOG.md#unreleased) in the same PR. This includes bug fixes,
performance improvements and changes to supported Go versions.

Use the existing heading that best describes the effect on users.

| Heading | What to include |
| --- | --- |
| Added | New APIs or capabilities and what they enable |
| Changed | Changes to existing behavior or defaults |
| Fixed | The symptom users encountered and when it occurred |
| Performance | The operation and workload that improved, with measurements for numerical claims |
| Breaking Changes | What stops working and how users should migrate |

Write concise release notes from the user's perspective. Use absolute URLs for links
because the same text appears on GitHub Releases. Preserve other pending entries,
published Forge releases and the Ark history. Leave version headings, dates and
rollover to the release workflow.

For documentation-only or internal changes with no user-facing effect, leave
`CHANGELOG.md` unchanged. Apply `skip-changelog` when authorized to manage the PR,
or flag the label for a maintainer. Never use it to bypass a user-facing entry.

Run `task changelog:check` to validate the file. For user-facing work, also review
the diff against the PR base. CI checks for a new bullet under Unreleased, so
editing an existing bullet alone will not pass.

## Code and verification

- Update the affected API documentation and user guide alongside behavior changes.
- Update the [Forge ECS skill](skills/forge-ecs/SKILL.md) when changes affect
  setup, recommended usage, examples or audit guidance. Check any revised Go
  examples against the current API.
- Edit generated API templates in `ecs/internal/generate`, run `task generate` and
  include the regenerated files in the same change.
- Cover bug fixes with regression tests. Use the Go standard library for assertions.
- On Linux, see [development dependencies](CONTRIBUTING.md#development) for
  the Ebitengine build required by `task ci`.
- Run focused tests while developing and `task ci` for code changes before handoff.
  Run `git diff --check` and report any checks that could not run.
