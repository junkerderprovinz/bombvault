# Encryption and keys

restic encrypts your backups. This is on by default: **Settings > Security > Encryption > Encrypt backups**.

![The Encryption card with everything encrypted and five unused recovery codes.](assets/screenshots/security/encryption-dark.png#only-dark)
![The Encryption card with everything encrypted and five unused recovery codes.](assets/screenshots/security/encryption-light.png#only-light)

## What opens what {#keys}

| You have | It opens |
|---|---|
| The login password | BombVault, its files, and the backups |
| The [recovery kit](recovery-kit.md) | All backups, also without BombVault |
| `APP_KEY` in `/config/app.key` | All backups of this server |
| A recovery code from the **Encryption** card | BombVault's files on another machine, not the backups |
| The recovery code of a [key keeper](key-keeper.md) | The recovery kit kept there |

## The password encrypts BombVault's files {#one-password}

Settings, sign-ins, history and templates in `/config` are encrypted as soon as you set a login password.

- **After a move to other hardware**, BombVault asks once for the password or a recovery code. No backup runs until then.
- **Recovery codes:** click **Create codes** in the **Encryption** card. You get five, and each works once.
- **Back to an older version:** remove the password first and wait until the card says nothing is left. Older versions cannot read the encrypted files.

Two keys stay readable, because BombVault needs them before you sign in: the certificate's in `certs/` and the one for ZFS replicas in `ssh-replica/`.

## The password opens your backups {#password-opens-backups}

After a total loss, type your login password in the [Emergency wizard](emergency.md) and everything comes back.

!!! warning "Use a long password"
    Anyone who copies a storage location can try passwords on it for as long as they like.

- If a location was offline when you set the password, the **Encryption** card names it. Sign in once more while it is reachable.
- After you change the password, a location with delete protection still accepts the old one too.
- It does not work for [nodes](nodes.md) and [shared repositories](shared-repository.md). Use the recovery kit for those.

## After taking over another server {#backup-key}

The Emergency wizard stores the old server's key beside this server's own. If you change `APP_KEY` later, BombVault cannot read the old one and stops backing up. **Needs you** says so. Set the key back, or load the recovery kit again under **Restore > Emergency**.
