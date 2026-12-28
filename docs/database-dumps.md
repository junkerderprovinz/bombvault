# Database dumps

BombVault dumps PostgreSQL, MySQL and MariaDB databases before it backs up their container. You get a clean export next to the files.

This works for the official images, PostGIS, TimescaleDB, pgvector, pgautoupgrade, Immich's database images, the linuxserver, yobasystems and jc21 MariaDB images and Oracle's mysql-server. The password comes from the container's own variables.

## Switch dumps on or off {#switch}

- **All databases:** **Settings > General > Automatic database dumps**.
- **One container:** the **Database** card on its **Settings** tab. A container that only looks like a database starts switched off.
- **By label:** a label is an extra entry on the container. On Unraid you add it when you edit the container, elsewhere under `labels:` in the compose file. `bombvault.dbdump=false` switches the dump off. `postgres`, `mysql` or `mariadb` as the value names the kind of database. The label wins over the card.

If a dump fails, the backup still goes on. The dump then shows in the history as a failed run of its own, with the reason. See [A database dump failed](troubleshooting-backups.md#a-database-dump-failed).

## Import a dump {#import}

1. Open the database container under **Backups**.
2. On its **Backups** tab, find the dump under **Database dumps**.

    ![The Database dumps of a MariaDB container, each with buttons to download, save and import it.](assets/screenshots/restore/database-dumps-dark.png#only-dark)
    ![The Database dumps of a MariaDB container, each with buttons to download, save and import it.](assets/screenshots/restore/database-dumps-light.png#only-light)

3. Click **Import into a fresh database** and confirm.

BombVault stops the container, moves the old data folder aside and loads the dump into a new, empty database. The old folder stays beside it. Its name then ends in `.bombvault-before-import-` with the date and time. You can also download the dump or save it to a folder.

!!! warning "A full dump replaces the accounts"
    If the root password is in the container's variables, a MySQL or MariaDB dump holds all user accounts too. After the import, the users and passwords from the time of the dump apply, including the root password.

## Get a dump without BombVault {#without-bombvault}

You need restic, the program behind the backups, and the [recovery kit](recovery-kit.md), which names `<repo>` and `<host>`.

1. Find and save the newest dump:

    ```sh
    restic -r <repo> snapshots --host <host> --host bombvault --tag dbdump:<container>
    restic -r <repo> dump --host <host> --host bombvault --tag dbdump:<container> latest /dbdump/<container>.sql > <container>.sql
    ```

2. Check the end of the file. A complete dump ends with `-- PostgreSQL database cluster dump complete` or `-- Dump completed`.
3. Create the database container again with an empty data folder and start it, so it sets up an empty database. PostgreSQL needs the same version or a newer one, MySQL and MariaDB the same major version. The list from step 1 shows the old version after `dbversion:`.
4. Import with the line for your database:

    ```sh
    docker exec -i <container> sh -c 'exec psql -X -U "${POSTGRES_USER:-postgres}" -d postgres' < <container>.sql
    docker exec -i <container> sh -c 'exec mariadb -uroot -p"$MARIADB_ROOT_PASSWORD"' < <container>.sql
    docker exec -i <container> sh -c 'exec mysql -uroot -p"$MYSQL_ROOT_PASSWORD"' < <container>.sql
    ```

On PostgreSQL, the message `role ... already exists` is harmless.

**Only one database of a dump:** add `--one-database <name>` for MySQL and MariaDB. For PostgreSQL, copy the part that starts with `\connect <name>` into a file, create the database and import with `-d <name>`.
