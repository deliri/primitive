# Executable metadata fixtures

The metadata tests read three retained executables from `.artifacts/metadata` at the repository root. Witness filters subprocess environment variables. The tests fail if a required artifact is missing. They inspect the binaries without executing them.

Build the input files from a Git checkout. Use the historical Go 1.27.3 compiler for the format pinned by these tests. The module under test uses its own current compiler. The Linux and Darwin binaries must contain a dependency checksum and a genuine VCS revision. A third fixture exercises a replaced dependency in an isolated module file.

Run these commands from the repository root with `GO1273` pointing to the Go 1.27.3 executable and the pinned x/mod dependency already in the module cache. Preserve the checksum list alongside the inputs for transfer to a test host.

```sh
set -eu
root=$PWD
dest=$root/.artifacts/metadata
mkdir -p "$dest"
work=$(mktemp -d "$root/.artifacts/native-metadata.XXXXXXXX")
cd "$work"
cat >main.go <<'GO'
package main
import ("fmt";"golang.org/x/mod/module")
func main(){ fmt.Println(module.CheckPath("example.org/metadata")) }
GO
printf 'module github.com/deliri/primitive/v2026\n\ngo 1.27.3\n\nrequire golang.org/x/mod v0.44.0\n' >input.mod
grep '^golang.org/x/mod v0.44.0' "$root/go.sum" >input.sum
cp input.sum replacement.sum
sed 's/v0.44.0/v0.43.0/' input.mod >replacement.mod
echo 'replace golang.org/x/mod v0.43.0 => golang.org/x/mod v0.44.0' >>replacement.mod
unset GOROOT
export GOPROXY=off GOTOOLCHAIN=local CGO_ENABLED=0 GOWORK=off
GOOS=linux GOARCH=amd64 "$GO1273" build -mod=readonly -modfile="$work/input.mod" -buildvcs=true -trimpath -o "$dest/linux-amd64" .
GOOS=darwin GOARCH=arm64 "$GO1273" build -mod=readonly -modfile="$work/input.mod" -buildvcs=true -trimpath -o "$dest/darwin-arm64" .
GOOS=linux GOARCH=amd64 "$GO1273" build -mod=readonly -modfile="$work/replacement.mod" -buildvcs=true -trimpath -o "$dest/replaced" .
cd "$dest"
shasum -a256 darwin-arm64 linux-amd64 replaced >SHA256SUMS
```
