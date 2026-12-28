# Deine erste Sicherung

Das dauert etwa zehn Minuten, dazu kommt die Laufzeit der ersten Sicherung.

## Schritt für Schritt {#first-run}

1. Öffne BombVault. Eine neue Installation zeigt, was sie auf deinem Server gefunden hat. Klicke auf **Los geht’s**.

    ![Die Willkommensseite einer neuen Installation mit dem, was BombVault auf dem Server gefunden hat.](assets/screenshots/getting-started/welcome-dark.png#only-dark)
    ![Die Willkommensseite einer neuen Installation mit dem, was BombVault auf dem Server gefunden hat.](assets/screenshots/getting-started/welcome-light.png#only-light)

2. **Bereiche wählen.** Schalte ein, was du sichern willst, etwa Container und Flash. **Auswählen** öffnet die Liste eines Bereichs. Soll ein Eintrag nicht gesichert werden, klicke ihn dort an und dann auf **Zeitplan pausieren**.

    ![Die Karte Erste Schritte mit ihren drei Schritten, der zweite ist offen.](assets/screenshots/getting-started/first-steps-dark.png#only-dark)
    ![Die Karte Erste Schritte mit ihren drei Schritten, der zweite ist offen.](assets/screenshots/getting-started/first-steps-light.png#only-light)

3. **Speicherort hinzufügen.** Das geht jetzt auf dieser Karte oder später unter **Einstellungen > Speicherorte**. Deine Sicherungen haben schon einen Ordner auf diesem Server, unter `/mnt/user/bombvault`. Füge einen zweiten Ort außer Haus hinzu, etwa gemieteten Speicher wie eine Hetzner Storage Box oder [Backblaze B2](example-backblaze.md).
4. **Erste Sicherung.** Öffne **Sicherungen** und klicke auf **Jetzt alles sichern**, oder warte auf die Nacht. Die Übersicht zählt mit.

    ![Der Statuskopf während einer Sicherung, mit dem Fortschrittsring und seinen Stationen.](assets/screenshots/getting-started/status-ring-dark.png#only-dark)
    ![Der Statuskopf während einer Sicherung, mit dem Fortschrittsring und seinen Stationen.](assets/screenshots/getting-started/status-ring-light.png#only-light)

5. **Kontrollieren.** Steht in der Übersicht **Alles gesichert**, öffne **Sicherungen** und klicke auf einen Eintrag. Sein Tab **Sicherungen** zeigt den ersten Snapshot, so heißt eine einzelne Sicherung. Ein paar Minuten später findest du unter **Prüfung** eine Wiederherstellungsprüfung.
6. **Den Schlüssel schützen.** Deine Sicherungen sind von Haus aus verschlüsselt, und der Schlüssel dafür steckt im Recovery-Kit. Setze unter **Einstellungen > Sicherheit** ein Anmeldepasswort. Klicke dann unter **Einstellungen > Wiederherstellung** auf **Recovery-Kit herunterladen**, lege die Datei außerhalb des Servers ab und klicke in der Übersicht auf **Sicher aufbewahrt**.

Ab jetzt läuft alles jede Nacht. Die erste Sicherung liest alle Daten, die späteren speichern nur, was sich geändert hat.

!!! note "Container stehen kurz still"
    Ein Container wird gestoppt, während seine Daten gelesen werden, und startet gleich danach wieder. Liegen seine Daten auf ZFS und ist die [SSH-Verbindung](vm-backup-ssh-setup.md) eingerichtet, steht er nur ein paar Sekunden. Siehe [Wie Container gestoppt werden](stop-containers.md).

## Du hast BombVault schon einmal genutzt {#existing-backups}

Klicke auf der Willkommensseite auf **Ich habe schon Sicherungen**. Der [Notfall-Assistent](emergency.md) holt Einstellungen, Container, VMs und Ordner zurück.

## Die nächsten Schritte {#next-steps}

1. [Füge einen Speicherort außer Haus hinzu](storage-locations.md), damit ein toter Server die Sicherungen nicht mitnimmt.
2. [Richte Benachrichtigungen ein](notifications.md), damit du von einer fehlgeschlagenen Sicherung erfährst.
3. [Ändere den Zeitplan](schedules.md), wenn dir die voreingestellte Zeit nicht passt.
