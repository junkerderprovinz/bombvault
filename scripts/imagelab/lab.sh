#!/bin/sh
# Usage: lab.sh vm.sh-arguments...
#
# Runs vm.sh in a throwaway container with /dev/kvm, one at a time through
# the build slot. LAB is the folder with the Debian cloud image, the payload
# and the disks; paths in the arguments are relative to it.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
lab=${LAB:-/mnt/cache/tmp/bv-imagelab}
slot=${SLOT:-/boot/config/build-slot.sh}
bash "$slot" docker build -q -t bv-imagelab "$here" >/dev/null
# vm.sh kills its own QEMU when it runs over; this limit only catches a
# container that hangs anyway, and the slot is free again either way.
rc=0
bash "$slot" timeout -k 30 "${LAB_LIMIT:-6000}" docker run --rm --init --name bv-imagelab --memory=3g --cpus=4 \
	-e LAB_TIMEOUT --device /dev/kvm -v "$lab":/lab bv-imagelab "$@" || rc=$?
docker rm -f bv-imagelab >/dev/null 2>&1 || true
exit $rc
