# Configuration

Most settings are in the app. This page lists what you set on the container.

## Environment variables {#environment-variables}

None is required. To set one:

- **Unraid:** On the **Docker** tab, click BombVault, then **Edit**. If the variable is not there, add it with **Add another Path, Port, Variable, Label or Device**.
- **Docker Compose:** Add it under `environment` in the compose file.
- **TrueNAS:** Edit the app.

These are the ones you may need:

| Variable | Default | What it does |
|---|---|---|
| `TZ` | UTC | Time zone for all plans, such as `Europe/Berlin`. Unraid sets it for you. |
| `PLATFORM` | detected | `unraid`, `truenas` or `generic`. Set it outside Unraid. |
| `HOST_SOURCE_ROOT` | `/mnt` | The folder of your server with your data. BombVault sees it as **Host Data**. |
| `HOST_MOUNT_ROOT` | `/host/user` | Where Host Data is in the container. On TrueNAS the same path as on the server. |
| `APP_KEY` | made at the first start | An existing key with 64 characters. See [Your key](getting-started.md#the-one-required-setting). |
| `HTTPS_PORT` | `3443` | Port of the web interface. |
| `HTTP_ONLY` | off | `true` serves plain HTTP on `PORT` (`3000`). Only behind a proxy with TLS. |
| `TRUSTED_PROXY` | none | Address of your reverse proxy, such as `192.168.20.11` or `10.0.0.0/8`. See [Behind a reverse proxy](#network). |

### VMs and ZFS {#variables-ssh}

| Variable | Default | What it does |
|---|---|---|
| `LIBVIRT_HOST` | `host.docker.internal` | The server, reached over SSH. |
| `LIBVIRT_SSH_PORT` | `22` | Its SSH port. |
| `LIBVIRT_SSH_USER` | `root` | The SSH user. |
| `LIBVIRT_URI` | none | The full address, needed for [VMs on TrueNAS](vm-truenas.md). It fills the three above if they are empty. |

### Finding container data {#variables-data}

| Variable | Default | What it does |
|---|---|---|
| `DATA_ROOT_SEGMENTS` | `appdata` | Folder names that mark data, such as `appdata,config`. |
| `BOMBVAULT_SELF_CONTAINER` | detected | The name of BombVault's own container, so it never stops itself. |

### Time limits {#variables-limits}

| Variable | Default | What it does |
|---|---|---|
| `BACKUP_MAX_HOURS` | `48` | Stops a backup or prune after this time, with `context deadline exceeded`. `0` means never. |
| `BACKUP_STALL_HOURS` | `2` | Stops a backup that makes no progress. `0` means never. |
| `DB_DUMP_MAX_HOURS` | `6` | Stops a database dump, 1 to 48. The container's backup goes on. |

### Rarely needed {#variables-rare}

| Variable | Default | What it does |
|---|---|---|
| `BIND_HOST` | `0.0.0.0` | Address the interface listens on. Leave it alone in the container. |
| `DATA_DIR` | `/config` | Folder for BombVault's data. |
| `FLASH_DIR`, `FLASH_TEMPLATES_DIR` | from the template | Where the flash drive is mounted. |
| `MODE` | `full` | `node` for a node from a compose file. |
| `NODE_HOME`, `NODE_NAME` | none | The home and the name of such a node. |

## Mounts {#mounts}

| Path in the container | What it is |
|---|---|
| `/config` | BombVault's settings and key |
| `/host/user` | Host Data: everything you back up, and local backups. Access mode **Read/Write - Slave**. |
| `/host/boot` | The flash drive, on Unraid |
| `/var/run/docker.sock` | Docker |

Local backups go to `/mnt/user/bombvault` on the host. The **Host Integration** card on the overview checks all mounts.

## How BombVault finds container data {#backup-source-detection}

It picks these up by itself:

- folders whose path has a part named `appdata`, in any case
- Docker volumes
- the project folder of a Compose stack

Change the choice on the container's page under [Backup folders](excludes.md#folders), or with a label, an [extra entry on the container](database-dumps.md#switch):

| Label | What it does |
|---|---|
| `bombvault.data=true` | Backs up all folders of the container. |
| `bombvault.dbdump=false` | Makes no database dump. |
| `bombvault.dbdump=postgres` | Dumps this engine. Also `mysql` and `mariadb`. |

A Docker volume outside Host Data is read through a short-lived helper container. The container you back up is then stopped for its whole backup. BombVault needs the Docker permission `SYS_CHROOT` for this. Docker grants it by default, only a YAML of your own on TrueNAS lists it [under `cap_add`](install-truenas.md). Without it the volume is left out, and the run names it.

## Behind a reverse proxy {#network}

On BombVault's container, set `TRUSTED_PROXY`. Otherwise ten wrong passwords from one person lock out everybody for up to 15 minutes.

In the reverse proxy itself, only if it applies:

- **An AI assistant connects through the proxy:** for `/mcp`, the proxy has to pass on the headers `Authorization` and `X-API-Key` and send answers on at once, without buffering. See [Certificates](mcp-clients.md#tls).
- **This instance is the [relay](pairing.md#relay) for your other servers:** switch on WebSockets, which are connections that stay open.

## Security {#security-model}

See [Security](security.md).

### Login {#login}

Password, two-factor, passkeys and a forgotten password are on [Login](login.md).
