# Settings

The settings are fifteen tiles. Changes save themselves. The **(i)** beside a control explains it.

![Settings with the General tile open.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Settings with the General tile open.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

To search them, click the magnifier beside **Settings** in the sidebar or press `/`. To change their order, press and hold a tile and drag it into place. **Look > Order of the settings pages** brings the original order back.

| Tile | What you set there |
|---|---|
| **General** {#general} | Which [sections](backups.md#what-is-saved) are on, and automatic [database dumps](database-dumps.md) |
| **Look** {#look} | Language, theme, colours, labels, animation |
| **Notifications** {#notifications} | [Channels and messages](notifications.md) |
| **Schedule** {#schedule} | [Plans](schedules.md), order, [stopping containers](stop-containers.md) |
| **Storage locations** {#storage-locations} | [Places](storage-locations.md), sign-ins, [copies](offsite-copies.md) and their speed |
| **Restore** {#restore} | [Restore folders](restore.md#folders), sign-ins for private registries, [recovery kit](recovery-kit.md) |
| **Verify** {#verify} | [Checks and test restores](delete-protection.md#dr-drills), [anomalies](anomalies.md#settings) |
| **Snapshots** {#snapshots} | [Snapshot plans](snapshots.md) |
| **Instances** {#instances} | [Pages for several servers](roles.md) |
| **Security** {#security} | [Password, two-factor, passkeys](login.md), [encryption](encryption.md) |
| **Pairing** {#pairing} | [The twelve words](pairing.md), relay, [other apps](group-apps.md) |
| **Integrations** {#integrations} | [MCP](mcp.md), [API tokens](api.md), [Home Assistant](home-assistant.md), [widget](api.md#dashboard-widget), [Host SSH](vm-backup-ssh-setup.md) |
| **Apps** {#apps} | [Android app](android.md), ParleyPort, TollRoll |
| **System** {#system} | [Settings backups](settings-file.md), performance |
| **Info** {#info} | Version, what's new, manual, bug report |

## Switch a section off {#sections}

A section that is off is not backed up by any plan, and its entries do not count. **Back up now** still works.

## Checks {#checks}

Under **Verify > Check backups**, each section shows its last check. **More** has two actions:

- **Unlock** is for runs that report `repository is already locked`. The storage location is locked during a backup, and after a crash the lock can stay behind. **Unlock** removes it. A lock in use stays.
- **Prune** applies the keep rules at once.

**Verify > Automatic checks** sets the plan for restore checks, the off-site trial restore, the delete protection test and **Start test**, which starts one container as an isolated copy.

A new installation reads 5% of your local backups once a week. If a repository is in the cloud, the weekly check only looks whether all its files are still there and downloads no backups. The off-site trial restore and **Start test** are off until you switch them on. Once the off-site trial restore is on, the weekly check reads its 5% from the cloud too.

Each check that reads data takes the next part of a repository. At 5%, everything has been read once after 20 checks, and then it starts over. If a check fails or finds damage, the next one reads the same part again until it passes. A backup you make in between can end up in a part that was already read. Its turn then comes in the next round.

You set the percentage under **Data sample**. 1, 2, 4, 5, 10, 20, 25 and 50% work this way. With any other value below 100%, each check picks its data at random and can miss some of it for a long time. A check without findings means that the data it read is intact. It says nothing about the rest.

## Performance {#performance}

Under **System > Performance**:

| Setting | Use it when |
|---|---|
| **CPU threads** | Backups take too much of the CPU. |
| **Cache size limit** | BombVault's folder (`/config`, on Unraid `appdata/bombvault`) grows too large. It holds a cache that makes backups faster. |
| **Memory limit per backup** | Large backups are killed for lack of memory. |

## Look {#appearance}

The server remembers the look for new browsers. You set **OLED**, **System color** and **Sign-in screen** on each device separately. **Sign-in screen** is the picture on the sign-in page: **Particles**, **Paper cut**, **Stained glass** or **Plain** (no picture). If your system asks for less motion, BombVault follows it.
