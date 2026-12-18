#!/bin/sh
# Usage: [TOOL_OVERLAY=DIR] fetch-tool.sh restic|rclone VERSION ARCH DEST [OS]
#
# Compiles the OS/ARCH build of restic or rclone from the tagged source with
# the Go on the PATH and installs it as DEST/<tool>, or DEST/<tool>.exe for
# windows. OS is linux unless given. The Go module proxy checks the source
# against its checksum database, so a new version needs no new hashes here.
# Upstream's binaries carry the Go version they were released with, and a
# patched standard library only reaches them with the next release.
# TOOL_OVERLAY names a folder whose NAME.go.txt files are copied into the main
# package as NAME.go before the build, for a platform that needs a few lines
# upstream does not have. The suffix keeps go build ./... from seeing a main
# package without a main function.
set -eu

tool=$1 version=$2 arch=$3 dest=$4 os=${5:-linux}
ext=
[ "$os" = windows ] && ext=.exe
mkdir -p "$dest"
dest=$(cd "$dest" && pwd)
overlay=
[ -n "${TOOL_OVERLAY:-}" ] && overlay=$(cd "$TOOL_OVERLAY" && pwd)

# Both tools ship an x/net with open advisories (GO-2026-7051 and
# GO-2026-7052), and a plain go install would use exactly that one.
xnet=v0.64.0

case $tool in
restic)
	module=github.com/restic/restic pkg=./cmd/restic
	# main.version is what restic's own build.go sets.
	ldflags="-X main.version=$version"
	;;
rclone)
	module=github.com/rclone/rclone pkg=.
	# fs.Version is what rclone's Makefile sets, with the leading v.
	ldflags="-X github.com/rclone/rclone/fs.Version=v$version"
	;;
*)
	echo "unknown tool: $tool" >&2
	exit 2
	;;
esac

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"

go mod download "$module@v$version"
cp -R "$(go list -m -f '{{.Dir}}' "$module@v$version")" src
chmod -R u+w src
cd src
go get "golang.org/x/net@$xnet"
if [ -n "$overlay" ]; then
	for f in "$overlay"/*.go.txt; do
		cp "$f" "$pkg/$(basename "$f" .txt)"
	done
fi
CGO_ENABLED=0 GOOS=$os GOARCH=$arch \
	go build -trimpath -ldflags "-s -w $ldflags" -o "$dest/$tool$ext" "$pkg"
