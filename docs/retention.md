# How long to keep backups

Each storage location has a rule for how many backups stay. Set it on the location's page, in **How long to keep**.

![How long to keep with Balanced picked: the dots show which of the 40 sample backups stay.](assets/screenshots/storage/keep-dark.png#only-dark)
![How long to keep with Balanced picked: the dots show which of the 40 sample backups stay.](assets/screenshots/storage/keep-light.png#only-light)

## Pick a rule {#keep}

A rule keeps the newest backup of each day, week, month and year, as far back as you set.

| Rule | Days | Weeks | Months | Years |
|---|---|---|---|---|
| **Short** | 7 | 4 | 3 | 0 |
| **Balanced** | 7 | 4 | 6 | 2 |
| **Long** | 14 | 8 | 12 | 3 |

**Custom values** sets the numbers yourself, including how many of the latest backups stay. A 0 switches a count off. All at 0 keeps everything.

- **One section differs:** under **Rules per section**, click **Change rules**.
- **See what goes next:** open **How long to keep** under **Settings > Storage locations** and look at **What the next run would remove**. It changes nothing.
- **Ask before keeping less** is on and asks before a change removes backups.

## When nothing is deleted {#exceptions}

- At a location with delete protection. The far side decides there.
- While an entry has an open critical [anomaly](anomalies.md#retention-hold) about lost data.
- After an incomplete backup, for example when a folder was missing or files could not be read. The older backups stay until a complete one comes through, and you get a message.

## Example: what Balanced keeps {#example-retention}

A container was backed up every night since 1 October 2024. On Wednesday, 4 November 2026, that makes 765 backups. **Balanced** keeps 14 of them:

| Rule | Backups it adds |
|---|---|
| 7 days | 29, 30 and 31 Oct, 1, 2, 3 and 4 Nov |
| 4 weeks | 18 and 25 Oct |
| 6 months | 30 Jun, 31 Jul, 31 Aug, 30 Sep |
| 2 years | 31 Dec 2025 |

A backup that several counts pick is kept once. The current year counts as a year, so **2** years reaches back to the end of last year.

| Rule | Backups kept | Oldest one that day |
|---|---|---|
| **Short** | 10 | 30 September 2026 |
| **Balanced** | 14 | 31 December 2025 |
| **Long** | 30 | 31 December 2024 |

Going from **Balanced** to **Short** would delete four of them for good: 30 June, 31 July, 31 August and 31 December 2025.
