# Other apps in the group

Your BombVault servers and phones form a [group](pairing.md). You join with twelve secret words, the phrase. ShipLog, TowerTorch, FireSquire and TollRoll can join too.

## Connect an app {#fortress}

1. In BombVault, open **Settings > Pairing** and click **Show phrase**, or **Generate phrase** the first time. Enter the words in the other app, or scan the QR code.
2. If the other app has a group already and BombVault has none, click **Enter phrase** in BombVault instead.
3. The app is now on the **Instances** page under **Other apps in the group**. You can open or remove it there.

Under **Settings > Pairing**, **Permissions** has a switch for everything an app may do. All start on except [giving backups back](#app-backup), which only the other app can switch on.

| App | What it does with BombVault |
|---|---|
| **ShipLog** | Asks for a backup before it updates a container. BombVault leaves updating those containers to it, so their **Update after a successful backup** stays off. |
| **TowerTorch** | Asks for a backup before a maintenance run. |
| **FireSquire** | Checks when the flash drive was backed up. |
| **TollRoll** | Shows BombVault on the Unraid Dashboard. |

## The app's own backup {#app-backup}

Before BombVault backs up such an app's container, it also fetches the app's own backup. This works only while your backups are [encrypted](encryption.md), which is the default.

To give it back, for example to ShipLog:

1. In ShipLog, switch on the permission that lets BombVault give it backups back. BombVault can only switch it off again.
2. In BombVault, open the container under **Backups** and click **Give back to ShipLog** in the backup's menu. It replaces what the app holds. If the app then asks for a password, enter the one the backup was made with.

## Change the phrase {#change}

**Change** makes new words and tells every device. The old ones work for 30 more days. The **Pairing** page names devices that did not get them.
