# BombVault installieren

## Was du brauchst {#requirements}

| Voraussetzung | Einzelheiten |
|---|---|
| **Unraid 6.12 oder neuer** | Oder ein anderer Docker-Host, siehe [Generischer Docker-Host](install-docker.md) und [TrueNAS SCALE](install-truenas.md). |
| **Platz für die Sicherungen** | Ein Ordner auf dem Array oder einem Pool, eine Freigabe oder ein Cloud-Dienst. |
| **VMs oder ZFS-Datasets** (optional) | Eine SSH-Verbindung zum Host, siehe [VM-Sicherungen](vm-backup-ssh-setup.md). |
| **Handy** (optional) | Android 10 oder neuer, siehe [Android-App](android.md). |

## Auf Unraid installieren {#install-on-unraid}

1. Öffne den Tab **Apps** und suche nach **BombVault**.
2. Klicke auf **Install** und dann auf **Apply**. Ausfüllen musst du nichts.
3. Öffne `https://<your-unraid-ip>:3443` und bestätige die Zertifikatswarnung. BombVault stellt sein eigenes Zertifikat aus.
4. Weiter geht es mit deiner [ersten Sicherung](first-backup.md).

Alle nötigen Zugriffe sind im Template, also der fertigen Vorlage für Unraid, schon eingetragen: auf Docker, den Flash-Stick und deine Daten unter `/mnt`.

??? tip "Ohne Community Applications"
    Geh zu **Docker > Add Container > Template repositories**, füge `https://github.com/junkerderprovinz/unraid-apps` hinzu und wähle dann **BombVault** aus den Templates.

## Generischer Docker-Host {#generic-docker-host}

Ein schlichter Docker-Host, ZimaOS, CasaOS, MOS, Synology und Proxmox stehen unter [Mit Docker installieren](install-docker.md).

## TrueNAS SCALE {#truenas}

Wie du BombVault aus dem App-Katalog oder von Hand installierst, steht unter [Auf TrueNAS SCALE installieren](install-truenas.md).

## Dein Schlüssel {#the-one-required-setting}

Beim ersten Start erzeugt BombVault ein 32 Byte langes Geheimnis, den `APP_KEY`, und legt es in `/config/app.key` ab. Daraus wird das Passwort deiner Sicherungen abgeleitet. Lösche den Ordner also nicht. Auf Unraid liegt `/config` unter `/mnt/user/appdata/bombvault`, sonst dort, wo du es beim Installieren eingebunden hast.

Hast du schon einen Schlüssel, etwa von einem früheren BombVault? Trage ihn vor dem ersten Start beim Container als Umgebungsvariable `APP_KEY` ein. BombVault legt ihn in der Datei ab, danach kannst du die Variable entfernen. Stehen in Variable und Datei verschiedene Schlüssel, startet BombVault nicht und ändert nichts.

!!! danger "Verliere den Schlüssel nicht"
    Um verschlüsselte Sicherungen zu öffnen, reicht eines davon: der Schlüssel, das Recovery-Kit oder dein Anmeldepasswort. Fehlen alle drei, sind die Sicherungen verloren. Setze ein Anmeldepasswort und [lade das Recovery-Kit herunter](recovery-kit.md), sobald die erste Sicherung fertig ist.

## Aktualisieren {#update}

Aktualisiere, wenn weder eine Sicherung noch eine Wiederherstellung läuft. Einstellungen und Sicherungen bleiben, wie sie sind.

- **Unraid:** Klicke im Tab **Docker** auf **Check for Updates** und dann neben BombVault auf **apply update**.
- **Docker Compose:** Führe im Ordner mit deiner Compose-Datei `docker compose pull` und dann `docker compose up -d` aus.
- **TrueNAS SCALE, ZimaOS, CasaOS, MOS:** Aktualisiere die App auf der App-Seite des Hosts.

**Einstellungen > Info** sagt dir, wenn es eine neuere Version gibt. **Neuigkeiten** zeigt, was drin ist.

## So findest du dich zurecht {#navigation}

![Die Einstellungen als Kacheln, daneben die Karten der gewählten Kachel.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Die Einstellungen als Kacheln, daneben die Karten der gewählten Kachel.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

| Seite | Was du dort machst |
|---|---|
| [Übersicht](overview.md) | Sehen, ob alles gesichert ist und was dich braucht. |
| [Anomalien](anomalies.md) | Sicherungen prüfen, die seltsam aussehen. |
| [Sicherungen](backups.md) | Alle Einträge sehen, eine Sicherung starten, Einstellungen ändern. |
| [Wiederherstellung](restore.md) | Etwas zurückholen. |
| [Speicherorte](storage-locations.md) | Festlegen, wohin die Sicherungen gehen. |
| [Instanzen](roles.md) | Gekoppelte Server betreuen. Erscheint, sobald du unter **Einstellungen > Instanzen** in der Karte **Mehrere Server** einen Schalter einschaltest. Von dort lässt sie sich auch direkt öffnen. |
| [Snapshots](snapshots.md) | ZFS-, btrfs- und VM-Snapshots ansehen. Erscheint, solange VMs oder ZFS-Datasets eingeschaltet sind. |
| [Einstellungen](settings.md) | Alles andere, in fünfzehn Kacheln. |

- Änderungen speichern sich selbst. Auf den Seiten gibt es keinen Speichern-Knopf.
- Das **(i)** neben einem Bedienelement erklärt es.
- Mit `/` durchsuchst du die Einstellungen. Strg+K (Cmd+K auf dem Mac) durchsucht Seiten, Einstellungen und Einträge.
- Auf dem Handy liegen die vier Hauptseiten in der Leiste unten, und das Zahnrad öffnet die Einstellungen.

![Die Einstellungen auf dem Handy, mit der Leiste unten.](assets/screenshots/getting-started/phone-more-dark.png#only-dark)
![Die Einstellungen auf dem Handy, mit der Leiste unten.](assets/screenshots/getting-started/phone-more-light.png#only-light)
