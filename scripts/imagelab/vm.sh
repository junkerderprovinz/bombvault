#!/bin/sh
# Usage: vm.sh run PAYLOAD [DISK...] | vm.sh boot [--uefi | --vars FILE] IMAGE | vm.sh disks | vm.sh prepare
#
# run boots a throwaway Debian VM from the cloud image in $LAB with OVMF,
# attaches each DISK as an extra virtio disk, copies the PAYLOAD folder in,
# runs its run.sh as root and copies the folder's out/ back to $LAB/out. The
# VM's firmware variables stay behind in run-vars.fd. Loop devices, LVM,
# dm-crypt and ZFS all live in the VM's own kernel, never in the host's.
#
# boot starts IMAGE, a raw disk, on its own, with SeaBIOS, with OVMF, or
# with OVMF and a copy of the firmware variables in FILE, and waits for a
# login prompt on the serial console.
#
# disks makes the system disk the boot tests restore, subject.raw, from the
# nocloud image, empty targets of the same size and ztarget.raw for the
# system the lab builds on ZFS. fedora.raw and arch.raw come from the cloud
# images of Fedora and Arch, each with an empty target of its size.
#
# Every QEMU runs under a hard limit and is killed when it is over, so a
# VM that hangs, in the kernel or at shutdown, ends on its own: LAB_TIMEOUT
# seconds for run, twice that for prepare, five minutes for boot.
set -eu

lab=${LAB:-/lab}
mem=${LAB_MEM:-2048}
limit=${LAB_TIMEOUT:-2400}
images=https://cloud.debian.org/images/cloud/trixie/latest
cloud=debian-13-genericcloud-amd64.qcow2
nocloud=debian-13-nocloud-amd64.qcow2
fedora=https://dl.fedoraproject.org/pub/fedora/linux/releases/45/Cloud/x86_64/images/Fedora-Cloud-Base-Generic-45-1.4.x86_64.qcow2
fedora_sum=50bdc5e70f6a24f540932d15411c1c6ae9fcfa40fb990d876d83c5cc823b2ad0
arch=https://geo.mirror.pkgbuild.com/images/latest/Arch-Linux-x86_64-cloudimg.qcow2
cd "$lab"

opts="-i $lab/id_lab -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=5 -o ServerAliveInterval=15 -o ServerAliveCountMax=4"
ssh_opts="$opts -p 2222"
scp_opts="$opts -P 2222"
[ -f id_lab ] || ssh-keygen -q -t ed25519 -N '' -f id_lab

# fetch downloads the cloud images once and checks them against the sums
# published beside them.
fetch() {
	[ -f SHA512SUMS ] || curl -fsSL -o SHA512SUMS "$images/SHA512SUMS"
	for img in "$cloud" "$nocloud"; do
		if [ ! -f "$img" ]; then
			curl -fsSL -o "$img.part" "$images/$img"
			mv "$img.part" "$img"
		fi
		grep " $img\$" SHA512SUMS | sha512sum -c --quiet -
	done
}

# distros downloads the Fedora and Arch cloud images. Fedora is pinned by
# its sum. Arch keeps only recent builds, so the lab takes the latest one
# and the sum published beside it.
distros() {
	[ -f fedora.qcow2 ] || curl -fsSL --retry 3 -o fedora.qcow2 "$fedora"
	echo "$fedora_sum  fedora.qcow2" | sha256sum -c --quiet -
	sum=$(curl -fsSL --retry 3 "$arch.SHA256" | cut -d' ' -f1)
	if [ -f arch.qcow2 ] && ! echo "$sum  arch.qcow2" | sha256sum -c --quiet - 2>/dev/null; then
		rm arch.qcow2
	fi
	[ -f arch.qcow2 ] || curl -fsSL --retry 3 -o arch.qcow2 "$arch"
	echo "$sum  arch.qcow2" | sha256sum -c --quiet -
}

