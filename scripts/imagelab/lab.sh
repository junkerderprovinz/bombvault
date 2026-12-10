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
exec bash "$slot" docker run --rm --name bv-imagelab --memory=3g --cpus=4 \
	--device /dev/kvm -v "$lab":/lab bv-imagelab "$@"
