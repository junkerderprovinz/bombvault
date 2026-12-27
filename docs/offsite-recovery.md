# Off-site & recovery

A backup on the same server does not help when that server burns, is stolen or gets encrypted. This page leads you to the right place.

## Before it happens {#before}

1. [Add a storage location](storage-locations.md) outside your house and send [copies](offsite-copies.md) there.
2. Make sure an attacker cannot delete them, with [delete protection](delete-protection.md).
3. [Download the recovery kit](recovery-kit.md) and keep it off the server.
4. Run a [trial restore](delete-protection.md#dr-drills) once.

## When a server is lost {#emergency}

Install BombVault on the new server, click **I already have backups** and follow the [Emergency wizard](emergency.md). You need your old login password or the recovery kit.

![The Emergency wizard at its Restore step, with the containers, VMs and folders it found switched on.](assets/screenshots/offsite/emergency-restore-dark.png#only-dark)
![The Emergency wizard at its Restore step, with the containers, VMs and folders it found switched on.](assets/screenshots/offsite/emergency-restore-light.png#only-light)

## Find a topic {#topics}

| Topic | Page |
|---|---|
| Add a NAS, S3, SFTP or cloud drive | [Add a storage location](storage-locations.md) |
| When copies run, speed, growth | [Off-site copies](offsite-copies.md) |
| How many backups stay | [How long to keep backups](retention.md) |
| Write straight to a NAS or bucket | [Move a section's own folder](own-folder.md) |
| Send one entry somewhere else | [Choose where an entry goes](placement.md) |
| Copies wait after a rebuild | [After a rebuild](offsite-copies.md#after-a-rebuild) |
| Backups of another BombVault | [Restore from another server](restore-other-server.md) |
| Load a database dump by hand | [Get a dump without BombVault](database-dumps.md#without-bombvault) |

## Several servers {#roles}

Two or more servers can keep each other's copies. Start with [Pair your servers](pairing.md), then give out [roles](roles.md). The [two-server example](example-two-servers.md) shows it from start to end.

## Key keeper {#key-keeper}

A second server can keep a sealed copy of your recovery kit. See [Key keeper](key-keeper.md).

## Other apps in the group {#fortress}

ShipLog, TowerTorch, FireSquire and TollRoll can join the same group. See [Other apps in the group](group-apps.md).
