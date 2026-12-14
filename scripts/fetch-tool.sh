#!/bin/sh
# Usage: fetch-tool.sh restic|rclone VERSION ARCH DEST [OS]
#
# Installs the OS/ARCH build of restic or rclone as DEST/<tool>, or
# DEST/<tool>.exe for windows. OS is linux unless given, and darwin for macOS.
# restic is compiled from the tagged source with the Go on the PATH, which the
# Go module proxy checks against its checksum database. Upstream's binaries
# carry the Go version they were released with, and a patched standard
# library only reaches them with the next restic release.
# rclone's archive has to match upstream's SHA256SUMS, and those have to carry
# a signature by one of the keys in keys/rclone.asc, so a new version needs no
# new hashes in this repository.
set -eu

tool=$1 version=$2 arch=$3 dest=$4 os=${5:-linux}
ext=
[ "$os" = windows ] && ext=.exe
keys=$(cd "$(dirname "$0")/keys" && pwd)
mkdir -p "$dest"
dest=$(cd "$dest" && pwd)

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"

if [ "$tool" = restic ]; then
	mods=$(go env GOMODCACHE)
	# main.version is what restic's own build.go sets, so that restic version
	# reports the release.
	GOPATH=$work/gopath GOMODCACHE=$mods GOOS=$os GOARCH=$arch CGO_ENABLED=0 \
		go install -trimpath -ldflags "-s -w -X main.version=$version" "github.com/restic/restic/cmd/restic@v$version"
	# go install leaves a cross-compiled binary in a subfolder named after
	# the target, and a native one directly in bin.
	bin=$work/gopath/bin/${os}_$arch/restic$ext
	[ -f "$bin" ] || bin=$work/gopath/bin/restic$ext
	install -m 0755 "$bin" "$dest/restic$ext"
	exit 0
fi

gpg --dearmor <"$keys/$tool.asc" >keyring.gpg

case $tool in
rclone)
	url=https://downloads.rclone.org/v$version
	# rclone calls macOS osx.
	rcloneos=$os
	[ "$os" = darwin ] && rcloneos=osx
	file=rclone-v$version-$rcloneos-$arch.zip
	curl -fsSL -o SHA256SUMS "$url/SHA256SUMS" -o "$file" "$url/$file"
	# The sums are clearsigned. Lines outside the signed block still pass
	# gpgv, so only what it writes out is trusted. It writes to stdout
	# because gpgv 2.5 on macOS leaves --output files as sums.part.
	gpgv --keyring ./keyring.gpg --output - SHA256SUMS >sums
	;;
*)
	echo "unknown tool: $tool" >&2
	exit 2
	;;
esac

awk -v f="$file" '$2 == f' sums >want
if [ "$(wc -l <want)" -ne 1 ]; then
	echo "$file: not listed once in the signed SHA256SUMS" >&2
	exit 1
fi
if command -v sha256sum >/dev/null; then
	sha256sum -c want
else
	shasum -a 256 -c want
fi

# Git for Windows does not always come with unzip, while the tar of Windows
# reads zip files.
unzip_p() {
	if command -v unzip >/dev/null; then
		unzip -p "$1" "$2"
	else
		"$(cygpath -S)/tar.exe" -xOf "$1" "$2"
	fi
}

unzip_p "$file" "rclone-v$version-$rcloneos-$arch/rclone$ext" >bin
install -m 0755 bin "$dest/$tool$ext"
