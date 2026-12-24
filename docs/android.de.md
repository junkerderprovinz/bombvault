# Android-App

Die Android-App kann zweierlei, und du kannst eins davon nutzen oder beides. Sie sichert das Handy selbst mit seinen Apps und Ordnern, und sie steuert die BombVault-Instanzen deiner Gruppe. Beim ersten Öffnen fragt sie, ob du **Dieses Handy sichern**, **Eine Instanz fernsteuern** oder beides möchtest. Das andere kannst du später in den Einstellungen ergänzen.

Unten findest du die Reiter **Übersicht**, **Sichern**, **Wiederherstellen**, **Verlauf** und **Instanzen**. Die Übersicht zeigt die letzte und die nächste Sicherung, wie es deinen Instanzen geht und unter **Das braucht dich**, was noch offen ist, zum Beispiel ein Wiederherstellungsschlüssel, den du noch nicht aufgeschrieben hast.

## Die App besorgen {#install}

- **Einstellungen, Apps:** Die Karte der Android-App bietet die APK für die Version, die dein Server betreibt, mit einem QR-Code zum Scannen vom Handy, und verlinkt den F-Droid-Eintrag.
- **APK:** Jede Version hat auf ihrer Release-Seite `bombvault-android.apk`, und [dieser Link](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) lädt immer den neuesten Build herunter. Sie braucht Android 10 oder neuer, und Android fragt einmal, ob die App, mit der du die Datei öffnest, Apps installieren darf.
- **Google Play:** [BombVault auf Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Die App ist mit demselben Schlüssel signiert wie die APK, also lässt sich die eine über die andere installieren.
- **F-Droid:** [BombVault auf F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid baut die App aus dem Quellcode und signiert sie mit seinem eigenen Schlüssel, sodass eine neue Version ein paar Tage später dort ankommt. Um zwischen der F-Droid-App und der APK zu wechseln, deinstalliere zuerst die jeweils andere.

Koppele die App mit Servern ab Version 9.7.0. Ein Server mit einer älteren Version kann in derselben Gruppe sein, zeigt das Handy aber als gewöhnliche Instanz.

## BombVault auf dem Handy {#phone}

BombVault läuft auf dem Handy selbst und braucht dafür keinen Server. Nötig ist ein Handy mit 64-Bit-ARM. restic und rclone bringt die App mit, und jede Sicherung ist verschlüsselt.

Solange BombVault läuft, siehst du eine Benachrichtigung. Sie sorgt dafür, dass Android es nicht beendet. Nach einem Neustart des Handys startet BombVault von selbst wieder. Android fragt einmal, ob die App Benachrichtigungen senden darf.

### Speicherort {#storage}

Du wählst ihn unter **Einstellungen, Speicherort**:

- **Auf diesem Handy:** ein Ordner im Speicher des Handys, auf einer SD-Karte oder auf einem USB-Stick.
- **Im Netzwerk:** SMB, SFTP oder WebDAV.
- **In der Cloud:** Google Drive, OneDrive, Dropbox und andere mit einer Anmeldung im Browser, Dienste wie MEGA und Proton Drive mit deinen Zugangsdaten, andere mit einem API-Schlüssel oder Token aus deinem Konto und Nextcloud, ownCloud, OpenCloud, OxiCloud oder Seafile auf deinem eigenen Server. Nutzt dein Konto die Zwei-Faktor-Anmeldung, gibst du den Code bei MEGA, Proton Drive, iCloud Drive und Internxt einfach mit ein.
- **Objektspeicher:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift und viele mehr, dazu **Eigenes S3** für jeden anderen Dienst, der wie S3 arbeitet.

Bevor BombVault etwas speichert, probiert es die Verbindung aus. Eine falsche Adresse oder ein falsches Passwort fällt also sofort auf. Wird der Platz knapp, sagt dir das die Übersicht, und **Platz schaffen** listet die Sicherungen auf, die du löschen kannst. Geschützte Sicherungen und die neueste bleiben immer.

### Apps, Ordner und Pläne {#plans}

Unter **Sichern** wählst du die Apps und Ordner aus und was vom Handy sonst noch mitkommt: die gespeicherten WLANs, SMS, die Anrufliste und die Kontakte. Der Hauptplan sichert alles nach dem Zeitplan, den du einstellst. Auf Wunsch wartet er auf WLAN, auf das Ladegerät oder auf genug Akku. Dazu kannst du eigene Pläne für Apps, Ordner oder das Handy anlegen und einen, der die Sicherungen von Apps löscht, die du schon lange entfernt hast. Die Kachel **Jetzt sichern** in den Schnelleinstellungen startet eine Sicherung, ohne dass du die App öffnest.

Mit Root werden auch die Berechtigungen jeder App mitgesichert. Tippe eine App in der Liste an, wenn ihre Berechtigungen draußen bleiben sollen. Apps, die schon auf dem Handy waren, werden nicht gesichert. Auch sich selbst lässt BombVault aus, seine Einstellungen kommen von allein mit in die Sicherung.

SMS, Anrufliste und Kontakte brauchen ebenfalls Root, weil die App Android um keine dieser Berechtigungen bittet. Empfangene und gesendete Textnachrichten werden gesichert, Bilder und andere Anhänge nicht. Kontakte, die zu einem Konto gehören, etwa zu Google, kommen mit dessen Abgleich zurück, deshalb nimmt BombVault nur die mit, die allein auf dem Handy liegen. Kontaktgruppen bleiben außen vor.

Die letzten drei Sicherungen jeder App und alle Sicherungen eines Ordners bleiben erhalten, bis du im Plan eine eigene Zahl wählst. Unter **Verlauf** kannst du an eine Sicherung eine Notiz schreiben und sie schützen. Eine geschützte Sicherung bleibt, egal was die Zahl sagt.

Schlägt eine Sicherung fehl oder ist sie überfällig, meldet sich BombVault mit einer Benachrichtigung. Jede Art von Benachrichtigung kannst du in den Einstellungen der App unter Aussehen abschalten. Gehen deine Sicherungen auf einen Stick oder eine Karte und steckt sie gerade nicht, wartet eine fällige Sicherung und startet binnen einer Minute, sobald du sie einsteckst.

Mit Root hält BombVault eine App an, während es ihre Daten liest, damit sich mittendrin nichts ändert. Ab Android 13 behält die App ihre Wecker und geplanten Aufgaben. Auf älteren Versionen hält Android sie zurück, bis du die App wieder öffnest. Öffne dort also nach einer Sicherung einmal deinen Messenger und deinen Wecker.

### Zugriff {#access}

**Einstellungen, Zugriff** zeigt, was BombVault auf dem Handy darf:

- **Alle Dateien:** Ohne diese Erlaubnis sieht BombVault deine Ordner nicht. Android öffnet die Seite, auf der du sie gibst.
- **Root:** Android lässt keine App die Daten einer anderen lesen, deshalb werden ohne Root nur die Apps selbst gesichert. Mit Root kommen ihre Einstellungen, Konten und Spielstände mit, und auch die WLANs, SMS, Anrufliste und Kontakte. Dein Root-Manager fragt dich einmal, und auf derselben Seite schaltest du Root wieder aus. Manche Root-Manager, etwa APatch und KernelSU, fragen nicht. Erlaube BombVault dort zuerst in der App-Liste.
- **Shizuku:** installiert wiederhergestellte Apps ohne Root und ohne dich bei jeder einzeln zu fragen. Nach jedem Neustart des Handys startest du es selbst. Die App listet die Varianten auf, aus denen du wählen kannst, und öffnet die gewählte. Von [Shizuku](https://shizuku.rikka.app/download/) selbst kam das letzte Release im Mai 2025. Ableger, die weiter gepflegt werden, etwa [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) und [der von HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), funktionieren auch und passen besser zu neueren Android-Versionen.
- **Akku-Optimierung:** Schalte sie für BombVault aus, sonst beendet Android nachts womöglich eine Sicherung.
- **Hintergrundregeln des Handys:** Handys von Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung und Asus haben eigene Regeln für Apps im Hintergrund. Der Knopf bringt dich dorthin. Erlaube BombVault, sonst startet eine geplante Sicherung womöglich nicht.

### Wiederherstellungsschlüssel {#key}

Der Schlüssel besteht aus zwölf Wörtern. Schreib sie unter **Einstellungen, Wiederherstellungsschlüssel** auf Papier und bewahre den Zettel gut auf. Ohne sie kann niemand die Sicherung öffnen, wenn das Handy weg ist, auch du nicht. Bevor die App das abhakt, fragt sie dich nach drei der Wörter.

### Wiederherstellen {#restore}

Unter **Wiederherstellen** suchst du eine Sicherung aus und holst alles zurück, alle Apps, alle Ordner oder einzelne Einträge. Du entscheidest, welche Teile einer App zurückkommen und ob sie an den ursprünglichen Ort gehen oder in einen Ordner deiner Wahl. Ohne Root fragt Android bei jeder App nach, die es installiert, es sei denn, Shizuku läuft.

Die Daten einer App kommen genau so zurück, wie sie gesichert wurden, und was die App seitdem gespeichert hat, ist weg. Dateien in den gemeinsamen Ordnern einer App, etwa die Bilder eines Messengers, bleiben. WLANs kommen ab Android 11 zurück. SMS, Anrufe und Kontakte kommen zu dem dazu, was auf dem Handy ist, und nichts erscheint doppelt.

Läuft eine App auf diesem Handy nicht, sagt BombVault das, bevor du anfängst. Installierst du eine App neu, von der noch Daten in einer Sicherung liegen, bietet eine Benachrichtigung an, sie zurückzuholen. Dafür braucht es Root.

Mit Root kannst du auch die Geräte-ID der Apps übernehmen. Das Handy startet dann am Ende einmal neu.

### Umzug auf ein neues Handy {#move}

Installiere die App auf dem neuen Handy und tippe auf **Von einem alten Handy übernehmen**. Steck die SD-Karte oder den USB-Stick ein, oder verbinde dich mit dem Ort, an dem die Sicherung liegt. Gib dann die zwölf Wörter des alten Handys ein. BombVault zeigt, was es gefunden hat, und du holst alles oder eine Auswahl herüber, zusammen mit deinen Plänen und Einstellungen.

## Koppeln per QR-Code {#pairing}

1. Öffne auf einem beliebigen Server deiner Gruppe **Einstellungen, Kopplung** und wähle **Phrase zeigen**. Die zwölf Wörter erscheinen mit einem QR-Code daneben.
2. Öffne in der App **Einstellungen, Instanzen** und tippe auf **Instanz koppeln**. Mit **QR-Code scannen** liest das Handy den Code ein. Du kannst die Wörter auch einfügen oder eintippen. Beim ersten Öffnen des Scanners fragt Android nach der Kamera.
3. Das Handy wartet dann in der Karte **Wartet auf Freigabe** unter **Einstellungen, Kopplung** auf den Servern der Gruppe. Drück auf einem davon **Freigeben**. Die Wörter allein lassen kein neues Gerät herein, siehe [Instanzen koppeln](offsite-recovery.md#pairing).

Das Handy tritt der Gruppe wie eine weitere Instanz bei und bekommt jeden Server darin. Es liest über die Gruppe ohne Anmeldung, was auf jedem Server läuft, zu Hause direkt und unterwegs über das Relay. Wie die Gruppe selbst funktioniert, beschreibt [Instanzen koppeln](offsite-recovery.md#pairing).

Die App tritt der Gruppe über deren Relay bei, auch zu Hause. Steht das Relay deiner Instanzen auf **Selbstgehostet**, scanne den Code: Darin steckt die Adresse des Relays, in den zwölf Wörtern allein nicht. Bei **Diese Instanz** folgt das Handy deinen Instanzen auf dieses Relay und nimmt **ParleyPort**, solange das Relay ausfällt.

**Trennen** neben einer Instanz nimmt sie vom Handy. Entkoppelst du den letzten, verlässt das Handy die Gruppe.

## Unterwegs {#away}

Die App versucht es zuerst mit einem Server unter seiner eigenen Adresse. Antwortet die nicht, etwa im Mobilfunknetz, öffnet sie stattdessen die Oberfläche des Servers über das Relay der Gruppe. Ein Server der Gruppe, dessen Adresse die App noch nicht kennt, wird genauso geöffnet. Antworten weder die Adresse noch das Relay, steht der Server im Reiter **Instanzen** als **Nicht erreichbar**.

Über das Relay erreicht die Seite, was ein gekoppeltes Handy zu Hause erreicht, siehe unten. Das Anmelden mit dem Passwort und das Speichern von Dateien funktionieren nur unter der eigenen Adresse des Servers. Fortschrittsbalken aktualisieren sich alle zwei Sekunden statt fortlaufend. Die Dateien der Oberfläche bleiben nach dem ersten Besuch auf dem Handy, spätere Besuche laden also schneller. Ein Server älter als 10.0.0 öffnet sich nur unter seiner eigenen Adresse.

Die App nimmt eine Antwort nur an, wenn der Server sie mit dem Schlüssel signiert hat, den die App beim ersten Kennenlernen dieses Servers festgehalten hat. Antwortet der Server später mit einem anderen Schlüssel, zeigt dir die App den Fingerabdruck des neuen Schlüssels, und die Seite öffnet sich erst, nachdem du ihm vertraust.

## Instanzen wechseln {#switch}

Der Reiter **Instanzen** zeigt immer eine Instanz, mit ihren Jobs, den letzten Läufen und ob sie **Verbunden** oder **Nicht erreichbar** ist. Du kannst dort einen Job starten oder einen laufenden abbrechen. Hast du mehrere Instanzen, tippe oben auf den Namen, um zu wechseln.

Tippe auf **Ganze Oberfläche öffnen**, und die Seiten der Instanz erscheinen in einem eigenen Fenster, zu Hause direkt und sonst über das Relay. Der Zurück-Pfeil neben dem Namen der Instanz schließt es.

## Auf einem gekoppelten Handy angemeldet {#sign-in}

Ein mit deiner Gruppe gekoppeltes Handy öffnet jeden ihrer Server schon angemeldet. Bevor es eine Seite lädt, fragt es diesen Server über die Gruppe nach einer Sitzung, und ein Server gibt eine nur an ein Mitglied heraus, das ein Handy ist.

Ein gekoppeltes Handy bekommt nicht alles, was ein Passwort bekommt. Seine Sitzung reicht an eine feste Liste dessen, was die App zeigt: die Übersicht, die Läufe und das Aktivitätsprotokoll, die Sicherungen zum Ansehen, Starten, Prüfen und Wiederherstellen, die Anomalien, die Update-Prüfung und die Seite Instanzen zum Ansehen, ohne die empfangenen Repositories und Pull-Quellen ihrer Mitglieder. Auf den Seiten der Sicherungen und Einträge kann es außerdem einen Eintrag in den Zeitplan nehmen oder herausnehmen, ihn ablehnen, eine Sicherung mit einem Tag versehen, übrig gebliebene Snapshots eines ZFS-Baums entfernen und im Sicherungsspeicher nach Einträgen suchen. Einen Eintrag hinzuzufügen bleibt der Weboberfläche vorbehalten, weil der neue Eintrag aus den Ordnern des Servers gewählt wird. Speicherorte, ZFS-Server und Befehle kommen ohne ihre Adressen, Zugangsdaten und Geheimnisse zurück.

Eine Wiederherstellung, die das Original ersetzt, sichert vorher den heutigen Zustand: einen Container, eine VM, ein Ordner-Set, einen ganzen Compose-Stack mit seinem Projektordner, ein Flash-Plugin (gesichert wird der Flash) und einen Datenbank-Dump, der in die laufende Datenbank importiert wird (gesichert wird der Container). Schlägt diese Sicherung fehl, wird nichts ersetzt. Eine Wiederherstellung in einen Ordner und ein Datenbank-Dump, der in einen Ordner gespeichert wird, landen in einem neuen Ordner innerhalb des Ordners für Wiederherstellungen, der unter **Einstellungen, Wiederherstellung** eingestellt ist, und das Fenster bietet keinen anderen an.

Unter **Andere Quellen** öffnet **Aus einem alten Sicherungsordner** das Repository einer anderen Instanz mit ihrem Schlüssel oder Recovery-Kit. Ein Repository im Netz öffnet sich mit den Zugangsdaten, die du eingibst. Sie gelten nur für diese Sitzung und werden nie zurückgeschickt. Ein Ordner auf dem Server öffnet sich nur aus dem Ordner für Wiederherstellungen heraus, und jeder Eintrag kommt als Dateien in einem neuen Ordner dort zurück: Ein Container oder eine VM wird vom Handy aus nicht neu angelegt. **Aus dem Appdata.Backup-Plugin übernehmen** und **Jobs aus Duplicati, Duplicacy oder Borg** brauchen eine Anmeldung am Server selbst, weil sie Ordner überall auf dem Server lesen oder Speicherorte und Zugangsdaten anlegen.

Eine Anomalie, die auf dem Handy quittiert oder als erwartet markiert wurde, behält die alten Sicherungen, die sie zurückhält, bis sich jemand mit dem Passwort anmeldet und bei den geschlossenen Befunden **Alte Sicherungen nicht mehr zurückhalten** wählt. Schlüssel, das Recovery-Kit, Schlüsselhinterlegungen, Einstellungen und das Löschen von Sicherungen bleiben einer Anmeldung am Server selbst vorbehalten, und alles andere antwortet, dass es diese Anmeldung braucht. Über das Relay gilt dieselbe Liste, auch auf einem Server ohne Passwort.

Jedes Handy, das die Gruppe hereingelassen hat, meldet sich von selbst an, und dafür gibt es keinen Schalter. Ein Passwort-Reset meldet jedes Handy ab, und die Handys melden sich danach von selbst wieder an. Um ein Handy draußen zu halten, entferne es auf der Seite Instanzen.

## Zertifikate {#certificates}

Ein selbstsigniertes Zertifikat wird einmal über seinen SHA-256-Fingerabdruck als vertrauenswürdig eingestuft. Die App fragt danach, wenn du die ganze Oberfläche des Servers zum ersten Mal öffnest. Zeigt der Server später ein anderes, warnt dich die App und öffnet ihn erst, nachdem du dem neuen Zertifikat vertraust.

## Das Handy auf der Seite Instanzen {#instances}

Das Handy bekommt auf der Seite Instanzen jedes Servers der Gruppe eine eigene Karte, als Android-App gekennzeichnet und mit dem Namen, den das Handy in den Einstellungen von Android hat. Sie hat keine Bewertungskarte, weil das Handy seine eigenen Sicherungen für sich behält. **Entfernen** nimmt es von der Seite und beendet sofort seine Sitzung, genauso wie das Ausschalten von **Diese Instanz abfragen** unter **Überwachung** in seinen Details. **Entfernen** nimmt auch die Anmeldung zurück, die das Handy für den Empfangsserver dieses Servers bekommen hat. Seine Sicherungen dort bleiben, und sobald du das Handy wieder einschaltest, kann es sich über seine Übersicht am Empfangsserver anmelden. Schaltest du ein Handy nur aus, behält es diese Anmeldung. Das Handy kennt die Wörter weiter, taucht also wieder auf, wenn seine App sich öffnet, aber ausgeschaltet, und es bekommt keine Sitzung, bis jemand es einschaltet. Bei einem verlorenen Handy entferne seine Karte auf jedem Server, oder lass jede Instanz **Gruppe verlassen** und koppele sie mit neuen Wörtern neu. Das Verlassen der Gruppe nimmt auch die Anmeldungen aller ihrer Handys an den Empfangsservern zurück.

Ein Handy, das vor 10.0.0 gekoppelt wurde, beginnt bei seinem ersten Besuch nach dem Update, seine Aufrufe zu signieren, und jeder Server behält den ersten Schlüssel, den er für das Handy bekommt. Kommt jemand anderes, der die Wörter der Gruppe kennt, zuerst dorthin, während das Handy offline ist, weist dieser Server das Handy von da an ab, und die App kann ihn über das Relay nicht mehr öffnen. Zur Behebung melde dich an diesem Server in einem Browser an, wähle auf der Karte des Handys auf der Seite Instanzen **Schlüssel vergessen** und dann **Vergessen bestätigen**, und öffne die App wieder. Der Server nimmt bei seinem nächsten Aufruf den eigenen Schlüssel des Handys. Wird das Handy wieder abgewiesen, hat jemand anderes die Wörter: Lass jede Instanz **Gruppe verlassen** und koppele sie mit neuen Wörtern neu, wie bei einem verlorenen Handy.

## Knoten {#nodes}

[Knoten](nodes.md) verwaltest du in der Weboberfläche. Die Sitzung eines gekoppelten Handys reicht nicht bis zu ihnen, deshalb zeigt die App keine Knotenkarten auf der Seite Instanzen, keine Karte **Knoten** in der Übersicht und keine Knotenabschnitte unter **Sicherungen**, und **Phrase zeigen** im Fenster **Hinzufügen** antwortet, dass es eine Anmeldung am Server selbst braucht. Öffne den Server im Browser und melde dich mit dem Passwort an, um einen Knoten hinzuzufügen, das Ziel seiner Sicherungen zu ändern oder einen seiner Einträge wiederherzustellen.

## Einstellungen {#settings}

Das Zahnrad öffnet die Einstellungen der App. Neben Speicherort, Zeitplan, Wiederherstellungsschlüssel, Zugriff und Instanzen findest du dort:

- **Aussehen:** hell oder dunkel, Farben, Ecken, Beschriftungen, Animationen und mehr. Das Aussehen gilt nur für dieses Handy, deine Instanzen bleiben, wie sie sind. Geschlossene Hinweise holst du hier auch zurück.
- **App-Sperre:** fragt beim Öffnen der App nach der Bildschirmsperre, auf Wunsch per Fingerabdruck oder Gesicht, und nach der Zeit, die du wählst, noch einmal.
- **Kachel „Jetzt sichern“:** legt die Kachel in die Schnelleinstellungen.
- **Einstellungssicherung:** speichert deine Instanzen und die Einstellungen der App in einer Datei und holt sie zurück. Mit einem Passwort ist die ganze Datei verschlüsselt und kann deine Zugangsdaten enthalten. Bevor etwas ersetzt wird, zeigt die App, was in der Datei steckt. Die Karte **Automatische Sicherungen** schreibt so eine Datei alle paar Tage von selbst und behält so viele, wie du einstellst.
- **Info:** die Version, **Neuigkeiten**, die Komponenten und ein **Fehlerbericht** zum Speichern als ZIP-Datei, falls etwas schiefgeht. Er enthält kein Passwort, keinen Schlüssel und keine Phrase.

Die App spricht die Sprache deines Handys.

## Downloads und Uploads {#files}

Die Sitzung eines gekoppelten Handys speichert eine einzige Art von Datei: Ein Datenbank-Dump landet im Ordner Downloads des Handys, wenn die App den Server unter seiner eigenen Adresse öffnet. Für alles andere melde dich zuerst mit dem Passwort unter der eigenen Adresse des Servers an. Nach dieser Anmeldung landen Exporte, Recovery-Kits und Flash-ZIPs im Ordner Downloads des Handys, wie bei einem Browser, und ein Import von Einstellungen öffnet die Dateiauswahl des Handys. Über das Relay wird keine Datei gespeichert.

## Auf einem Touchscreen {#touch}

Unter einem Finger schwebt nichts, daher wird ein Bedienelement abgedunkelt, solange man es hält, und ein Knopf mit einem Markenlogo leuchtet in seiner Markenfarbe, bis der Finger sich hebt. Ein langer Druck auf einen Knopf gilt als langsamer Tipp und öffnet kein Link-Menü. Ein Tipp auf einen ausgegrauten Knopf zeigt, warum er ausgegraut ist, bis du irgendwo anders tippst.

## Stattdessen im Browser {#browser}

Chrome und Edge können die Weboberfläche von BombVault als App in einem eigenen Fenster installieren, auf dem Handy wie auf dem Computer. Es wird nichts zwischengespeichert, ein Update zeigt sich also sofort.

## Datenschutz {#privacy}

Die App hat keine Konten, keine Werbung und keine Analyse. Im Hintergrund läuft sie nur, um das Handy zu sichern, wenn du das möchtest. Ihre [Datenschutzerklärung](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) listet auf, was sie speichert und was sie wohin sendet.
