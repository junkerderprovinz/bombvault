# Install with Docker

BombVault runs on any Linux host with Docker.

## With Docker Compose {#compose}

1. Create a folder on the server and save this in it as `docker-compose.yml`. Replace `/srv/appdata`, both times, with the folder that holds your containers' data. The manual calls it Host Data.

    ```yaml
    services:
      bombvault:
        image: junkerderprovinz/bombvault:latest
        restart: unless-stopped
        hostname: bombvault
        container_name: bombvault
        volumes:
          - ./config:/config
          - /var/run/docker.sock:/var/run/docker.sock
          - /srv/appdata:/host/user
        environment:
          PLATFORM: generic
          HOST_SOURCE_ROOT: /srv/appdata
          TZ: Europe/Berlin
        ports:
          - "3443:3443"
    ```

2. Open a terminal in that new folder and run `docker compose up -d`.
3. Open `https://<host-ip>:3443/` and accept the certificate warning.
4. Go on with your [first backup](first-backup.md).

Set `TZ` to your time zone, or all schedules run in UTC. The repository has a [longer file with comments](https://github.com/junkerderprovinz/bombvault/blob/main/deploy/docker-compose.generic.yml), including the lines for VM backups.

## What differs from Unraid {#differences}

- **No Flash section.** There is no boot stick. If your Host Data is the whole system (`/`), you can back up the **System configuration** instead, with **Add** on the **Backups** page.
- **No Unraid notifications.** Use one of the other [channels](notifications.md).
- **VMs** are only backed up if your host runs them with libvirt, a common VM manager for Linux. BombVault must also reach the host over SSH.
- **Finding container data** goes by the folder name, Docker volumes, the Compose project folder and a label. See [How BombVault finds container data](configuration.md#backup-source-detection).

## Docker volumes {#volumes}

A volume is storage that Docker manages itself. If it is outside your data folder, BombVault backs it up through a helper container. BombVault's own container needs the `SYS_CHROOT` right for this, which Docker grants by default.

If your host does not grant it, the backup leaves the volume out and names it in the run. Then mount a folder that holds both your data and Docker's data root, and set `HOST_SOURCE_ROOT` to it. On most hosts that folder is `/`. This shows Docker's data root:

```sh
docker info -f '{{.DockerRootDir}}'
```

## Other systems {#other-hosts}

| System | How |
|---|---|
| **ZimaOS, CasaOS** | Add the [community store](https://github.com/junkerderprovinz/zimaos-apps#install) and install BombVault from it. Host Data is `/DATA`. |
| **MOS** | Install it from the [MOS Hub](https://mos-official.net/apps.html?search=BombVault). Host Data is `/mnt/cache`. |
| **Synology** | Create a project from the compose file in Container Manager (DSM 7.2 or newer). |
| **Proxmox** | Run it in a VM or an LXC container that has Docker. |
