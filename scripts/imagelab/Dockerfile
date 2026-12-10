# The host side of the image lab: QEMU and what vm.sh needs to boot a
# throwaway Debian VM and reach it over ssh.
FROM debian:13
RUN apt-get update \
 && apt-get install -y --no-install-recommends qemu-system-x86 qemu-utils genisoimage openssh-client ca-certificates curl ovmf \
 && rm -rf /var/lib/apt/lists/*
COPY vm.sh /usr/local/bin/vm.sh
ENTRYPOINT ["sh", "/usr/local/bin/vm.sh"]
