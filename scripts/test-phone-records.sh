#!/bin/sh
# Usage: test-phone-records.sh APK DEBUG_APK TEST_APK
#
# Writes made-up messages, calls, contacts and events to the rooted emulator
# adb is connected to, reads them back and compares. APK does so as root the way
# the engine does, and then the installed DEBUG_APK with the permissions of an
# app, driven by TEST_APK. It clears what the phone had and leaves its own
# records there, so it is no test for a phone somebody uses.
set -eu

data=$(cd "$(dirname "$0")" && pwd)/testdata/phone-records
app=bombvault.halleluja.design
tmp=/data/local/tmp
own=/data/data/$app/cache
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

as_root() {
	adb shell app_process -Djava.class.path=$tmp/bombvault.apk /system/bin $app.Records "$1" "$2" "$tmp/$3" | tail -n 1 | tr -d '\r'
}

# Prints the answer of the app to the arguments, which are pairs of a name and a value.
ask() {
	said=$(adb shell am instrument -w "$@" $app.test/$app.RecordsInstrumentation | tr -d '\r')
	case $said in
	*"answer="*) echo "$said" | sed -n 's/^INSTRUMENTATION_RESULT: answer=//p' ;;
	*) echo "$said" >&2 && return 1 ;;
	esac
}

as_app() {
	ask -e verb "$1" -e kind "$2" -e file "$own/$3" | sed 's/^{"count":\([0-9]*\)}$/\1/'
}

put() {
	adb push "$1" $tmp/saved.json >/dev/null
	adb shell chmod 644 $tmp/saved.json
	[ "$way" = as_root ] || adb shell run-as $app cp $tmp/saved.json $own/saved.json
}

get() {
	if [ "$way" = as_root ]; then
		adb pull $tmp/read.json "$1" >/dev/null
	else
		adb exec-out run-as $app cat $own/read.json >"$1"
	fi
}

expect() {
	if [ "$2" != "$3" ]; then
		echo "$way, $1: $2 instead of $3" >&2
		exit 1
	fi
	echo "$way, $1: $2"
}

names() {
	case $2 in
	*"$3"*) echo "$way, $1: $2" ;;
	*) echo "$way, $1: $2 does not name $3" >&2 && exit 1 ;;
	esac
}

comes_back() {
	saved=$(python3 -c 'import json, sys; print(len(json.load(open(sys.argv[1], encoding="utf-8"))))' "$data/$1.json")
	put "$data/$1.json"
	expect "$1 before" "$($way export "$1" read.json)" 0
	expect "$1 added" "$($way import "$1" saved.json)" "$saved"
	expect "$1 added again" "$($way import "$1" saved.json)" 0
	expect "$1 read" "$($way export "$1" read.json)" "$saved"
	get "$work/$1.json"
	python3 - "$data/$1.json" "$work/$1.json" <<'PY'
import json
import sys


def fits(want, got):
    if isinstance(want, dict):
        # Android renders a photo anew, so only its presence can be compared.
        return all(k in got and (k.endswith(":base64") or fits(v, got[k])) for k, v in want.items())
    if isinstance(want, list):
        return all(any(fits(one, other) for other in got) for one in want)
    return want == got


saved, read = (json.load(open(path, encoding="utf-8")) for path in sys.argv[1:])
for record in saved:
    if not any(fits(record, other) for other in read):
        sys.exit(f"{record} did not come back, there is {read}")
PY
}

stand_in() {
	ask -e verb sms-begin >/dev/null
	adb shell cmd role add-role-holder android.app.role.SMS $app
	expect "SMS app" "$(ask -e verb sms-app)" $app
}

step_back() {
	ask -e verb sms-end >/dev/null
	for _ in $(seq 20); do
		[ "$(ask -e verb sms-app)" = "$before" ] && break
		sleep 3
	done
	expect "SMS app afterwards" "$(ask -e verb sms-app)" "$before"
}

way=as_root
adb push "$1" $tmp/bombvault.apk >/dev/null
for kind in sms calls contacts calendar; do
	comes_back $kind
done

way=as_app
adb install -r "$2" >/dev/null
adb install -r "$3" >/dev/null
names "sms without leave" "$(as_app export sms read.json)" READ_SMS
names "calls without leave" "$(as_app export calls read.json)" READ_CALL_LOG
names "contacts without leave" "$(as_app export contacts read.json)" READ_CONTACTS
names "calendar without leave" "$(as_app export calendar read.json)" READ_CALENDAR
for permission in READ_SMS READ_CALL_LOG WRITE_CALL_LOG READ_CONTACTS WRITE_CONTACTS READ_CALENDAR WRITE_CALENDAR; do
	adb shell pm grant $app android.permission.$permission
done
for kind in calls contacts calendar; do
	ask -e verb clear -e kind $kind >/dev/null
	comes_back $kind
done
# The first Choir and the moved one, but not the cancelled one.
expect "occurrences" "$(ask -e verb occurrences -e from 1704326400000 -e to 1705622400000)" 2

put "$data/sms.json"
names "sms beside the SMS app" "$(as_app import sms saved.json)" "only the SMS app"
before=$(ask -e verb sms-app)
stand_in
ask -e verb clear -e kind sms >/dev/null
comes_back sms
step_back
# Quicker than Android looks at what changed.
stand_in
step_back
