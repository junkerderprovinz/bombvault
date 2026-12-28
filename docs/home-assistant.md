# Home Assistant

BombVault shows up in Home Assistant as a device with sensors and buttons. They talk over MQTT, a message service for smart home devices. In Home Assistant you need the MQTT integration and a broker. That is the server that passes the messages on, such as the Mosquitto add-on.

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
| *Section* last backup, last result, repository free space | These three exist for every section, such as containers or VMs |
| Back up *section* | A button |

The buttons start an entry at most every 15 minutes and four times in 24 hours.

## Example: a card and an alert {#home-assistant-example}

First look up your entity names in Home Assistant under **Settings > Tools > States**. Older versions call it **Developer Tools > States**. For a card, edit your dashboard, click **Add card**, pick **Manual** and paste this:

```yaml
type: entities
title: Backups
entities:
  - sensor.bombvault_status
  - sensor.bombvault_running_job
  - sensor.bombvault_open_anomalies
  - sensor.bombvault_next_scheduled_backup
```

For a message to your phone, open **Settings > Automations & scenes** and click **Create automation > Create new automation**. Pick **Edit in YAML** in the menu at the top right and paste this:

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

Replace `mobile_app_my_phone` with the name of your phone. Under **Developer tools > Actions**, type `notify.mobile_app` to find it.
