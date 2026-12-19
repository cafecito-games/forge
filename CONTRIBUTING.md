# Contributing to Forge

[Open an issue](https://github.com/cafecito-games/forge/issues) to report a bug or suggest an improvement.

## Development

Forge requires Go 1.26 or later. Use Go 1.26.x, Task 3 and golangci-lint 2.11 to match CI.

On Linux, `task ci` builds the Ebitengine example. On Ubuntu, install the same
development packages as [PR Checks](.github/workflows/pr-checks.yml) once per
machine or include them in your development image.

```sh
sudo apt-get update
sudo apt-get install -y libgl1-mesa-dev libxcursor-dev libxi-dev libxinerama-dev libxrandr-dev libxxf86vm-dev libasound2-dev
```

If the linker reports `cannot find -lXxf86vm`, install `libxxf86vm-dev` and rerun
`task build`. The runtime package alone lacks the linker name `libXxf86vm.so`.

| Command | What it does |
| --- | --- |
| `task ci` | Runs the Go checks used on pull requests and pushes to main. |
| `task generate` | Updates the generated ECS code after you edit the templates. |
| `task bench` | Runs the benchmarks locally. Use `task bench -- -tags forge_tiny` for the tiny build. |
| `goreleaser release --snapshot --clean` | Builds a local source archive and checksums. |

Run `task` with no arguments to list every task.

## Changelog

For a user-facing change, add a new `- ` bullet under the appropriate `###` heading in
[Unreleased](CHANGELOG.md#unreleased). Describe the effect on users and include migration
steps for breaking changes. Use absolute links so they also work in GitHub release notes.
Leave published sections and the separate Ark history intact.

The **Changelog entry** check compares the PR merge result with its base. For internal or
documentation-only work, a maintainer can apply the `skip-changelog` label. Adding or
removing that label reruns the check. The file must still be well formed.

| Command | Effect |
| --- | --- |
| `task changelog:check` | Validate the Forge sections locally. |
| `task changelog:release VERSION=v0.1.1` | Rewrite the working copy for that version using today's UTC date. This creates no commit or tag. |
| `task changelog:notes VERSION=v0.1.0` | Print just that release's Markdown. |

## Releases

1. Run **Actions → Release** on `main` and choose patch, minor or major. Actions computes
   the next version from the latest stable GitHub release and opens a `release/vX.Y.Z`
   PR. It dates the notes at preparation time, omits empty categories and restores a
   fresh Unreleased template. Empty releases and duplicate versions fail.
2. Review the PR. Select **Approve workflows to run** if GitHub prompts you, then wait for
   the required checks and merge. Reserve `release/v*` branches for release PRs.
   If new entries land before merge, close the stale PR, delete its branch and prepare
   again from main. The release check compares the rollover with the actual base.
3. The merge triggers verification of the exact merge commit. Actions tags that commit
   and passes its versioned changelog section to GoReleaser. The GitHub release includes
   the source archive and checksums. The Go module is available by tag.

If publication fails, rerun the failed release workflow. It can reuse a tag only at the
verified commit. Direct tag pushes also trigger publication and require a matching
first Forge release section and a fresh Unreleased template in the tagged commit.
The release workflow needs permission to create pull requests in the repository's
Actions settings.

> [!WARNING]
> This fork shares its history with Ark. Push individual Forge tags only. A bulk tag push would publish Ark's version history under Forge.

## Documentation

Run **Actions → Documentation** to build the guide with fresh benchmark results. Runs from main also update the `gh-pages` branch.
