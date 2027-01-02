#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(cat VERSION)
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
out=${1:-dist}
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp LICENSE README.md README.zh-CN.md CONTRIBUTING.md CHANGELOG.md "$tmp/"
mkdir -p "$tmp/docs" "$tmp/examples/workflows" "$tmp/examples/openfactory"
cp examples/openfactory/{accounts,usage}.json "$tmp/examples/openfactory/"
cp examples/workflows/starter.toml "$tmp/examples/workflows/"
cp docs/{agent-factory.md,account-routing.md,usage.gif,usage.png,guide.md,verification.md,work.md,bootstrap.md,intervention.md,roster.md,workflows.md,templates.md,v1.3.md,logo.svg,demo.gif,workflow.png,workflow-zh.png,welcome-en.png,welcome-zh.png,settings-en.png,settings-zh.png} "$tmp/docs/"
for os in darwin linux; do
  for arch in arm64 amd64; do
    name=lazynoodle_${version}_${os}_${arch}.tar.gz
    echo "Building $name"
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -mod=readonly -buildvcs=false -trimpath -ldflags='-s -w' -o "$tmp/lazynoodle" ./cmd/lazynoodle
    COPYFILE_DISABLE=1 tar -czf "$out/$name" -C "$tmp" lazynoodle LICENSE README.md README.zh-CN.md CONTRIBUTING.md CHANGELOG.md docs examples
  done
done
(cd "$out" && shasum -a 256 lazynoodle_"$version"_{darwin,linux}_{arm64,amd64}.tar.gz > checksums.txt && shasum -a 256 -c checksums.txt)
