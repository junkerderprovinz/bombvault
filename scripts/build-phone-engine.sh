#!/bin/sh
# Usage: build-phone-engine.sh VERSION
#
# Compiles the engine, restic and rclone for the phone, with the same bytes on
# every machine, because F-Droid compares its build with ours.
set -eu

version=$1
cd "$(dirname "$0")/.."

# Android runs a program only from the folder it unpacks libraries into, which
# takes files named lib*.so.
libs=$PWD/android/app/src/main/jniLibs/arm64-v8a
tools=$(mktemp -d)
trap 'rm -rf "$tools"' EXIT
mkdir -p "$libs"

# Another Go release writes other programs, so a newer one on the PATH fetches
# the one go.mod names.
GOTOOLCHAIN=$(sed -n 's/^toolchain //p' go.mod)
export GOTOOLCHAIN

CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=false \
	-ldflags "-s -w -X github.com/junkerderprovinz/bombvault/internal/api.Version=$version" \
	-o "$libs/libbombvault.so" ./cmd/bombvault

# Go finds no nameserver on Android without the file in android/restic.
export TOOL_OVERLAY=android/restic
for tool in restic rclone; do
	pin=$(echo "$tool" | tr a-z A-Z)_VERSION
	sh scripts/fetch-tool.sh "$tool" "$(sed -n "s/^ARG $pin=//p" Dockerfile)" arm64 "$tools"
	cp "$tools/$tool" "$libs/lib$tool.so"
done
