#!/bin/bash
# build.sh builds the BombVault Rescue ISO with live-build. It runs as root on
# Debian 13, in a container started with --privileged for the chroot and the
# loop mounts.
#
#   build.sh <version> <bombvault-desktop program> <output folder>
set -euo pipefail

version=$1
app=$2
out=$3
here=$(cd "$(dirname "$0")" && pwd)

apt-get -o Acquire::Retries=5 update
apt-get -o Acquire::Retries=5 install -y --no-install-recommends live-build ca-certificates cpio mtools fdisk

work=$(mktemp -d)
cp -r "$here/config" "$work/"
install -D -m 0755 "$app" "$work/config/includes.chroot/usr/bin/bombvault-desktop"
chmod 0755 "$work"/config/hooks/normal/*.hook.*
# The app reads the version of a stick from the ISO's application name on
# Linux and from this file on Windows, which mounts only the boot partition,
# so a hook copies it there as well.
mkdir -p "$work/config/includes.binary"
echo "$version" > "$work/config/includes.binary/bombvault-rescue-version.txt"
# The settings take one whole sector, which the app that writes the stick
# fills in with the keyboard layout as it writes.
settings="$work/config/includes.binary/bombvault-rescue.conf"
printf '# BombVault Rescue settings\n' > "$settings"
printf '%*s' $((2048 - $(wc -c < "$settings"))) '' | tr ' ' '\n' >> "$settings"
cd "$work"

# The shim and grub Debian signs boot the stick with Secure Boot on. The
# screen comes last, which makes it the console the PIN shows on. The boot
# test reads the log on the serial port.
lb config \
  --mode debian \
  --distribution trixie \
  --architecture amd64 \
  --archive-areas "main contrib non-free non-free-firmware" \
  --binary-images iso-hybrid \
  --bootloaders "syslinux,grub-efi" \
  --uefi-secure-boot enable \
  --firmware-binary true \
  --firmware-chroot true \
  --linux-flavours amd64 \
  --apt-recommends false \
  --apt-indices false \
  --cache false \
  --debian-installer none \
  --memtest none \
  --security true \
  --updates true \
  --checksums sha256 \
  --zsync false \
  --image-name bombvault-rescue \
  --iso-application "BombVault Rescue $version" \
  --iso-volume "BOMBVAULT_RESCUE" \
  --iso-publisher "BombVault" \
  --bootappend-live "boot=live components quiet hostname=bombvault-rescue username=rescue console=ttyS0,115200 console=tty0"

lb build

iso=bombvault-rescue-amd64.hybrid.iso
esp=$(sfdisk --dump "$iso" | awk '/type=ef/ { sub(/,/, "", $4); print $4 }')
onboot=$(mtype -i "$iso@@$((esp * 512))" ::bombvault-rescue-version.txt)
[ "$(echo "$onboot" | tr -d '\r\n')" = "$version" ] || { echo "the boot partition says version '$onboot'" >&2; exit 1; }

mkdir -p "$out"
mv "$iso" "$out/bombvault-rescue-$version-amd64.iso"
ls -l "$out"
