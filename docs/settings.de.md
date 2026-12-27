# Einstellungen

Die Einstellungen sind fünfzehn Kacheln. Änderungen speichern sich selbst. Das **(i)** neben einem Bedienelement erklärt es.

![Die Einstellungen mit geöffneter Kachel Allgemein.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Die Einstellungen mit geöffneter Kachel Allgemein.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

Mit `/` durchsuchst du sie. Die Reihenfolge änderst du unter **Aussehen > Reihenfolge der Einstellungsseiten**: Halte einen Reiter gedrückt und ziehe ihn.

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

- **Entsperren** entfernt eine zurückgebliebene Sperre. Eine genutzte Sperre bleibt.
- **Aufräumen** wendet die Aufbewahrungsregeln sofort an.

**Prüfung > Automatische Prüfungen** legt den Plan für Wiederherstellungsprüfungen, die Off-site-Probe-Wiederherstellung und den Test des Löschschutzes fest und hat den **Start-Test**, der einen Container als isolierte Kopie startet.

## Leistung {#performance}

Unter **System > Leistung**:

| Einstellung | Nimm sie, wenn |
|---|---|
| **CPU-Threads** | Sicherungen zu viel CPU brauchen. |
| **Cache-Größenlimit** | `/config` zu groß wird. |
| **Speicherlimit pro Sicherung** | Große Sicherungen mangels Speicher abgebrochen werden. |

## Aussehen {#appearance}

Der Server merkt sich das Aussehen für neue Browser. **OLED** und **Systemfarbe** bleiben auf jedem Gerät. Wünscht dein System weniger Bewegung, hält sich BombVault daran.
