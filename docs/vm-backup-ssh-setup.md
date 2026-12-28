# Set up VM backups

For VMs and ZFS datasets, BombVault needs an SSH link to your server. On Unraid you set it up once in about five minutes. For TrueNAS, see [VMs on TrueNAS](vm-truenas.md).

## 1. Switch SSH on {#step-1}

In Unraid, open **Settings > Management Access** and set **Use SSH** to **Yes**. Note the port if it is not 22.

## 2. Authorize BombVault's key {#step-2}

In Unraid, click the terminal icon `>_` at the top right and run this there. The container has to be named `BombVault`, as in the template. The key is also saved on the flash drive, so it survives a reboot.

```sh
K=$(docker exec BombVault cat /config/ssh/id_ed25519.pub)
mkdir -p /root/.ssh /boot/config/ssh && chmod 700 /root/.ssh
grep -qxF "$K" /root/.ssh/authorized_keys 2>/dev/null  || echo "$K" >> /root/.ssh/authorized_keys
grep -qxF "$K" /boot/config/ssh/root.pubkeys 2>/dev/null || echo "$K" >> /boot/config/ssh/root.pubkeys
chmod 600 /root/.ssh/authorized_keys
```

## 3. Set the address {#step-3}

On Unraid's **Docker** tab, look up the network in BombVault's row.

| Network | What to do |
|---|---|
| **bridge** (the default) | Leave **Host SSH: Address** as it is. |
| **br0, macvlan, ipvlan** | Set **Settings > Docker > Host access to custom networks** to **Enabled**. Then edit the container and set **Host SSH: Address** to your server's IP, such as `192.168.1.10`. |

If your SSH port is not 22, also set **Host SSH: Port**. If the container sits in another VLAN, allow it to reach the server's SSH port in your router.

## 4. Test {#step-4}

In BombVault, open **Settings > Integrations > Host SSH** and click **Test connection**. It should turn green.

![The Host SSH card after a successful test, which shows Connected.](assets/screenshots/integrations/host-ssh-dark.png#only-dark)
![The Host SSH card after a successful test, which shows Connected.](assets/screenshots/integrations/host-ssh-light.png#only-light)

Then open a VM under **Backups** and pick its [method](vm-methods.md). By default BombVault shuts a VM down for the backup.

## The settings {#what-you-configure}

These are fields in the container's template.

| Field | Variable | Default |
|---|---|---|
| **Host SSH: Address** | `LIBVIRT_HOST` | `host.docker.internal` |
| **Host SSH: Port** | `LIBVIRT_SSH_PORT` | `22` |
| **Host SSH: User** | `LIBVIRT_SSH_USER` | `root` |

The placeholder `192.168.x.x` counts as empty. BombVault makes its key at the first start and keeps it in `/config/ssh`.

!!! warning "This key is root on your server"
    It gives as much access as the Docker socket does. Keep BombVault on a trusted network.

## When the test fails {#troubleshooting}

First check that the container reaches the server. Use your own IP and port:

```sh
docker exec BombVault timeout 6 bash -c 'echo > /dev/tcp/192.168.1.10/22' && echo OPEN || echo UNREACHABLE
```

`OPEN` means it does. Then look up the message **Test connection** shows in BombVault in this table:

| You see | What to do |
|---|---|
| `UNREACHABLE`, or the test hangs | Check step 3. If the server's IP still does not answer from `br0`, use the second address Unraid sets up for itself on this network. Run `ip -4 addr show` in the Unraid terminal. It is after `inet` at the entry whose name starts with `shim-`. |
| `Permission denied (publickey)` | Repeat step 2. If the key is there, see below. |
| `Host key verification failed` | Run `docker exec BombVault rm -f /config/ssh/known_hosts` and test again. |
| The fields are missing in the template | Import the template again. |

This command lists your VMs over the same link. Put in your own IP and port here too:

```sh
docker exec BombVault virsh -c "qemu+ssh://root@192.168.1.10:22/system?keyfile=/config/ssh/id_ed25519&known_hosts=/config/ssh/known_hosts&known_hosts_verify=auto" list --all
```

### The key is there but refused {#persistence}

In Unraid, **Tools > System Log** then says `Authentication refused: bad ownership or modes for directory`. This happens when `/root/.ssh` is a link to the flash drive. The setting `StrictModes no` allows it. Unraid forgets it at every reboot, but runs the file `/boot/config/go` each time. Open that file in the terminal with `nano /boot/config/go` and add this at the end:

```sh
( for i in $(seq 1 30); do [ -f /etc/ssh/sshd_config ] && break; sleep 2; done
  grep -q '^StrictModes no' /etc/ssh/sshd_config || \
    sed -i '0,/^Match /s/^Match /StrictModes no\n&/' /etc/ssh/sshd_config
  pidof sshd >/dev/null && killall -HUP sshd ) &
```

Run the same lines once in the terminal, or reboot.

## TrueNAS SCALE {#truenas-scale}

The socket, the key, zvols and VM names are on [VMs on TrueNAS](vm-truenas.md).
