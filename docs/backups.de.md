# Die Liste Sicherungen

**Sicherungen** listet alles auf, was BombVault sichern kann. Mit den Kacheln oben wählst du eine Art.

![Die Liste Sicherungen: Jede Zeile zeigt ihre letzte Sicherung und ihre letzten Läufe als Streifen.](assets/screenshots/backups/list-dark.png#only-dark)
![Die Liste Sicherungen: Jede Zeile zeigt ihre letzte Sicherung und ihre letzten Läufe als Streifen.](assets/screenshots/backups/list-light.png#only-light)

## Jetzt sichern {#back-up-now}

- **Alles:** Klicke unten rechts auf **Jetzt alles sichern**.
- **Ein Eintrag:** Klicke ihn an und dann auf **Jetzt sichern**.
- **Ein paar:** Markiere sie und klicke auf **Auswahl sichern**. Siehe [Mehrere Einträge markieren](#select).

Ein Lauf geht weiter, wenn du den Browser schließt. Du kannst ihn gefahrlos abbrechen, weil dabei keine halbe Sicherung zurückbleibt.

## Eine Zeile lesen {#list}

Jede Zeile zeigt die letzten zehn Läufe als kleine Quadrate und einen Status wie **Geschützt**, **Nicht geschützt** oder **Zurückgestellt**. Zeig auf die Zeile, um Einzelheiten zu sehen. Steht neben dem Namen eines Containers **Seit der Sicherung geändert**, wurde er seit seiner letzten Sicherung mit anderen Einstellungen neu erstellt.

**Filter**, **Sortieren** und **Suchen** grenzen die Liste ein. Einträge, die vom Server verschwunden sind, aber noch Sicherungen haben, stehen unter **Nicht installiert (nur Sicherungen)**. Du kannst sie wiederherstellen oder ihre Sicherungen löschen.

Unter **Mehr** unten rechts findest du:

- **Sicherungen entdecken:** findet Einträge anhand der Sicherungen in deinen Speicherorten, etwa nach einer Neuinstallation.
- **ZFS-Verbindung zu diesem Server:** prüft, ob BombVault den Server erreicht. Das brauchst du nur für [ZFS-Datasets](zfs-datasets.md).
- **Alle jetzt replizieren:** schickt von jedem ZFS-Eintrag den neuesten Stand an seinen [zweiten ZFS-Server](zfs-replica.md). Erscheint, solange die ZFS-Kachel gewählt ist.

## Mehrere Einträge markieren {#select}

Markiere Zeilen wie in einem Dateimanager: Strg+Klick, Umschalt+Klick, Strg+A oder langes Drücken auf dem Handy. Die Leiste über der Liste bietet dann **Auswahl sichern**, **Zeitplan pausieren** und **Zeitplan fortsetzen**.

![Zwei markierte Container mit der Leiste über der Liste.](assets/screenshots/backups/bulk-dark.png#only-dark)
![Zwei markierte Container mit der Leiste über der Liste.](assets/screenshots/backups/bulk-light.png#only-light)

Um mehrere Einträge zusammen wiederherzustellen, nimm die [Seite Wiederherstellung](restore.md#several).

## Einen Ordner oder ein ZFS-Dataset hinzufügen {#add}

Container, VMs und der Flash-Stick erscheinen von selbst. Ordner und Datasets wählst du selbst aus:

1. Klicke auf **Hinzufügen**.
2. Wähle **Einen Ordner** oder **Ein ZFS-Dataset**.
3. Für einen Ordner wählst du eine Freigabe oder einen beliebigen Ordner unter Host Data, auf Unraid also unter `/mnt`. Gib dem Eintrag einen Namen, etwa `Documents`. Nach der ersten Sicherung lässt sich der Name nicht mehr ändern.

Zu Datasets siehe [ZFS-Datasets](zfs-datasets.md#items-and-children).

## Einen Eintrag auslassen {#dont-back-up}

| Wahl | Was passiert |
|---|---|
| **Zeitplan pausieren** | Keine geplanten Sicherungen. Der Eintrag zählt als nicht geschützt. **Jetzt sichern** geht weiterhin. |
| **Nicht sichern** | Der Eintrag zählt nicht mehr als fehlend. Du findest es auf seiner Seite unter **Mehr**, solange ihn kein Zeitplan sichert. **Nicht mehr ausnehmen** an derselben Stelle holt ihn zurück. |

## Was gesichert wird {#what-is-saved}

| Bereich | Einzelheiten |
|---|---|
| **Container** | Die Daten der App (Appdata) und die Einstellungen, mit denen der Container erstellt wurde. Die Ordner wählst du auf der Seite des Eintrags. Docker-Volumes werden mitgesichert. Andere Ordner außerhalb von Host Data werden nicht gesichert, und der Lauf nennt sie. |
| **VMs** | Disks, Definition und NVRAM. Siehe [VM-Sicherungen](vm-backup-ssh-setup.md). |
| **Flash** | Das ganze `/boot`. Nur Unraid. |
| **Selbstsicherung** | BombVaults `/config`: Einstellungen, Anmeldedaten, SSH-Schlüssel und Zertifikate. |
| **Ordner** | Der Ordner mit allem darin, ohne das, was deine Ausschlussmuster treffen. |
| **ZFS-Datasets** | Jedes Dataset des Baums, aus einem Snapshot. |

Hast du das Image eines Containers selbst gebaut und liegt es in keiner Registry, sichert BombVault es mit. Neu gesichert wird es nur, wenn es sich geändert hat. Auf einem neuen Server lädt die Wiederherstellung das Image aus der Sicherung. Images aus einer Registry werden nicht gesichert, denn Docker kann sie neu herunterladen.

BombVault sichert und stoppt nie seinen eigenen Container.

Auf dem Handy sieht die Liste so aus:

![Die Liste Sicherungen auf dem Handy.](assets/screenshots/backups/list-phone-dark.png#only-dark)
![Die Liste Sicherungen auf dem Handy.](assets/screenshots/backups/list-phone-light.png#only-light)
