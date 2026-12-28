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

# Leaves the number of records alone in an answer that names no missing attachment.
number() {
	sed 's/^{"count":\([0-9]*\),"unread":0}$/\1/'
}

# Both ways take a verb, a kind, a file and the word accounts, if those are to be read too.
as_root() {
	adb shell app_process -Djava.class.path=$tmp/bombvault.apk /system/bin $app.Records "$1" "$2" "$tmp/$3" ${4:-} | tail -n 1 | tr -d '\r' | number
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
	ask -e verb "$1" -e kind "$2" -e file "$own/$3" ${4:+-e accounts true} | number
}

# Lays the made-up records in "saved" and an empty folder "read" where the way finds them.
lay_out() {
	if [ "$way" = as_root ]; then
		adb shell rm -rf $tmp/saved $tmp/read
		adb push "$data" $tmp/saved >/dev/null
		adb shell chmod -R a+rX $tmp/saved
		adb shell mkdir $tmp/read
	else
		adb shell run-as $app rm -rf $own/saved $own/read
		adb shell run-as $app mkdir -p $own/read
		adb shell run-as $app cp -r $tmp/saved $own/saved
	fi
}

# Fetches what the way read into the folder "read" at $1.
get() {
	mkdir -p "$1"
	if [ "$way" = as_root ]; then
		adb pull $tmp/read "$1" >/dev/null
	else
		adb exec-out run-as $app tar -C $own -cf - read | tar -C "$1" -xf -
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

# The files the records of a kind lie in.
files() {
	case $1 in
	sms) echo sms.json mms.json ;;
	*) echo "$1.json" ;;
	esac
}

count() {
	(cd "$data" && python3 -c 'import json, sys; print(sum(len(json.load(open(path, encoding="utf-8"))) for path in sys.argv[1:]))' $(files "$1"))
}

comes_back() {
	saved=$(count "$1")
	expect "$1 before" "$($way export "$1" "read/$1.json")" 0
	expect "$1 added" "$($way import "$1" "saved/$1.json")" "$saved"
	expect "$1 added again" "$($way import "$1" "saved/$1.json")" 0
	expect "$1 read" "$($way export "$1" "read/$1.json")" "$saved"
	get "$work/$way-$1"
	for file in $(files "$1"); do
		same "$data" "$work/$way-$1/read" "$file"
	done
}

# Fails when a record of the file $3 in the folder $1 is not in $2 too.
same() {
	python3 - "$@" <<'PY'
import hashlib
import json
import pathlib
import sys


def fits(want, got):
    if isinstance(want, dict):
        # Android renders a photo anew, so only its presence can be compared.
        return all(k in got and (k.endswith(":base64") or fits(v, got[k])) for k, v in want.items())
    if isinstance(want, list):
        return all(any(fits(one, other) for other in got) for one in want)
    return want == got


*folders, file = sys.argv[1:]
saved, read = (json.loads(pathlib.Path(folder, file).read_text(encoding="utf-8")) for folder in folders)
for record in saved:
    if not any(fits(record, other) for other in read):
        sys.exit(f"{record} did not come back, there is {read}")
    for part in record.get("parts", []):
        if "file" in part and hashlib.sha256(pathlib.Path(folders[1], "mms", part["file"]).read_bytes()).hexdigest() != part["file"]:
            sys.exit(f"the content of {part} is another one")
PY
}

# What an account holds is read only on demand and comes back once the account is gone.
account_comes_back() {
	ask -e verb clear -e kind "$1" >/dev/null
	expect "$1 account made" "$(ask -e verb account-begin -e kind "$1")" true
	expect "$1 without the account" "$($way export "$1" "read/$1.json")" 0
	expect "$1 with the account" "$($way export "$1" "read/$1.json" accounts)" 1
	expect "$1 added beside the account" "$($way import "$1" "read/$1.json")" 0
	expect "$1 account removed" "$(ask -e verb account-end)" true
	for _ in $(seq 20); do
		[ "$($way export "$1" read/after.json accounts)" = 0 ] && break
		sleep 3
	done
	expect "$1 added without the account" "$($way import "$1" "read/$1.json")" 1
	expect "$1 on the phone" "$($way export "$1" read/after.json)" 1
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
lay_out
for kind in sms calls contacts calendar; do
	comes_back $kind
done

way=as_app
adb install -r "$2" >/dev/null
adb install -r "$3" >/dev/null
lay_out
names "sms without leave" "$(as_app export sms read/sms.json)" READ_SMS
names "calls without leave" "$(as_app export calls read/calls.json)" READ_CALL_LOG
names "contacts without leave" "$(as_app export contacts read/contacts.json)" READ_CONTACTS
names "calendar without leave" "$(as_app export calendar read/calendar.json)" READ_CALENDAR
for permission in READ_SMS READ_CALL_LOG WRITE_CALL_LOG READ_CONTACTS WRITE_CONTACTS READ_CALENDAR WRITE_CALENDAR; do
	adb shell pm grant $app android.permission.$permission
done
for kind in calls contacts calendar; do
	ask -e verb clear -e kind $kind >/dev/null
	comes_back $kind
done
# The first Choir and the moved one, but not the cancelled one.
expect "occurrences" "$(ask -e verb occurrences -e from 1704326400000 -e to 1705622400000)" 2

for way in as_root as_app; do
	account_comes_back contacts
	account_comes_back calendar
done

names "sms beside the SMS app" "$(as_app import sms saved/sms.json)" "only the SMS app"
before=$(ask -e verb sms-app)
stand_in
ask -e verb clear -e kind sms >/dev/null
# Drafts and the like, which no backup takes.
ask -e verb mms-unfinished >/dev/null
comes_back sms
step_back

picture=$(adb shell find /data/user_de/0/com.android.providers.telephony/app_parts -type f | tr -d '\r' | head -n 1)
adb shell rm "$picture"
for way in as_root as_app; do
	expect "sms without a picture" "$($way export sms read/sms.json)" "{\"count\":$(count sms),\"unread\":1}"
done
# Quicker than Android looks at what changed.
stand_in
ask -e verb clear -e kind sms >/dev/null
expect "sms added without a picture" "$(as_app import sms read/sms.json)" "{\"count\":$(count sms),\"unread\":1}"
step_back
