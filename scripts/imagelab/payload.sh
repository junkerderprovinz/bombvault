#!/bin/sh
# The payload of the image lab tests: vm.sh copies a folder with this file as
# run.sh and the test binary as imager.test into the VM and runs it there.
#
#   CGO_ENABLED=0 GOOS=linux go test -c -tags imagelab -o PAYLOAD/imager.test ./internal/imager
#   cp scripts/imagelab/payload.sh PAYLOAD/run.sh
#   lab.sh run PAYLOAD subject.raw target.raw
#   lab.sh boot target.raw
#
# subject.raw is a Debian nocloud image converted to raw, target.raw an empty
# file of the same size. Without them the boot test skips.
set -u
cd /tmp/payload
chmod +x imager.test
mkdir -p out
systemctl stop apt-daily.timer apt-daily-upgrade.timer apt-daily.service apt-daily-upgrade.service unattended-upgrades.service 2>/dev/null
apt-get install -y -q attr >/dev/null 2>&1
subject=
target=
for d in /dev/vd?; do
	case $(lsblk -dno SERIAL "$d") in
	labdisk1) subject=$d ;;
	labdisk2) target=$d ;;
	esac
done
# The nocloud image asks for a locale on first boot, which would hide the
# login prompt the boot check waits for.
if [ -n "$subject" ]; then
	mkdir -p /mnt/subject && mount "${subject}1" /mnt/subject
	ln -sf /dev/null /mnt/subject/etc/systemd/system/systemd-firstboot.service
	umount /mnt/subject
fi
BV_IMAGELAB=1 BV_LAB_SUBJECT=$subject BV_LAB_TARGET=$target ./imager.test -test.v -test.run "${RUN:-TestLab}" -test.timeout 40m > out/test.log 2>&1
rc=$?
cat out/test.log
exit $rc
