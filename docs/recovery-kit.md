# Recovery kit

The recovery kit opens your backups even if BombVault is gone. It is one file with the key and all storage locations with their sign-ins. It also holds the password and the commands for restic, the program behind the backups.

## Get it {#recovery-kit}

1. Set a login password under **Settings > Security**.
2. Open **Settings > Restore** and click **Download recovery kit**.

    ![The For emergencies card with the Download recovery kit button.](assets/screenshots/security/recovery-kit-dark.png#only-dark)
    ![The For emergencies card with the Download recovery kit button.](assets/screenshots/security/recovery-kit-light.png#only-light)

3. Store it away from the server, for example in a password manager or printed in a safe.
4. On the overview, click **I've stored it safely**.

!!! danger "Without a key, your backups are lost"
    If BombVault and its key are gone, you need one of three things for encrypted backups: the kit, a [key deposit](key-keeper.md) or the [login password that opens the backups](encryption.md#password-opens-backups). Anyone who has the kit can read your backups.

Download it again after you:

- add a storage location or change a sign-in
- add a [node](nodes.md) or change where its backups go
- used the Emergency wizard

## Restore with restic alone {#restic}

Install [restic](https://restic.net) on a computer that reaches the storage location and open a terminal there. The kit lists the commands for each repository, a folder with backups. A backup in it is called a snapshot. Look at the sizes before you pick one:

!!! warning "The newest snapshot is not always the good one"
    After data loss it can be almost empty. After ransomware it can hold encrypted files at the usual size. If BombVault still runs, its [Anomalies](anomalies.md) page names the last good backup.

Containers and VMs come back completely from the original repository. Off-site and fetched copies hold only the files. The settings of the containers and VMs are then in the self-backup.

## The name of a server in the repository {#backup-host}

Each server writes under a restic host of its own, such as `bv-3f9a0c41d2e7`. Old backups can have the host `bombvault`. The commands in the kit pass both with `--host`. Without it, `latest` could pick another server's backup.

## Work out the restic password yourself {#if-you-do-not-have-the-kit-to-hand}

Without the kit, you need the `APP_KEY` for this, BombVault's key with 64 characters. It is in `/config/app.key`. With a login password that file is encrypted, and only a note of your own helps. Put the key in place of `$APP_KEY` in a Linux terminal:

```sh
printf 'bombvault:restic-repo' | openssl dgst -sha256 -mac HMAC -macopt hexkey:$APP_KEY -r | cut -d' ' -f1
echo "bv-$(printf 'bombvault:host' | openssl dgst -sha256 -mac HMAC -macopt hexkey:$APP_KEY -r | cut -c1-12)"
```

The first line prints the restic password, the second the host. If you replaced an old server with a new one, use the old server's key.

!!! warning "For received backups, use the sender's key"
    A copy that came from another server opens only with that server's key. With the wrong one, restic just keeps asking for the password.

## A sealed kit {#sealing-the-kit}

This concerns you only if **Settings > System** has the row **Your own age keys**. BombVault then encrypts the kit with the program age and these keys, and the file ends in `.md.age`. You can still print it or paste it. Keep your private age key somewhere else, or you need the kit to open the kit.
