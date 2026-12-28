# Exporte

Ein Export ist eine einfache Kopie, für die du weder BombVault noch restic brauchst.

| Was du willst | Wo |
|---|---|
| Den Container oder die VM, wie sie gerade sind | **Mehr > Container exportieren** oder **VM exportieren** auf der Seite des Eintrags |
| Eine gespeicherte Sicherung als tar, zip oder restic-Repository | Im Menü einer Sicherung unter **Exportieren** |
| Jede Flash-Sicherung als ZIP | **Flash-ZIP-Export** im Tab **Einstellungen** beim Flash |

![Das Fenster zum Exportieren einer Sicherung mit Format und Ordner auf dem Server.](assets/screenshots/backups/export-dark.png#only-dark)
![Das Fenster zum Exportieren einer Sicherung mit Format und Ordner auf dem Server.](assets/screenshots/backups/export-light.png#only-light)

Ein VM-Export liegt auf dem Server im Ordner `export` neben den Sicherungen der Container, auf Unraid meist `/mnt/user/bombvault/export`. So holst du die VM zurück:

1. Schalte die VM aus, falls es sie noch gibt. Ihre Platten werden überschrieben.
2. Enden die Dateien auf `.age`, [öffne sie zuerst](#exports).
3. Führe im Terminal des Servers in diesem Ordner das aus. `/mnt` ist dabei dein Host Data:

    ```bash
    tar -xzf <Name>.tar.gz -C /mnt
    virsh define <Name>.xml
    ```

Virtuelle Platten, die als ZFS-Volume (zvol) gespeichert sind, fehlen im Export. Die normale Sicherung enthält sie.

## Einen gesperrten Export öffnen {#exports}

Hast du ein Anmeldepasswort gesetzt, enden tar- und ZIP-Dateien auf `.age` und sind mit diesem Passwort gesperrt. Daneben liegt eine Schlüsseldatei namens `open-with-password-….key`. Bewahr sie zusammen mit der exportierten Datei auf.

1. Installiere [age](https://age-encryption.org) 1.3 oder neuer.
2. Öffne ein Terminal in dem Ordner mit den beiden Dateien. Führe das mit deinen Dateinamen aus und tippe dein Passwort ein:

    ```bash
    age -d -i open-with-password-1a2b3c4d.key -o plex.tar.gz plex.tar.gz.age
    ```

Nach einem Passwortwechsel öffnen sich ältere Exporte weiter mit ihrer eigenen Schlüsseldatei und dem alten Passwort. Ohne Anmeldepasswort sind Exporte ganz normale Dateien.

Für den Export einer Flash-Sicherung oder einer Selbstsicherung brauchst du ein Anmeldepasswort, denn beide enthalten Schlüssel.
