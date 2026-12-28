# Snapshots

BombVault kann einfache ZFS-, btrfs- und VM-Snapshots nach Zeitplan anlegen. Damit kommst du schnell an den Stand von vor ein paar Stunden.

!!! warning "Ein Snapshot ist keine Sicherung"
    Er liegt auf derselben Platte wie die Daten und geht mit ihr verloren.

1. Öffne **Einstellungen > Snapshots** und klicke auf **Zeitplan hinzufügen**.
2. Wähle ein Dataset (ein Bereich auf einem ZFS-Pool), ein Subvolume (ein Bereich auf einer btrfs-Platte) oder eine VM.
3. Stelle ein, wie oft und wie viele Snapshots bleiben.

    ![Die Karte mit den Snapshot-Zeitplänen: einer für ein ZFS-Dataset, einer für eine VM.](assets/screenshots/settings/snapshots-dark.png#only-dark)
    ![Die Karte mit den Snapshot-Zeitplänen: einer für ein ZFS-Dataset, einer für eine VM.](assets/screenshots/settings/snapshots-light.png#only-light)

Die Seite **Snapshots** listet alle Snapshots auf dem Server, auch die anderer Programme. Dort kannst du sie anlegen, umbenennen, halten und löschen. Ein Zeitplan entfernt nur Snapshots, die er selbst angelegt hat, und keine, die du hältst oder umbenannt hast.

Zurück gehst du im Terminal des Servers, denn BombVault selbst kann das nicht:

- **ZFS:** Einzelne Dateien liegen im versteckten Ordner `.zfs/snapshot/<name>` des Datasets. Das ganze Dataset setzt [`zfs rollback`](zfs-restore.md#safety-snapshot) zurück.
- **btrfs:** Kopiere die Dateien aus dem Ordner `.bombvault-snapshots` auf derselben Platte.
- **VM:** `virsh snapshot-revert <vm> <name>` setzt sie zurück. Alles, was sich seitdem geändert hat, ist dann weg.

**Auch in der Seitenleiste zeigen** heftet die Seite dort an.
