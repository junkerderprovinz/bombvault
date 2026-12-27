# Festplattenabbilder

Ein Abbild enthält eine ganze Festplatte mit allen Partitionen, sodass du auch einen Computer zurückholst, der nicht mehr startet. Das geht unter Windows und mit dem Linux-AppImage.

## Ein Abbild erstellen {#images}

1. Öffne **Sicherung > Abbilder**.
2. Klicke einmal auf **Einrichten**. BombVault installiert dabei ein kleines Hilfsprogramm, weil das Lesen einer Festplatte Administratorrechte braucht.
3. Wähle die Festplatten und lege einen Plan fest.

Nach dem ersten Abbild werden nur geänderte Blöcke gespeichert. Läuft der Computer auf Akku, wartet der Lauf.

Unter Windows kann nur ein Administrator das Hilfsprogramm einrichten.

## Einen Rettungsstick erstellen {#rescue}

**Rettungsmedium** schreibt BombVault Rescue auf einen USB-Stick oder speichert es als ISO. Mach das, bevor du es brauchst. Ein Computer, der vom Stick startet, kann ein Abbild auf seine eigene Systemplatte zurückschreiben oder einzelne Dateien herauskopieren.

Deine Sicherungen findet er mit den zwölf Wörtern und dem Wiederherstellungscode oder mit einer Recovery-Kit-Datei. Du kannst ihm auch eine lokale Festplatte, SMB, einen rest-server oder S3 angeben.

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
- Bei Linux mit LVM oder RAID über mehrere Festplatten wählst du für jede Festplatte ein Ziel. LUKS fragt nach seiner Passphrase.

Ohne BombVault nimmst du [restic, tar und dd](restore-images-with-restic.md).

## Ein Abbild testen {#check}

**Abbild prüfen** liest es zurück und prüft die Partitionstabelle, eine Stichprobe von Blöcken und die Startdateien. **Starttest** startet es als vorübergehende VM auf deinem Server und hält ein Bild vom Bildschirm fest.
