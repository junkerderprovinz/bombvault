# Folders and exclude patterns

## Choose the folders of a container {#folders}

1. Open the container under **Backups**, then its **Settings** tab.
2. In **Backup folders**, tick what to back up. The card counts the paths and lists what is left out.
3. **Skip cache folders (CACHEDIR.TAG)** leaves out folders that programs marked as cache.

## Exclude files and folders {#excludes}

Type one pattern per line into **Exclude patterns**. The preview shows what each line matches.

For a container, use the path the container itself sees. The **Backup folders** card shows it: in `/config ← /mnt/user/appdata/plex` it is the left part, `/config`.

![The Exclude patterns card of a Plex container: under the field it says what each line leaves out.](assets/screenshots/backups/excludes-dark.png#only-dark)
![The Exclude patterns card of a Plex container: under the field it says what each line leaves out.](assets/screenshots/backups/excludes-light.png#only-light)

| Pattern | Leaves out |
|---|---|
| `/config/cache` | That folder of a container |
| `/mnt/user/data/cache` | That folder of a folder set, with its path on the server |
| `.git` | Everything with this name, at any depth. |

A line that would empty the backup, such as `/` or `*`, is ignored. To leave out a whole mapped folder, untick it under **Backup folders**.

**Suggestions.** For well-known apps such as Plex, Jellyfin, Sonarr, Radarr, Immich and Nextcloud, the card offers folders the app fills again by itself, such as caches and thumbnails. Nothing is excluded until you click **Exclude selected**.

!!! warning "Apps with their database in a second container"
    Immich, for example, keeps albums, faces and dates in PostgreSQL. A backup of the Immich container alone restores the pictures without them. Back up the database container too.

## System junk in folder sets {#system-junk}

A new folder set leaves out `.DS_Store`, `Thumbs.db`, `desktop.ini`, `@eaDir`, `.Recycle.Bin`, `.Trash-*` and `*.tmp`. You can switch each one off before you create the set. For an older set, use **Exclude system junk** in its edit window.

## Skip large files {#large-files}

**Skip files larger than** keeps every file above that size out of a folder set. An empty field means no limit.
