# Konfiguration

Die meisten Einstellungen findest du in der App. Diese Seite listet, was du am Container setzt.

## Umgebungsvariablen {#environment-variables}

Keine ist Pflicht. So setzt du eine:

- **Unraid:** Klicke im Tab **Docker** auf BombVault und dann auf **Edit**. Fehlt die Variable dort, lege sie mit **Add another Path, Port, Variable, Label or Device** an.
- **Docker Compose:** Trage sie in der Compose-Datei unter `environment` ein.
- **TrueNAS:** Bearbeite die App.

Diese brauchst du vielleicht:

| Variable | Standard | Was sie tut |
|---|---|---|
| `TZ` | UTC | Zeitzone für alle Pläne, etwa `Europe/Berlin`. Unraid setzt sie für dich. |
| `PLATFORM` | erkannt | `unraid`, `truenas` oder `generic`. Außerhalb von Unraid setzt du sie. |
| `HOST_SOURCE_ROOT` | `/mnt` | Der Ordner deines Servers mit deinen Daten. BombVault sieht ihn als **Host Data**. |
| `HOST_MOUNT_ROOT` | `/host/user` | Wo Host Data im Container liegt. Auf TrueNAS derselbe Pfad wie auf dem Server. |
| `APP_KEY` | beim ersten Start erzeugt | Ein vorhandener Schlüssel mit 64 Zeichen. Siehe [Dein Schlüssel](getting-started.md#the-one-required-setting). |
| `HTTPS_PORT` | `3443` | Port der Weboberfläche. |
| `HTTP_ONLY` | aus | `true` liefert einfaches HTTP auf `PORT` (`3000`). Nur hinter einem Proxy mit TLS. |
| `TRUSTED_PROXY` | keiner | Adresse deines Reverse Proxys, etwa `192.168.20.11` oder `10.0.0.0/8`. Siehe [Hinter einem Reverse Proxy](#network). |

### VMs und ZFS {#variables-ssh}

| Variable | Standard | Was sie tut |
|---|---|---|
| `LIBVIRT_HOST` | `host.docker.internal` | Der Server, erreicht über SSH. |
| `LIBVIRT_SSH_PORT` | `22` | Sein SSH-Port. |
| `LIBVIRT_SSH_USER` | `root` | Der SSH-Benutzer. |
| `LIBVIRT_URI` | keine | Die volle Adresse, nötig für [VMs auf TrueNAS](vm-truenas.md). Sie füllt die drei oben, wenn sie leer sind. |

### Container-Daten finden {#variables-data}

| Variable | Standard | Was sie tut |
|---|---|---|
| `DATA_ROOT_SEGMENTS` | `appdata` | Ordnernamen, die Daten kennzeichnen, etwa `appdata,config`. |
| `BOMBVAULT_SELF_CONTAINER` | erkannt | Der Name des eigenen Containers, damit BombVault sich nie selbst stoppt. |

### Zeitlimits {#variables-limits}

| Variable | Standard | Was sie tut |
|---|---|---|
| `BACKUP_MAX_HOURS` | `48` | Bricht Sicherung oder Aufräumen nach dieser Zeit ab, mit `context deadline exceeded`. `0` heißt nie. |
| `BACKUP_STALL_HOURS` | `2` | Bricht eine Sicherung ab, die nicht vorankommt. `0` heißt nie. |
| `DB_DUMP_MAX_HOURS` | `6` | Bricht einen Datenbank-Dump ab, 1 bis 48. Die Sicherung des Containers läuft weiter. |

### Selten gebraucht {#variables-rare}

| Variable | Standard | Was sie tut |
|---|---|---|
| `BIND_HOST` | `0.0.0.0` | Adresse, auf der die Oberfläche lauscht. Im Container lass sie in Ruhe. |
| `DATA_DIR` | `/config` | Ordner für die Daten von BombVault. |
| `FLASH_DIR`, `FLASH_TEMPLATES_DIR` | aus der Vorlage | Wo der Flash-Stick eingebunden ist. |
| `MODE` | `full` | `node` für einen Knoten aus einer Compose-Datei. |
| `NODE_HOME`, `NODE_NAME` | keine | Zuhause und Name eines solchen Knotens. |

## Mounts {#mounts}

| Pfad im Container | Was es ist |
|---|---|
| `/config` | Einstellungen und Schlüssel von BombVault |
| `/host/user` | Host Data: alles, was du sicherst, und lokale Sicherungen. Zugriffsmodus **Read/Write - Slave**. |
| `/host/boot` | Der Flash-Stick, auf Unraid |
| `/var/run/docker.sock` | Docker |

Lokale Sicherungen landen auf dem Host unter `/mnt/user/bombvault`. Die Karte **Host-Integration** auf der Übersicht prüft alle Mounts.

## Wie BombVault Container-Daten findet {#backup-source-detection}

Diese nimmt es von selbst:

- Ordner, in deren Pfad ein Teil `appdata` heißt, egal ob groß oder klein geschrieben
- Docker-Volumes
- den Projektordner eines Compose-Stacks

Die Auswahl änderst du auf der Seite des Containers unter [Sicherungsordner](excludes.md#folders) oder mit einem Label, einem [Zusatz am Container](database-dumps.md#switch):

| Label | Was es tut |
|---|---|
| `bombvault.data=true` | Sichert alle Ordner des Containers. |
| `bombvault.dbdump=false` | Macht keinen Datenbank-Dump. |
| `bombvault.dbdump=postgres` | Dumpt diese Datenbank. Auch `mysql` und `mariadb`. |

Ein Docker-Volume außerhalb von Host Data wird über einen kurzlebigen Hilfscontainer gelesen. Der gesicherte Container steht dann während seiner ganzen Sicherung. BombVault braucht dafür das Docker-Recht `SYS_CHROOT`. Docker gibt es von selbst, nur ein eigenes YAML auf TrueNAS nennt es [unter `cap_add`](install-truenas.md). Fehlt es, bleibt das Volume außen vor, und der Lauf nennt es.

## Hinter einem Reverse Proxy {#network}

Am Container von BombVault setzt du `TRUSTED_PROXY`. Sonst reichen zehn falsche Passwörter von einer Person, und alle sind bis zu 15 Minuten ausgesperrt.

Im Reverse Proxy selbst, nur bei Bedarf:

- **Ein KI-Assistent greift über den Proxy zu:** Der Proxy muss bei `/mcp` die Kopfzeilen `Authorization` und `X-API-Key` weitergeben und Antworten sofort durchreichen, also nicht puffern. Siehe [Zertifikate](mcp-clients.md#tls).
- **Diese Instanz ist das [Relay](pairing.md#relay) für deine anderen Server:** Schalte WebSockets ein, also Verbindungen, die offen bleiben.

## Sicherheit {#security-model}

Siehe [Sicherheit](security.md).

### Anmeldung {#login}

Passwort, Zwei-Faktor, Passkeys und ein vergessenes Passwort stehen unter [Anmeldung](login.md).
