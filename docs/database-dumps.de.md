# Datenbank-Dumps

Ein Dump ist der Export einer ganzen Datenbank in eine Datei. BombVault zieht ihn von PostgreSQL-, MySQL-, MariaDB-, MongoDB-, Redis- und Valkey-Datenbanken, bevor es ihren Container sichert. So hast du neben den Dateien eine saubere Kopie.

Das klappt mit den offiziellen Images, dem Community-Server-Image von MongoDB, PostGIS, TimescaleDB, pgvector, pgautoupgrade, den Datenbank-Images von Immich, den MariaDB-Images von linuxserver, yobasystems und jc21 und mit mysql-server von Oracle. Das Passwort kommt aus den Variablen des Containers.

Von allen anderen Datenbanken, etwa SQLite oder InfluxDB, gibt es keinen Dump, auch nicht von den Images von Bitnami. Ihre Dateien sind in der normalen Sicherung des Containers, der dafür [gestoppt](stop-containers.md) wird. [SQLite-Dateien](anomalies.md#sqlite) prüft BombVault außerdem auf Schäden.

## Dumps ein- oder ausschalten {#switch}

- **Alle Datenbanken:** **Einstellungen > Allgemein > Automatische Datenbank-Dumps**.
- **Ein Container:** die Karte **Datenbank** in seinem Tab **Einstellungen**. Kennt BombVault ein Image nicht, es sieht aber nach einer dieser Datenbanken aus, ist der Dump erst einmal aus. Hier schaltest du ihn ein.
- **Per Label:** Ein Label ist ein Zusatz am Container. Du trägst es in Unraid beim Bearbeiten des Containers ein, sonst unter `labels:` in der Compose-Datei. `bombvault.dbdump=false` schaltet den Dump aus. `bombvault.dbdump=postgres` schaltet ihn ein und nennt die Art der Datenbank. Statt `postgres` geht auch `mysql`, `mariadb`, `mongodb`, `redis` oder `valkey`. Das Label hat Vorrang vor der Karte.

Geht ein Dump schief, läuft die Sicherung trotzdem weiter. Der Dump steht dann als eigener fehlgeschlagener Lauf mit dem Grund im Verlauf. Siehe [Ein Datenbank-Dump ist fehlgeschlagen](troubleshooting-backups.md#a-database-dump-failed).

Ob sich ein Dump wirklich laden lässt, zeigt dir ein [Start-Test](entry.md#verify-tab) des Containers. Er lädt den neuesten Dump in eine leere Datenbank und entfernt sie danach wieder.

## MongoDB, Redis und Valkey {#nosql}

| Datenbank | Datei | Was drin ist |
|---|---|---|
| MongoDB | `.archive` | alle Datenbanken und die Benutzerkonten, geschrieben von `mongodump` |
| Redis, Valkey | `.rdb` | alle Schlüssel aller Datenbanken, geschrieben vom Server selbst |

- **MongoDB** braucht `mongodump` im Container. Die offiziellen Images haben es. Fehlt es in deinem, schlägt der Dump mit „kein Dump-Werkzeug im Container gefunden“ fehl. Was während des Dumps geschrieben wird, kann darin fehlen oder nur teilweise enthalten sein.
- **MongoDB mit Passwort:** BombVault meldet sich mit den Variablen `MONGO_INITDB_ROOT_USERNAME` und `MONGO_INITDB_ROOT_PASSWORD` des MongoDB-Containers an. Fehlen sie oder stimmen sie nicht, schlägt der Dump fehl. Trag dort das Root-Konto ein, das die Datenbank schon hat. Deine Konten bleiben, wie sie sind.
    - **Unraid:** Klick im Tab **Docker** auf den Container und dann auf **Edit**. Klick auf **Add another Path, Port, Variable, Label or Device**, wähl **Variable** und trag den Namen als **Key** und die Anmeldung als **Value** ein. Mach das für beide und klick dann auf **Apply**.
    - **Compose:** Trag beide in der Compose-Datei unter `environment:` ein und führ `docker compose up -d` aus.
    - **Passwort in einer Datei:** Häng `_FILE` an den Namen der Variablen und trag den Pfad der Datei im Container ein.
- **Redis oder Valkey mit Passwort:** BombVault liest `requirepass` aus dem Startbefehl des Containers oder seiner Konfigurationsdatei, sonst nimmt es `REDIS_PASSWORD` oder `VALKEY_PASSWORD`.
- **Replica Set:** Ein Replica Set mit nur einem Mitglied richtet BombVault beim Import wieder ein. In eines mit mehreren Mitgliedern importiert es nicht.
- **Append-only-Datei:** Ist `appendonly` an, lesen Redis und Valkey beim Start nur diese Datei. BombVault legt den Dump dann dort ab, damit der Server ihn auch wirklich lädt. Konfigurations- und Kontendateien (`.conf`, `.acl`) aus dem alten Datenordner ziehen mit um.

## Einen Dump importieren {#import}

1. Öffne den Datenbank-Container unter **Sicherungen**.
2. Suche in seinem Tab **Sicherungen** unter **Datenbank-Dumps** den Dump.

    ![Die Datenbank-Dumps eines MariaDB-Containers, jeder mit Knöpfen zum Herunterladen, Speichern und Importieren.](assets/screenshots/restore/database-dumps-dark.png#only-dark)
    ![Die Datenbank-Dumps eines MariaDB-Containers, jeder mit Knöpfen zum Herunterladen, Speichern und Importieren.](assets/screenshots/restore/database-dumps-light.png#only-light)

3. Klicke auf **In eine frische Datenbank importieren** und bestätige.

BombVault stoppt den Container, legt den alten Datenordner beiseite und spielt den Dump in eine neue, leere Datenbank ein. Der alte Ordner bleibt daneben liegen. An seinem Namen hängt dann `.bombvault-before-import-` mit Datum und Uhrzeit. Du kannst den Dump auch herunterladen oder in einen Ordner speichern.

!!! warning "Ein voller Dump ersetzt die Konten"
    Steht das Root-Passwort in den Variablen des Containers, sichert BombVault bei MySQL und MariaDB auch alle Benutzerkonten mit. Nach dem Import gelten die Benutzer und Passwörter aus der Zeit des Dumps, auch das Root-Passwort.

    Auch ein MongoDB-Dump bringt die Konten aus der Zeit des Dumps zurück. Konten, die es schon gibt, etwa das Root-Konto, behalten ihr aktuelles Passwort.

## Einen Dump ohne BombVault holen {#without-bombvault}

Du brauchst restic, das Programm hinter den Sicherungen, und das [Recovery-Kit](recovery-kit.md), in dem `<repo>`, `<host>` und das Passwort stehen, nach dem restic fragt. `--host bombvault` lässt du so stehen, denn unter diesem Namen liegen ältere Sicherungen.

1. Suche den neuesten Dump und speichere ihn:

    ```sh
    restic -r <repo> snapshots --host <host> --host bombvault --tag dbdump:<container>
    restic -r <repo> dump --host <host> --host bombvault --tag dbdump:<container> latest /dbdump/<container>.sql > <container>.sql
    ```

    Dumps von MongoDB enden auf `.archive`, die von Redis und Valkey auf `.rdb`. Ändere `.sql` dann an beiden Stellen.

2. Prüfe bei einem `.sql`-Dump das Ende der Datei. Ein vollständiger endet mit `-- PostgreSQL database cluster dump complete` oder `-- Dump completed`.
3. Lege den Datenbank-Container mit einem leeren Datenordner neu an und starte ihn, damit er eine leere Datenbank einrichtet. PostgreSQL braucht dieselbe oder eine neuere Version, MySQL und MariaDB dieselbe Hauptversion. Auch MongoDB, Redis und Valkey brauchen dieselbe oder eine neuere Version. Die alte Version steht in der Liste aus Schritt 1 hinter `dbversion:`.
4. Importiere mit der Zeile für deine Datenbank. Bei Redis und Valkey geht es stattdessen weiter unten weiter.

    ```sh
    # PostgreSQL
    docker exec -i <container> sh -c 'exec psql -X -U "${POSTGRES_USER:-postgres}" -d postgres' < <container>.sql
    # MariaDB
    docker exec -i <container> sh -c 'exec mariadb -uroot -p"$MARIADB_ROOT_PASSWORD"' < <container>.sql
    # MySQL und MariaDB vor Version 11
    docker exec -i <container> sh -c 'exec mysql -uroot -p"$MYSQL_ROOT_PASSWORD"' < <container>.sql
    # MongoDB
    docker exec -i <container> sh -c 'exec mongorestore --archive -u "$MONGO_INITDB_ROOT_USERNAME" -p "$MONGO_INITDB_ROOT_PASSWORD" --authenticationDatabase admin' < <container>.archive
    ```

    Hat die MongoDB kein Passwort, lässt du `-u`, `-p` und `--authenticationDatabase` weg.

Für **Redis und Valkey** gibt es keinen Importbefehl. Sie lesen beim Start eine Datei aus dem Datenordner, und welche das ist, hängt von der Einstellung `appendonly` ab. Nach Schritt 3 oben geht es so weiter:

1. Frag den neuen Container, ob `appendonly` an ist. Die Antwort ist `yes` oder `no`. Die zweite Zeile ist für einen Server mit Passwort und fragt nach dem, das dieser Container benutzt. Bei Valkey schreibst du `valkey-cli` statt `redis-cli`.

    ```sh
    docker exec <container> redis-cli config get appendonly
    docker exec -it <container> redis-cli --askpass config get appendonly
    ```

2. Stoppe den Container. Sein Datenordner ist der Ordner auf deinem Server, der im Container `/data` heißt. Verschieb alles daraus in einen anderen Ordner, außer Konfigurations- und Kontendateien (`.conf`, `.acl`). Bleiben alte Daten liegen, etwa der Ordner `appendonlydir`, lädt der Server vielleicht die statt deines Dumps.
3. Kopiere die `.rdb`-Datei in den Datenordner. Nenn sie `dump.rdb`, wenn die Antwort `no` war, und `appendonly.aof`, wenn sie `yes` war. Es ist beide Male dieselbe Datei.
4. Starte den Container.

Bei PostgreSQL ist die Meldung `role ... already exists` harmlos.

**Nur eine Datenbank aus einem Dump:** Setz bei MySQL und MariaDB ` --one-database <name>` hinter das Passwort, noch vor das letzte `'`. Bei PostgreSQL kopierst du den Teil von `\connect <name>` bis zum nächsten `\connect` in eine Datei, legst die Datenbank an und importierst diese Datei mit `-d <name>` statt `-d postgres`.
