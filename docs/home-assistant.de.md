# Home Assistant

BombVault erscheint in Home Assistant als Gerät mit Sensoren und Knöpfen. Die Verbindung läuft über MQTT, einen Nachrichtendienst für Smart-Home-Geräte. Du brauchst in Home Assistant die MQTT-Integration und einen Broker. Das ist der Server, der die Nachrichten verteilt, etwa das Mosquitto-Add-on.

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
| *Bereich* letzte Sicherung, letztes Ergebnis, freier Platz im Repository | Diese drei gibt es für jeden Bereich, etwa Container oder VMs |
| *Bereich* sichern | Ein Knopf |

Über die Knöpfe startet ein Eintrag höchstens alle 15 Minuten und viermal in 24 Stunden.

## Beispiel: eine Karte und ein Alarm {#home-assistant-example}

Schau zuerst in Home Assistant unter **Settings > Tools > States** nach den Namen deiner Entitäten. In älteren Versionen heißt das **Developer Tools > States**. Für eine Karte bearbeite dein Dashboard, klicke auf **Add card**, wähle **Manual** und füge das ein:

```yaml
type: entities
title: Backups
entities:
  - sensor.bombvault_status
  - sensor.bombvault_running_job
  - sensor.bombvault_open_anomalies
  - sensor.bombvault_next_scheduled_backup
```

Für eine Nachricht aufs Handy öffne **Settings > Automations & scenes** und klicke auf **Create automation > Create new automation**. Wähle im Menü oben rechts **Edit in YAML** und füge das ein:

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

Ersetze `mobile_app_my_phone` durch den Namen deines Handys. Du findest ihn unter **Developer tools > Actions**, wenn du dort `notify.mobile_app` eintippst.
