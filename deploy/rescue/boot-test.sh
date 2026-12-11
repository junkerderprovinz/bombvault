#!/bin/bash
# boot-test.sh starts the rescue ISO in QEMU with OVMF and waits until the
# stick's screens are up. With "screen" the VM has graphics and the app shows
# under cage. With "lan" it has none, so the screens go on the network and
# the test asks for them there. With "entry" it has graphics but picks the
# boot entry for the network through its hotkey, so the screens go on the
# network all the same.
#
# With a keyboard layout it first writes the layout into the ISO's settings
# sector, as the app does when it writes a stick, and checks that the screen
# starts with it.
#
#   boot-test.sh <iso> <on|off> <screen|lan|entry> <output folder> [layout]
set -euo pipefail

iso=$1
secureboot=$2
mode=$3
out=$4
keyboard=${5:-}
mkdir -p "$out"

if [ -n "$keyboard" ]; then
  header="# BombVault Rescue settings"
  at=$(grep -obUa "$header" "$iso" | awk -F: '$1 % 2048 == 0 { print $1; exit }') || true
  [ -n "$at" ] || { echo "::error::the ISO has no settings sector"; exit 1; }
  printf '%s\nkeyboard=%s\n' "$header" "$keyboard" > "$out/settings"
  printf '%*s' $((2048 - $(wc -c < "$out/settings"))) '' | tr ' ' '\n' >> "$out/settings"
  dd if="$out/settings" of="$iso" bs=2048 seek=$((at / 2048)) conv=notrunc status=none
fi

if [ "$secureboot" = on ]; then
  code=/usr/share/OVMF/OVMF_CODE_4M.secboot.fd
  # The variables with Microsoft's keys enrolled, which sign Debian's shim.
  cp /usr/share/OVMF/OVMF_VARS_4M.ms.fd "$out/vars.fd"
  machine=(-machine q35,smm=on -global driver=cfi.pflash01,property=secure,value=on)
  want_sb="rescue: secure boot on"
else
  code=/usr/share/OVMF/OVMF_CODE_4M.fd
  cp /usr/share/OVMF/OVMF_VARS_4M.fd "$out/vars.fd"
  machine=(-machine q35)
  want_sb="rescue: secure boot off"
fi

if [ "$mode" = screen ]; then
  graphics=(-vga none -device virtio-vga)
  marker="rescue: the screens are up"
elif [ "$mode" = entry ]; then
  graphics=(-vga none -device virtio-vga)
  marker="rescue: the screens are served at"
else
  graphics=(-vga none)
  marker="rescue: the screens are served at"
fi

serial="$out/serial.log"
: > "$serial"
qemu-system-x86_64 \
  "${machine[@]}" \
  -enable-kvm -cpu host -smp 2 -m 4096 \
  -drive if=pflash,format=raw,unit=0,file="$code",readonly=on \
  -drive if=pflash,format=raw,unit=1,file="$out/vars.fd" \
  -drive file="$iso",media=cdrom,readonly=on \
  -netdev user,id=net0,hostfwd=tcp:127.0.0.1:8443-:443 -device virtio-net-pci,netdev=net0 \
  "${graphics[@]}" \
  -display none \
  -serial file:"$serial" \
  -monitor unix:"$out/monitor.sock",server,nowait &
echo $! > "$out/qemu.pid"

stop() {
  if [ -S "$out/monitor.sock" ]; then
    echo "screendump $out/screen.ppm" | socat - UNIX-CONNECT:"$out/monitor.sock" > /dev/null || true
    sleep 1
    echo quit | socat - UNIX-CONNECT:"$out/monitor.sock" > /dev/null || true
  fi
}
trap stop EXIT

if [ "$mode" = entry ]; then
  # The key goes to grub once its menu is up; before that the firmware
  # ignores it, and after it the console does. The first line of systemd on
  # the serial port ends the presses.
  for _ in $(seq 120); do
    grep -q "systemd\[1\]" "$serial" && break
    echo "sendkey n" | socat - UNIX-CONNECT:"$out/monitor.sock" > /dev/null 2>&1 || true
    sleep 0.5
  done
fi

for _ in $(seq 120); do
  grep -q "$marker" "$serial" && break
  sleep 5
done
if ! grep -q "$marker" "$serial"; then
  echo "::error::the rescue screens did not come up ($mode, Secure Boot $secureboot)"
  tail -n 80 "$serial"
  exit 1
fi
if ! grep -q "$want_sb" "$serial"; then
  echo "::error::the stick did not report \"$want_sb\""
  exit 1
fi

if [ "$mode" = screen ] && ! grep -q "rescue: keyboard ${keyboard:-us}" "$serial"; then
  echo "::error::the screen did not start with the keyboard layout ${keyboard:-us}"
  exit 1
fi

if [ "$mode" = entry ] && grep -q "rescue: the screens are up" "$serial"; then
  echo "::error::the screens came up on the screen although the network entry was picked"
  exit 1
fi

if [ "$mode" != screen ]; then
  # Without the PIN every route of the stick answers 401.
  status=$(curl -sk -o "$out/status.json" -w '%{http_code}' https://127.0.0.1:8443/api/rescue/status)
  cat "$out/status.json"
  echo
  if [ "$status" != 401 ] || ! grep -q '"reason":"pin"' "$out/status.json"; then
    echo "::error::the stick answered $status on the network, want 401 asking for the PIN"
    exit 1
  fi
fi
grep "rescue:" "$serial"
