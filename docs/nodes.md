# Nodes

A node is another BombVault whose backups you plan from here, for example on a computer or on a VPS, a rented server on the internet. The server that plans is called home on this page.

![The card of the node vps-falkenstein on the Instances page: Connected, its version, its backups on the receiving server and when each section backs up.](assets/screenshots/nodes/card-dark.png#only-dark)
![The card of the node vps-falkenstein on the Instances page: Connected, its version, its backups on the receiving server and when each section backs up.](assets/screenshots/nodes/card-light.png#only-light)

## What a node can do {#how-it-works}

- A server backs up containers and folders. A computer backs up folders.
- It needs no open port, unless it keeps its backups itself.
- Its backups go straight to the storage location, never through the [relay](pairing.md#relay), the server that connects your group.
- A BombVault that already plans nodes of its own cannot become the node of another one.

## Add a node {#add}

You need a login password on home, and BombVault [on the other server](install-docker.md) or the [desktop app](desktop.md) on the computer.

1. On home, open **Settings > Instances > Open** and click **Add**.
2. Pick **Server with BombVault** or **Computer**, then **Next**.
3. Click **Show phrase**. If home has none yet, the button is called **Generate phrase**. On the new one, open **Settings > Pairing**, click **Enter phrase** and enter the twelve words. On a computer, use **Connect to my server** at the first start.
4. When it says the server has joined, click **Next**.
5. Leave **Let this server plan it** on. Pick [where the backups go](node-placement.md) and set **Backs up daily at**.

    ![The plan step: the receiving server picked, Address for nodes filled in with an https address, and Backs up daily at 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![The plan step: the receiving server picked, Address for nodes filled in with an https address, and Backs up daily at 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

6. Click **Done**.

With **Let this server plan it** off, it stays in your group and follows its own plan. Full example: [A VPS as a node](example-vps.md).

## Change the plan {#schedule}

Click a plan on the node's card. Each section has its own.

![The plan of a node's containers open from its card, with Off, Daily, Weekly, Every N days and Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![The plan of a node's containers open from its card, with Off, Daily, Weekly, Every N days and Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- A node that was off catches up when it is back.
- A computer waits while it runs on battery, is on a metered network or was paused. The card shows **Backup waits** with the reason.
- Old backups are cleaned up on Sundays at 03:00, by home's rules. The node waits during that time.

## Back up and restore its entries {#entries}

The node's entries have a section of their own in the **Backups** list.

![The section of the node vps-falkenstein in the Containers list: nextcloud, nextcloud-db, caddy and uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![The section of the node vps-falkenstein in the Containers list: nextcloud, nextcloud-db, caddy and uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

- **Back up now** starts a backup on the node. You find it on the entry's page and with a right-click on the entry in the list.
- **Restore** on the entry's page writes a container back on the node and replaces what is there. For a folder set, you first choose where the files go.
- **Add folder set** adds another folder of the node to its backups.

![The page of nextcloud on vps-falkenstein with its backups and a Restore button beside each.](assets/screenshots/nodes/entry-dark.png#only-dark)
![The page of nextcloud on vps-falkenstein with its backups and a Restore button beside each.](assets/screenshots/nodes/entry-light.png#only-light)

Home cannot reach the settings, keys and storage locations of the node. It cannot delete entries or backups on the node either.

## Hear about problems {#watch}

![The Nodes card on the overview: one of three nodes connected, two errors, one anomaly and one inactive node.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![The Nodes card on the overview: one of three nodes connected, two errors, one anomaly and one inactive node.](assets/screenshots/nodes/overview-card-light.png#only-light)

Home sends a message when a node's backup or copy fails, or when the node was not heard from for 26 hours. A node without a place for its backups counts as lost after 6 hours.

## Replace or release a node {#replace-release}

**The server was set up again or replaced:** first shut the old server down, if it still runs. Then install BombVault on the new one. On home, click **Connect again** on the node's card and enter the twelve words on the new server. The node gets its key, its folder sets and its backups back. If the new one already had a plan of its own, turn on **Let this server plan it**.

**The node's compose file says `MODE: node`:** start the same file on the new server. Home knows the node again by `APP_KEY`, its key, and `NODE_HOME`, which names home. If the values are lost, [the API](api-nodes.md) returns them. Never run two servers with the same key.

**You no longer want it:** click **Release**. Its backups and copies stay.

!!! warning "Protect home"
    Whoever takes over home controls all its nodes. Use a login password and keep home off the internet. More under [Security](security.md#nodes).
