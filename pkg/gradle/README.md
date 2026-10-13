# Gradle Wrapper

A Go package that provides a simple wrapper for executing Gradle commands using the Gradle Wrapper (gradlew).

## What is this package?

This package simplifies interaction with Gradle projects from Go code by providing a convenient API to execute Gradle commands. It automatically configures Gradle to run in non-daemon mode with plain console output and quiet logging, making it ideal for programmatic use.

## How to use it

### Basic Usage

```go
import "github.com/dector/lampa/pkg/gradle"

// Create a Gradle wrapper for a project directory
g := gradle.In("/path/to/gradle/project")

// Execute Gradle tasks
output, err := g.Execute("clean", "build")
if err != nil {
    log.Fatal(err)
}

fmt.Println(string(output))
```

### Project discovery

`FindProjectRoot(startDir string) (string, error)` searches the supplied directory,
then its parents, for the nearest regular `gradlew` file. The returned root is an
absolute, cleaned path. Pass `os.Getwd()`'s result to search from the current
working directory. Empty, missing, non-directory, or unreadable starting paths
return errors; unexpected wrapper stat errors are preserved with context.
Directories and other non-regular files named `gradlew` are skipped. Symlinks to
regular files are accepted; ancestor traversal uses lexical paths, not resolved
symlink paths. Execute permissions are not required for discovery.

Discovery alone does not execute Gradle or locate configuration. `lampa +init`
uses this API for automatic ID detection; its config stays in the current directory.

### Android application ID detection

```go
id, err := gradle.DetectApplicationID(ctx, cwd, ":app") // "" auto-selects a single app
apps, err := gradle.DetectApplications(ctx, projectRoot) // []gradle.Application
```

`DetectApplicationID(context.Context, startDir, module) (string, error)` finds the
nearest root, queries applications, then selects an exact module path in Go. Zero
apps, multiple apps without a selection, unknown modules, and missing/blank IDs
return clear errors. Ambiguity errors list modules. The ID is the base
`defaultConfig.applicationId` only: no namespace fallback, variant IDs, flavors,
or build-type suffixes.

`DetectApplications(context.Context, projectDir) ([]Application, error)` queries
all `com.android.application` modules in that root build (including a root app).
Each result has `Module` and `ApplicationID`; missing IDs are empty strings.
Results are sorted by module path. Included/composite builds are not searched.

Execution uses an executable `gradlew`, direct argument passing (no shell), and a
unique private temp directory containing an init script and versioned JSON result
file. Temp files are cleaned up on return, including failure/cancellation. Console
logs are not parsed as results; execution errors include combined logs. Module
selection is never interpolated into the script. A uniquely named, explicitly
root-qualified task inspects the Android DSL after project evaluation. Configure
on demand and configuration caching are disabled to evaluate all modules. No app
build task is requested, though project configuration itself can have side effects.
Gradle must support `tasks.register` and `--no-configuration-cache` (Gradle 6.6+).

**Trust and runtime requirements:** Gradle executes project/wrapper code. Only use
trusted projects. Java and any environment required to configure the project are
needed (some Android projects may require an SDK even without building). First use
may download Gradle/plugins and take time. Context cancellation kills the wrapper;
waiting on inherited output pipes is bounded, but independently spawned processes
are not guaranteed to stop. Cleanup cannot be guaranteed after process termination
such as SIGKILL. `--package-id` on `lampa +init` bypasses all discovery and Gradle
execution; any `--module` is then ignored.

### API Reference

#### `In(dir string) Gradle`

Creates a new Gradle instance for the specified project directory. The directory should contain a `gradlew` executable.

**Parameters:**
- `dir`: Path to the Gradle project root directory

**Returns:** A `Gradle` instance

#### `Execute(args ...string) (GradleOutput, error)`

Runs a Gradle command with the specified arguments. Automatically adds the following flags:
- `--no-daemon`: Prevents the Gradle daemon from starting
- `--console plain`: Uses plain console output (no ANSI colors)
- `-q`: Quiet mode (less verbose output)

**Parameters:**
- `args`: Gradle task names and arguments

**Returns:**
- `GradleOutput`: Combined stdout/stderr output
- `error`: Any error that occurred during execution

#### `GradlewPath() string`

Returns the complete file path to the gradlew executable in the project directory.

**Returns:** Full path to gradlew

#### `EnsureExistsAndIsAFile() error`

Validates that the gradlew wrapper exists in the project directory and is a regular file (not a directory). This is useful for validating the Gradle setup before attempting to execute commands.

**Returns:**
- `error`: An error if the wrapper doesn't exist, can't be accessed, or is a directory; `nil` if validation succeeds

### Example: Validating Gradle setup

```go
g := gradle.In("/path/to/project")

// Validate that gradlew exists and is a file
if err := g.EnsureExistsAndIsAFile(); err != nil {
    log.Fatalf("Gradle wrapper validation failed: %v", err)
}

// Now safe to execute Gradle commands
output, err := g.Execute("tasks")
```

### Example: Running multiple tasks

```go
g := gradle.In("/path/to/project")

// Run clean and build tasks
output, err := g.Execute("clean", "build", "--stacktrace")
if err != nil {
    fmt.Printf("Build failed: %s\n", output)
    return err
}

fmt.Printf("Build successful:\n%s\n", output)
```

## Requirements

- The target directory must contain a `gradlew` (Gradle Wrapper) executable.
- The gradlew executable must have execute permissions.

## Contributing

This package is part of the [Lampa](https://github.com/dector/lampa) project. See the main repository for contribution guidelines.

## License

MIT License - see the main Lampa project for details.
