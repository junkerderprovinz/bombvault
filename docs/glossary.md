# Glossary

These words have a fixed meaning in BombVault and in this manual.

| Word | Meaning |
|---|---|
| **Entry** | One thing BombVault backs up: a container, a VM, a folder set, the flash drive, a ZFS dataset with those below it, or the settings of BombVault itself. |
| **Section** | All entries of one kind, such as Containers. You switch sections on under **Settings > General**. |
| **Storage location** | A place backups go: a folder on this server, a share, a server of your own or a cloud service. See [Storage locations](storage-locations.md). |
| **Local** | The storage location on this server. |
| **Own folder** | The place a section writes its backups to first, usually a folder on this server. Copies go from there to the other storage locations. See [A section's own folder](own-folder.md). |
| **Copy** | A backup copied from the own folder to another storage location. See [Off-site copies](offsite-copies.md). |
| **Direct repository** | A repository at an off-site location that entries back up straight to, without a local copy. See [Direct repositories](placement.md#direct-repositories). |
| **Placement** | The storage locations an entry's backups go to. See [Choose where an entry goes](placement.md). |
| **Sign-in** | The saved key or password for an S3 service or a rest-server. See [Sign-ins](storage-locations.md#sign-ins). |
| **Repository** | The encrypted folder restic keeps backups in. |
| **Snapshot** | One backup of one entry in a repository. A ZFS snapshot is something else: a frozen state of a dataset on the same disk. |
| **Replica** | A block-exact copy of a ZFS entry on a second ZFS server. It does not replace the backup. See [ZFS replica](zfs-replica.md). |
| **Append-only** | A storage location that takes new backups and refuses to delete old ones. See [Delete protection](delete-protection.md). |
| **Group** | BombVault instances, phones and other apps that share twelve words. See [Pair your servers](pairing.md). |
| **Role** | A job one instance of the group does for another: receiver, fetcher, ZFS server or key keeper. See [Instances and roles](roles.md). |
| **Node** | A BombVault whose backups another BombVault plans. See [Nodes](nodes.md). |
| **Home** | The instance that plans a node. |
