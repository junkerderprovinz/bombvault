#!/bin/sh
# The payload of the image lab tests: vm.sh copies a folder with this file as
# run.sh and the test binary as imager.test into the VM and runs it there.
#
#   CGO_ENABLED=0 GOOS=linux go test -c -tags imagelab -o PAYLOAD/imager.test ./internal/imager
#   cp scripts/imagelab/payload.sh PAYLOAD/run.sh
#   lab.sh disks
#   lab.sh run PAYLOAD subject.raw target.raw target2.raw ztarget.raw fedora.raw fedora-target.raw arch.raw arch-target.raw target3.raw
#   lab.sh boot target.raw; lab.sh boot --uefi target.raw (and the others)
#   lab.sh boot --vars run-vars.fd target2.raw
#
# subject.raw is a Debian nocloud image converted to raw, target.raw,
# target2.raw and target3.raw empty files of the same size, ztarget.raw an
# empty disk for the system on ZFS. fedora.raw and arch.raw are the cloud
# images of Fedora and Arch, each with an empty target. Without them the
# boot tests skip.
set -u
cd /tmp/payload
chmod +x imager.test
mkdir -p out
systemctl stop apt-daily.timer apt-daily-upgrade.timer apt-daily.service apt-daily-upgrade.service unattended-upgrades.service 2>/dev/null
subject=
target=
target2=
ztarget=
fedora=
fedora_target=
arch=
arch_target=
target3=
for d in /dev/vd?; do
	case $(lsblk -dno SERIAL "$d") in
	labdisk1) subject=$d ;;
	labdisk2) target=$d ;;
	labdisk3) target2=$d ;;
	labdisk4) ztarget=$d ;;
	labdisk5) fedora=$d ;;
	labdisk6) fedora_target=$d ;;
	labdisk7) arch=$d ;;
	labdisk8) arch_target=$d ;;
	labdisk9) target3=$d ;;
	esac
done
# The nocloud image asks for a locale on first boot, which would hide the
# login prompt the boot check waits for.
if [ -n "$subject" ]; then
	mkdir -p /mnt/subject && mount "${subject}1" /mnt/subject
	ln -sf /dev/null /mnt/subject/etc/systemd/system/systemd-firstboot.service
	umount /mnt/subject
fi
BV_IMAGELAB=1 BV_LAB_SUBJECT=$subject BV_LAB_TARGET=$target BV_LAB_TARGET2=$target2 BV_LAB_TARGET3=$target3 BV_LAB_ZTARGET=$ztarget \
	BV_LAB_FEDORA=$fedora BV_LAB_FEDORA_TARGET=$fedora_target BV_LAB_ARCH=$arch BV_LAB_ARCH_TARGET=$arch_target \
	./imager.test -test.v -test.run "${RUN:-TestLab}" -test.timeout 45m > out/test.log 2>&1
rc=$?
cat out/test.log
exit $rc
