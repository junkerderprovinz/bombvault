#!/bin/sh
# Usage: fetch-tool.sh restic|rclone VERSION ARCH DEST [OS]
#
# Installs the upstream OS/ARCH build of restic or rclone as DEST/<tool>, or
# DEST/<tool>.exe for windows. OS is linux unless given, and darwin for macOS.
# restic publishes no windows arm64 build, so that one is compiled from the
# tagged source, which the Go module proxy checks against its checksum
# database.
# The archive has to match upstream's SHA256SUMS, and those have to carry a
# signature by one of the keys in keys/<tool>.asc, so a new version needs no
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

if [ "$tool-$os-$arch" = restic-windows-arm64 ]; then
	mods=$(go env GOMODCACHE)
	GOPATH=$work/gopath GOMODCACHE=$mods GOOS=windows GOARCH=arm64 CGO_ENABLED=0 \
		go install -trimpath -ldflags "-s -w" "github.com/restic/restic/cmd/restic@v$version"
	# go install leaves a cross-compiled binary in a subfolder named after
	# the target, and a native one on an arm64 runner directly in bin.
	bin=$work/gopath/bin/windows_arm64/restic.exe
	[ -f "$bin" ] || bin=$work/gopath/bin/restic.exe
	install -m 0755 "$bin" "$dest/restic.exe"
	exit 0
fi

gpg --dearmor <"$keys/$tool.asc" >keyring.gpg

case $tool in
restic)
	url=https://github.com/restic/restic/releases/download/v$version
	file=restic_${version}_${os}_$arch.bz2
	[ "$os" = windows ] && file=restic_${version}_${os}_$arch.zip
	curl -fsSL -o SHA256SUMS "$url/SHA256SUMS" -o SHA256SUMS.asc "$url/SHA256SUMS.asc" -o "$file" "$url/$file"
	gpgv --keyring ./keyring.gpg SHA256SUMS.asc SHA256SUMS
	mv SHA256SUMS sums
	;;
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

case $tool$ext in
restic) bunzip2 -c "$file" >bin ;;
restic.exe) unzip_p "$file" "restic_${version}_${os}_$arch.exe" >bin ;;
rclone*) unzip_p "$file" "rclone-v$version-$rcloneos-$arch/rclone$ext" >bin ;;
esac
install -m 0755 bin "$dest/$tool$ext"
