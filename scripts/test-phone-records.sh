#!/bin/sh
# Usage: test-phone-records.sh APK
#
# Writes made-up messages, calls and contacts to the rooted emulator adb is
# connected to, reads them back and compares. It leaves them there, so it is no
# test for a phone somebody uses.
set -eu

data=$(cd "$(dirname "$0")" && pwd)/testdata/phone-records
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
adb push "$1" /data/local/tmp/bombvault.apk >/dev/null

records() {
	adb shell app_process -Djava.class.path=/data/local/tmp/bombvault.apk /system/bin bombvault.halleluja.design.Records "$1" "$2" "$3" | tail -n 1 | tr -d '\r'
}

expect() {
	if [ "$2" != "$3" ]; then
		echo "$1: $2 instead of $3" >&2
		exit 1
	fi
	echo "$1: $2"
}

for kind in sms calls contacts; do
	saved=$(python3 -c 'import json, sys; print(len(json.load(open(sys.argv[1], encoding="utf-8"))))' "$data/$kind.json")
	adb push "$data/$kind.json" /data/local/tmp/saved.json >/dev/null
	expect "$kind before" "$(records export $kind /data/local/tmp/read.json)" 0
	expect "$kind added" "$(records import $kind /data/local/tmp/saved.json)" "$saved"
	expect "$kind added again" "$(records import $kind /data/local/tmp/saved.json)" 0
	expect "$kind read" "$(records export $kind /data/local/tmp/read.json)" "$saved"
	adb pull /data/local/tmp/read.json "$work/$kind.json" >/dev/null
	python3 - "$data/$kind.json" "$work/$kind.json" <<'PY'
import json
import sys


def rows(record):
    # Android renders a photo anew, so only its presence can be compared.
    for row in record.get("data", [record]):
        yield {k: v for k, v in row.items() if not k.endswith(":base64")}


saved, read = (json.load(open(path, encoding="utf-8")) for path in sys.argv[1:])
for want, got in zip(saved, read):
    there = list(rows(got))
    for row in rows(want):
        if not any(row.items() <= other.items() for other in there):
            sys.exit(f"{row} did not come back, there is {there}")
    if want.get("starred") != got.get("starred"):
        sys.exit(f"starred did not come back in {got}")
PY
done
