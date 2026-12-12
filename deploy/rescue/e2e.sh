#!/bin/bash
# e2e.sh backs up a Debian cloud image as the desktop app does, starts the
# rescue ISO in QEMU with an empty disk and a USB stick, restores the image
# onto the disk through the stick's screens on the network, copies a file of
# the image's ext4 root onto the USB stick, backs up an unmounted ext4 disk
# from the stick and restores it onto a third disk, restores a disk whose
# system lives on a ZFS pool onto a fourth, restores a system whose volume
# group spans two disks onto two more, and boots the restored disk.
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

# A disk whose system lives on a ZFS pool, imaged in file mode the way the
# app images a running system. The stick makes the pool again with the
# module it built for its kernel.
(cd "$repo" && CGO_ENABLED=0 go test -c -tags imagelab -o "$work/imager.test" ./internal/imager)
sudo env "PATH=$PATH" BV_IMAGELAB=1 BV_STICK_REPO="$work/repos/e2e" BV_STICK_PASSWORD=$password BV_STICK_SUMS="$work/zfs.sums" \
  "$work/imager.test" -test.run TestLabZFSImageForTheStick -test.count=1 -test.v
truncate -s 600M zfs-target.raw
# A system whose volume group spans two disks, imaged in file mode too.
sudo env "PATH=$PATH" BV_IMAGELAB=1 BV_STICK_REPO="$work/repos/e2e" BV_STICK_PASSWORD=$password BV_STICK_SUMS="$work/span.sums" \
  "$work/imager.test" -test.run TestLabSpanningImageForTheStick -test.count=1 -test.v
truncate -s 500M span-a.raw span-b.raw

docker run -d --name bv-e2e-rest -p 127.0.0.1:8000:8000 -v "$work/repos:/data" -e DISABLE_AUTHENTICATION=1 restic/rest-server
truncate -s $((size + 1024 * 1024 * 1024)) target.raw
# A FAT stick with one partition, to copy files from the image onto.
truncate -s 64M stick.raw
echo 'start=2048, type=c' | sfdisk -q stick.raw
mkfs.vfat -n RESCUE --offset 2048 stick.raw 64512 > /dev/null
# An old disk with one ext4 partition of 192 MiB that holds 24 MiB, which the
# stick backs up, and an empty disk of the same size it restores that onto.
mkdir -p old
head -c $((24 * 1024 * 1024)) /dev/urandom > old/big.bin
echo "kept by the stick" > old/note.txt
mkfs.ext4 -q -L old -d old part.img 192M
truncate -s 256M old.raw
echo 'start=2048, size=393216, type=L' | sfdisk -q old.raw
dd if=part.img of=old.raw bs=1M seek=1 conv=notrunc status=none
truncate -s 256M copy.raw

cp /usr/share/OVMF/OVMF_VARS_4M.fd rescue-vars.fd
: > rescue.log
qemu-system-x86_64 -machine q35 -enable-kvm -cpu host -smp 2 -m 4096 \
  -drive if=pflash,format=raw,unit=0,file=/usr/share/OVMF/OVMF_CODE_4M.fd,readonly=on \
  -drive if=pflash,format=raw,unit=1,file=rescue-vars.fd \
  -drive file="$iso",media=cdrom,readonly=on \
  -drive file=target.raw,if=none,format=raw,id=target -device virtio-blk-pci,drive=target,serial=E2ETARGET \
  -device qemu-xhci -drive file=stick.raw,if=none,format=raw,id=stick -device usb-storage,drive=stick,serial=E2ESTICK \
  -drive file=old.raw,if=none,format=raw,id=old -device virtio-blk-pci,drive=old,serial=E2EOLD \
  -drive file=copy.raw,if=none,format=raw,id=copy -device virtio-blk-pci,drive=copy,serial=E2ECOPY \
  -drive file=zfs-target.raw,if=none,format=raw,id=zfs -device virtio-blk-pci,drive=zfs,serial=E2EZFS \
  -drive file=span-a.raw,if=none,format=raw,id=spana -device virtio-blk-pci,drive=spana,serial=E2ESPANA \
  -drive file=span-b.raw,if=none,format=raw,id=spanb -device virtio-blk-pci,drive=spanb,serial=E2ESPANB \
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
  sudo zpool export -f labstick > /dev/null 2>&1 || true
  [ -f zfs.loop ] && sudo losetup -d "$(cat zfs.loop)" || true
  sudo umount "$work/sr" > /dev/null 2>&1 || true
  sudo vgchange -q -an labspan > /dev/null 2>&1 || true
  [ -f span.loops ] && sudo losetup -d $(cat span.loops) || true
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
# The repository holds the ZFS and the spanning image too, so the ext4 image
# is picked by its set.
ext4='[.computers[].images[] | select(.setId != "zfs" and .setId != "span")][0]'
image=$(echo "$found" | jq -r "$ext4.id")
source=$(echo "$found" | jq -r "$ext4.disks[0].id")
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

