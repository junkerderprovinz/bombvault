#!/bin/bash
# e2e.sh backs up a Debian cloud image as the desktop app does, starts the
# rescue ISO in QEMU with an empty disk, restores the image onto it through
# the stick's screens on the network, and boots the restored disk.
#
#   e2e.sh <iso> <work folder>
set -euo pipefail

iso=$(realpath "$1")
work=$(realpath -m "$2")
repo=$(cd "$(dirname "$0")/../.." && pwd)
password=e2e-rescue-password
mkdir -p "$work/repos"
cd "$work"

curl -fsSL -o source.qcow2 https://cloud.debian.org/images/cloud/trixie/latest/debian-13-genericcloud-amd64.qcow2
qemu-img convert -O raw source.qcow2 source.raw
size=$(stat -c %s source.raw)

(cd "$repo" && BV_E2E_IMAGE="$work/source.raw" BV_E2E_REPO="$work/repos/e2e" BV_E2E_PASSWORD=$password \
  go test -tags rescuee2e -run TestBackUpTheImageTheStickRestores -count=1 -v ./internal/rescue/)

docker run -d --name bv-e2e-rest -p 127.0.0.1:8000:8000 -v "$work/repos:/data" -e DISABLE_AUTHENTICATION=1 restic/rest-server
truncate -s $((size + 1024 * 1024 * 1024)) target.raw

cp /usr/share/OVMF/OVMF_VARS_4M.fd rescue-vars.fd
: > rescue.log
qemu-system-x86_64 -machine q35 -enable-kvm -cpu host -smp 2 -m 4096 \
  -drive if=pflash,format=raw,unit=0,file=/usr/share/OVMF/OVMF_CODE_4M.fd,readonly=on \
  -drive if=pflash,format=raw,unit=1,file=rescue-vars.fd \
  -drive file="$iso",media=cdrom,readonly=on \
  -drive file=target.raw,if=none,format=raw,id=target -device virtio-blk-pci,drive=target,serial=E2ETARGET \
  -netdev user,id=net0,hostfwd=tcp:127.0.0.1:8443-:443 -device virtio-net-pci,netdev=net0 \
  -vga none -display none -serial file:rescue.log &
echo $! > rescue.pid

cleanup() {
  status=$?
  if [ "$status" != 0 ]; then
    echo "::error::the rescue stopped with $status"
    tail -n 60 rescue.log
  fi
  [ -f rescue.pid ] && kill "$(cat rescue.pid)" 2> /dev/null || true
  [ -f restored.pid ] && kill "$(cat restored.pid)" 2> /dev/null || true
  docker rm -f bv-e2e-rest > /dev/null 2>&1 || true
}
trap cleanup EXIT

waitfor() {
  for _ in $(seq "$3"); do
    grep -aq "$2" "$1" && return 0
    sleep 5
  done
  echo "::error::$1 never showed \"$2\""
  tail -n 80 "$1"
  return 1
}

waitfor rescue.log "enter the PIN [0-9]" 120
pin=$(grep -aoE "enter the PIN [0-9]{6}" rescue.log | tail -1 | grep -oE "[0-9]{6}")
api() {
  curl -sfk -b cookies -c cookies -H 'Content-Type: application/json' "https://127.0.0.1:8443$1" "${@:2}"
}
api /api/rescue/pin -d "{\"pin\":\"$pin\"}" | grep -q '"ok":true'

found=$(api /api/rescue/find -d "{\"way\":\"rest\",\"url\":\"rest:http://10.0.2.2:8000/e2e/\",\"password\":\"$password\"}")
echo "$found" | jq -e '.ok' > /dev/null
image=$(echo "$found" | jq -r '.computers[0].images[0].id')
source=$(echo "$found" | jq -r '.computers[0].images[0].disks[0].id')
disks=$(api /api/rescue/disks)
target=$(echo "$disks" | jq -r '.disks[] | select(.serial == "E2ETARGET") | .id')
typed=$(echo "$disks" | jq -r '.disks[] | select(.serial == "E2ETARGET") | if .model == "" then "vda" else .model end')
ask="{\"image\":\"$image\",\"source\":\"$source\",\"target\":\"$target\",\"grow\":true}"

api /api/disks/restore/plan -d "$ask" | jq .
job=$(api /api/disks/restore -d "${ask%\}},\"typed\":\"$typed\"}")
echo "$job" | jq -e '.ok' > /dev/null
id=$(echo "$job" | jq -r '.job.id')
for _ in $(seq 360); do
  phase=$(api "/api/disks/restore/$id" | jq -r '.job.phase')
  [ "$phase" = done ] && break
  if [ "$phase" = failed ]; then
    api "/api/disks/restore/$id" | jq .
    echo "::error::the restore failed"
    exit 1
  fi
  sleep 5
done
[ "$phase" = done ] || { echo "::error::the restore did not finish"; exit 1; }
grep -a "rescue:" rescue.log | tail -20
kill "$(cat rescue.pid)"
rm rescue.pid
sleep 2

# The restored disk starts on a computer of its own, without the stick.
cp /usr/share/OVMF/OVMF_VARS_4M.fd restored-vars.fd
: > restored.log
qemu-system-x86_64 -machine q35 -enable-kvm -cpu host -smp 2 -m 2048 \
  -drive if=pflash,format=raw,unit=0,file=/usr/share/OVMF/OVMF_CODE_4M.fd,readonly=on \
  -drive if=pflash,format=raw,unit=1,file=restored-vars.fd \
  -drive file=target.raw,if=virtio,format=raw \
  -vga none -display none -serial file:restored.log &
echo $! > restored.pid
waitfor restored.log "login:" 60
echo "the restored disk boots"
