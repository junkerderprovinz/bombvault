# Desktop-App

Die Desktop-App sichert Ordner auf einem Computer mit Windows, Linux oder macOS. Unter Windows und Linux kann sie auch [Abbilder ganzer Festplatten](desktop-images.md) erstellen.

## Installieren {#install}

| System | Datei |
|---|---|
| Windows 10 und 11 | [Installationsprogramm](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-windows-installer.exe) |
| Windows 11 auf ARM | [Installationsprogramm](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-windows-arm64-installer.exe) |
| Linux, x86-64 | [AppImage](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-x86_64.AppImage) oder [Flatpak](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-amd64.flatpak) |
| Linux, ARM64 | [AppImage](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-aarch64.AppImage) oder [Flatpak](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-arm64.flatpak) |
| macOS 11 oder neuer, Apple Silicon | [Disk-Image](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-macos-arm64.dmg) |
| macOS 11 oder neuer, Intel | [Disk-Image](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-macos-x86_64.dmg) |

Ob ein Download heil angekommen ist, zeigt seine Prüfsumme. Lass sie dir im Terminal ausgeben und vergleiche sie mit der Zeile in [SHA256SUMS](https://github.com/junkerderprovinz/bombvault/releases/latest/download/SHA256SUMS): unter Windows mit `certutil -hashfile <file> SHA256`, unter Linux mit `sha256sum <file>`, unter macOS mit `shasum -a 256 <file>`.

=== "Windows"

    Starte das Installationsprogramm und bestätige die Abfrage für Administratoren. Setze den Haken bei **BombVault beim Anmelden im Infobereich starten**. Ohne Fenster installierst du in der Eingabeaufforderung mit `bombvault-windows-installer.exe /S`.

    Dabei wird auch [WinFsp](https://github.com/winfsp/winfsp) (GPLv3) installiert, das Festplattenabbilder als Laufwerke öffnet. Du kannst den Haken dafür entfernen.

=== "Linux AppImage"

    Du brauchst GTK 3 und WebKitGTK 4.1.

    ```sh
    chmod +x bombvault-linux-x86_64.AppImage
    ./bombvault-linux-x86_64.AppImage
    ```

    Damit es beim Anmelden startet, führe einmal `./bombvault-linux-x86_64.AppImage install-unit` aus. Wiederhole das, wenn du die Datei verschiebst.

=== "Flatpak"

    ```sh
    flatpak install --user ./bombvault-linux-amd64.flatpak
    flatpak run io.github.junkerderprovinz.bombvault
    ```

    Hänge `install-unit` an die zweite Zeile an, damit die App beim Anmelden startet. Das Flatpak kann keine Festplattenabbilder erstellen, keinen Rettungsstick schreiben und keine Ordner lesen, die nur ein Administrator lesen darf. Es erreicht deinen persönlichen Ordner, `/media`, `/run/media` und `/mnt`.

=== "macOS"

    1. Ziehe BombVault in den Ordner **Programme** und öffne es. macOS blockiert die App, weil sie nicht von Apple signiert ist.
    2. Öffne **Systemeinstellungen > Datenschutz & Sicherheit** und klicke auf **Dennoch öffnen**.

    Für geschützte Ordner erlaube dort auch den **Festplattenvollzugriff**. Damit die App beim Anmelden startet, führe einmal `/Applications/BombVault.app/Contents/MacOS/BombVault install-unit` aus.

Die App aktualisiert sich nicht selbst, außer als Flatpak mit `flatpak update`. **Einstellungen > Info** sagt dir, wenn es eine neue Version gibt. Installiere sie einfach über die alte.

## Die erste Sicherung {#first-start}

1. Wähle **Nur dieser Computer** oder **Mit meinem Server verbinden**.
2. Füge auf der Seite **Sicherung** einen Ordner hinzu.
3. Stelle den **Plan für alle Ordner** ein.
4. Füge unter **Speicherorte** einen zweiten Ort hinzu, etwa eine USB-Festplatte oder einen Server.

!!! warning "Der erste Speicherort liegt auf diesem Computer"
    Ohne zweiten Speicherort nimmt eine kaputte Festplatte die Sicherungen mit.

Schließt du das Fenster, bleibt BombVault im Infobereich, wo du **Jetzt sichern** und **Beenden** findest. War der Computer aus, wird eine verpasste Sicherung etwa zwei Minuten nach dem Start nachgeholt. Unter Windows verbinde eine Netzwerkfreigabe als Laufwerk, bevor du darauf einen Ordner auswählst.

## Dateien zurückholen {#restore}

Öffne **Wiederherstellung**, klicke auf den Ordner und wähle dann die Sicherung und die Dateien. Sie landen in `BombVault/Restored` in deinem persönlichen Ordner, es wird also nichts überschrieben.

**Der Computer ist verloren?** Zwei Dinge bringen deine Dateien zurück: ein zweiter Speicherort, denn der erste ist mit dem Computer weg, und das Recovery-Kit. Hast du diesen zweiten Speicherort, lade das Kit unter **Einstellungen > Wiederherstellung** herunter und bewahre es nicht auf diesem Computer auf. Der Schlüssel zu deinen Sicherungen steckt darin, ein Passwort brauchst du also nicht.

1. Installiere BombVault auf dem neuen Computer und wähle **Ich habe schon Sicherungen**. Später findest du dasselbe unter **Wiederherstellung** bei **Computer verloren oder neu aufgesetzt?** Mach das, bevor dieser Computer seine erste eigene Sicherung anlegt.
2. Liegen deine Sicherungen auf einer USB-Festplatte, schließ sie an, mit demselben Laufwerksbuchstaben oder Pfad wie vorher. Wähle **Ich habe das Recovery-Kit** und dann die Datei. Fragt BombVault auch nach einem Speicherort, der auf dem Laufwerk des alten Computers lag, klicke auf **Ohne weitermachen**.
3. Du siehst jeden Ordner aus deinen Sicherungen. Schalte aus, was du nicht brauchst. Der Rest landet in `BombVault/Restored`, wenn du den **Zielordner** eines Eintrags nicht änderst. Klicke auf **Zurückholen**.

Die Einträge bleiben auf der Seite **Wiederherstellung** stehen. Öffne dort einen, wenn du eine ältere Sicherung oder eine einzelne Datei brauchst. Liegen deine Sicherungen auf einer USB-Festplatte, schließ sie vorher an.

Soll ein Ordner wieder gesichert werden, öffne ihn auf der Seite **Sicherung**. Trage in seinem Tab **Einstellungen** den Ordner ein und schalte **Im Zeitplan** an. Deine alten Pläne kommen nicht zurück, stelle also auch den **Plan für alle Ordner** neu ein.

## Programme {#programs}

Klick auf der Seite **Sicherung** auf **Hinzufügen** und wähle **Ein Programm**. BombVault zeigt dir die Programme, die es auf diesem Computer gefunden hat. Wähl eins aus, dann trägt BombVault den Ordner ein und lässt weg, was das Programm von selbst neu anlegt, zum Beispiel den Zwischenspeicher. Klick danach auf **Anlegen**. Das Programm gehört jetzt zum **Plan für alle Ordner**, und **Jetzt sichern** startet die erste Sicherung sofort. Auf der Seite **Sicherung** haben deine Programme eine eigene Karte, **Programme**. Bei diesen Browsern und Mailprogrammen ist das Wiederherstellen von Hand ausprobiert:

- Browser: Firefox, LibreWolf, Waterfox, Floorp, Zen, Google Chrome, Chromium, Microsoft Edge, Brave, Vivaldi, Opera und Opera GX.
- Mailprogramme: Thunderbird, Betterbird und Mailspring.

Diese Programme speichern deine Daten in einem oder mehreren Profilen. Liegt ein Profil in einem anderen Ordner, sagt dir BombVault das. Klick dann noch einmal auf **Hinzufügen** und wähle dafür **Einen Ordner**. Genauso machst du es, wenn du deine Post in Thunderbird selbst an einen anderen Ort gelegt hast, sonst fehlt sie in der Sicherung.

**Dein Programm fehlt in der Liste?** Starte es einmal, damit es seinen Ordner anlegt, und schau noch einmal nach. Fehlt es immer noch, klick auf **Hinzufügen**, wähle **Einen Ordner** und such den Ordner des Programms selbst aus. Er heißt meist wie das Programm oder sein Hersteller und liegt in deinem persönlichen Ordner:

- Windows: unter `AppData\Roaming` oder `AppData\Local`
- macOS: unter `Library/Application Support`
- Linux: unter `.config` oder `.local/share`, bei einem Flatpak unter `.var/app`, bei einem Snap unter `snap`

Unter Linux sieht das Flatpak von BombVault keine Programme, die ebenfalls als Flatpak installiert sind. Nimm dafür das AppImage von BombVault.

### Alle anderen Programme {#programs-other}

Bei den anderen Programmen schaut BombVault nach, was auf diesem Computer installiert ist und was in der Liste von [Mackup](https://github.com/lra/mackup) steht, einem freien Werkzeug, das von vielen Programmen weiß, wo sie ihre Einstellungen speichern. Ihren Ordner erkennt es am Namen. Das Wiederherstellen hat bei ihnen noch niemand ausprobiert, und das steht auch im Formular. Schau vor dem **Anlegen** nach, ob der Ordner wie das Programm oder sein Hersteller heißt.

- **Windows:** alles aus der Liste der installierten Apps, was einen Ordner oder einen Eintrag im Startmenü hat, und Apps aus dem Microsoft Store.
- **macOS:** die Apps in den Ordnern **Programme** und die Programme aus der Liste von Mackup. Apps von Apple sind nur dabei, wenn sie einen Ordner haben. Apps, die ihre Daten in `Library/Containers` speichern, fehlen, denn macOS schützt diesen Ordner vor anderen Programmen. Viele Apps speichern Einstellungen auch in einer `.plist`-Datei in `Library/Preferences`, und die gehört nicht zu ihrem Ordner.
- **Linux:** die Programme aus deinem Anwendungsmenü, Flatpaks, Snaps und die Programme aus der Liste von Mackup. Einstellungen, Systemwerkzeuge und Programme fürs Terminal sind nur dabei, wenn sie in der Liste stehen. Programme für GNOME, KDE oder einen anderen Desktop sind nur dabei, wenn sie einen Ordner haben. Hast du BombVault als Flatpak installiert, sieht es Programme nicht, die für alle Benutzer installiert sind, außer sie stehen in der Liste. Ein Snap speichert einen Teil seiner Daten in einem Ordner mit der Nummer der Version. Nach einem Update des Snaps liegen wiederhergestellte Einstellungen vielleicht noch im Ordner der älteren Version.

Findet BombVault zu einem Programm keinen Ordner, wählst du ihn mit **Ordner durchsuchen** aus. Er liegt an einem der Orte, die unter **Dein Programm fehlt in der Liste?** stehen.

Bei diesen Programmen lässt BombVault nur Zwischenspeicher und Sperrdateien weg. Ob eins offen ist, merkt es nicht. Schließ das Programm deshalb vor jeder Sicherung, auch vor einer geplanten, denn offene Dateien können fehlen oder unvollständig sein. Schließ es auch vor dem Wiederherstellen, selbst wenn es nur im Hintergrund läuft. Sonst überschreibt es vielleicht die wiederhergestellten Dateien. Kennt BombVault weitere Orte, an denen das Programm etwas speichert, stehen sie im Formular. Füg sie danach über **Einen Ordner** hinzu. Gespeicherte Passwörter und Anmeldungen funktionieren auf einem anderen Computer vielleicht nicht.

Ein Ordner, den mehrere Programme nutzen, fehlt in der Auswahl, zum Beispiel `.ssh` in deinem persönlichen Ordner. Auch deine eigenen Dokumente, etwa deine Notizen in Obsidian, liegen meist nicht im Ordner des Programms. Füg beides über **Einen Ordner** hinzu.

### Was bei Browsern und Mailprogrammen zurückkommt {#programs-limits}

Firefox, LibreWolf, Waterfox, Floorp, Zen, Thunderbird und Betterbird kommen vollständig zurück, auch auf einem anderen Computer. Gespeicherte Passwörter, Lesezeichen und E-Mails sind dabei. Nur Kartennummern, die du im Browser gespeichert hast, musst du dort vielleicht neu eingeben. Während der Sicherung können diese Programme offen bleiben.

Chrome, Chromium, Edge, Brave, Vivaldi, Opera und Opera GX binden gespeicherte Passwörter an den Computer, auf dem du sie gespeichert hast. Dasselbe gilt für das, was dich auf Webseiten angemeldet hält. Auf demselben Computer kommt alles zurück. Auf einem anderen bekommst du Lesezeichen und den Browserverlauf, meldest dich aber auf Webseiten neu an und musst vielleicht deine Erweiterungen wieder einschalten. Ziehst du auf einen neuen Computer um, exportier vorher die Passwörter in den Passworteinstellungen des alten Browsers und importier die Datei im neuen.

Unter Windows schließt du diese Browser und Mailspring vor jeder Sicherung, auch vor einer geplanten. Solange eins davon offen ist, kann BombVault deine offenen Tabs nicht lesen und auch nicht das, was dich angemeldet hält. Die Sicherung läuft trotzdem, und bei ihrem Eintrag in BombVault steht, dass Dateien fehlen. Unter Linux und macOS können sie offen bleiben.

Mailspring fragt auf einem anderen Computer noch einmal nach den Passwörtern deiner Mailkonten.

### Zurückholen {#programs-restore}

Schließ das Programm und öffne **Wiederherstellung**. Klick auf den Eintrag des Programms, wähle eine Sicherung und dann **Original ersetzen**. Der Ordner, den du jetzt hast, geht dabei nicht verloren: BombVault benennt ihn vorher um und zeigt dir, wo er liegt. Sein neuer Name endet auf `.bombvault-before-restore`. Läuft alles, kannst du ihn löschen. Willst du doch zu ihm zurück, schließ das Programm, lösch im Dateimanager den wiederhergestellten Ordner und entfern beim anderen `.bombvault-before-restore` aus dem Namen.

Bei den Browsern und Mailprogrammen von oben benennt BombVault den Ordner immer um. Bei einem anderen Programm tut es das nicht, wenn du den Ordner selbst ausgesucht hast. Die wiederhergestellten Dateien ersetzen dann die mit demselben Namen, alle anderen bleiben.

**Auf einem neuen Computer** sagst du BombVault, wo das Programm dort seinen Ordner hat. Hast du den alten noch, klick dort ein letztes Mal auf **Jetzt sichern** und warte, bis die Sicherung auch an deinem zweiten Speicherort liegt.

1. Starte das Programm auf dem neuen Computer einmal und schließ es wieder, damit es seinen eigenen Ordner anlegt.
2. Installiere BombVault und klick beim ersten Start auf **Überspringen**. Klick auf der Seite **Sicherung** auf **Hinzufügen**, wähle **Ein Programm** und dann das Programm. Merk dir, was im Feld **Ordner** steht, und klick auf **Abbrechen**.
3. Verschieb alles aus diesem Ordner an einen anderen Ort, damit sich alte und neue Dateien nicht mischen. Bei einem Browser oder Mailprogramm kannst du dir das sparen, dort benennt BombVault den neuen Ordner wie oben selbst um. Das gilt auch für jedes andere Programm, dessen Sicherung mit BombVault 10.10.2 oder neuer entstanden ist.
4. Öffne **Wiederherstellung**, klick auf **Computer verloren oder neu aufgesetzt?** und mach mit Schritt 2 unter [Dateien zurückholen](#restore) weiter. Sobald du dort deine Ordner in der Liste siehst, trag als **Zielordner** des Programms den Ordner ein, den du dir gemerkt hast.

## Mit deinem Server verbinden {#join}

1. Öffne auf dem Server **Einstellungen > Instanzen > Öffnen**. Wähle **Hinzufügen > Computer** und klicke auf **Phrase zeigen**. Beim ersten Mal heißt der Knopf **Phrase generieren**.
2. Wähle in der Desktop-App **Mit meinem Server verbinden**, oder später **Einstellungen > Kopplung > Phrase eingeben**. Gib die zwölf Wörter ein.
3. Klicke auf dem Server auf **Weiter**. Lass **Von diesem Server planen lassen** an, wenn der Server festlegen soll, was, wann und wohin der Computer sichert. Siehe [Knoten](nodes.md#add).

**Verbindung trennen** in der App beendet das.

## Abbilder ganzer Festplatten {#images}

Wie du ein Abbild erstellst, zurückschreibst und einen Rettungsstick machst, steht unter [Festplattenabbilder](desktop-images.md).

## Wo die Dateien liegen {#files}

| | Windows | Linux | macOS |
|---|---|---|---|
| Daten | `%LOCALAPPDATA%\BombVault Desktop\Data` | `~/.local/state/bombvault-desktop` | `~/Library/Application Support/BombVault/Data` |
| Sicherungen | `%LOCALAPPDATA%\BombVault Desktop\Backups` | `~/.local/share/bombvault-desktop` | `~/Library/Application Support/BombVault/Backups` |
| Schlüssel | Anmeldeinformationsverwaltung | Secret Service, etwa KWallet | Schlüsselbund |

Ohne Schlüsselspeicher steht der Schlüssel in `app.key`: unter Windows im Datenordner, unter Linux in `~/.config/bombvault-desktop` und unter macOS in `BombVault/Config`. Das Flatpak legt alles in `~/.var/app/io.github.junkerderprovinz.bombvault` ab.

**BombVault startet nicht und vermisst seinen Schlüssel?** Entsperre den Schlüsselspeicher oder lege `app.key` zurück.

## Deinstallieren {#uninstall}

| System | So geht es |
|---|---|
| Windows | **Einstellungen > Apps** |
| AppImage | `./bombvault-linux-x86_64.AppImage uninstall-unit`. Hast du Festplattenabbilder erstellt, danach auch `./bombvault-linux-x86_64.AppImage uninstall-imager`. Beende BombVault und lösche die Datei. |
| Flatpak | `flatpak run io.github.junkerderprovinz.bombvault uninstall-unit`, dann `flatpak uninstall io.github.junkerderprovinz.bombvault` |
| macOS | `/Applications/BombVault.app/Contents/MacOS/BombVault uninstall-unit` im Terminal. Beende die App und ziehe sie in den Papierkorb. |

Deine Sicherungen und der Schlüssel bleiben, eine neue Installation macht also dort weiter, wo du aufgehört hast.

!!! danger "Flatpak: Lösche nicht die Daten der App"
    `flatpak uninstall --delete-data` löscht auch den Schlüssel und jede Sicherung im eigenen Ordner der App.
