# Ordner und Ausschlussmuster

## Die Ordner eines Containers wählen {#folders}

1. Öffne den Container unter **Sicherungen** und dann seinen Tab **Einstellungen**.
2. Hake unter **Sicherungsordner** an, was gesichert werden soll. Die Karte zählt die Pfade und listet auf, was außen vor bleibt.
3. **Cache-Ordner überspringen (CACHEDIR.TAG)** lässt Ordner aus, die Programme als Cache markiert haben.

## Dateien und Ordner ausschließen {#excludes}

Schreib unter **Ausschlussmuster** ein Muster pro Zeile. Die Vorschau zeigt, worauf jede Zeile passt.

Bei einem Container zählt der Pfad, den der Container selbst sieht. Du findest ihn in der Karte **Sicherungsordner**: In `/config ← /mnt/user/appdata/plex` ist es der linke Teil, `/config`.

![Die Karte Ausschlussmuster eines Plex-Containers. Unter dem Feld steht, was jede Zeile auslässt.](assets/screenshots/backups/excludes-dark.png#only-dark)
![Die Karte Ausschlussmuster eines Plex-Containers. Unter dem Feld steht, was jede Zeile auslässt.](assets/screenshots/backups/excludes-light.png#only-light)

| Muster | Lässt aus |
|---|---|
| `/config/cache` | Diesen Ordner eines Containers |
| `/mnt/user/data/cache` | Diesen Ordner eines Ordner-Sets, mit dem Pfad auf dem Server |
| `.git` | Alles mit diesem Namen, egal wie tief. |

Eine Zeile, die die Sicherung leeren würde, etwa `/` oder `*`, wird ignoriert. Um einen ganzen gemappten Ordner auszulassen, entferne unter **Sicherungsordner** seinen Haken.

**Vorschläge.** Für bekannte Apps wie Plex, Jellyfin, Sonarr, Radarr, Immich und Nextcloud bietet die Karte Ordner an, die die App von selbst wieder füllt, etwa Caches und Vorschaubilder. Ausgeschlossen wird erst, wenn du auf **Auswahl ausschließen** klickst.

!!! warning "Apps mit ihrer Datenbank in einem zweiten Container"
    Immich zum Beispiel speichert Alben, Gesichter und Datumsangaben in PostgreSQL. Eine Sicherung nur des Immich-Containers bringt die Bilder ohne all das zurück. Sichere den Datenbank-Container mit.

## Systemmüll in Ordner-Sets {#system-junk}

Ein neues Ordner-Set lässt `.DS_Store`, `Thumbs.db`, `desktop.ini`, `@eaDir`, `.Recycle.Bin`, `.Trash-*` und `*.tmp` aus. Du kannst jede Zeile abschalten, bevor du das Set anlegst. Bei einem älteren Set nimmst du **Systemmüll ausschließen** in seinem Bearbeiten-Fenster.

## Große Dateien überspringen {#large-files}

**Dateien überspringen, die größer sind als** hält jede Datei über dieser Größe aus einem Ordner-Set heraus. Ein leeres Feld heißt: keine Grenze.
