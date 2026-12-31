# Database dumps

BombVault dumps PostgreSQL, MySQL, MariaDB, MongoDB, Redis and Valkey databases before it backs up their container. You get a clean export next to the files.

This works for the official images, MongoDB's own community server image, PostGIS, TimescaleDB, pgvector, pgautoupgrade, Immich's database images, the linuxserver, yobasystems and jc21 MariaDB images and Oracle's mysql-server. The password comes from the container's own variables.

## Switch dumps on or off {#switch}

- **All databases:** **Settings > General > Automatic database dumps**.
- **One container:** the **Database** card on its **Settings** tab. A container that only looks like a database starts switched off.
- **By label:** a label is an extra entry on the container. On Unraid you add it when you edit the container, elsewhere under `labels:` in the compose file. `bombvault.dbdump=false` switches the dump off. `postgres`, `mysql`, `mariadb`, `mongodb`, `redis` or `valkey` as the value names the kind of database. The label wins over the card.

If a dump fails, the backup still goes on. The dump then shows in the history as a failed run of its own, with the reason. See [A database dump failed](troubleshooting-backups.md#a-database-dump-failed).

To find out whether a dump really loads, run a [start test](entry.md#verify-tab) of the container. It loads the newest dump into an empty database and removes that again.

## MongoDB, Redis and Valkey {#nosql}

| Database | File | What is in it |
|---|---|---|
| MongoDB | `.archive` | every database and the user accounts, written by `mongodump` |
| Redis, Valkey | `.rdb` | every key of every database, written by the server itself |

- **MongoDB** needs `mongodump` inside the container. The official images have it. If yours does not, the dump fails with "no dump tool found in the container". Writes that happen during the dump can be missing from it or be in it only in part.
- **Password:** for MongoDB, BombVault uses `MONGO_INITDB_ROOT_USERNAME` and `MONGO_INITDB_ROOT_PASSWORD` or their `_FILE` versions. For Redis and Valkey it reads `requirepass` from the container's start command or its config file, or takes `REDIS_PASSWORD` or `VALKEY_PASSWORD`.
- **Replica set:** a MongoDB replica set with a single member is set up again when you import. BombVault does not import into a set with more members.
- **Append-only file:** if `appendonly` is on, Redis and Valkey only read that file when they start. BombVault then puts the dump there, so the server really loads it. Config and account files (`.conf`, `.acl`) from the old data folder move along.

## Import a dump {#import}

1. Open the database container under **Backups**.
2. On its **Backups** tab, find the dump under **Database dumps**.

    ![The Database dumps of a MariaDB container, each with buttons to download, save and import it.](assets/screenshots/restore/database-dumps-dark.png#only-dark)
    ![The Database dumps of a MariaDB container, each with buttons to download, save and import it.](assets/screenshots/restore/database-dumps-light.png#only-light)

3. Click **Import into a fresh database** and confirm.

BombVault stops the container, moves the old data folder aside and loads the dump into a new, empty database. The old folder stays beside it. Its name then ends in `.bombvault-before-import-` with the date and time. You can also download the dump or save it to a folder.

!!! warning "A full dump replaces the accounts"
    If the root password is in the container's variables, a MySQL or MariaDB dump holds all user accounts too. After the import, the users and passwords from the time of the dump apply, including the root password.

    A MongoDB dump also brings back the accounts from the time of the dump. Accounts that already exist, such as the root account, keep their current password.

## Get a dump without BombVault {#without-bombvault}

You need restic, the program behind the backups, and the [recovery kit](recovery-kit.md), which names `<repo>` and `<host>`.

1. Find and save the newest dump:

    ```sh
    restic -r <repo> snapshots --host <host> --host bombvault --tag dbdump:<container>
    restic -r <repo> dump --host <host> --host bombvault --tag dbdump:<container> latest /dbdump/<container>.sql > <container>.sql
    ```

    MongoDB dumps end in `.archive` and those of Redis and Valkey in `.rdb`, so change `.sql` in both places.

2. Check the end of the file. A complete `.sql` dump ends with `-- PostgreSQL database cluster dump complete` or `-- Dump completed`.
3. Create the database container again with an empty data folder and start it, so it sets up an empty database. PostgreSQL needs the same version or a newer one, MySQL and MariaDB the same major version. MongoDB, Redis and Valkey also need the same version or a newer one. The list from step 1 shows the old version after `dbversion:`.
4. Import with the line for your database:

    ```sh
    docker exec -i <container> sh -c 'exec psql -X -U "${POSTGRES_USER:-postgres}" -d postgres' < <container>.sql
    docker exec -i <container> sh -c 'exec mariadb -uroot -p"$MARIADB_ROOT_PASSWORD"' < <container>.sql
    docker exec -i <container> sh -c 'exec mysql -uroot -p"$MYSQL_ROOT_PASSWORD"' < <container>.sql
    docker exec -i <container> sh -c 'exec mongorestore --archive -u "$MONGO_INITDB_ROOT_USERNAME" -p "$MONGO_INITDB_ROOT_PASSWORD" --authenticationDatabase admin' < <container>.archive
    ```

    A MongoDB without a password takes the line without `-u`, `-p` and `--authenticationDatabase`.

Redis and Valkey have no import command. They read a file from the data folder when they start, and the setting `appendonly` decides which one:

1. Ask the running container whether `appendonly` is on. The answer is `yes` or `no`. The second line is for a server with a password and asks you for it. For Valkey, write `valkey-cli` instead of `redis-cli`.

    ```sh
    docker exec <container> redis-cli config get appendonly
    docker exec -it <container> redis-cli --askpass config get appendonly
    ```

2. Stop the container and move everything in its data folder to another folder, except config and account files (`.conf`, `.acl`). If old data stays there, such as the folder `appendonlydir`, the server can load that instead of your dump.
3. Copy the `.rdb` file into the data folder. Name it `dump.rdb` if the answer was `no`, and `appendonly.aof` if it was `yes`. It is the same file either way. With `appendonly` on, the server looks only for that name and reads an `.rdb` file under it too.
4. Start the container.

On PostgreSQL, the message `role ... already exists` is harmless.

**Only one database of a dump:** add `--one-database <name>` for MySQL and MariaDB. For PostgreSQL, copy the part that starts with `\connect <name>` into a file, create the database and import with `-d <name>`.
