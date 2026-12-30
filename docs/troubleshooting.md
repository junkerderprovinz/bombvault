# Troubleshooting

First click **Customize** on the overview and add the **Host Integration** card. It checks Docker, SSH, restic and all mounts, and names what is missing.

## Find your problem {#index}

| Topic | Page |
|---|---|
| BombVault does not open or start, sign-in, phone, nodes | This page |
| A backup, dump or restore failed | [Problems with backups](troubleshooting-backups.md) |
| A storage location or copy does not work | [Problems with storage](troubleshooting-storage.md) |
| VMs do not connect | [Set up VM backups](vm-backup-ssh-setup.md#troubleshooting) |
| A ZFS code | [ZFS problems](zfs-problems.md) |
| An AI assistant does not connect | [MCP tools and limits](mcp-tools.md#troubleshooting) |

## The page does not open {#i-cannot-reach-the-web-ui}

Open `https://<server-ip>:3443`, with `https`, and accept the certificate warning. Only if you set `HTTP_ONLY` to `true` on the container, it is `http://<server-ip>:3000`.

## The container does not start {#container-does-not-start}

| What you see | What to do |
|---|---|
| It restarts over and over, and the log says `APP_KEY is set but is not a key` or `APP_KEY must be exactly 64 lowercase hex characters` | Up to version 10.9.0, BombVault needed a key of your own. Update to the newest version. If this is a new install, remove the variable `APP_KEY` too: on Unraid, click the BombVault icon, then **Edit**. |
| It never starts, and the log is empty | Docker refused to start it. The reason is in the window Unraid shows when you install or edit the container. |
| `port is already allocated` in that window | Another container already uses the port named in the message. Enter a free number in **WebUI Port (HTTPS)** or **WebUI Port (HTTP)**. |
| The log window closes at once | Open the terminal with the `>_` icon at the top right of Unraid and run `docker logs BombVault`. |

## I forgot the login password {#i-forgot-the-login-password}

Click **Forgot password?** on the login page. The code is in the container's log. See [Forgotten password](login.md#forgotten).

## I lost my APP_KEY {#i-lost-my-app_key}

Your login password, the [recovery kit](recovery-kit.md) or a [key deposit](key-keeper.md) still opens the backups. Use the [Emergency wizard](emergency.md). Without any of them, encrypted backups are lost.

## BombVault asks for the password before it starts {#locked-after-a-move}

`/config` came from another machine, or the mainboard was replaced. Type the login password or a recovery code from the **Encryption** card. If you have neither, enter the key from your recovery kit on the container as the variable `APP_KEY` and start again. On Unraid, edit the container for that and click **Add another Path, Port, Variable, Label or Device** at the bottom.

## It says app.key is missing {#app-key-missing}

- **You have a copy of the file:** put it back as `app.key` into the folder `/config`, `appdata/bombvault` on Unraid, and start again.
- **You only have the recovery kit:** enter its key as the variable `APP_KEY`, as in the section above, and start again. Sign in once with your password, then remove the variable.

## Backups stopped, the key can no longer be opened {#backups-stopped-and-say-the-key-can-no-longer-be-opened}

`APP_KEY` was changed after you took over another server. Set it back, or load the recovery kit again under **Restore > Emergency**.

## The phone does not get in {#android-cannot-open}

| You see | What to do |
|---|---|
| The login page | Update the app. On the server's **Instances** page, open the phone's **Details** and switch on **Poll this instance** under **Monitoring**. |
| **Unreachable** | Neither the server nor the [relay](pairing.md#relay) answers. The relay connects the phone to the server when you are away. Check that the server runs. |
| **Certificate changed**, **Instance key changed** | Trust it only if you know why, for example after a reinstall. |

## Notifications do not arrive {#notifications-do-not-arrive}

Click **Send test** on the channel and read the line below it.

- **Nothing is sent:** check that the channel is on, and what **Notify** says. **Only on failure** is silent after a good run.
- **You changed the address:** enter the token or password again.
- **Gotify:** the **Server URL** has no `/message` at the end. Copy the app token again.
- **Discord:** use a **Discord** channel, not a **Webhook**.
- **Webhook:** check the spelling of placeholders, such as `%%title%%`.
- **Unraid:** test **Settings > Integrations > Host SSH** first.
- **Email:** use **STARTTLS** with port 587 and **TLS** with 465.

## A node does not work {#node-waiting}

A [node](nodes.md) is a BombVault whose backups you plan from here.

- **Waiting for the node:** check that it runs and can reach the relay.
- **The node cannot reach its repository:** click **Edit placement** on the node's card and copy the **Address for nodes**. On the node's server, run `curl <address>` in the terminal. If there is an answer, save the placement again. If there is none, the address is wrong or a firewall blocks it. For a node that keeps its backups itself, open the port in its firewall.
- **You released a node and want it back:** add it again with **Add**. A node from a compose file needs an empty `config` folder and no `MODE` or `NODE_HOME`.

A node from a compose file writes the reason to its log (`docker logs bombvault-node`):

| Log line | What to do |
|---|---|
| `node mode, waiting for home` | It runs. Check that the server reaches the relay. |
| `NODE_HOME is not set` | Put `APP_KEY` and `NODE_HOME` back. [The API](api-nodes.md) returns them. |
| `NODE_HOME does not belong to this APP_KEY` | Take both values from the same node. |
| `this node belongs to the home ...` | Release it at the other home, or start with an empty `config` folder. |
| `MODE=... is neither full nor node` | Set `MODE: node`. |

## Still stuck? {#still-stuck}

1. Open **Settings > Info > Help** and click **Bug report**. It needs a login password. Passwords and keys are removed from the file.
2. Ask in the [Unraid support thread](https://forums.unraid.net/topic/199509-support-junkerderprovinz-bombvault/) or open a [GitHub issue](https://github.com/junkerderprovinz/bombvault/issues).
