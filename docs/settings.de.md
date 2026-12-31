# Einstellungen

Die Einstellungen sind fünfzehn Kacheln. Änderungen speichern sich selbst. Das **(i)** neben einem Bedienelement erklärt es.

![Die Einstellungen mit geöffneter Kachel Allgemein.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Die Einstellungen mit geöffneter Kachel Allgemein.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

Zum Durchsuchen klickst du auf die Lupe neben **Einstellungen** in der Seitenleiste oder drückst `/`. Um die Reihenfolge zu ändern, halte eine Kachel gedrückt und ziehe sie an ihren Platz. **Aussehen > Reihenfolge der Einstellungsseiten** stellt die ursprüngliche wieder her.

| Kachel | Was du dort einstellst |
|---|---|
| **Allgemein** {#general} | Welche [Bereiche](backups.md#what-is-saved) an sind, und automatische [Datenbank-Dumps](database-dumps.md) |
| **Aussehen** {#look} | Sprache, Design, Farben, Beschriftungen, Animation |
| **Benachrichtigungen** {#notifications} | [Kanäle und Meldungen](notifications.md) |
| **Zeitplan** {#schedule} | [Pläne](schedules.md), Reihenfolge, [Container stoppen](stop-containers.md) |
| **Speicherorte** {#storage-locations} | [Orte](storage-locations.md), Zugangsdaten, [Kopien](offsite-copies.md) und ihr Tempo |
| **Wiederherstellung** {#restore} | [Ordner für Wiederherstellungen](restore.md#folders), Zugangsdaten für private Registries, [Recovery-Kit](recovery-kit.md) |
| **Prüfung** {#verify} | [Prüfungen und Test-Wiederherstellungen](delete-protection.md#dr-drills), [Anomalien](anomalies.md#settings) |
| **Snapshots** {#snapshots} | [Snapshot-Pläne](snapshots.md) |
| **Instanzen** {#instances} | [Seiten für mehrere Server](roles.md) |
| **Sicherheit** {#security} | [Passwort, Zwei-Faktor, Passkeys](login.md), [Verschlüsselung](encryption.md) |
| **Kopplung** {#pairing} | [Die zwölf Wörter](pairing.md), Relay, [andere Apps](group-apps.md) |
| **Anbindungen** {#integrations} | [MCP](mcp.md), [API-Tokens](api.md), [Home Assistant](home-assistant.md), [Widget](api.md#dashboard-widget), [Host-SSH](vm-backup-ssh-setup.md) |
| **Apps** {#apps} | [Android-App](android.md), ParleyPort, TollRoll |
| **System** {#system} | [Sicherungen der Einstellungen](settings-file.md), Leistung |
| **Info** {#info} | Version, Neuigkeiten, Handbuch, Fehlerbericht |

## Einen Bereich ausschalten {#sections}

Ein ausgeschalteter Bereich wird von keinem Plan gesichert, und seine Einträge zählen nicht. **Jetzt sichern** geht trotzdem.

## Prüfungen {#checks}

Unter **Prüfung > Sicherungen prüfen** zeigt jeder Bereich seine letzte Prüfung. **Mehr** hat zwei Aktionen:

- **Entsperren** brauchst du, wenn Läufe `repository is already locked` melden. Während einer Sicherung ist der Speicherort gesperrt, und nach einem Absturz kann die Sperre liegen bleiben. **Entsperren** entfernt sie. Eine Sperre, die gerade genutzt wird, bleibt.
- **Aufräumen** wendet die Aufbewahrungsregeln sofort an.

**Prüfung > Automatische Prüfungen** legt den Plan für Wiederherstellungsprüfungen, die Off-site-Probe-Wiederherstellung und den Test des Löschschutzes fest und hat den **Start-Test**, der einen Container als isolierte Kopie startet.

Eine neue Installation liest einmal pro Woche 5 % deiner lokalen Sicherungen. Bei einem Repository in der Cloud sieht die wöchentliche Prüfung nur nach, ob die Dateien noch vollständig da sind, und lädt keine Sicherungen herunter. Die Off-site-Probe-Wiederherstellung und der **Start-Test** sind aus, bis du sie einschaltest. Sobald die Off-site-Probe-Wiederherstellung an ist, liest die wöchentliche Prüfung ihre 5 % auch aus der Cloud.

Jede Prüfung, die Daten liest, nimmt sich den nächsten Teil eines Repositorys vor. Bei 5 % ist nach 20 Prüfungen alles einmal gelesen, danach geht es von vorn los. Schlägt eine Prüfung fehl oder findet sie Schäden, liest die nächste denselben Teil noch einmal, bis er in Ordnung ist. Eine Sicherung, die du zwischendurch machst, kann in einem schon gelesenen Teil landen. Sie ist dann in der nächsten Runde dran.

Den Anteil stellst du unter **Datenstichprobe** ein. So reihum geht es bei 1, 2, 4, 5, 10, 20, 25 und 50 %. Bei anderen Werten unter 100 % wählt jede Prüfung ihre Daten zufällig aus und kann manches lange auslassen. Findet eine Prüfung nichts, sind die gelesenen Daten in Ordnung. Über den Rest sagt sie nichts.

## Leistung {#performance}

Unter **System > Leistung**:

| Einstellung | Nimm sie, wenn |
|---|---|
| **CPU-Threads** | Sicherungen zu viel CPU brauchen. |
| **Cache-Größenlimit** | der Ordner von BombVault (`/config`, auf Unraid `appdata/bombvault`) zu groß wird. Dort liegt ein Zwischenspeicher, der Sicherungen schneller macht. |
| **Speicherlimit pro Sicherung** | Große Sicherungen mangels Speicher abgebrochen werden. |

## Aussehen {#appearance}

Der Server merkt sich das Aussehen für neue Browser. **OLED**, **Systemfarbe** und **Anmeldebildschirm** stellst du auf jedem Gerät einzeln ein. **Anmeldebildschirm** ist das Bild auf der Anmeldeseite: **Teilchen**, **Papierschnitt**, **Glasscherben** oder **Schlicht** (ohne Bild). Wünscht dein System weniger Bewegung, hält sich BombVault daran.
