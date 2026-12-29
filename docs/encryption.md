# Encryption and keys

BombVault encrypts your backups with restic. This is on by default, so there is nothing to do. The switch **Encrypt backups** is under **Settings > Security > Encryption** and applies to new storage locations.

![The Encryption card with everything encrypted and five unused recovery codes.](assets/screenshots/security/encryption-dark.png#only-dark)
![The Encryption card with everything encrypted and five unused recovery codes.](assets/screenshots/security/encryption-light.png#only-light)

## What opens what {#keys}

| You have | It opens |
|---|---|
| The login password | BombVault, its files, and the backups |
| The [recovery kit](recovery-kit.md) | All backups, also without BombVault |
| The `APP_KEY`, the key of this server | All backups of this server |
| One of the five recovery codes from the **Encryption** card | BombVault's files on another machine. With a [key keeper](key-keeper.md), also the recovery kit kept there, and with it all backups |

The `APP_KEY` is in the recovery kit and in the file `/config/app.key`. Once you set a login password, that file is encrypted and you cannot read the key from it. Use the kit then.

## The password encrypts BombVault's files {#one-password}

Settings, sign-ins, history and templates in `/config` are encrypted as soon as you set a login password.

- **After a move to other hardware**, BombVault asks once for the password or a recovery code. No backup runs until then.
- **Recovery codes:** click **Create codes** in the **Encryption** card. You get five, and each works once. They also open the copy at a [key keeper](key-keeper.md) and stand in for your [authenticator app](login.md#two-factor).
- **Back to an older version:** remove the password first and wait until the card says **Not encrypted**. Older versions cannot read the encrypted files.

Two keys stay readable, because BombVault needs them before you sign in: the certificate's in `certs/` and the one for ZFS replicas in `ssh-replica/`.

## The password opens your backups {#password-opens-backups}

After a total loss, type your login password in the [Emergency wizard](emergency.md) and everything comes back.

!!! warning "Use a long password"
    Anyone who copies a storage location can try passwords on it for as long as they like.

- If a location was offline when you set the password, the **Encryption** card names it. Sign in once more while it is reachable.
- After you change the password, a location with delete protection can still be opened with the old one too.
- Your password does not open the backups of [nodes](nodes.md) or those in [shared repositories](shared-repository.md). Use the recovery kit for those.

## After taking over another server {#backup-key}

The Emergency wizard stores the old server's key beside this server's own. If you change `APP_KEY` later, BombVault cannot read the old one and stops backing up. **Needs you** says so. Set the key back, or load the recovery kit again under **Restore > Emergency**.
