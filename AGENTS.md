# AGENTS.md - slack-cli

Instructions for AI coding agents working on this repository.

## Project Overview

The Slack CLI is a command-line interface for building apps on the Slack Platform. Written in Go, it provides developers with tools to create, run, deploy, and manage Slack apps locally and remotely.

## Development Commands

### Building

```bash
make build              # Build the CLI (includes linting and cleaning)
make build-ci           # Build for CI (skips lint and tests)
./bin/slack --version   # Run the compiled binary
```

### Testing

```bash
make test                                          # Run all unit tests
make test testdir=cmd/auth testname=TestLoginCommand  # Run specific test
make coverage                                      # View test coverage report
bash scripts/upgrade-test.sh                       # Update a build below the latest release with auto-update, in an empty home
pwsh scripts/upgrade-windows-test.ps1              # Same, on Windows
```

### Linting

```bash
make lint                      # Run golangci-lint
go tool golangci-lint version  # Verify linter version
```

### Formatting

Always run `gofmt -w` on changed Go files after making edits to ensure proper formatting.

### Other Commands

```bash
make init               # Initialize project (fetch tags, dependencies)
make clean              # Remove build artifacts (bin/, dist/)
make docs               # Generate command and error reference docs
```

## Architecture

### Project Structure

```
cmd/              Commands (user interface layer)
  ├── auth/       Authentication commands
  ├── app/        App management commands
  ├── platform/   Platform commands (deploy, run, activity)
  ├── project/    Project commands (create, init, samples)
  └── root.go     Root command initialization and alias mapping

internal/         Private packages (implementation details)
  ├── api/        Slack API client and HTTP communication
  ├── app/        App manifest and client logic
  ├── auth/       Authentication handling
  ├── config/     Configuration management
  ├── hooks/      Hook system for lifecycle events
  ├── iostreams/  I/O handling (stdin, stdout, stderr)
  ├── shared/     Shared client factory pattern
  └── experiment/ Feature flag system

main.go           Entry point with tracing and context setup
```

### Key Architectural Patterns

**Command Aliases**: Many commands have shortcut aliases defined in `cmd/root.go`'s `AliasMap`:

- `slack login` → `slack auth login`
- `slack deploy` → `slack platform deploy`
- `slack create` → `slack project create`

**Client Factory Pattern**: `internal/shared/clients.go` provides a `ClientFactory` that manages shared clients and configurations across commands:

- `API()` - Slack API client
- `Auth()` - Authentication client
- `AppClient()` - App management client
- `Config` - Configuration state
- `IO` - I/O streams
- `Fs` - File system (afero)

Commands receive the `ClientFactory` and use it to access functionality.

**Context-Based State**: The codebase uses `context.Context` extensively to pass runtime state (session IDs, trace IDs, versions) through the call stack via `internal/slackcontext`.

**Tracing**: OpenTelemetry is initialized in `main.go` for observability, sending over OTLP. Start spans with `tracer.Start(ctx, name)` and end them with `span.End()`.

**Hook System**: `internal/hooks/` implements a lifecycle hook system that allows SDK projects to inject custom behavior at key points. The specification exists in `docs/reference/hooks` files.

**Experiment System**: Features can be gated behind experiments defined in `internal/experiment/experiment.go`:

- Add new experiments as constants
- Register in `AllExperiments` slice
- Enable permanently via `EnabledExperiments`
- Use `--experiment` flag to toggle

### Command Structure

Commands follow this pattern:

1. Define in `cmd/<category>/<command>.go`
2. Create a Cobra command with use/short/long descriptions
3. Add flags specific to that command
4. Implement `RunE` function that receives clients
5. Add unit tests in `*_test.go` alongside

Example command structure:

```go
func NewExampleCommand(clients *shared.ClientFactory) *cobra.Command {
    return &cobra.Command{
        Use:   "example",
        Short: "Brief description",
        RunE: func(cmd *cobra.Command, args []string) error {
            ctx := cmd.Context()
            // Command implementation using clients
            return nil
        },
    }
}
```

### Testing Philosophy

- Unit tests live alongside code with `_test.go` suffix
- Mock implementations use `_mock.go` suffix
- Test code uses syntax compatible with the minimum supported Go version (see `go.mod`)
- The codebase uses `testify` for assertions and `testify/mock` for mocking
- Mock the `ClientFactory` and its dependencies for testing
- Always mock file system operations using `afero.Fs` to enable testability

### Test Naming Conventions

Test function names use the format `Test_StructName_FunctionName` for methods on a struct, or `Test_FunctionName` for package-level functions:

```go
func Test_Client_GetAppStatus(t *testing.T) { ... }  // struct method
func Test_getKeyLength(t *testing.T) { ... }         // package-level function
```

### Test Ordering Conventions

Constructor functions (`NewXYZ`) should always be declared first, at the top of the test file. After constructors, test functions should be ordered alphabetically within each file. When a file has logical sections (separated by comments), tests should be alphabetical within each section. Getter and setter functions are grouped together under the base name — ignore the `Get` or `Set` prefix when determining order (e.g. `Test_AppName` and `Test_SetAppName` both sort under `A`). Exceptions to alphabetical ordering can be made when it doesn't work well for readability or logical grouping.

### Table-Driven Test Conventions

**Preferred: Map pattern** - uses `tc` for test case variable:

