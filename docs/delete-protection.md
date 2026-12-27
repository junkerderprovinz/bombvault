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

1. Start the far side with `--append-only`. The [rest-server example](example-rest-server.md) shows how.
2. Open the location's page and switch on **Delete protection (append-only)**.
3. Click **Test** next to **Test delete protection now**. It should say **Last: delete refused**.

    ![The Delete protection card of a storage location after a test: delete refused.](assets/screenshots/storage/protection-dark.png#only-dark)
    ![The Delete protection card of a storage location after a test: delete refused.](assets/screenshots/storage/protection-light.png#only-light)

!!! warning "Old backups are not cleaned up there"
    BombVault cannot prune a protected location. Clean up on the far side, and set a [growth budget](offsite-copies.md#growth-budget) so you are warned before it is full.

## The tamper test {#tamper-test}

BombVault tries to delete something that does not exist. If the server refuses, the location is protected. The schedule for this is **Settings > Verify > Automatic checks > Check delete protection**.

| Result | Meaning |
|---|---|
| **Last: delete refused** | Protected |
| **Last: delete not refused** | Not protected, usually because `--append-only` is missing. You get a message. |
| No clear result | The server did not answer. The last result stands. |

Deletes under `/locks/` work even with protection. restic needs them for its own locks.

## No protection on purpose {#accept}

Switch on **Accept without delete protection** on the location's page. The overview then shows a grey ring. The backups there can still be deleted.

## Prove that you can restore {#dr-drills}

| Check | What it does |
|---|---|
| **Check backups** | Reads part of your local backups and checks them. The plan is under **Settings > Verify > Automatic checks**. |
| **Trial restore** | Restores a real entry from off-site into a closed-off folder, compares every file and cleans up. Click a section under **Protection status** to start it. |
