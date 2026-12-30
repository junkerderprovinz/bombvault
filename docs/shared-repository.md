# Shared repository

Several servers can copy into one shared repository, which is the folder that holds the encrypted backups. Data they have in common is stored once, which saves space.

One server, the holder, keeps the repository and cleans it up. The others can only add to it.

## Before you decide {#shared-limits}

!!! warning "All members can read everything"
    Every server in a shared repository can open the backups of the others. If you remove a server, it could have kept the key. Only a new shared repository locks it out for sure.

- The holder can delete everybody's backups.
- Damage to the repository reaches every server, so keep another copy elsewhere.
- It works only on a [receiving server](receiver.md#receiving-server), and only for copies.
- Existing backups in other repositories are not moved in.

## Set it up on the holder {#shared-set-up}

You need a [group](pairing.md), a running receiving server, and **Encrypt backups** switched on at every server.

1. On the **Instances** page, click **Set up shared repository**.
2. Pick a **Folder for the shared repository** with plenty of room. Keep port 8001 unless it is taken.
3. Click **Set up and start**. BombVault starts the container `rest-server-shared` and tests it.

The repository then has a card of its own under **Shared repositories**. Everything else is behind its **Details** button.

If the holder should back up there too, open **Details**, go to the **Members** tab and click **Copy in as well**. Then switch on the sections under **Storage locations**. This does not replace a copy outside the house, because the repository lies on the holder's own disks.

## Join as a member {#shared-join}

1. On the other server, open **Storage locations > From your group** and pick **Shared repository on** the holder.
2. The card on the holder now shows a request. Open **Details** there and click **Allow**. If joining is not finished within a day, ask again.

    ![The Shared repository window on the holder, with a request to join and the space its two servers save.](assets/screenshots/offsite/shared-repository-dark.png#only-dark)
    ![The Shared repository window on the holder, with a request to join and the space its two servers save.](assets/screenshots/offsite/shared-repository-light.png#only-light)

3. On the member, open the new location **Shared with** the holder and switch on the sections to copy.

Each server appears under its own name in the repository. Two servers with the same `APP_KEY` cannot both join.

## Cleaning up {#shared-upkeep}

Only the holder does this. It deletes data that no backup needs any more, which is also called a prune. Open **Details** on the repository's card and go to the **Prune** tab. You find these settings there:

| Setting | Default |
|---|---|
| **Tidy-up window** | Sundays at 03:00 |
| **Window length** | 6 h |
| **Unused space a prune may leave** | 5% |
| **Data read back after a prune** | 5% |
| **How long to keep** | The holder's off-site rules, unless you **Set a rule of its own** |

Members wait with their copies until the window closes. **Tidy up now** starts it at once. While a member has an open [anomaly](anomalies.md), its old backups stay.

## See your place in it {#shared-members}

On a member, the repository is on the **Instances** page under **Shared repositories**, with the holder's name. The card shows how many servers are in and when the last copy ran. **Details** names the other servers and says when the next clean-up runs and how much space it saves.

## Restore {#shared-restore}

Your own backups are on the **Backups** tab of each entry. For those of the others, see [Other servers](restore-other-server.md#other-servers).

## Leave {#shared-leave}

On the member, open **Details** and click **Leave**. You can also do it on the holder: open **Details**, go to the **Members** tab and click **Remove** next to the server. The backups stay, and the holder's rules keep clearing out the old ones. **Forget backups** under **Servers that left** deletes them all.

## Give it up {#shared-give-up}

On the holder, open **Details** on the repository's card. Click **Give up** at the bottom, and click again to confirm. BombVault removes the container of the shared repository and the copies that went there. The backups stay in the folder. Delete it yourself once you no longer need them.

The members are told and stop copying there. If one is offline, it hears about it as soon as it is back. While a backup is still being copied, or BombVault is tidying up, you cannot give up the repository. Try again once that is done.

Afterwards you can set up a new shared repository, also in another folder. The members then [join](#shared-join) it again.

## If a server is lost {#shared-emergency}

- **A member:** run the [Emergency wizard](emergency.md) on the new server. It finds the repository and its own backups in it.
- **The holder:** run the wizard with the holder's kit. Then pair the new server again, set up its receiving server and set the clean-up rules again. The members check that the new server really has the repository, then copy there by themselves.

With the holder's kit, another server takes over the repository. If that was a mistake and the old holder still runs, click **Take it back** in **Details** there.
