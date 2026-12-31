# Delete protection

An attacker who takes over your server can delete every backup it can reach. A storage location with delete protection refuses that.

## What can protect {#what-protects}

| Place | Protection |
|---|---|
| rest-server with `--append-only` | Yes, and BombVault tests it. |
| [Receiving server](receiver.md#receiving-server) of a paired BombVault | Yes, set up for you. |
| S3 bucket with versioning and object lock | Possible, but BombVault cannot test it. |
| Cloud drive | No |
| Folder on this server | No |

## Switch it on {#delete-protection-append-only}

For the receiving server of a paired BombVault, this is already done.

1. Prepare the storage location. Start your own rest-server with `--append-only`, as in the [rest-server example](example-rest-server.md). For S3, switch on versioning and object lock at the provider.
2. In BombVault, open the location's page and switch on **Delete protection (append-only)**.
3. Click **Test** next to **Test delete protection now**. It should say **Last: delete refused**.

    ![The Delete protection card of a storage location after a test: delete refused.](assets/screenshots/storage/protection-dark.png#only-dark)
    ![The Delete protection card of a storage location after a test: delete refused.](assets/screenshots/storage/protection-light.png#only-light)

!!! warning "Old backups are not cleaned up there"
    BombVault cannot prune a protected location. Set a [growth budget](offsite-copies.md#growth-budget) so you are warned before it is full. Never delete files there by hand, that destroys the backups.

If space runs low, lift the protection for a short time:

1. Remove your own rest-server with `docker rm -f rest-server` and start it with the same command without `--append-only`. The backups stay. With S3, skip this step.
2. In BombVault, switch off **Delete protection (append-only)** and click **Replicate now** at the section under **Off-site copies**. BombVault then cleans up by your [rule](retention.md).
3. Undo both and click **Test**.

With S3, the space is free only once the lock on the data has run out and the provider deletes old versions.

## The tamper test {#tamper-test}

BombVault tries to delete something that does not exist. If the server refuses, the location is protected. The schedule for this is **Settings > Verify > Automatic checks > Check delete protection**.

| Result | Meaning |
|---|---|
| **Last: delete refused** | Protected |
| **Last: delete not refused** | Not protected, usually because `--append-only` is missing. You get a message. |
| No clear result | The server did not answer. The last result stands. |

One exception is normal: in the subfolder `/locks/`, restic, the backup program inside BombVault, may delete its own lock files. No backups are kept there.

## No protection on purpose {#accept}

Switch on **Accept without delete protection** on the location's page. On the **Overview**, the ring for delete protection under **Protection status** then turns grey and the warning goes away. The backups there can still be deleted.

## Prove that you can restore {#dr-drills}

| Check | What it does |
|---|---|
| **Check backups** | Reads part of your local backups and checks them, once a week in a new installation. The plan is under **Settings > Verify > Automatic checks**. |
| **Trial restore** | Restores a real entry from off-site into a closed-off folder, compares every file and cleans up. Click a section under **Protection status** to start it. |
| **Start test** | Starts a copy of a container from its newest backup and loads its newest database dump into an empty database. Each scheduled check tests one container. See [Verify tab](entry.md#verify-tab). |
