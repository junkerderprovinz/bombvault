# Database dumps

BombVault dumps PostgreSQL, MySQL and MariaDB databases before it backs up their container. You get a clean export next to the files.

This works for the official images, PostGIS, TimescaleDB, pgvector, pgautoupgrade, Immich's database images, the linuxserver, yobasystems and jc21 MariaDB images and Oracle's mysql-server. The password comes from the container's own variables.

## Switch dumps on or off {#switch}

- **All databases:** **Settings > General > Automatic database dumps**.
- **One container:** the **Database** card on its **Settings** tab. A container that only looks like a database starts switched off.
- **By label:** `bombvault.dbdump=false` switches the dump off. `postgres`, `mysql` or `mariadb` as the value names the engine. The label wins over the card.

A failed dump does not fail the backup. It shows as a failed run of its own with the reason. See [A database dump failed](troubleshooting-backups.md#a-database-dump-failed).

## Import a dump {#import}

1. Open the database container under **Backups**.
2. On its **Backups** tab, find the dump under **Database dumps**.

    ![The Database dumps of a MariaDB container, each with buttons to download, save and import it.](assets/screenshots/restore/database-dumps-dark.png#only-dark)
    ![The Database dumps of a MariaDB container, each with buttons to download, save and import it.](assets/screenshots/restore/database-dumps-light.png#only-light)

3. Click **Import into a fresh database** and confirm.

BombVault stops the container, moves its data folder aside, lets the image create an empty database and loads the dump. The old data stays beside it as `<data folder>.bombvault-before-import-<timestamp>`. You can also download the dump or save it to a folder.

!!! warning "A full dump replaces the accounts"
    A MySQL or MariaDB dump made as root holds the `mysql` system database. Importing it replaces the server's accounts and the root password.

## Get a dump without BombVault {#without-bombvault}

You need restic and the [recovery kit](recovery-kit.md), which names `<repo>` and `<host>`.

1. Find and save the newest dump:

    ```sh
    restic -r <repo> snapshots --host <host> --host bombvault --tag dbdump:<container>
    restic -r <repo> dump --host <host> --host bombvault --tag dbdump:<container> latest /dbdump/<container>.sql > <container>.sql
    ```

2. Check the end of the file. A complete dump ends with `-- PostgreSQL database cluster dump complete` or `-- Dump completed`.
3. Start a database container once with an empty data folder. PostgreSQL needs the same version or a newer one, MySQL and MariaDB the same major version. The tag `dbversion:` on the snapshot names it.
4. Import with the line for your database:

    ```sh
    docker exec -i <container> sh -c 'exec psql -X -U "${POSTGRES_USER:-postgres}" -d postgres' < <container>.sql
    docker exec -i <container> sh -c 'exec mariadb -uroot -p"$MARIADB_ROOT_PASSWORD"' < <container>.sql
    docker exec -i <container> sh -c 'exec mysql -uroot -p"$MYSQL_ROOT_PASSWORD"' < <container>.sql
    ```

On PostgreSQL, the message `role ... already exists` is harmless.

**Only one database of a dump:** add `--one-database <name>` for MySQL and MariaDB. For PostgreSQL, copy the part that starts with `\connect <name>` into a file, create the database and import with `-d <name>`.
