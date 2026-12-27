# Home Assistant

BombVault shows up in Home Assistant as a device with sensors and buttons. You need the MQTT integration and a broker, such as the Mosquitto add-on.

## Connect it {#home-assistant}

1. In BombVault, open **Settings > Integrations > Services** and switch on **Home Assistant**.
2. Enter the broker's address and port, and its user and password. For port 8883, switch on **Use TLS**.
3. Click **Save**. The row shows when it is connected.
4. For buttons that start backups, switch on **Buttons start backups**.

!!! warning "Give the broker a password"
    Anyone who can write to it can press the buttons.

## What you get {#entities}

| Entity | What it shows |
|---|---|
| Status | `ok`, `warning`, `overdue`, `failed` or `off` |
| Running job | What runs now, or `idle` |
| Open anomalies | How many are open |
| Next scheduled backup | When it starts |
| *Section* last backup, last result, repository free space | One set per section |
| Back up *section* | A button |

Buttons follow the same [limits](mcp-tools.md#starting-backups) as the API.

## Example: a card and an alert {#home-assistant-example}

Look up your entity names under **Developer Tools > States** first. A card:

```yaml
type: entities
title: Backups
entities:
  - sensor.bombvault_status
  - sensor.bombvault_running_job
  - sensor.bombvault_open_anomalies
  - sensor.bombvault_next_scheduled_backup
```

A message to your phone when something is wrong:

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
