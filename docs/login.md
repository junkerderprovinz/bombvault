# Login

Everything here is under **Settings > Security > Sign-in**.

![The Sign-in card with a password, two-factor authentication and a passkey set up.](assets/screenshots/security/sign-in-dark.png#only-dark)
![The Sign-in card with a password, two-factor authentication and a passkey set up.](assets/screenshots/security/sign-in-light.png#only-light)

## Set a password {#login}

1. Type a password and save it. 12 characters or more are best.
2. [Download the recovery kit](recovery-kit.md).

The password also [encrypts BombVault's files](encryption.md) and opens your backups after a total loss. Five wrong tries lock an address out for a minute. Changing the password signs everyone out.

## Two-factor authentication {#two-factor}

Switch it on and scan the code with your authenticator app. If you have no [recovery codes](encryption.md#one-password) yet, you get five. Save them. Without the app, you sign in with one of them, and each works once.

## Passkeys {#passkeys}

Passkeys let you sign in with a fingerprint, a PIN or a security key. They need a real domain name and a trusted certificate, so they do not work at `https://<ip>:3443`. You usually get both through a [reverse proxy](configuration.md#network). Under **Address of this instance**, enter the address you then open BombVault with, such as `https://backup.example.com`.

## Sessions and the password check {#sessions}

**Sessions** lists every browser that is signed in. **Sign out all others** ends all but yours.

When you signed in more than 10 minutes ago, BombVault asks for your password again before a sensitive change, such as a new passkey or API token. You can switch that off with **Ask for the password on changes**.

## Open BombVault without signing in {#no-sign-in}

Switch off **Require sign-in**. BombVault's files stay encrypted. The recovery kit and everything else that holds keys, such as flash backups, cannot be downloaded this way.

!!! warning "Only on a network you fully trust"
    Everyone there can then run, restore and delete backups.

## Forgotten password {#forgotten}

1. On the login page, click **Forgot password?**
2. Open the container's log. On Unraid: **Docker** tab, BombVault's icon, **Logs**.
3. Enter the 12-character code from there and a new password within 10 minutes.

This switches off two-factor authentication and removes passkeys, API tokens (keys for scripts and other programs) and MCP keys (for AI assistants). Create the ones you use again afterwards. Phones sign in again by themselves.

Restoring BombVault's settings also removes passkeys, API tokens and MCP keys.
