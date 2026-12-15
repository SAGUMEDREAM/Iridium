#!/bin/sh
# Only test binaries linking internal/store change with the oneconn tag.
set -eu
go=${GO:-go}
deps=$("$go" list -tags oneconn -deps -test \
  -f '{{if eq .Name "main"}}{{.ImportPath}} {{join .Deps ","}}{{end}}' ./internal/...)
packages=$(printf '%s\n' "$deps" | awk '$1 ~ /\.test$/ && /\/internal\/store([, ]|$)/ {sub(/\.test$/, "", $1); print $1}')
[ -n "$packages" ] || { echo 'no store test packages found' >&2; exit 1; }
# Go import paths contain no whitespace or shell wildcards.
exec "$go" test -tags oneconn $packages
