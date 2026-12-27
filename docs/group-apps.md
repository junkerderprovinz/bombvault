# Other apps in the group

ShipLog, TowerTorch, FireSquire and TollRoll can join BombVault's group with the same twelve words.

## Connect an app {#fortress}

1. In BombVault, open **Settings > Pairing** and click **Show phrase**. Enter the words in the other app, or scan the QR code.
2. If the other app has a group already and BombVault has none, click **Enter phrase** in BombVault instead.
3. Switch on **Other apps in the group**.

**Permissions** holds a switch for everything an app may do. All start on.

| App | What it does with BombVault |
|---|---|
| **ShipLog** | Asks for a backup before it updates a container. BombVault leaves updating those containers to it, so their **Update after a successful backup** stays off. |
| **TowerTorch** | Asks for a backup before a maintenance run. |
| **FireSquire** | Checks when the flash drive was backed up. |
| **TollRoll** | Shows BombVault on the Unraid Dashboard. |

## The app's own backup {#app-backup}

Before BombVault backs up such an app's container, it fetches the app's own backup too. It needs an encrypted repository. You find it in the container's list of backups.

To hand one back, switch on **Give backups back to apps** and use **Give back to**. This replaces what the app holds.

## Change the phrase {#change}

**Change** makes new words and tells every device. The old ones work for 30 more days. The **Pairing** page names devices that did not get them.
