# Ein Dataset wiederherstellen

## Schritt für Schritt {#restore}

1. Öffne **Wiederherstellung**, wähle **ZFS** und klicke auf den Eintrag.
2. Wähle die Sicherung und dann das **Dataset**.
3. Nimm unter **Was** alles oder hake einzelne Dateien an.
4. Wähle bei **Wohin** ein Ziel:

    | Ziel | Was passiert |
    |---|---|
    | **In das Dataset zurückschreiben** | Gleichnamige Dateien werden überschrieben, alle anderen bleiben. Das Dataset wird nicht zurückgesetzt. |
    | **In einen Ordner** | Klappt auch ohne SSH und bei Datasets, die es nicht mehr gibt. |
    | **In ein neues Dataset** | Legt `<dataset>-restored` mit den gespeicherten Eigenschaften an. |

5. Klicke auf **Wiederherstellen**.

Beim Zurückschreiben in das Dataset bleiben die Datasets darunter unberührt. Stelle sie einzeln wieder her, oder wähle **Alle Datasets dieser Sicherung** und einen Ordner.

## Beispiel: eine Datei {#example-zfs-file}

1. Öffne **Wiederherstellung**, wähle **ZFS** und klicke auf `cache/appdata`.
2. Wähle die Sicherung und das Dataset, in dem die Datei liegt.
3. Wähle unter **Was** den Punkt **Einzelne Dateien** und hake die Datei an.
4. Wähle **In einen Ordner** und nimm `user/restore`.
5. Klicke auf **Wiederherstellen**. Die Datei liegt direkt in diesem Ordner.

## Der Sicherheits-Snapshot {#safety-snapshot}

Bevor BombVault in ein Dataset schreibt, erstellt es den Snapshot `bombvault-prerestore-<time>`. **Vorher einen ZFS-Snapshot vom jetzigen Stand behalten** ist von Haus aus an.

Zum Rückgängigmachen kopierst du Dateien aus `.zfs/snapshot/bombvault-prerestore-<time>` oder führst `zfs rollback <dataset>@bombvault-prerestore-<time>` aus. Ein Rollback geht nur, solange es der neueste Snapshot ist.

!!! warning "`zfs rollback -r` löscht neuere Snapshots"
    Das trifft auch deine automatischen.

Sicherheits-Snapshots bleiben, bis du sie auf der Seite des Eintrags löschst. Sie belegen Platz, und nach 30 Tagen warnt dich BombVault.

## Eigenschaften {#new-dataset}

Ein neues Dataset bekommt die gespeicherten Eigenschaften, etwa Kompression und Quota. Mountpoint, `canmount`, `readonly` und Verschlüsselung werden nicht übernommen. Unter einem verschlüsselten Dataset ist auch das neue verschlüsselt.

Bei einem vorhandenen Dataset schaltest du **Diese Eigenschaften auch setzen** ein.

Für den Umzug auf einen neuen Pool legst du ihn an und stellst jedes Dataset mit **In ein neues Dataset** wieder her.
