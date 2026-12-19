# Contributing to Forge

[Open an issue](https://github.com/cafecito-games/forge/issues) to report a bug or suggest an improvement.

## Development

Forge requires Go 1.26 or later. Use Go 1.26.x, Task 3 and golangci-lint 2.11 to match CI.
On Linux the Ebitengine example also requires the X11, OpenGL and ALSA development packages listed in [PR Checks](.github/workflows/pr-checks.yml).

| Command | What it does |
| --- | --- |
| `task ci` | Runs the Go checks used on pull requests and pushes to main. |
| `task generate` | Updates the generated ECS code after you edit the templates. |
| `task bench` | Runs the benchmarks locally. Use `task bench -- -tags forge_tiny` for the tiny build. |
| `goreleaser release --snapshot --clean` | Builds a local source archive and checksums. |

Run `task` with no arguments to list every task.

## Releases

Run **Actions → Release** and choose patch, minor or major. The workflow increments the latest published stable release, starting at `v0.0.0`, and tags the verified commit from main. Pushing a Forge version tag directly also starts verification and publication. The Go module is available by tag. GitHub Releases also includes a source archive and checksums.

> [!WARNING]
> This fork shares its history with Ark. Push individual Forge tags only. A bulk tag push would publish Ark's version history under Forge.

## Documentation

Run **Actions → Documentation** to build the guide with fresh benchmark results. Runs from main also update the `gh-pages` branch.
