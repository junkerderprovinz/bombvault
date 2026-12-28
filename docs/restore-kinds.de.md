# Was zurückkommt

## Container {#containers}

Der Container wird neu angelegt, mit seinen gespeicherten Einstellungen und dem Image von damals. Ein fehlendes Image wird geholt, mit den Zugangsdaten aus **Einstellungen > Wiederherstellung > Container-Registries**. Auf Unraid erscheint er als normale App im Docker-Tab.

- **Vorher stoppen:** alles, was gerade seine feste IP oder seine Ports benutzt. Fehlt ein `br0` oder ein anderes macvlan- oder ipvlan-Netzwerk, musst du es selbst wieder einrichten. Ein fehlendes Bridge-Netzwerk wird für dich angelegt.
- **Keine GPU in diesem Server?** Wähle **Ohne GPU und Laufzeit wiederherstellen**.
- **Ein Ordner, den du nach der Sicherung abgewählt hast,** bleibt, wie er ist, wenn Dateien darin liegen. Den gesicherten Stand holst du dann mit **Einzelne Dateien** oder **In einen Ordner**. Ist der Ordner leer oder fehlt er, kommt er von selbst zurück.
- **Ein Container, der Volumes von einem anderen übernimmt** (`--volumes-from`), braucht zuerst diesen anderen Container.
- **Ein Ordner, den auch andere Container nutzen,** bekommt eine Warnung. Die Wiederherstellung läuft trotzdem.

Schlägt eine Wiederherstellung fehl, nachdem der alte Container schon entfernt war, setzt BombVault ihn gestoppt wieder ein.

## VMs {#vms}

Die VM wird mit ihren Platten und dem NVRAM neu definiert, auch wenn du sie gelöscht hattest. Mehr dazu unter [VM-Sicherungen](vm-backup-ssh-setup.md).

## Ordner-Sets {#folder-sets}

Die Dateien kommen mit Besitzer, Rechten und Zeiten zurück. Unter `/mnt/user` lässt sich der Besitzer oft nicht setzen. Der Lauf sagt dir das dann. Es schadet nicht, die Dateien sind trotzdem vollständig. Danach vergleicht BombVault die Dateien, und fehlt eine, schlägt die Wiederherstellung fehl.

## Flash {#flash}

Klicke unter **Wiederherstellung** auf **Flash** und wähle bei **Wohin** die Option **Als ZIP herunterladen**. Du bekommst `flash-<id>.zip` und schreibst sie mit dem Unraid USB Creator auf einen Stick. Die Datei enthält deinen Schlüssel, darum braucht der Download ein Anmeldepasswort.

Im selben Fenster stehen bei **Was** auch die **Plugins** aus der Sicherung. Du kannst ein einzelnes in den laufenden Flash zurücklegen. Unraid installiert es beim nächsten Start oder sofort unter **Plugins > Install Plugin**.

## ZFS-Datasets {#zfs}

Sie kommen mit ihren Eigenschaften zurück. Siehe [Ein Dataset wiederherstellen](zfs-restore.md).

## Datenbank-Dumps {#dumps}

Ein Dump ist der Inhalt einer Datenbank als Datei. Er wird nie von selbst eingespielt. Lad ihn herunter, speichere ihn oder [importiere ihn](database-dumps.md#import).

## Selbstsicherung {#self-backup}

Die Einstellungen von BombVault selbst kommen nur über den [Notfall-Assistenten](emergency.md) zurück.
