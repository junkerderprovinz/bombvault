# Schedules

**Settings > Schedule** holds all plans. By default one full backup runs every night.

![Settings, Schedule: the Week card on top, then the full backup and the plans per section.](assets/screenshots/schedule/week-dark.png#only-dark)
![Settings, Schedule: the Week card on top, then the full backup and the plans per section.](assets/screenshots/schedule/week-light.png#only-light)

## Change when backups run {#full-backup}

1. Open **Settings > Schedule**.
2. In **Full backup**, click the plan beside **When backups run**.
3. Pick a mode:

| Mode | What you set |
|---|---|
| **Off** | Nothing. Only entries and sections with a plan of their own run. |
| **Daily** | The time |
| **Weekly** | Days and time |
| **Every N days** | The number of days and the time |
| **Cron** | Five fields, such as `0 */6 * * *` for every 6 hours. The window shows the next runs. |

Times are in the server's time zone. Unraid sets it for you. Elsewhere you set it on the container as the variable `TZ`, in the compose file for example as `TZ: Europe/Berlin`. Without it, plans run in UTC, the world time, and backups start at the wrong hour.

Two more settings in this card:

- **Catch up missed backups after start** runs a missed full backup about two minutes after BombVault starts.
- **Command before the full backup** and **Command after the full backup** run on the server with `sh -c`. The backup runs even if the first one fails.

## A plan for one section {#plans-per-section}

In **Plans per section**, click **Exception**, pick the section and set its plan. It then leaves the full backup, so nothing is backed up twice. **Remove exception** sends it back.

**Off-site copies per section** does the same for copies. Without an exception, copies run right after each backup.

## A plan for one entry {#own-plan}

Open the entry under **Backups**, then **Settings**, and switch on **Own plan**. The entry leaves the full backup and its section's plan.

## Choose what takes part {#scheduled-entries}

- **Scheduled entries** counts the entries per section. **Entries** opens the list with an **On schedule** switch for each.
- **Back up new containers automatically** puts containers you have not decided about on the schedule. It is off by default.

## Set the order {#order}

Drag containers and VMs in the **Order** card. Scheduled runs follow it. What you did not sort comes after that, starting with what was not backed up for the longest time.

## See the week {#week}

The **Week** card draws every planned backup, copy and check. It marks places where three plans start within two hours.

## Example: three plans that fit together {#example}

Most containers can run at night, the VMs are big and change slowly, and Immich gets new photos all day.

1. In **Full backup**, set **Daily** at `03:00`.
2. In **Plans per section**, click **Exception**, pick **VMs** and set **Weekly**, Sunday, `04:00`.
3. In **Off-site copies per section**, click **Exception**, pick **VMs** and set **Weekly**, Sunday, `06:00`.
4. Open `immich` under **Backups**, then **Settings**. Set **Own plan** to **Cron** with `0 */6 * * *`.

| When | What runs |
|---|---|
| Every day at 03:00 | Everything except the VMs and `immich` |
| Sunday at 04:00 | The VMs |
| Sunday at 06:00 | The off-site copy of the VMs |
| 00:00, 06:00, 12:00, 18:00 | `immich` |

What happens around a container's stop is on [How containers are stopped](stop-containers.md).
