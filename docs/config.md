# Project configuration

The `internal/config` package supports parsing `lampa.kdl` using
[github.com/dector/kdly](https://github.com/dector/kdly) (KDL v2).

```kdl
app packageId=foo.bar
```

Quoted strings and KDL comments are also supported:

```kdl
// Application metadata
app packageId="foo.bar"
```

## Validation

- Exactly one `app` node is required.
- `packageId` must be a non-empty string, not just whitespace.
- Unknown nodes/properties, positional arguments, children, and type annotations
  are rejected.
- Duplicate properties follow KDL v2 rules: the rightmost value wins.
- The package ID is preserved as supplied. Android identifier syntax is not
  validated yet.

## Internal API

- `config.Parse(input)` parses text into `Config.App.PackageID`.
- `config.Load(path)` explicitly reads and parses a file. Errors include the path,
  and underlying read/parse errors are wrapped.
- `config.FileName` is `lampa.kdl`.

Existing CLI commands do not discover or load this file yet. `lampa +init`
creates it in cwd, detecting the base application ID from the nearest Gradle
project in cwd or its parents, or using an explicit `--package-id` to bypass
Gradle. See [initialization usage](../README.md#initialize-project-configuration).