seed() {
	rm -rf seed.d && mkdir seed.d
	printf 'instance-id: lab-%s\nlocal-hostname: imagelab\n' "$(date +%s)" > seed.d/meta-data
	{
		echo '#cloud-config'
		echo 'users:'
		echo '  - name: lab'
		echo '    sudo: ALL=(ALL) NOPASSWD:ALL'
		echo '    shell: /bin/bash'
		echo "    ssh_authorized_keys: [\"$(cat id_lab.pub)\"]"
		printf '%s\n' "$1"
	} > seed.d/user-data
	genisoimage -quiet -output seed.iso -volid cidata -joliet -rock seed.d/user-data seed.d/meta-data
}

# start runs the VM in the background for at most $1 seconds; further
# arguments are more drives. $vm is the timeout around QEMU: a plain kill
# reaches QEMU through it, while kill -9 would leave QEMU running without
# its limit.
start() {
	secs=$1
	disk=$2
	shift 2
	timeout -s KILL "$secs" qemu-system-x86_64 -enable-kvm -cpu host -m "$mem" -smp 4 -display none \
		-serial file:"$lab/console.log" -monitor none \
		-drive file="$disk",if=none,id=sys -device virtio-blk-pci,drive=sys,bootindex=0 -cdrom seed.iso \
		-nic user,model=virtio-net-pci,hostfwd=tcp:127.0.0.1:2222-:22 \
		"$@" &
	vm=$!
}

# stop asks the VM to power off and kills it when it does not within a
# minute.
stop() {
	ssh $ssh_opts lab@127.0.0.1 'sudo poweroff' 2>/dev/null || true
	i=0
	while kill -0 "$vm" 2>/dev/null && [ $i -lt 60 ]; do
		i=$((i + 1))
		sleep 1
	done
	kill "$vm" 2>/dev/null || true
	wait "$vm" 2>/dev/null || true
}

wait_ssh() {
	i=0
	until ssh $ssh_opts lab@127.0.0.1 true 2>/dev/null; do
		i=$((i + 1))
		if [ $i -gt 120 ] || ! kill -0 "$vm" 2>/dev/null; then
			echo "the VM did not come up; console:" >&2
			tail -n 40 console.log >&2
			exit 1
		fi
		sleep 2
	done
}

# prepare installs the tools once into lab-base.qcow2, which every run then
# starts from through an overlay. ZFS comes from contrib and builds its
# module for the newest cloud kernel, which the runs then boot.
prepare() {
	[ -f lab-base.qcow2 ] && return
	fetch
	qemu-img create -q -f qcow2 -F qcow2 -b "$cloud" prep.qcow2 16G
	seed 'bootcmd:
  - sed -i "/^Components:/{/contrib/!s/\$/ contrib/}" /etc/apt/sources.list.d/debian.sources
package_update: true
package_upgrade: true
packages: [lvm2, mdadm, cryptsetup, btrfs-progs, xfsprogs, dosfstools, gdisk, fdisk, parted, partclone, restic, e2fsprogs, rsync, kpartx, attr, efibootmgr, linux-image-cloud-amd64, linux-headers-cloud-amd64, zfs-dkms, zfsutils-linux, zfs-initramfs]
power_state: {mode: poweroff, timeout: 2400, condition: true}'
	start $((limit * 2)) prep.qcow2
	wait "$vm" || true
	if ! grep -q 'Cloud-init.*finished' console.log; then
		echo "preparing the base image failed; console:" >&2
		tail -n 60 console.log >&2
		rm -f prep.qcow2
		exit 1
	fi
	qemu-img convert -O qcow2 prep.qcow2 lab-base.qcow2
	rm -f prep.qcow2
}

