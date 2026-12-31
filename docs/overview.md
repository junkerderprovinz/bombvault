# Overview

The overview answers two questions: is everything backed up, and does anything need you?

![The overview after a few days: the status head, Needs you with one warning, the protection of each section and the storage locations.](assets/screenshots/overview/home-dark.png#only-dark)
![The overview after a few days: the status head, Needs you with one warning, the protection of each section and the storage locations.](assets/screenshots/overview/home-light.png#only-light)

## The status head {#status-head}

| It says | What it means |
|---|---|
| **Everything backed up** | Every entry has a current backup. |
| **Backed up, with notes** | Every entry has a current backup, but something is worth a look. Single files may be missing because they could not be read, or a check under **Protection status** is yellow or red. |
| **Not everything is protected yet** | Some entries have no current backup, for example because they wait for their first one. |
| **3 things need you** | Something failed or waits for a decision. |
| **Backing up now** | A backup runs. **View run** opens it. |
| **Off-site copy running** | A copy runs. It shows no percentage. |

## Needs you {#needs-you}

This card lists what to look at, newest first. Each row has its own way out:

| Row | What to click |
|---|---|
| A backup failed | **View errors**, then **Try again** |
| Off-site copy failed | **Replicate now** |
| An anomaly | **Check** |
| A new container that nothing backs up yet | **Start backing up** or **Don't back up** |
| A backup gave up because its app was busy | **Try again**, see [When the app is busy](app-busy.md) |
| Backups from before this database, so from before a new install | **Check the rules first**, then **Take them as this server's own**, see [After a rebuild](offsite-copies.md#after-a-rebuild) |
| Save your recovery kit | Download it, store it, click **I've stored it safely** |
| Your backups are not checked automatically | **Turn on** to have 5% of your local backups read once a week, or **Leave off** |

## Protection status {#protection-status}

Every section has a row with four checks:

| Check | Green when |
|---|---|
| **Local** | the last backup is current and the last check found no damage |
| **Off-site** | the last copy outside the house is current |
| **Delete protection** | a test proved that the far side refuses deletes |
| **Trial restore** | a restore from the off-site copy worked |

A grey ring means the check does not count, for example because the switch **No off-site copies** is on or you accepted a location without delete protection. A click on a section spells out every check. You can start a trial restore there too.

![The protection window of the Containers section with its checks spelled out.](assets/screenshots/overview/protection-window-dark.png#only-dark)
![The protection window of the Containers section with its checks spelled out.](assets/screenshots/overview/protection-window-light.png#only-light)

**What counts as protected:** an entry that a schedule reaches and that has a backup. An old backup of an entry you took off the schedule does not count. Entries marked **Don't back up** are left out of the count.

**When a section is overdue:** when the last backup of one of its entries is more than twice as old as the plan allows. With a daily plan, that is after two days. A section that waits for its first scheduled run says **No backup yet** and is not overdue.

## Storage locations {#storage-locations}

The card shows how full each location is, how fast it grows and when it will be full. S3, B2 and rest-servers do not report their free space, so only the growth shows there.

## History {#history}

**Runs** lists every run with its result and duration. **Log** shows every line BombVault wrote. An orange line means the backup worked but left something out, and the line names it.

## Arrange the cards {#customize}

Click **Customize**, then drag, resize or hide cards. **Done** ends it. The layout is saved in this browser.

![Customize mode: the cards can be dragged, resized and hidden.](assets/screenshots/overview/customize-dark.png#only-dark)
![Customize mode: the cards can be dragged, resized and hidden.](assets/screenshots/overview/customize-light.png#only-light)

These cards start hidden:

| Card | Shows |
|---|---|
| **Anomalies** | open findings |
| **Not backed up** | everything no schedule covers, with the reason |
| **Calendar** | the last 90 days, one square per day |
| **Storage** | the size of each section and how much space it saves to store equal data only once |
| **Overview** | the oldest snapshot, the next backup, the last one |
| **Statistics** | counts of containers, VMs, errors and plans |
| **Host Integration** | whether BombVault reaches Docker, libvirt, restic and rclone |
