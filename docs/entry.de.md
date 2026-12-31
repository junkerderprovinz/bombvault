# Die Seite eines Eintrags

Klicke unter **Sicherungen** auf eine Zeile, um den Eintrag zu öffnen. Der Kopf zeigt seinen Zustand und seine Knöpfe. Die Seite hat drei Tabs.

## Tab Sicherungen {#backups-tab}

![Der Tab Sicherungen eines Containers: ein Balken pro Tag und die Speicherorte, die jeden Snapshot enthalten.](assets/screenshots/backups/entry-backups-dark.png#only-dark)
![Der Tab Sicherungen eines Containers: ein Balken pro Tag und die Speicherorte, die jeden Snapshot enthalten.](assets/screenshots/backups/entry-backups-light.png#only-light)

- **Klick auf einen Snapshot**, also eine einzelne Sicherung, um ihn wiederherzustellen. Ein Klick auf einen Speicherort im Snapshot stellt genau von dort wieder her.
- **Über das Menü eines Snapshots** gibst du ihm mit **Tag hinzufügen** ein Schlagwort, vergleichst ihn mit einem anderen Snapshot, exportierst ihn oder löschst ihn an einem Ort.
- **Speicherorte** zeigt, wie viele Sicherungen jeder Ort enthält. Orte außer Haus liest BombVault erst ein, wenn du auf **Prüfen** klickst. Das kann eine Weile dauern.
- **Nur frühere Sicherungen** kennzeichnet einen Ort, an den der Eintrag nicht mehr sichert. Wiederherstellen kannst du von dort trotzdem.
- **Datenbank-Dumps** haben eine eigene Liste. Siehe [Datenbank-Dumps](database-dumps.md).

Wie viele Snapshots bleiben, stellst du beim Speicherort ein. Siehe [Wie lange aufheben](retention.md).

## Tab Einstellungen {#settings-tab}

![Der Tab Einstellungen eines Containers, mit Eigener Plan in der ersten Karte.](assets/screenshots/backups/entry-settings-dark.png#only-dark)
![Der Tab Einstellungen eines Containers, mit Eigener Plan in der ersten Karte.](assets/screenshots/backups/entry-settings-light.png#only-light)

Die erste Karte ist bei jedem Eintrag gleich:

| Einstellung | Was sie macht |
|---|---|
| **Im Zeitplan** | Nimmt den Eintrag in geplante Läufe auf oder heraus. |
| **Eigener Plan** | Gibt diesem Eintrag eigene Zeiten. Siehe [Zeitpläne](schedules.md#own-plan). |
| **Speicherorte** | Legt fest, wohin seine Sicherungen gehen. Siehe [Wohin ein Eintrag geht](placement.md). |
| **Gespeichert auf** | Zeigt, wohin die Sicherungen des Eintrags zuerst geschrieben werden. Ab der ersten Sicherung kannst du diesen Ort für den einzelnen Eintrag nicht mehr ändern. Stellst du den [ganzen Bereich](placement.md#placement-defaults) um, zieht der Eintrag mit, solange er der Vorgabe folgt. |

Die anderen Karten hängen von der Art ab:

| Art | Was du einstellen kannst |
|---|---|
| Container | [Ordner und Ausschlüsse](excludes.md), [Stoppen und Befehle](stop-containers.md), [Datenbank-Dumps](database-dumps.md), [Warten auf eine beschäftigte App](app-busy.md) |
| VM | Die [Methode](vm-methods.md) |
| Ordner-Set | Den Ordner, die [Ausschlussmuster](excludes.md), **Dateien überspringen, die größer sind als** |
| Flash-Stick | **Flash-ZIP-Export**: schreibt jede Sicherung zusätzlich als normales ZIP in einen Ordner deiner Wahl |
| ZFS-Dataset | [Untergeordnete Datasets und Container, die stoppen sollen](zfs-datasets.md) und die [Replik](zfs-replica.md) |

## Tab Prüfung {#verify-tab}

![Der Tab Prüfung eines Containers, Größe nach Ordner ist aufgeklappt.](assets/screenshots/backups/entry-verify-dark.png#only-dark)
![Der Tab Prüfung eines Containers, Größe nach Ordner ist aufgeklappt.](assets/screenshots/backups/entry-verify-light.png#only-light)

| Karte | Was sie macht |
|---|---|
| **Prüfungen** | **Wiederherstellung prüfen** stellt eine Stichprobe der neuesten Sicherung (bis zu 100 Dateien und 256 MB) in einen temporären Ordner wieder her und liest sie zurück. Nach der ersten Sicherung läuft das auch von selbst. |
| **Start-Test** | Startet eine Kopie des Containers aus seiner neuesten Sicherung. Siehe unten. |
| **Anomalien** | Stellt die Empfindlichkeit für diesen Eintrag ein. Siehe [Anomalien](anomalies.md). |
| **Größe nach Ordner** | Zeigt, was den Platz belegt und was die letzte Sicherung hinzugefügt hat. |
| **Letzte Läufe** | Listet die letzten Läufe auf. Ein langsamer Lauf sagt, was ihn gebremst hat, etwa eine ausgelastete Festplatte. |

**Start-Test** führt die Kopie in einem abgeschotteten Netz ohne Zugriff auf dein LAN aus, mit 1 CPU und 2 GB Arbeitsspeicher. Er ist bestanden, wenn die Kopie sich gesund meldet, auf ihrem Port antwortet oder weiterläuft. Das Original bleibt unberührt, und die Kopie wird danach entfernt. Container, die das Host-Netz, Geräte, den privilegierten Modus oder einen anderen Container nutzen, lassen sich nicht testen.

Hat der Container [Datenbank-Dumps](database-dumps.md), startet der Test danach dasselbe Image noch einmal, mit leerem Datenordner und ganz ohne Netz, und lädt den neuesten Dump hinein. Bestanden ist er, wenn alle Datenbanken da sind und Tabellen, Sammlungen oder Schlüssel angekommen sind. Sonst steht im Ergebnis, was fehlt oder warum der Import abgebrochen ist. Im Wiederherstellungsordner braucht ein Dump dafür etwa das Doppelte seiner Größe an freiem Platz.

## Selten gebrauchte Aktionen {#entry-page}

Diese Knöpfe stehen oben neben dem Namen des Eintrags. Welche es gibt, hängt von seiner Art ab.

- **Container exportieren** und **VM exportieren:** schreiben normale Dateien. Siehe [Exporte](exports.md).
- **Mit früherem Eintrag verknüpfen:** übernimmt die Sicherungen eines Containers oder einer VM, die du umbenannt hast. Der Knopf erscheint nur, solange der neue Name noch keine Sicherung hat.
- **Sicherungen überall löschen:** siehe unten.

### Sicherungen überall löschen {#delete-everywhere}

!!! danger "Das lässt sich nicht rückgängig machen"
    **Sicherungen überall löschen** löscht die Sicherungen des Eintrags an jedem Speicherort, auch die Off-site-Kopien.

Vor dem Bestätigen zeigt das Fenster jeden Ort mit seiner Zahl an Sicherungen. Append-only-Speicherorte behalten ihre. Der Eintrag und seine Einstellungen bleiben.
