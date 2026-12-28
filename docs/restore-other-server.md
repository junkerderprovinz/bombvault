# Restore from another server

## From an old backup folder {#old-backup-folder}

Opens the backups of a BombVault that no longer runs. Your own settings and backups stay as they are, and nothing is written to the old folder.

1. Open **Restore > Other sources > From an old backup folder**.
2. Pick the folder or type the address.
3. Enter the old server's login password, or drag the file of its [recovery kit](recovery-kit.md) onto the **Choose recovery kit** field.
4. Pick a snapshot and restore it.

This also reads folders you left behind when you moved or removed a storage location.

To replace a whole server, use the [Emergency wizard](emergency.md).

## A container needs another network {#network}

If the container's network does not exist here, pick another one under its row. Its fixed IP and MAC address are dropped.

## Fetched backups {#fetched}

Backups this server [fetched](receiver.md#fetcher) are under **Other sources** as **Fetched from** and the server's name. You need no password. Folders and datasets go into a folder you choose. Containers and VMs come back as files only.

## Other servers {#other-servers}

If you use a [shared repository](shared-repository.md), its members are listed under **Other servers**. Click one to see its backups. Containers and VMs come back as files only.

## Nodes {#nodes}

A node is another BombVault whose backups this server plans. Under **Backups**, click the entry in the node's section and restore it on its page. See [Nodes](nodes.md#entries). If the node itself is gone, set it up again with [Connect again](nodes.md#replace-release).
