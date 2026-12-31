# Datenbank-Dumps

BombVault zieht von PostgreSQL-, MySQL-, MariaDB-, MongoDB-, Redis- und Valkey-Datenbanken einen Dump, bevor es ihren Container sichert. So hast du neben den Dateien einen sauberen Export.

Das klappt mit den offiziellen Images, dem Community-Server-Image von MongoDB, PostGIS, TimescaleDB, pgvector, pgautoupgrade, den Datenbank-Images von Immich, den MariaDB-Images von linuxserver, yobasystems und jc21 und mit mysql-server von Oracle. Das Passwort kommt aus den Variablen des Containers.

## Dumps ein- oder ausschalten {#switch}

- **Alle Datenbanken:** **Einstellungen > Allgemein > Automatische Datenbank-Dumps**.
- **Ein Container:** die Karte **Datenbank** in seinem Tab **Einstellungen**. Sieht ein Container nur wie eine Datenbank aus, ist der Dump erst einmal aus.
- **Per Label:** Ein Label ist ein Zusatz am Container. Du trägst es in Unraid beim Bearbeiten des Containers ein, sonst unter `labels:` in der Compose-Datei. `bombvault.dbdump=false` schaltet den Dump aus. Mit `postgres`, `mysql`, `mariadb`, `mongodb`, `redis` oder `valkey` als Wert nennst du die Art der Datenbank. Das Label hat Vorrang vor der Karte.

