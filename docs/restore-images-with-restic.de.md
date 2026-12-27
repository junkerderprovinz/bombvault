# Ein Abbild mit restic wiederherstellen

Ein [Festplattenabbild](desktop-images.md) kannst du mit `restic`, `tar` und `dd` zurückschreiben, unter Linux oder Windows, auch wenn es BombVault nicht mehr gibt. Hast du BombVault noch, ist [Zurückschreiben](desktop-images.md#write-back) einfacher, weil es Partitionen vergrößern und den Start reparieren kann.

!!! danger "Die Zielplatte wird überschrieben"
    Prüfe Name und Größe der Festplatte zweimal, bevor du schreibst.

## Unter Linux wiederherstellen {#linux}

Starte ein Linux-Live-System oder die Shell des Rettungssticks. Du brauchst `restic` und `tar` und eine Zielplatte, die mindestens so groß ist wie die ursprüngliche.

1. Gib das Repository und sein Passwort an. Im [Recovery-Kit](recovery-kit.md) stehen das Passwort und deine Speicherorte:

    ```sh
    export RESTIC_REPOSITORY=/mnt/backup/images
    export RESTIC_PASSWORD_FILE=/root/restic-password
    ```

2. Suche den Snapshot. Nimm den neuesten, dessen Tag mit `disk:` beginnt, nicht mit `disk-partial:`:

    ```sh
    restic snapshots
    restic ls <snapshot> /
    ```

    `restic ls` zeigt für jede Festplatte einen Ordner, zum Beispiel `/SNA`. Wiederhole die nächsten Schritte für jede Festplatte.

3. Prüfe, dass das Ziel nicht kleiner ist. Setze deine Festplatte für `/dev/sdX` ein:

    ```sh
    restic dump <snapshot> /SNA/bombvault-disk.json | jq .size
    lsblk -b -d -o NAME,SIZE,MODEL /dev/sdX
    ```

4. Schreibe das Abbild:

    ```sh
    restic dump <snapshot> /SNA/seg | tar -xO | dd of=/dev/sdX bs=4M conv=fsync status=progress
    ```

5. Lies die neue Partitionstabelle ein:

    ```sh
    partprobe /dev/sdX
    sgdisk -p /dev/sdX
    ```

6. Ziehe den Stick ab und starte den Computer von der Festplatte.

So schreibst du stattdessen in eine Datei, zum Beispiel für eine virtuelle Maschine:

```sh
truncate -s <size> disk.img
restic dump <snapshot> /SNA/seg | tar -xO | dd of=disk.img bs=4M conv=notrunc,sparse
```

## Unter Windows wiederherstellen {#windows}

Auch für Windows-Platten klappt der Linux-Weg von oben, mit einem Live-Stick, am besten.

Unter Windows brauchst du `restic.exe` von [restic.net](https://restic.net) und einen zweiten Computer oder Windows PE. Auf eine Festplatte, die Windows gerade nutzt, lässt es dich nicht schreiben.

1. Speichere das als `write-disk.ps1`. Es schreibt das Abbild auf die Festplatte:

    ```powershell
    param([Parameter(Mandatory)][string]$Target)
    $in = [Console]::OpenStandardInput()
    $out = New-Object System.IO.FileStream($Target, [IO.FileMode]::OpenOrCreate, [IO.FileAccess]::Write, [IO.FileShare]::ReadWrite, 4096, [IO.FileOptions]::WriteThrough)
    $buf = New-Object byte[] (4MB)
    $total = 0L
    while ($true) {
        $n = 0
        while ($n -lt $buf.Length) {
            $r = $in.Read($buf, $n, $buf.Length - $n)
            if ($r -le 0) { break }
            $n += $r
        }
        if ($n -eq 0) { break }
        $out.Write($buf, 0, $n)
        $total += $n
        if ($n -lt $buf.Length) { break }
    }
    $out.Flush()
    $out.Dispose()
    [Console]::Error.WriteLine("wrote $total bytes to $Target")
    ```

2. Öffne eine Eingabeaufforderung als Administrator. PowerShell würde die Daten unterwegs beschädigen. Suche den Snapshot:

    ```bat
    set RESTIC_REPOSITORY=D:\backup\images
    set RESTIC_PASSWORD_FILE=C:\restic-password.txt
    restic snapshots
    restic ls <snapshot> /
    ```

3. Finde die Nummer der Zielplatte und leere sie. Vergleiche die Nummer mit der Größe in der Liste:

    ```bat
    diskpart
    list disk
    select disk 2
    clean
    exit
    ```

4. Schreibe das Abbild:

    ```bat
    restic dump <snapshot> /SNA/seg | tar -xOf - | powershell -NoProfile -ExecutionPolicy Bypass -File write-disk.ps1 -Target \\.\PhysicalDrive2
    ```

5. Öffne `diskpart` noch einmal und führe `rescan` aus.

## Größere oder zweite Festplatte {#bigger-disk}

- **Größere Festplatte:** Der zusätzliche Platz ist zunächst nicht zugeordnet. Unter Linux führst du `sgdisk -e /dev/sdX` aus und vergrößerst dann die letzte Partition, zum Beispiel mit `growpart` und `resize2fs`. Unter Windows nimmst du die Datenträgerverwaltung.
- **Kopie neben dem Original:** Beide Festplatten haben dieselben IDs, deshalb nimmt Windows die zweite offline. Führe `sgdisk -G /dev/sdX` aus, bevor du beide an einen Computer hängst. Mach das nicht mit einer Festplatte, von der du Windows starten willst, denn die Starteinträge nutzen die alten IDs.

## Was im Snapshot steckt {#layout}

```text
/bombvault-disks.json            the disks of the set
/<disk>/bombvault-disk.json      size and segment size of this disk
/<disk>/layout/head.bin          the first 34 sectors, with the partition table
/<disk>/layout/tail.bin          the last 33 sectors, with the backup GPT
/<disk>/layout/layout.json       partitions as BombVault read them
/<disk>/seg/000/00000000         segment 0 of the disk
/<disk>/seg/000/00000001         segment 1, and so on
```

- `<disk>` ist die Seriennummer der Festplatte. Für jede Festplatte gibt es einen Ordner.
- Die Segmente in Namensreihenfolge ergeben die ganze Festplatte, samt Partitionstabelle. Ein Segment ist bei Festplatten bis 512 GiB 8 MiB groß, darüber größer.
- Platz, den die Dateisysteme nicht genutzt haben, kommt als Nullen zurück.
