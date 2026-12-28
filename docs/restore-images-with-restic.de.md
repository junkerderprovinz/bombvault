# Ein Abbild mit restic wiederherstellen

Ein [Festplattenabbild](desktop-images.md) kannst du mit `restic`, `tar` und `dd` zurückschreiben, unter Linux oder Windows, auch wenn es BombVault nicht mehr gibt. Hast du BombVault noch, ist [Zurückschreiben](desktop-images.md#write-back) einfacher, weil es Partitionen vergrößern und den Start reparieren kann.

!!! danger "Die Zielplatte wird überschrieben"
    Prüfe Name und Größe der Festplatte zweimal, bevor du schreibst.

## Unter Linux wiederherstellen {#linux}

Starte den Computer mit einem Linux-Live-System, also einem Linux, das direkt vom USB-Stick läuft. Öffne dort ein Terminal als root. Unter Ubuntu und Debian installierst du die nötigen Programme mit `apt update && apt install -y restic jq gdisk parted cifs-utils`. Die Zielplatte muss mindestens so groß sein wie die ursprüngliche.

1. Lege eine Datei mit dem restic-Passwort aus dem [Recovery-Kit](recovery-kit.md) an:

    ```sh
    echo '<password>' > /root/restic-password
    export RESTIC_PASSWORD_FILE=/root/restic-password
    ```

    Das Kit nennt auch den Ort deiner Abbilder und die Anmeldedaten dafür. Führe nur die Zeilen aus, die zu diesem Ort passen, mit deinen Angaben:

    ```sh
    # Folder on a connected disk
    export RESTIC_REPOSITORY=/mnt/backup/images

    # Network share
    mkdir -p /mnt/backup
    mount -t cifs //192.168.1.10/backups /mnt/backup -o username=<user>
    export RESTIC_REPOSITORY=/mnt/backup/images

    # rest-server
    export RESTIC_REST_USERNAME=<user> RESTIC_REST_PASSWORD=<password>
    export RESTIC_REPOSITORY=rest:http://192.168.1.10:8000/bombvault/images

    # S3
    export AWS_ACCESS_KEY_ID=<key> AWS_SECRET_ACCESS_KEY=<secret>
    export RESTIC_REPOSITORY=s3:https://s3.example.com/bucket/images
    ```

2. Suche den Snapshot. Nimm den neuesten, dessen Tag mit `disk:` beginnt, nicht mit `disk-partial:`:

    ```sh
    restic snapshots
    restic ls <snapshot> /
    ```

    Setze für `<snapshot>` die ID aus der ersten Spalte ein. `restic ls` zeigt für jede Festplatte einen Ordner, zum Beispiel `/SNA`. Wiederhole die nächsten Schritte für jede Festplatte.

3. Prüfe, ob das Ziel groß genug ist. `lsblk` allein zeigt dir alle Festplatten. Setze deine für `/dev/sdX` ein. Die Zahl unter `SIZE` darf nicht kleiner sein als die Zahl aus der ersten Zeile:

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

Am besten nimmst du auch für eine Windows-Platte den Linux-Weg von oben.

Willst du es unter Windows machen, brauchst du `restic.exe` von [restic.net](https://restic.net). Auf die Festplatte, von der Windows gerade läuft, kannst du nicht schreiben. Schließe die Zielplatte deshalb an einen zweiten Computer an, oder starte von einem USB-Stick mit Windows PE, einem kleinen Windows für Reparaturen.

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

2. Öffne die Eingabeaufforderung als Administrator und wechsle mit `cd /d <folder>` in den Ordner mit `restic.exe` und `write-disk.ps1`. Nimm nicht PowerShell, das würde die Daten unterwegs beschädigen. Setze deinen Speicherort und deine Passwortdatei ein und suche den Snapshot wie unter Linux:

    ```bat
    set RESTIC_REPOSITORY=D:\backup\images
    set RESTIC_PASSWORD_FILE=C:\restic-password.txt
    restic snapshots
    restic ls <snapshot> /
    ```

3. Lass dir die Festplatten anzeigen und suche deine Zielplatte an ihrer Größe:

    ```bat
    diskpart
    list disk
    ```

4. Leere die Zielplatte. Setze ihre Nummer statt `2` ein, denn `clean` löscht die gewählte Platte sofort und ohne Rückfrage:

    ```bat
    select disk 2
    clean
    exit
    ```

5. Schreibe das Abbild. Auch bei `PhysicalDrive2` setzt du die Nummer deiner Platte ein:

    ```bat
    restic dump <snapshot> /SNA/seg | tar -xOf - | powershell -NoProfile -ExecutionPolicy Bypass -File write-disk.ps1 -Target \\.\PhysicalDrive2
    ```

6. Öffne `diskpart` noch einmal und führe `rescan` aus.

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
