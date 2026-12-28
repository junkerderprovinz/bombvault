# MCP server

An AI assistant such as Claude Code can read how your backups are doing. If you allow it, it can also start one. The server is off until you create a key.

## Connect an assistant {#switch-on}

1. Open **Settings > Integrations > Connected clients** and click **Choose a client**.
2. Pick your assistant. If it is not listed, use **Other client**.
3. Keep the preselected **New key** and the suggested name. Use one key per assistant, so you can revoke each on its own.
4. Switch on **Allow starting backups** if it should be able to start some. Otherwise it can only read.
5. Click **Create key** and copy it. It shows only once.
6. Follow the steps in the window. It turns green when the assistant calls for the first time.

!!! warning "Set a login password first"
    Without one, anyone on your network can create a key.

ChatGPT and claude.ai connect differently. See [Assistants in the cloud](mcp-cloud.md).

## What it may do {#tools}

| It can | It cannot |
|---|---|
| Read what is backed up and what is not, how the runs went, how full the storage is and which [anomalies](anomalies.md) there are, meaning unusual backups | Restore, delete or prune |
| Search files in backups | Change settings, keys or storage locations |
| Start a backup, if you allow it | Acknowledge anomalies, which marks them as dealt with |
| Cancel a backup it started | Cancel other backups |
| Ask for a restore, if you allow it | Approve that restore |

A backup it starts stops containers just like one you start. The full list is under [MCP tools and limits](mcp-tools.md).

## Let it ask for a restore {#restore-requests}

1. Open the key's **Details** and switch on **Allow restore requests**.
2. When the assistant asks, the request shows on the **Overview** and under **Restore**.
3. Click **Review**, then **Approve** or **Decline**. Without an answer it expires after 24 hours.

Only a signed-in person can approve.

## Look after your keys {#keys}

Each key has a row under **Connected clients**. **Details** renames, replaces or revokes it and shows its log for the last 30 days. A revoked key stops at once.

![The details of an access key: what it may do, when it was last used and its log.](assets/screenshots/integrations/mcp-key-dark.png#only-dark)
![The details of an access key: what it may do, when it was last used and its log.](assets/screenshots/integrations/mcp-key-light.png#only-light)

Restoring BombVault's settings revokes all keys. They also stop working when you change the [`APP_KEY`](encryption.md#keys), the server's main key. Then click **Replace key** in the **Details** and enter the new one in the assistant.

## What the assistant's provider sees {#privacy}

Everything the assistant reads goes to its provider: names of containers and VMs, schedules, error messages, sizes, and file names from a search. BombVault removes paths on the host, addresses, passwords and commands first.

## Clients and certificates {#clients}

The list of clients, the setup for Claude Code and Claude Desktop and what to do about [certificates](mcp-clients.md#tls) are on [Set up an MCP client](mcp-clients.md).
