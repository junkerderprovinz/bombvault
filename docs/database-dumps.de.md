# Datenbank-Dumps

BombVault zieht von PostgreSQL-, MySQL- und MariaDB-Datenbanken einen Dump, bevor es ihren Container sichert. So hast du neben den Dateien einen sauberen Export.

Das klappt mit den offiziellen Images, PostGIS, TimescaleDB, pgvector, pgautoupgrade, den Datenbank-Images von Immich, den MariaDB-Images von linuxserver, yobasystems und jc21 und mit mysql-server von Oracle. Das Passwort kommt aus den Variablen des Containers.

## Dumps ein- oder ausschalten {#switch}

- **Alle Datenbanken:** **Einstellungen > Allgemein > Automatische Datenbank-Dumps**.
- **Ein Container:** die Karte **Datenbank** in seinem Tab **Einstellungen**. Sieht ein Container nur wie eine Datenbank aus, ist der Dump erst einmal aus.
- **Per Label:** `bombvault.dbdump=false` schaltet den Dump aus. Mit `postgres`, `mysql` oder `mariadb` als Wert nennst du die Datenbank-Engine. Das Label hat Vorrang vor der Karte.

Geht ein Dump schief, gilt die Sicherung trotzdem nicht als fehlgeschlagen. Er erscheint als eigener fehlgeschlagener Lauf mit dem Grund. Siehe [Ein Datenbank-Dump ist fehlgeschlagen](troubleshooting-backups.md#a-database-dump-failed).

## Einen Dump importieren {#import}

1. Öffne den Datenbank-Container unter **Sicherungen**.
2. Suche in seinem Tab **Sicherungen** unter **Datenbank-Dumps** den Dump.

    ![Die Datenbank-Dumps eines MariaDB-Containers, jeder mit Knöpfen zum Herunterladen, Speichern und Einspielen.](assets/screenshots/restore/database-dumps-dark.png#only-dark)
    ![Die Datenbank-Dumps eines MariaDB-Containers, jeder mit Knöpfen zum Herunterladen, Speichern und Einspielen.](assets/screenshots/restore/database-dumps-light.png#only-light)

3. Klicke auf **In eine frische Datenbank importieren** und bestätige.

BombVault stoppt den Container, legt seinen Datenordner beiseite, lässt das Image eine leere Datenbank anlegen und spielt den Dump ein. Die alten Daten bleiben daneben als `<data folder>.bombvault-before-import-<timestamp>` liegen. Du kannst den Dump auch herunterladen oder in einen Ordner speichern.

!!! warning "Ein voller Dump ersetzt die Konten"
    Ein als root erstellter Dump von MySQL oder MariaDB enthält die Systemdatenbank `mysql`. Beim Import ersetzt er die Konten des Servers und das Root-Passwort.

## Einen Dump ohne BombVault holen {#without-bombvault}

Du brauchst restic und das [Recovery-Kit](recovery-kit.md), das `<repo>` und `<host>` nennt.

1. Suche den neuesten Dump und speichere ihn:

    ```sh
    restic -r <repo> snapshots --host <host> --host bombvault --tag dbdump:<container>
    restic -r <repo> dump --host <host> --host bombvault --tag dbdump:<container> latest /dbdump/<container>.sql > <container>.sql
    ```

2. Prüfe das Ende der Datei. Ein vollständiger Dump endet mit `-- PostgreSQL database cluster dump complete` oder `-- Dump completed`.
3. Starte einmal einen Datenbank-Container mit leerem Datenordner. PostgreSQL braucht dieselbe oder eine neuere Version, MySQL und MariaDB dieselbe Hauptversion. Das Tag `dbversion:` an der Sicherung nennt sie.
4. Importiere mit der Zeile für deine Datenbank:

    ```sh
    docker exec -i <container> sh -c 'exec psql -X -U "${POSTGRES_USER:-postgres}" -d postgres' < <container>.sql
    docker exec -i <container> sh -c 'exec mariadb -uroot -p"$MARIADB_ROOT_PASSWORD"' < <container>.sql
    docker exec -i <container> sh -c 'exec mysql -uroot -p"$MYSQL_ROOT_PASSWORD"' < <container>.sql
    ```

Bei PostgreSQL ist die Meldung `role ... already exists` harmlos.

**Nur eine Datenbank aus einem Dump:** Hänge bei MySQL und MariaDB `--one-database <name>` an. Bei PostgreSQL kopierst du den Teil ab `\connect <name>` in eine Datei, legst die Datenbank an und importierst mit `-d <name>`.