disks() {
	fetch
	rm -f subject.raw target.raw target2.raw target3.raw ztarget.raw
	qemu-img convert -O raw "$nocloud" subject.raw
	size=$(stat -c %s subject.raw)
	truncate -s "$size" target.raw target2.raw target3.raw
	truncate -s 6G ztarget.raw
	distros
	for d in fedora arch; do
		rm -f "$d.raw" "$d-target.raw"
		qemu-img convert -O raw "$d.qcow2" "$d.raw"
		truncate -s "$(stat -c %s "$d.raw")" "$d-target.raw"
	done
}

run() {
	payload=$1
	shift
	prepare
	rm -f run.qcow2 console.log
	qemu-img create -q -f qcow2 -F qcow2 -b lab-base.qcow2 run.qcow2 24G
	extra=
	n=0
	for d in "$@"; do
		n=$((n + 1))
		extra="$extra -drive file=$d,if=none,format=raw,id=lab$n -device virtio-blk-pci,drive=lab$n,serial=labdisk$n"
	done
	seed ''
	cp /usr/share/OVMF/OVMF_VARS_4M.fd run-vars.fd
	# shellcheck disable=SC2086 # extra is a list of QEMU arguments
	start "$limit" run.qcow2 $extra \
		-drive if=pflash,format=raw,readonly=on,file=/usr/share/OVMF/OVMF_CODE_4M.fd -drive if=pflash,format=raw,file=run-vars.fd
	trap 'kill "$vm" 2>/dev/null || true; rm -f run.qcow2' EXIT
	trap 'exit 143' INT TERM
	wait_ssh
	scp -q -r $scp_opts "$payload" lab@127.0.0.1:/tmp/payload
	rc=0
	timeout -s KILL "$limit" ssh $ssh_opts lab@127.0.0.1 'sudo sh /tmp/payload/run.sh' || rc=$?
	timeout 60 ssh $ssh_opts lab@127.0.0.1 'sudo chmod -R a+rX /tmp/payload/out' 2>/dev/null || true
	rm -rf out
	timeout 120 scp -q -r $scp_opts lab@127.0.0.1:/tmp/payload/out ./out 2>/dev/null || true
	stop
	return $rc
}

boot() {
	firmware=
	case $1 in
	--uefi | --vars)
		vars=/usr/share/OVMF/OVMF_VARS_4M.fd
		[ "$1" = --vars ] && vars=$2 && shift
		shift
		cp "$vars" vars.fd
		firmware="-drive if=pflash,format=raw,readonly=on,file=/usr/share/OVMF/OVMF_CODE_4M.fd -drive if=pflash,format=raw,file=vars.fd"
		;;
	esac
	rm -f console.log
	# shellcheck disable=SC2086 # firmware is a list of QEMU arguments
	timeout -s KILL 300 qemu-system-x86_64 -enable-kvm -cpu host -m 1024 -smp 2 -display none \
		-serial file:"$lab/console.log" -monitor none -snapshot $firmware \
		-drive file="$1",if=virtio,format=raw -nic none >/dev/null &
	vm=$!
	trap 'kill "$vm" 2>/dev/null || true; wait "$vm" 2>/dev/null || true; rm -f vars.fd' EXIT
	trap 'exit 143' INT TERM
	i=0
	until grep -q 'login:' console.log 2>/dev/null; do
		i=$((i + 1))
		if [ $i -gt 180 ] || ! kill -0 "$vm" 2>/dev/null; then
			echo "no login prompt; console:" >&2
			tail -n 40 console.log >&2
			exit 1
		fi
		sleep 1
	done
	echo "booted to a login prompt after ${i}s"
	grep -a 'BdsDxe: starting' console.log | head -n 1 || true
}

cmd=$1
shift
case $cmd in
run) run "$@" ;;
boot) boot "$@" ;;
disks) disks ;;
prepare) prepare ;;
*)
	echo "usage: vm.sh run PAYLOAD [DISK...] | vm.sh boot [--uefi | --vars FILE] IMAGE | vm.sh disks | vm.sh prepare" >&2
	exit 2
	;;
esac
