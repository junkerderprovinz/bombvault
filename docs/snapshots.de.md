# Snapshots

BombVault kann einfache ZFS-, btrfs- und VM-Snapshots nach Zeitplan anlegen. Damit springst du schnell ein paar Stunden zurück.

!!! warning "Ein Snapshot ist keine Sicherung"
    Er liegt auf derselben Platte wie die Daten und geht mit ihr verloren.

1. Öffne **Einstellungen > Snapshots** und klicke auf **Zeitplan hinzufügen**.
2. Wähle ein Dataset, ein Subvolume oder eine VM.
3. Stelle ein, wie oft und wie viele Snapshots bleiben.

    ![Die Karte mit den Snapshot-Zeitplänen: einer für ein ZFS-Dataset, einer für eine VM.](assets/screenshots/settings/snapshots-dark.png#only-dark)
    ![Die Karte mit den Snapshot-Zeitplänen: einer für ein ZFS-Dataset, einer für eine VM.](assets/screenshots/settings/snapshots-light.png#only-light)

Die Seite **Snapshots** listet alle Snapshots auf dem Server, auch die anderer Programme. Dort kannst du sie anlegen, umbenennen, halten und löschen. Ein Zeitplan entfernt nur Snapshots, die er selbst angelegt hat, und keine, die du hältst oder umbenannt hast.

**Auch in der Seitenleiste zeigen** heftet die Seite dort an.