# The image's root, the volume with an etc folder, goes through NBD into the
# stick's kernel, and one file of it onto the USB stick.
uri() { jq -rn --arg v "$1" '$v|@uri'; }
files="/api/disks/images/$(uri "$image")/files"
root=""
while read -r vol; do
  if api "$files?path=$(uri "$vol")" | jq -e --arg p "$vol/etc" '.files[] | select(.path == $p)' > /dev/null; then
    root=$vol
  fi
done < <(api "$files" | jq -r '.files[].path')
[ -n "$root" ] || { echo "::error::the stick shows no root of the image"; api "$files"; exit 1; }
stick=$(api "/api/browse?path=media" | jq -r '.dirs[0].path')
[ "$stick" != null ] || { echo "::error::the USB stick did not show up"; exit 1; }
copied=$(api "/api/disks/images/$(uri "$image")/extract" -d "$(jq -n --arg f "$root/etc/debian_version" --arg t "$stick/rescued" '{paths: [$f], target: $t}')")
echo "$copied" | jq -e '.ok and .count == 1' > /dev/null || { echo "::error::copying from the image failed: $copied"; exit 1; }

# The stick backs up the old disk with the blocks partclone finds in use and
# restores that image onto the empty disk.
waitjob() {
  for _ in $(seq 360); do
    state=$(api "/api/disks/restore/$1")
    phase=$(echo "$state" | jq -r '.job.phase')
    [ "$phase" = done ] && return 0
    if [ "$phase" = failed ]; then
      echo "::error::$2 failed: $state"
      return 1
    fi
    sleep 5
  done
  echo "::error::$2 did not finish"
  return 1
}
disks=$(api /api/rescue/disks)
old=$(echo "$disks" | jq -r '.disks[] | select(.serial == "E2EOLD") | .id')
started=$(api /api/rescue/backup -d "{\"image\":\"$image\",\"disk\":\"$old\"}")
echo "$started" | jq -e '.ok' > /dev/null || { echo "::error::the backup did not start: $started"; exit 1; }
backup=$(echo "$started" | jq -r '.job.id')
waitjob "$backup" "the backup from the stick"
read_bytes=$(echo "$state" | jq -r '.job.writtenBytes')
echo "the stick read $read_bytes bytes of the old disk"
(( read_bytes > 24 * 1024 * 1024 && read_bytes < 96 * 1024 * 1024 )) || { echo "::error::the backup read $read_bytes bytes, not the blocks in use"; exit 1; }
found=$(api /api/rescue/find -d "{\"way\":\"rest\",\"url\":\"rest:http://10.0.2.2:8000/e2e/\",\"password\":\"$password\"}")
copied_image=$(echo "$found" | jq -r '[.computers[].images[] | select(.setId == "rescue-E2EOLD")][0].id')
[ "$copied_image" != null ] || { echo "::error::the stick does not find its own backup: $found"; exit 1; }
copy=$(echo "$disks" | jq -r '.disks[] | select(.serial == "E2ECOPY") | .id')
copy_name=$(echo "$disks" | jq -r '.disks[] | select(.serial == "E2ECOPY") | .model')
source_disk=$(echo "$found" | jq -r --arg i "$copied_image" '[.computers[].images[] | select(.id == $i)][0].disks[0].id')
job=$(api /api/disks/restore -d "{\"image\":\"$copied_image\",\"source\":\"$source_disk\",\"target\":\"$copy\",\"typed\":\"$copy_name\"}")
echo "$job" | jq -e '.ok' > /dev/null || { echo "::error::the restore of the stick's backup did not start: $job"; exit 1; }
waitjob "$(echo "$job" | jq -r '.job.id')" "the restore of the stick's backup"

zimage=$(echo "$found" | jq -r '[.computers[].images[] | select(.setId == "zfs")][0].id')
[ "$zimage" != null ] || { echo "::error::the stick does not find the ZFS image: $found"; exit 1; }
zsource=$(echo "$found" | jq -r --arg i "$zimage" '[.computers[].images[] | select(.id == $i)][0].disks[0].id')
ztarget=$(echo "$disks" | jq -r '.disks[] | select(.serial == "E2EZFS") | .id')
zname=$(echo "$disks" | jq -r '.disks[] | select(.serial == "E2EZFS") | .model')
zask="{\"image\":\"$zimage\",\"source\":\"$zsource\",\"target\":\"$ztarget\"}"
api /api/disks/restore/plan -d "$zask" | jq .
job=$(api /api/disks/restore -d "${zask%\}},\"typed\":\"$zname\"}")
echo "$job" | jq -e '.ok' > /dev/null || { echo "::error::the restore of the ZFS image did not start: $job"; exit 1; }
waitjob "$(echo "$job" | jq -r '.job.id')" "the restore of the ZFS image"

