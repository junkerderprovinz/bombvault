# Festplattenabbilder

Ein Abbild enthält eine ganze Festplatte mit allen Partitionen, sodass du auch einen Computer zurückholst, der nicht mehr startet. Das geht mit der [Desktop-App](desktop.md#install) unter Windows und Linux. Unter Linux nimm das AppImage, denn das Flatpak kann keine Abbilder.

## Ein Abbild erstellen {#images}

1. Öffne die Desktop-App auf dem Computer, den du sichern willst, und dort **Sicherung > Abbilder**.
2. Klicke einmal auf **Einrichten**. BombVault installiert dabei ein kleines Hilfsprogramm, weil das Lesen einer Festplatte Administratorrechte braucht.
3. Wähle die Festplatten und lege einen Plan fest.

Nach dem ersten Abbild werden nur geänderte Blöcke gespeichert. Läuft der Computer auf Akku, wartet der Lauf.

Unter Windows kann nur ein Administrator das Hilfsprogramm einrichten.

## Einen Rettungsstick erstellen {#rescue}

Klicke unter **Sicherung > Abbilder** in der Karte **Rettungsstick** auf **BombVault Rescue**. Die App lädt es herunter und schreibt es auf einen USB-Stick oder speichert es als ISO-Datei. Alles auf dem Stick wird dabei gelöscht. Mach das, bevor du ihn brauchst.

Ein Computer, der vom Stick startet, kann ein Abbild auf seine eigene Systemplatte zurückschreiben oder einzelne Dateien herauskopieren. Deine Sicherungen findet er mit der Datei deines [Recovery-Kits](recovery-kit.md). Gibt es einen [Schlüsselhüter](key-keeper.md), gehen auch die zwölf Wörter deiner [Gruppe](pairing.md) zusammen mit einem Wiederherstellungscode des Servers. Du kannst ihm auch eine lokale Festplatte, SMB, einen rest-server oder S3 angeben.

Secure Boot kann an bleiben. Schalte es nur aus, um einen ZFS-Pool wiederherzustellen, und danach wieder ein.

## Ein Abbild zurückschreiben {#write-back}

1. Klicke beim Abbild auf **Zurückschreiben**.
2. Wähle die Zielplatte: die ursprüngliche, eine neue oder eine größere.
3. Prüfe die Partitionen und lies den Plan.
4. Starte und bestätige.

!!! danger "Die Zielplatte wird überschrieben"
    Prüfe ihren Namen und ihre Größe.

- Auf die Festplatte, von der dein System gerade läuft, lässt sich nur vom Rettungsstick aus schreiben.
- Auf einer größeren Festplatte wächst die Systempartition mit. Danach repariert BombVault den Start.
- Du kannst auch eine einzelne Partition zurückschreiben.
- Verteilt sich dein Linux auf mehrere Festplatten (LVM oder RAID), wähle für jede ein Ziel. Ist es mit LUKS verschlüsselt, gib seine Passphrase ein.

Ohne BombVault nimmst du [restic, tar und dd](restore-images-with-restic.md).

## Ein Abbild testen {#check}

**Abbild prüfen** liest es zurück und prüft die Partitionstabelle, eine Stichprobe von Blöcken und die Startdateien. **Starttest** startet es als vorübergehende VM auf deinem Server und hält ein Bild vom Bildschirm fest.
