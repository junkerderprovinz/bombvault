# Features

What BombVault does, with a link to each page.

## Back up {#backup-scope}

| | |
|---|---|
| [Containers](backups.md#what-is-saved) | Appdata and definition, with [database dumps](database-dumps.md) |
| [VMs](vm-methods.md) | Shut down or live, or only changed blocks |
| [Flash drive](entry.md#settings-tab) | The whole boot stick, also as a ZIP |
| [Folders](backups.md#add) | Any folder on the server |
| [ZFS datasets](zfs-datasets.md) | A whole tree from one snapshot, with a [replica](zfs-replica.md) if you like |
| [Phone](android.md) and [computer](desktop.md) | Apps, folders and disk images |

## Plan {#storage-scheduling}

- [Plans](schedules.md) for everything, a section or one entry
- [Waiting](app-busy.md) while someone watches a film
- [Short stops](stop-containers.md) for single containers and for whole stacks, which are containers that belong together
- [Updates](stop-containers.md#updates) after a good backup

## Store {#storage}

- [Storage locations](storage-locations.md): NAS, rest-server, SFTP, S3 and cloud drives
- [Off-site copies](offsite-copies.md) with speed limits
- [Keep rules](retention.md) per location
- [Delete protection](delete-protection.md) with a test

## Restore {#restore}

- [One window](restore.md) for every kind, next to the original by default
- [Single files](restore.md#example-single-file), [several entries](restore.md#several) and [stacks](restore.md#stacks)
- [Search](find-a-file.md) for a file in all backups
- [Emergency wizard](emergency.md) for a new server
- [Import](import.md) from Appdata.Backup, Duplicati, Duplicacy and Borg

## Watch {#insight-verification-monitoring}

- [Overview](overview.md) with everything that needs you
- [Anomalies](anomalies.md) that point to ransomware or lost data
- A check of the [SQLite files](anomalies.md#sqlite) in your backups, which reports a damaged one while a good backup still exists
- [Restore checks and start tests](entry.md#verify-tab)
- [Notifications](notifications.md) to ten kinds of channels
- [API](api.md), [Home Assistant](home-assistant.md), Prometheus and [MCP](mcp.md)

## Several servers {#several-servers}

- [Pairing](pairing.md) with twelve words
- [Roles](roles.md): receiver, fetcher, ZFS server, key keeper
- [Nodes](nodes.md): plan the backups of a VPS or a computer from home
- [Shared repository](shared-repository.md) for data servers have in common

## Security {#ransomware-protection}

- [Encrypted backups](encryption.md) and settings
- [Two-factor authentication and passkeys](login.md)
- [Recovery kit](recovery-kit.md) and [key keeper](key-keeper.md)