span='[.computers[].images[] | select(.setId == "span")][0]'
[ "$(echo "$found" | jq -r "$span.together")" = true ] || { echo "::error::the spanning image does not come back together: $found"; exit 1; }
simage=$(echo "$found" | jq -r "$span.id")
sfirst=$(echo "$found" | jq -r "$span.disks[0].id")
ssecond=$(echo "$found" | jq -r "$span.disks[1].id")
starget=$(echo "$disks" | jq -r '.disks[] | select(.serial == "E2ESPANA") | .id')
sother=$(echo "$disks" | jq -r '.disks[] | select(.serial == "E2ESPANB") | .id')
sname=$(echo "$disks" | jq -r '.disks[] | select(.serial == "E2ESPANA") | .model')
sask="{\"image\":\"$simage\",\"source\":\"$sfirst\",\"target\":\"$starget\",\"others\":[{\"source\":\"$ssecond\",\"target\":\"$sother\"}]}"
splan=$(api /api/disks/restore/plan -d "$sask")
echo "$splan" | jq -e '.plan.others | length == 1' > /dev/null || { echo "::error::the plan of the spanning image leaves out its second disk: $splan"; exit 1; }
job=$(api /api/disks/restore -d "${sask%\}},\"typed\":\"$sname\"}")
echo "$job" | jq -e '.ok' > /dev/null || { echo "::error::the restore of the spanning image did not start: $job"; exit 1; }
waitjob "$(echo "$job" | jq -r '.job.id')" "the restore of the spanning image"

grep -a "rescue:" rescue.log | tail -20
# Switching off unmounts the USB stick, so the copy is on it.
api /api/rescue/power -d '{"reboot":false}' > /dev/null
for _ in $(seq 60); do
  kill -0 "$(cat rescue.pid)" 2> /dev/null || break
  sleep 1
done
kill "$(cat rescue.pid)" 2> /dev/null || true
rm rescue.pid
sleep 2

# The copy on the USB stick is Debian's version file.
got=$(mtype -i stick.raw@@1M "::rescued/${root#/}/etc/debian_version")
echo "copied debian_version: $got"
[[ "$got" =~ ^[0-9]+ ]] || { echo "::error::the USB stick holds no copy of the image's file"; exit 1; }

# The disk restored from the stick's backup holds the old disk's files.
dd if=copy.raw of=copy-part.img bs=1M skip=1 count=192 status=none
e2fsck -fn copy-part.img
for f in big.bin note.txt; do
  debugfs -R "cat /$f" copy-part.img 2> /dev/null | cmp - "old/$f" || { echo "::error::$f differs after the backup from the stick"; exit 1; }
done
echo "the old disk came back from the stick's backup"

# The pool the stick made holds the files of the ZFS image.
sudo losetup -fP --show zfs-target.raw > zfs.loop
sudo zpool import -f -d "$(cat zfs.loop)p1" -R "$work/zr" labstick
zroot=$(sudo zfs get -H -o value mountpoint labstick)
sudo sh -c "cd '$zroot' && sha256sum -c '$work/zfs.sums'"
sudo zpool export labstick
sudo losetup -d "$(cat zfs.loop)"
rm zfs.loop
echo "the ZFS pool came back from the stick"

# The volume group the stick made lies on both disks and holds the files of
# the spanning image.
for f in span-a.raw span-b.raw; do sudo losetup -fP --show "$f"; done > span.loops
sudo udevadm settle
sudo vgchange -q -ay labspan
pvs=$(sudo pvs --noheadings -o pv_name -S vg_name=labspan)
for l in $(cat span.loops); do
  grep -q "$l" <<< "$pvs" || { echo "::error::labspan does not lie on $l: $pvs"; exit 1; }
done
mkdir -p "$work/sr"
sudo mount -o ro /dev/labspan/root "$work/sr"
sudo sh -c "cd '$work/sr' && sha256sum -c '$work/span.sums'"
sudo umount "$work/sr"
sudo vgchange -q -an labspan
sudo losetup -d $(cat span.loops)
rm span.loops
echo "the volume group over two disks came back from the stick"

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
