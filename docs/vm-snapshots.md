# VMs with Unraid snapshots

A snapshot in the Unraid VM Manager adds a file to the disk. A disk with two snapshots is three files.

## What BombVault does {#unraid-snapshots}

- **Backup:** it saves every file and Unraid's list of snapshots. If a file is missing, the backup fails and names it.
- **Live snapshot:** with this [method](vm-methods.md#per-vm-method), the VM keeps running during the backup. Your own snapshots stay as they are.
- **Replace original:** all files and the snapshot list come back.
- **Next to the original:** the copy has its own files and boots, but the VM Manager lists no snapshots for it.
- **Changed blocks only:** if this switch in the VM's settings was on during the backup, the restore gives you one file without snapshots.

You always get the disk as it was in the backup you pick, even if you took or merged snapshots since then.

## Example: a VM with two snapshots {#example-unraid-snapshots}

`homeassistant` has two snapshots and runs all the time.

**Back it up**

1. Open **Backups**, click `homeassistant`, then **Settings**.
2. Set **Method** to **Live snapshot** and leave **Changed blocks only** off.
3. Click **Back up now**. The VM keeps running, and both snapshots are still there afterwards.

**Look at yesterday's state**

1. Open **Restore**, pick **VMs** and click `homeassistant`.
2. Under **Backup**, pick yesterday's, and below it choose **Next to the original**.
3. Click **Restore**. You get a second VM that ends in `-restored`.

**Roll back**

Choose **Replace original** instead. BombVault backs up the current state, shuts the VM down, writes the files back and starts it again.
