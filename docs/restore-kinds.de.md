# Was zurückkommt

## Container {#containers}

Der Container wird neu angelegt, mit seinen gespeicherten Einstellungen und dem Image von damals. Ein fehlendes Image wird geholt, mit den Zugangsdaten aus **Einstellungen > Wiederherstellung > Container-Registries**. Auf Unraid erscheint er als normale App im Docker-Tab.

- **Vorher freimachen:** seine feste IP und seine Ports. Fehlt ein `br0` oder ein anderes macvlan- oder ipvlan-Netzwerk, musst du es selbst wieder einrichten. Ein fehlendes Bridge-Netzwerk wird für dich angelegt.
- **Keine GPU in diesem Server?** Wähle **Ohne GPU und Laufzeit wiederherstellen**.
- **Ein Ordner, den du seitdem abgewählt hast,** bleibt wie er ist, solange Dateien darin liegen. Mit **Einzelne Dateien** oder **In einen Ordner** holst du ihn zurück.
- **Ein Container, der Volumes von einem anderen übernimmt** (`--volumes-from`), braucht zuerst diesen anderen Container.
- **Ein Ordner, den auch andere Container nutzen,** bekommt eine Warnung. Die Wiederherstellung läuft trotzdem.

Schlägt eine Wiederherstellung fehl, nachdem der alte Container schon entfernt war, setzt BombVault ihn gestoppt wieder ein.

## VMs {#vms}

Die VM wird mit ihren Platten und dem NVRAM neu definiert, auch wenn du sie gelöscht hattest. Mehr dazu unter [VM-Sicherungen](vm-backup-ssh-setup.md).

## Ordner-Sets {#folder-sets}

Die Dateien kommen mit Besitzer, Rechten und Zeiten zurück. Lehnt das Ziel den Besitzer ab, wie `/mnt/user` es tut, sagt dir der Lauf das. Danach vergleicht BombVault die Dateien, und fehlt eine, schlägt die Wiederherstellung fehl.

## Flash {#flash}

Du lädst `flash-<id>.zip` herunter und schreibst sie mit dem Unraid USB Creator auf einen Stick. Die Datei enthält deinen Schlüssel, darum braucht der Download ein Anmeldepasswort.

Das Fenster listet auch die Plugins aus der Sicherung. Du kannst ein einzelnes in den laufenden Flash zurücklegen. Unraid installiert es beim nächsten Start oder sofort unter **Plugins > Install Plugin**.

## ZFS-Datasets {#zfs}

Sie kommen mit ihren Eigenschaften zurück. Siehe [Ein Dataset wiederherstellen](zfs-restore.md).

## Datenbank-Dumps {#dumps}

Ein Dump wird nie von selbst eingespielt. Lad ihn herunter, speichere ihn oder [importiere ihn](database-dumps.md#import).

## Selbstsicherung {#self-backup}

Die Einstellungen von BombVault selbst kommen nur über den [Notfall-Assistenten](emergency.md) zurück.
