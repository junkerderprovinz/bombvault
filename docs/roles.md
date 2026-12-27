# Instances and roles

The **Instances** page shows your group: who does what for whom, and a card per server. Switch it on under **Settings > Instances > Multiple servers**.

![The Instances page: the group as a net, and a card per instance with its role tiles, one of them Inactive.](assets/screenshots/offsite/instances-dark.png#only-dark)
![The Instances page: the group as a net, and a card per instance with its role tiles, one of them Inactive.](assets/screenshots/offsite/instances-light.png#only-light)

## Give a server a role {#roles}

1. On the other server's card, switch the role on.
2. On that server, open **Instances**. This server's card there has a badge.
3. Open its **Details** and click **Allow**.

| Role | What the other server does for this one |
|---|---|
| **Receiver** | Takes copies after every backup and refuses to delete them. |
| **Fetcher** | Fetches backups when it suits it. It needs **Pull** switched on. |
| **ZFS server** | Takes [ZFS replicas](zfs-replica.md). |
| **Key keeper** | Keeps a [sealed copy of the recovery kit](key-keeper.md). |

The other server can take back a role at any time. A dashed line in the picture is a request still waiting.

## On a card {#cards}

- **Check now** asks a server to verify one section.
- **Details** shows its received repositories, sources and storage offers.
- **Inactive** means the server is off or a phone app is closed. **Remove** takes it off the page.
- **Without an instance** lists links that are not tied to a member. For an entry marked **Pair again**, pair both servers, then edit it and choose the instance.

A server can offer another one a place for its copies. The other admin finds the offer under **Details** and accepts or declines it.

Members cannot start, restore or delete anything on each other. [Nodes](nodes.md) are the exception.
