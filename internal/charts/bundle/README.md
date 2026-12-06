# Embedded chart bundle

`make charts` downloads the charts pinned in `charts.lock` into this directory.
The `.tgz` files are ignored by git. The operator embeds this directory with
`//go:embed bundle`, so a build without `make charts` starts with an empty
bundle and fails at runtime with a clear error.

Do not add chart files by hand. Update `charts.lock` instead.
