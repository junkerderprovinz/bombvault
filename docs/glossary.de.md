# Glossar

Diese Wörter haben in BombVault und in diesem Handbuch eine feste Bedeutung.

| Wort | Bedeutung |
|---|---|
| **Eintrag** | Eine Sache, die BombVault sichert: ein Container, eine VM, ein Ordner-Set, der Flash-Stick, ein ZFS-Dataset samt denen darunter oder die Einstellungen von BombVault selbst. |
| **Bereich** | Alle Einträge einer Art, etwa Container. Bereiche schaltest du unter **Einstellungen > Allgemein** ein. |
| **Speicherort** | Ein Ort, an den Sicherungen gehen: ein Ordner auf diesem Server, eine Freigabe, ein eigener Server oder ein Cloud-Dienst. Siehe [Speicherorte](storage-locations.md). |
| **Lokal** | Der Speicherort auf diesem Server. |
| **Eigener Ordner** | Der Platz, an den ein Bereich seine Sicherungen zuerst schreibt, meist ein Ordner auf diesem Server. Von dort gehen Kopien an die anderen Speicherorte. Siehe [Der eigene Ordner eines Bereichs](own-folder.md). |
| **Kopie** | Eine Sicherung, die aus dem eigenen Ordner an einen anderen Speicherort kopiert wurde. Siehe [Off-site-Kopien](offsite-copies.md). |
| **Direkt-Repository** | Ein Repository an einem Ort außer Haus, in das Einträge direkt sichern, ohne lokale Kopie. Siehe [Direkt-Repositories](placement.md#direct-repositories). |
| **Ziel** | Die Speicherorte, an die die Sicherungen eines Eintrags gehen. Siehe [Wohin ein Eintrag geht](placement.md). |
| **Anmeldedaten** | Der gespeicherte Schlüssel oder das Passwort für einen S3-Dienst oder einen rest-server. Siehe [Anmeldedaten](storage-locations.md#sign-ins). |
| **Repository** | Der verschlüsselte Ordner, in dem restic Sicherungen aufbewahrt. |
| **Snapshot** | Eine Sicherung eines Eintrags in einem Repository. Ein ZFS-Snapshot ist etwas anderes: ein eingefrorener Stand eines Datasets auf derselben Festplatte. |
| **Replik** | Eine blockgenaue Kopie eines ZFS-Eintrags auf einem zweiten ZFS-Server. Sie ersetzt die Sicherung nicht. Siehe [ZFS-Replik](zfs-replica.md). |
| **Append-only** | Ein Speicherort, der neue Sicherungen annimmt und das Löschen alter verweigert. Siehe [Löschschutz](delete-protection.md). |
| **Gruppe** | BombVault-Instanzen, Handys und andere Apps, die sich zwölf Wörter teilen. Siehe [Deine Server koppeln](pairing.md). |
| **Rolle** | Eine Aufgabe, die eine Instanz der Gruppe für eine andere übernimmt: Empfänger, Abholer, ZFS-Server oder Schlüsselhüter. Siehe [Instanzen und Rollen](roles.md). |
| **Knoten** | Ein BombVault, dessen Sicherungen ein anderes BombVault plant. Siehe [Knoten](nodes.md). |
| **Heiminstanz** | Die Instanz, die einen Knoten plant. |