Geht ein Dump schief, läuft die Sicherung trotzdem weiter. Der Dump steht dann als eigener fehlgeschlagener Lauf mit dem Grund im Verlauf. Siehe [Ein Datenbank-Dump ist fehlgeschlagen](troubleshooting-backups.md#a-database-dump-failed).

Ob sich ein Dump wirklich laden lässt, zeigt dir ein [Start-Test](entry.md#verify-tab) des Containers. Er lädt den neuesten Dump in eine leere Datenbank und entfernt sie danach wieder.

## MongoDB, Redis und Valkey {#nosql}

| Datenbank | Datei | Was drin ist |
|---|---|---|
| MongoDB | `.archive` | alle Datenbanken und die Benutzerkonten, geschrieben von `mongodump` |
| Redis, Valkey | `.rdb` | alle Schlüssel aller Datenbanken, geschrieben vom Server selbst |

- **MongoDB** braucht `mongodump` im Container. Die offiziellen Images haben es. Fehlt es in deinem, schlägt der Dump mit „kein Dump-Werkzeug im Container gefunden“ fehl. Was während des Dumps geschrieben wird, kann darin fehlen oder nur teilweise enthalten sein.
- **Passwort:** Bei MongoDB nimmt BombVault `MONGO_INITDB_ROOT_USERNAME` und `MONGO_INITDB_ROOT_PASSWORD` oder deren `_FILE`-Varianten. Bei Redis und Valkey liest es `requirepass` aus dem Startbefehl des Containers oder seiner Konfigurationsdatei, sonst nimmt es `REDIS_PASSWORD` oder `VALKEY_PASSWORD`.
- **Replica Set:** Ein Replica Set mit nur einem Mitglied richtet BombVault beim Import wieder ein. In eines mit mehreren Mitgliedern importiert es nicht.
- **Append-only-Datei:** Ist `appendonly` an, lesen Redis und Valkey beim Start nur diese Datei. BombVault legt den Dump dann dort ab, damit der Server ihn auch wirklich lädt. Konfigurations- und Kontendateien (`.conf`, `.acl`) aus dem alten Datenordner ziehen mit um.

## Einen Dump importieren {#import}

1. Öffne den Datenbank-Container unter **Sicherungen**.
2. Suche in seinem Tab **Sicherungen** unter **Datenbank-Dumps** den Dump.

    ![Die Datenbank-Dumps eines MariaDB-Containers, jeder mit Knöpfen zum Herunterladen, Speichern und Einspielen.](assets/screenshots/restore/database-dumps-dark.png#only-dark)
    ![Die Datenbank-Dumps eines MariaDB-Containers, jeder mit Knöpfen zum Herunterladen, Speichern und Einspielen.](assets/screenshots/restore/database-dumps-light.png#only-light)

3. Klicke auf **In eine frische Datenbank importieren** und bestätige.

BombVault stoppt den Container, legt den alten Datenordner beiseite und spielt den Dump in eine neue, leere Datenbank ein. Der alte Ordner bleibt daneben liegen. An seinem Namen hängt dann `.bombvault-before-import-` mit Datum und Uhrzeit. Du kannst den Dump auch herunterladen oder in einen Ordner speichern.

!!! warning "Ein voller Dump ersetzt die Konten"
    Steht das Root-Passwort in den Variablen des Containers, sichert BombVault bei MySQL und MariaDB auch alle Benutzerkonten mit. Nach dem Import gelten die Benutzer und Passwörter aus der Zeit des Dumps, auch das Root-Passwort.

    Auch ein MongoDB-Dump bringt die Konten aus der Zeit des Dumps zurück. Konten, die es schon gibt, etwa das Root-Konto, behalten ihr aktuelles Passwort.

## Einen Dump ohne BombVault holen {#without-bombvault}

Du brauchst restic, das Programm hinter den Sicherungen, und das [Recovery-Kit](recovery-kit.md), das `<repo>` und `<host>` nennt.

1. Suche den neuesten Dump und speichere ihn:

    ```sh
    restic -r <repo> snapshots --host <host> --host bombvault --tag dbdump:<container>
    restic -r <repo> dump --host <host> --host bombvault --tag dbdump:<container> latest /dbdump/<container>.sql > <container>.sql
    ```

    Dumps von MongoDB enden auf `.archive`, die von Redis und Valkey auf `.rdb`. Ändere `.sql` dann an beiden Stellen.

2. Prüfe das Ende der Datei. Ein vollständiger `.sql`-Dump endet mit `-- PostgreSQL database cluster dump complete` oder `-- Dump completed`.
3. Lege den Datenbank-Container mit einem leeren Datenordner neu an und starte ihn, damit er eine leere Datenbank einrichtet. PostgreSQL braucht dieselbe oder eine neuere Version, MySQL und MariaDB dieselbe Hauptversion. Auch bei MongoDB, Redis und Valkey geht dieselbe oder eine neuere Version. Die alte Version steht in der Liste aus Schritt 1 hinter `dbversion:`.
4. Importiere mit der Zeile für deine Datenbank:

    ```sh
    docker exec -i <container> sh -c 'exec psql -X -U "${POSTGRES_USER:-postgres}" -d postgres' < <container>.sql
    docker exec -i <container> sh -c 'exec mariadb -uroot -p"$MARIADB_ROOT_PASSWORD"' < <container>.sql
    docker exec -i <container> sh -c 'exec mysql -uroot -p"$MYSQL_ROOT_PASSWORD"' < <container>.sql
    docker exec -i <container> sh -c 'exec mongorestore --archive -u "$MONGO_INITDB_ROOT_USERNAME" -p "$MONGO_INITDB_ROOT_PASSWORD" --authenticationDatabase admin' < <container>.archive
    ```

    Hat die MongoDB kein Passwort, lässt du `-u`, `-p` und `--authenticationDatabase` weg.

Für Redis und Valkey gibt es keinen Importbefehl. Sie lesen beim Start eine Datei aus dem Datenordner, und welche das ist, hängt von der Einstellung `appendonly` ab:

1. Frag den laufenden Container, ob `appendonly` an ist. Die Antwort ist `yes` oder `no`. Die zweite Zeile ist für einen Server mit Passwort und fragt dich danach. Bei Valkey schreibst du `valkey-cli` statt `redis-cli`.

    ```sh
    docker exec <container> redis-cli config get appendonly
    docker exec -it <container> redis-cli --askpass config get appendonly
    ```

2. Stoppe den Container und verschieb alles aus seinem Datenordner in einen anderen Ordner, außer Konfigurations- und Kontendateien (`.conf`, `.acl`). Bleiben alte Daten liegen, etwa der Ordner `appendonlydir`, lädt der Server vielleicht die statt deines Dumps.
3. Kopiere die `.rdb`-Datei in den Datenordner. Nenn sie `dump.rdb`, wenn die Antwort `no` war, und `appendonly.aof`, wenn sie `yes` war. Es ist beide Male dieselbe Datei. Ist `appendonly` an, sucht der Server nur nach diesem Namen und liest darunter auch eine `.rdb`-Datei.
4. Starte den Container.

Bei PostgreSQL ist die Meldung `role ... already exists` harmlos.

**Nur eine Datenbank aus einem Dump:** Hänge bei MySQL und MariaDB `--one-database <name>` an. Bei PostgreSQL kopierst du den Teil ab `\connect <name>` in eine Datei, legst die Datenbank an und importierst mit `-d <name>`.
