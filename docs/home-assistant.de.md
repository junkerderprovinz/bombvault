# Home Assistant

BombVault erscheint in Home Assistant als Gerät mit Sensoren und Knöpfen. Du brauchst die MQTT-Integration und einen Broker, etwa das Mosquitto-Add-on.

## Verbinden {#home-assistant}

1. Öffne in BombVault **Einstellungen > Anbindungen > Dienste** und schalte **Home Assistant** ein.
2. Gib Adresse und Port des Brokers sowie Benutzer und Passwort ein. Für Port 8883 schalte **TLS verwenden** ein.
3. Klicke auf **Speichern**. Die Zeile zeigt, wann die Verbindung steht.
4. Für Knöpfe, die Sicherungen starten, schalte **Knöpfe starten Sicherungen** ein.

!!! warning "Gib dem Broker ein Passwort"
    Wer auf ihn schreiben kann, kann die Knöpfe drücken.

## Was du bekommst {#entities}

| Entität | Was sie zeigt |
|---|---|
| Status | `ok`, `warning`, `overdue`, `failed` oder `off` |
| Laufender Auftrag | Was gerade läuft, oder `idle` |
| Offene Anomalien | Wie viele offen sind |
| Nächste geplante Sicherung | Wann sie startet |
| *Bereich* letzte Sicherung, letztes Ergebnis, freier Platz im Repository | Ein Satz je Bereich |
| *Bereich* sichern | Ein Knopf |

Für die Knöpfe gelten dieselben [Limits](mcp-tools.md#starting-backups) wie für die API.

## Beispiel: eine Karte und ein Alarm {#home-assistant-example}

Schau zuerst unter **Developer Tools > States** nach den Namen deiner Entitäten. Eine Karte:

```yaml
type: entities
title: Backups
entities:
  - sensor.bombvault_status
  - sensor.bombvault_running_job
  - sensor.bombvault_open_anomalies
  - sensor.bombvault_next_scheduled_backup
```

Eine Nachricht aufs Handy, wenn etwas nicht stimmt:

```yaml
alias: BombVault needs you
trigger:
  - platform: state
    entity_id: sensor.bombvault_status
    to:
      - failed
      - overdue
action:
  - service: notify.mobile_app_my_phone
    data:
      message: "BombVault status: {{ trigger.to_state.state }}. Open the overview."
```