```go
tests := map[string]struct {
    input    string
    expected string
}{...}
for name, tc := range tests {
    t.Run(name, func(t *testing.T) {
        // use tc.field
    })
}
```

### Error Handling

- Wrap errors returned across package boundaries with `slackerror.Wrap(err, slackerror.ErrCode)` so they carry a structured error code
- Register new error codes in `internal/slackerror/errors.go`: add a constant and an entry in `ErrorCodeMap`
- Error codes are alphabetically ordered in both the constants block and `ErrorCodeMap`

## Version Management

Versions use semantic versioning with git tags (format: `v*.*.*`).

Version is generated dynamically using `git describe` and injected at build time:

```bash
LDFLAGS=-X 'github.com/slackapi/slack-cli/internal/version.Version=`git describe --tags --match 'v*.*.*'`'
```

**Versioning Rules**:

- `semver:patch` - Bug fixes and changes behind experiment flags
- `semver:minor` - New features (once experiments are removed)
- `semver:major` - Breaking changes

User-facing changes include a changeset in `.changeset/` with the bump level from these rules. Changes behind an experiment flag don't include a changeset until the experiment is removed. See the [maintainers guide](.github/MAINTAINERS_GUIDE.md#updating-changesets) for the format. Merging changesets to `main` opens or updates the release PR.

## Deprecation Process

When deprecating features, commands, or flags:

1. **Commands**: Add `Deprecated` attribute, optionally set `Hidden: true`
2. **Flags**: Print deprecation warning on use, hide with `.Hidden` attribute
3. **Public functionality**: Add comment `// DEPRECATED(semver:major): <description and migration path>`
4. **Internal functionality**: Add comment `// DEPRECATED: <description>`

## Style Guide

See [`.github/STYLE_GUIDE.md`](.github/STYLE_GUIDE.md) for conventions on command inputs and outputs.

### Doc Comments

Each function and method declaration, exported or unexported, gets a doc comment that starts with its name and says what it does or why, beyond what the name and signature already show:

```go
// parseParams converts key=value arguments into url.Values
func parseParams(params []string) (url.Values, error) {
```

A comment that only repeats the name, like `// getAppName gets the app name`, adds nothing: describe the inputs, outputs, edge cases or reason instead. Test functions, `Test_*` and older `TestXxx` alike, skip the doc comment, since their names follow the test naming conventions above. Comments inside function bodies stay rare: prefer a clearer variable or function name, unless a new function would be harder to follow than the inline code.

## Important Configuration Files

- `.golangci.yml` - Linter configuration with custom initialisms (CLI, API, SDK, etc.), staticcheck rules, and a depguard rule that keeps `internal` packages from importing `cmd` packages
- `.goreleaser.yml` - Release build configuration for multi-platform binaries
- `Makefile` - Common development tasks and build scripts
- `go.mod` - Go module dependencies and minimum Go version (see `go.mod` for current version)
- `.circleci/config.yml` - CircleCI workflows for CI/CD pipeline
- `.github/workflows/` - GitHub Actions for automated testing and releases
- `.githooks/` - Opt-in Git hooks (enable with `git config core.hooksPath .githooks`)

## Commit Message Format

When creating commits and PRs, append to the end of the commit message:

```
Co-Authored-By: Claude <svc-devxp-claude@slack-corp.com>
```

Use conventional commit format (feat:, fix:, chore:, etc.) for commit titles.

## Working with the Codebase

### Adding a New Command

1. Create `cmd/<category>/<command>.go`
2. Implement command using `NewXCommand(clients *shared.ClientFactory) *cobra.Command`
3. Register in `cmd/root.go` `Init()` function
4. Add tests in `cmd/<category>/<command>_test.go`
5. Run `make docs` to generate docs
6. Consider adding command alias in `AliasMap` if appropriate

### Command Descriptions and Documentation

Command `Long` descriptions are parsed as Go `text/template` by `docgen` and rendered as MDX for the documentation site. Escape `{` and `[` as `\{` and `\[` in description text to prevent build errors on the docs site. Available template functions: `{{Emoji "name"}}`, `{{LinkText "url"}}`, `{{ToBold "text"}}`.

### Adding New Dependencies

1. Update `go.mod` with the new module version
2. Run `go mod tidy` to update `go.sum`
3. Use `go mod graph | grep <module>` to inspect dependency tree

### Understanding API Calls

All Slack API interactions go through `internal/api/`:

- `client.go` - HTTP client setup
- `app.go` - App management API calls
- `auth.go` - Authentication API calls
- `datastore.go` - Datastore API calls
- Each file has corresponding `*_test.go` with mocks

### File System Operations

Always use `clients.Fs` (afero.Fs) instead of direct `os` calls to enable testing and mocking.

Use the CLI's own packages over the standard library where one exists. Operating system calls, like the working directory and environment variables, go through `clients.Os`. When it lacks a function, add it to the `Os` interface in `internal/shared/types/slackdeps.go`, with a mock in `internal/slackdeps/os_mock.go`, instead of calling `os` directly.

## Development Notes

- The CLI binary in development builds is at `./bin/slack`
- Official releases use `/usr/local/bin/slack`
- Set `SLACK_DISABLE_TELEMETRY="true"` to disable telemetry during development
- View experiments with `slack --help --verbose`
- Build artifacts are in `bin/` (local builds) and `dist/` (release builds)
- The `make build` command runs linting automatically before building
- When testing locally, always use `./bin/slack` to avoid conflicts with globally installed versions
