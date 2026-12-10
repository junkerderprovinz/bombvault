#!/bin/sh
# Usage: vm.sh run PAYLOAD [DISK...] | vm.sh boot IMAGE
#
# run boots a throwaway Debian VM from the cloud image in $LAB, attaches each
# DISK as an extra virtio disk, copies the PAYLOAD folder in, runs its run.sh
# as root and copies the folder's out/ back to $LAB/out. Loop devices, LVM
# and dm-crypt all live in the VM's own kernel, never in the host's.
#
# boot starts IMAGE, a raw disk, on its own and waits for a login prompt on
# the serial console.
set -eu

lab=${LAB:-/lab}
cloud=debian-13-genericcloud-amd64.qcow2
cd "$lab"

opts="-i $lab/id_lab -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=5"
ssh_opts="$opts -p 2222"
scp_opts="$opts -P 2222"
[ -f id_lab ] || ssh-keygen -q -t ed25519 -N '' -f id_lab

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

# start runs the VM in the background; extra arguments are more drives.
start() {
	disk=$1
	shift
	qemu-system-x86_64 -enable-kvm -cpu host -m 2048 -smp 4 -display none \
		-serial file:"$lab/console.log" -monitor none \
		-drive file="$disk",if=none,id=sys -device virtio-blk-pci,drive=sys,bootindex=0 -cdrom seed.iso \
		-nic user,model=virtio-net-pci,hostfwd=tcp:127.0.0.1:2222-:22 \
		"$@" &
	vm=$!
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
# starts from through an overlay.
prepare() {
	[ -f lab-base.qcow2 ] && return
	qemu-img create -q -f qcow2 -F qcow2 -b "$cloud" prep.qcow2 16G
	seed 'package_update: true
packages: [lvm2, cryptsetup, btrfs-progs, xfsprogs, dosfstools, gdisk, fdisk, parted, partclone, restic, e2fsprogs, rsync, kpartx]
power_state: {mode: poweroff, timeout: 900, condition: true}'
	start prep.qcow2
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

run() {
	payload=$1
	shift
	prepare
	rm -f run.qcow2 console.log
	qemu-img create -q -f qcow2 -F qcow2 -b lab-base.qcow2 run.qcow2 16G
	extra=
	n=0
	for d in "$@"; do
		n=$((n + 1))
		extra="$extra -drive file=$d,if=none,format=raw,id=lab$n -device virtio-blk-pci,drive=lab$n,serial=labdisk$n"
	done
	seed ''
	# shellcheck disable=SC2086 # extra holds several words on purpose
	start run.qcow2 $extra
	trap 'kill "$vm" 2>/dev/null || true; rm -f run.qcow2' EXIT
	wait_ssh
	scp -q -r $scp_opts "$payload" lab@127.0.0.1:/tmp/payload
	rc=0
	ssh $ssh_opts lab@127.0.0.1 'sudo sh /tmp/payload/run.sh' || rc=$?
	ssh $ssh_opts lab@127.0.0.1 'sudo chmod -R a+rX /tmp/payload/out' 2>/dev/null || true
	rm -rf out
	scp -q -r $scp_opts lab@127.0.0.1:/tmp/payload/out ./out 2>/dev/null || true
	ssh $ssh_opts lab@127.0.0.1 'sudo poweroff' 2>/dev/null || true
	wait "$vm" 2>/dev/null || true
	return $rc
}

boot() {
	rm -f console.log
	qemu-system-x86_64 -enable-kvm -cpu host -m 1024 -smp 2 -display none \
		-serial file:"$lab/console.log" -monitor none -snapshot \
		-drive file="$1",if=virtio,format=raw -nic none &
	vm=$!
	trap 'kill "$vm" 2>/dev/null || true' EXIT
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
}

cmd=$1
shift
case $cmd in
run) run "$@" ;;
boot) boot "$@" ;;
prepare) prepare ;;
*)
	echo "usage: vm.sh run PAYLOAD [DISK...] | vm.sh boot IMAGE" >&2
	exit 2
	;;
esac
