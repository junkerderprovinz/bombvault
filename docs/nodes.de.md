# Knoten

Ein Knoten ist ein weiteres BombVault, das deinem mit der Phrase aus zwölf Wörtern beigetreten ist, etwa auf einem VPS, auf einem kleinen Server bei einem Freund oder auf einem Computer mit der [Desktop-App](desktop.md). Das BombVault, dem er beigetreten ist, auf dieser Seite **Heiminstanz** genannt, kann seine Sicherungen planen: was er sichert, wann und wohin die Sicherungen gehen. Du verwaltest ihn in der Weboberfläche der Heiminstanz, gleich neben deinen eigenen Einträgen.

![Die Karte des Knotens vps-falkenstein auf der Seite Instanzen: Verbunden, seine Version, seine Sicherungen auf dem Empfangsserver und wann jeder Bereich sichert.](assets/screenshots/nodes/card-dark.png#only-dark)
![Die Karte des Knotens vps-falkenstein auf der Seite Instanzen: Verbunden, seine Version, seine Sicherungen auf dem Empfangsserver und wann jeder Bereich sichert.](assets/screenshots/nodes/card-light.png#only-light)

## So funktioniert es {#how-it-works}

- **Der Knoten erzeugt seinen Schlüssel selbst.** Wenn die Heiminstanz ihn aufnimmt, erzeugt der Knoten den Schlüssel, aus dem seine Verbindung und seine Sicherungen abgeleitet werden, und gibt der Heiminstanz über die Gruppe eine Kopie, die nur sie entsiegeln kann. Mit dieser Kopie erreicht die Heiminstanz den Knoten und öffnet seine Sicherungen.
- **Der Knoten braucht keinen offenen Port.** Heiminstanz und Knoten sprechen über das Relay miteinander, über eine eigene private Verbindung. Die Heiminstanz beginnt jeden Aufruf und signiert ihn, und der Knoten schickt ihr nichts außer seinem Hallo. Das einzige Ziel, das einen offenen Port braucht, ist [Auf dem Knoten aufbewahren](#keep-on-node).
- **Sicherungen laufen nie über das Relay.** Der Knoten schickt sie direkt an den Ort, den du gewählt hast: den Empfangsserver der Heiminstanz, einen ihrer Speicherorte oder einen rest-server auf dem Knoten selbst.
- **Die Heiminstanz plant die Sicherungen des Knotens.** Solange die Heiminstanz einen Knoten plant, startet sie seine Sicherungen, verfolgt, wie sie laufen, und schickt die Alarme. Ist **Von diesem Server planen lassen** aus, bleibt der Knoten Mitglied der Gruppe und sichert nach seinem eigenen Plan.
- **Ein Server sichert Container und Ordner-Sets, ein Computer sichert Ordner.** VMs, der Flash, ZFS-Datasets und das Selbstbackup bleiben vollen Installationen vorbehalten.
- **Knoten, die mit einer Compose-Datei hinzugefügt wurden, laufen weiter.** So ein Knoten behält seinen `APP_KEY` und sein `NODE_HOME`, und diese Seite gilt auch für ihn. Neue Knoten treten mit der Phrase bei.

Die Verbindung nutzt das eigene Relay der Heiminstanz, wenn ihre Gruppe eines hat, sonst das Relay des Projekts.

## Bevor du anfängst {#before-you-start}

- **Ein Login-Passwort auf der Heiminstanz.** Die zwölf Wörter erscheinen erst, wenn du dich noch einmal mit dem Passwort anmeldest, siehe [Login](configuration.md#login). Einen Knoten freigeben und seine Einträge öffnen geht ebenfalls nur mit einer Anmeldung.
- **BombVault auf der neuen Instanz.** Auf einem Server installierst du es, wie unter [Erste Schritte](getting-started.md#generic-docker-host) beschrieben. Auf einem Windows- oder Linux-Computer installierst du die [Desktop-App](desktop.md#install). Ein BombVault, das selbst Knoten hat, kann kein Knoten werden.
- **Ein Ort für die Sicherungen**, einer der drei unter [Wohin die Sicherungen gehen](#placement). Der Empfangsserver ist die sicherste Wahl, weil der Knoten dort nichts löschen kann.

## Einen Knoten hinzufügen {#add}

1. Öffne auf der Heiminstanz **Instanzen** und wähle unten rechts **Hinzufügen**.
2. **Art.** Wähle **Server mit BombVault** oder **Computer** und dann **Weiter**. Solange der Bereich **ZFS-Datasets** eingeschaltet ist, bietet das Fenster auch **ZFS-Server** an. Darauf läuft kein BombVault, die Heiminstanz erreicht ihn über SSH, siehe [Auf einen ZFS-Server schieben](zfs-datasets.md#replica-push).
3. **Phrase.** Wähle **Phrase zeigen** und melde dich noch einmal an, wenn die Heiminstanz danach fragt. Die zwölf Wörter erscheinen, und **Kopieren** legt sie in die Zwischenablage. Ist die Heiminstanz noch in keiner Gruppe, wähle stattdessen **Phrase generieren**. Gib die Wörter dann auf der neuen Instanz ein:

    - **Auf einem Server** öffnest du dort die Weboberfläche von BombVault, gehst zu **Einstellungen, Kopplung**, wählst **Phrase eingeben** und gibst die zwölf Wörter ein.
    - **Auf einem Computer** wählst du beim ersten Start der Desktop-App **Mit meinem Server verbinden** oder später **Phrase eingeben** unter **Einstellungen, Kopplung**, siehe [Einem Server beitreten](desktop.md#join).

    Das Fenster wartet mit **Wartet, bis der Server beitritt…** und meldet dann **vps-helsinki ist diesem Server beigetreten.** Wähle **Weiter**.

4. **Planen.** **Von diesem Server planen lassen** ist eingeschaltet. Wähle, wohin die Sicherungen gehen, und fülle aus, was dieser Ort braucht. **Sichert täglich um** ist die Zeit, zu der beide Bereiche starten. Die Heiminstanz schlägt eine halbe Stunde nach ihren eigenen Container-Sicherungen vor, damit nicht beide zugleich auf dieselben Platten zugreifen. Auf der Karte kannst du später jedem Bereich einen eigenen Plan geben.

    ![Der Schritt Planen: der Empfangsserver gewählt, Adresse für Knoten mit einer https-Adresse ausgefüllt und Sichert täglich um 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![Der Schritt Planen: der Empfangsserver gewählt, Adresse für Knoten mit einer https-Adresse ausgefüllt und Sichert täglich um 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Wähle **Fertig**. Die Heiminstanz speichert den Plan, sagt dem Knoten, wohin seine Sicherungen gehen, prüft, ob er sie dort erreicht, und meldet **Die Sicherungen gehen an https://backup.tower.example.org.**

Ist **Von diesem Server planen lassen** aus, lässt **Fertig** den Knoten als Mitglied der Gruppe zurück, das nach seinem eigenen Plan weitermacht. Seine Karte hat denselben Schalter, damit du das Planen später einschalten kannst. Solange die Heiminstanz den Knoten plant, überspringt der eigene Zeitplan des Knotens seine Container und Ordner, und die Heiminstanz startet sie.

Ein Computer funktioniert genauso, mit zwei Unterschieden: Er sichert nur Ordner, **Sichert täglich um** startet also seine Ordner, und er kann seine Sicherungen nicht selbst aufbewahren. Funktioniert die Adresse des Empfangsservers nur in deinem Heimnetz, sagt der Schritt das. Ein Laptop unterwegs hält seine Sicherungen dann zurück, bis er wieder zu Hause oder über ein VPN verbunden ist.

### Beispiel: ein VPS, der auf den Empfangsserver sichert {#example-vps}

Die Heiminstanz ist eine Unraid-Box namens `tower`, auf der der [Empfangsserver](offsite-recovery.md#receiving-server) läuft. Ein Reverse Proxy macht ihn als `https://backup.tower.example.org` erreichbar. Auf dem VPS `vps-helsinki` laufen Nextcloud und Caddy, ihre Daten liegen unter `/srv/appdata`.

1. Starte BombVault auf dem VPS mit der generischen Compose-Datei, das Volume Host Data und `HOST_SOURCE_ROOT` auf `/srv/appdata` gesetzt und mit einem eigenen `APP_KEY`, siehe [Die eine erforderliche Einstellung](getting-started.md#the-one-required-setting). Der Port ist an `127.0.0.1` gebunden, damit die Weboberfläche nicht im Internet steht:

    ```yaml
    services:
      bombvault:
        image: junkerderprovinz/bombvault:latest
        restart: unless-stopped
        hostname: vps-helsinki
        container_name: bombvault
        volumes:
          - ./config:/config
          - /var/run/docker.sock:/var/run/docker.sock
          - /srv/appdata:/host/user
        environment:
          APP_KEY: "<64 hex characters>"
          PLATFORM: generic
          HOST_SOURCE_ROOT: /srv/appdata
        ports:
          - "127.0.0.1:3443:3443"
    ```

2. `docker compose up -d`, dann öffne mit `ssh -L 3443:localhost:3443 vps-helsinki` einen Tunnel und auf deinem Computer `https://localhost:3443`.
3. Auf `tower`: **Instanzen**, **Hinzufügen**, **Server mit BombVault**, **Weiter**, **Phrase zeigen**. Auf dem VPS: **Einstellungen, Kopplung**, **Phrase eingeben**, und gib die zwölf Wörter ein.
4. Ein paar Sekunden später meldet das Fenster auf `tower` **vps-helsinki ist diesem Server beigetreten.** Wähle **Weiter**.
5. Wähle **Empfangsserver dieser Instanz** und gib unter **Adresse für Knoten** `https://backup.tower.example.org` ein. Die Container der Heiminstanz sichern um 02:30, also schlägt das Fenster 03:00 vor. Lass es dabei und wähle **Fertig**.
6. Um 03:00 startet die Heiminstanz die Sicherungen des Knotens. Am nächsten Morgen zeigt die Karte von `vps-helsinki` unter **Instanzen** seine letzte Sicherung, und **Sicherungen** listet seine Container in einem eigenen Abschnitt.

Wie BombVault die Daten eines Containers auf einem schlichten Docker-Host findet, steht unter [Erkennung der Sicherungsquellen](configuration.md#backup-source-detection).

## Wohin die Sicherungen gehen {#placement}

Jeder Knoten hat ein Ziel für beide Bereiche. **Ziel ändern** auf seiner Karte ändert es, sobald der Knoten online ist. Am neuen Ort entstehen neue Repositories, und die Sicherungen am alten Ort bleiben, wo sie sind.

### Empfangsserver dieser Instanz {#to-receiver}

Der Knoten schreibt im Append-only-Modus auf den Empfangsserver der Heiminstanz: Er kann Sicherungen hinzufügen, aber keine löschen. Er bekommt dort ein eigenes Login, benannt nach dem Knoten, und ein Repository pro Bereich in seinem eigenen Ordner. Die Heiminstanz fügt jedem dieser Repositories ihren eigenen Schlüssel hinzu und räumt sie selbst auf, weil der Knoten das nicht kann.

Betreibt die Heiminstanz noch keinen Empfangsserver, sagt der Schritt das und bietet **Empfangsserver einrichten** an. Eine Gruppe braucht die Heiminstanz dafür nicht. Wähl einen Ordner auf einem Share und einen Port, dann **Einrichten und weiter** und **Fertig**, sobald das Fenster den Server zeigt. Danach geht der Schritt mit ihm weiter. Die Einzelheiten stehen unter [Empfangsserver](offsite-recovery.md#receiving-server).

Der Knoten erreicht den Server unter der **Adresse für Knoten**, die du im Schritt Planen oder im Fenster **Empfangsserver** setzt. Ein Knoten sendet meist aus dem Internet, die Adresse muss also eine von diesen sein:

- `https://`, etwa hinter einem Reverse Proxy, Pangolin oder einem Tunnel. Zeigt der Server ein eigenes Zertifikat statt eines von einer öffentlichen Stelle, füge es im PEM-Format unter **Zertifikat** ein.
- `http://` mit einer privaten IP-Adresse, etwa `10.0.0.5` in einer WireGuard-Verbindung oder `100.101.102.103` bei Tailscale.

Einfaches `http://` an eine öffentliche Adresse lehnt BombVault ab, weil der Knoten seine Sicherungen sonst unverschlüsselt durchs Internet schicken würde. Änderst du die Adresse, sagt die Heiminstanz es jedem Knoten am Empfangsserver, und ein Knoten, der gerade nicht da ist, erfährt es, sobald er zurück ist.

### Ein Speicherort {#to-location}

Der Knoten schreibt auf einen Speicherort der Heiminstanz, den er selbst erreicht: einen S3-Dienst oder einen REST-Server, über `https://` oder unter einer privaten Adresse. Seine Repositories liegen dort in `bombvault-node-<node id>-containers` und `bombvault-node-<node id>-files`.

Der Knoten meldet sich mit eigenen [gespeicherten Zugangsdaten](offsite-recovery.md#sign-ins) an. Sie müssen andere sein als die, mit denen die Heiminstanz auf den Speicherort schreibt. Sagt das Fenster, dass es keine gibt, lege zuerst welche an. Anders als auf dem Empfangsserver kann der Knoten mit diesen Zugangsdaten meist löschen, was am Speicherort liegt, und das Fenster weist darauf hin.

### Auf dem Knoten aufbewahren {#keep-on-node}

Der Knoten bewahrt seine Sicherungen selbst auf, hinter einem eigenen rest-server im Append-only-Modus, und die Heiminstanz holt sich von jedem Bereich eine Kopie in ihren eigenen Speicher. Das passt zu einem Server, dem die Heiminstanz keinen Platz anbieten kann. Es ist das einzige Ziel, das einen offenen Port braucht, und ein Computer bietet es nicht an.

![Der Schritt Planen mit Auf dem Knoten aufbewahren gewählt, der Adresse https://203.0.113.7:8443 und dem Hinweis zum offenen Port.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![Der Schritt Planen mit Auf dem Knoten aufbewahren gewählt, der Adresse https://203.0.113.7:8443 und dem Hinweis zum offenen Port.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. Gib unter **Adresse des Knotens** ein, wo die Heiminstanz den Knoten erreicht: seine öffentliche Adresse und einen freien Port, etwa `https://203.0.113.7:8443`, ohne Ordner dahinter. Nimm `http://` nur mit einer privaten Adresse, wie oben.
2. Der Knoten startet auf diesem Port den Container `bombvault-node-rest-server`, mit seinen Repositories im Ordner `bombvault-node` unter Host Data. Bei `https://` erstellt er ein Zertifikat für diese Adresse, und die Heiminstanz vertraut danach nur diesem Zertifikat.
3. Gib den Port in der Firewall des Knotens frei, damit die Heiminstanz ihn erreicht. Belegt schon ein anderer Container auf dem Knoten den Port, lehnt BombVault ihn ab und nennt den Container.

Die Heiminstanz holt einen Bereich, sobald der Knoten ihn gesichert hat, und zur Sicherheit zusätzlich jede Stunde um Viertel nach, auch wenn **Holen** ausgeschaltet ist. Was die Heiminstanz geholt hat, bleibt bei ihr wie jede [geholte Kopie](offsite-recovery.md#receiver), auch wenn der Knoten nicht mehr da ist. Der Knoten räumt seine eigenen Repositories auf, wenn die Heiminstanz ihn darum bittet, weil sein rest-server kein Löschen annimmt. Seine Ordner-Sets lassen den Ordner `bombvault-node` aus, damit er nie seine eigenen Sicherungen sichert.

### Off-site-Kopien mit denen der Heiminstanz {#copy-onward}

Schalte im Schritt Planen oder unter **Ziel ändern** **Mit den Sicherungen dieser Instanz off-site kopieren** ein, dann kopiert die Heiminstanz die Container und Ordner-Sets des Knotens an die Speicherorte, an die sie ihre eigenen Container und Ordner kopiert, nach demselben Plan. Einen eigenen Ordner oder einen eigenen Kopierplan braucht der Knoten dafür nicht.

- Die Kopien liegen in denselben Repositories wie die Kopien der Heiminstanz, unter dem Host des Knotens. Die Regeln der Heiminstanz für den Speicherort lassen sie in Ruhe, und die Heiminstanz behält sie nach der Regel des Knotens, nach der sie auch [seine Sicherungen aufräumt](#schedule).
- Die Heiminstanz liest die Repositories des Knotens mit ihrem eigenen Schlüssel und schreibt mit ihren eigenen Zugangsdaten für den Speicherort. Der Knoten bekommt keine neuen Zugangsdaten, und der Empfangsserver bleibt Append-only. Bei einem Knoten, der seine Sicherungen selbst aufbewahrt, kopiert die Heiminstanz, was sie geholt hat.
- Die Repositories eines Knotens haben eigene Chunker-Einstellungen, deshalb teilen sich ihre Kopien am Speicherort kaum Daten mit denen der Heiminstanz.
- An einem Append-only-Speicherort altert nichts, wie bei den eigenen Kopien der Heiminstanz. Ein [geteiltes Repository](offsite-recovery.md#shared-repository) bekommt keine Kopien eines Knotens, weil sein Besitzer es nach den Regeln der Server der Gruppe aufräumt.
- Die Karte zeigt **Kopien gehen an** und die Speicherorte. Schlägt eine Kopie fehl, zählt das auf der Karte als Fehler, und ein Alarm geht raus, siehe [Deine Knoten im Blick](#watch).
- Ausgeschaltet kopiert die Heiminstanz nichts mehr. Die Kopien, die schon da sind, bleiben, und die Regeln der Heiminstanz lassen sie weiter in Ruhe.

#### Beispiel: ein VPS mit den Containern der Heiminstanz auf B2 {#example-copy-onward}

`tower` behält unter **Wie lange aufheben** 7 Sicherungen je Container und kopiert seine Container jede Nacht um 04:00 in einen B2-Bucket. Der Bucket behält die letzten 14. `vps-helsinki` sichert auf den Empfangsserver von `tower`, wo seine Sicherungen nach denselben 7 altern. Mit dem Schalter kopiert `tower` um 04:00 auch die Container des VPS in den Bucket. Dort liegen dann 14 Sicherungen je Container von `tower` und 7 je Container des VPS.

## Wann Knoten sichern {#schedule}

Die Heiminstanz bestimmt den Zeitplan jedes Knotens, den sie plant. Die Karte zeigt einen Plan pro Bereich, etwa **Container** *Täglich um 2:00* und **Ordner** *Wöchentlich (So) um 4:00*, und die Karte eines Computers zeigt nur **Ordner**. Ein Klick öffnet denselben Editor wie unter [Zeitpläne](schedules.md#plans), und eine Änderung ist sofort gespeichert.

![Der Plan für die Container eines Knotens, von seiner Karte aus geöffnet, mit Aus, Täglich, Wöchentlich, Alle N Tage und Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Der Plan für die Container eines Knotens, von seiner Karte aus geöffnet, mit Aus, Täglich, Wöchentlich, Alle N Tage und Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **Ein Knoten, der weg war,** holt die verpassten Sicherungen nach, sobald er zurück ist. Die Heiminstanz schaut alle fünf Minuten nach. Ein Computer, der aus war oder geschlafen hat, macht es genauso.
- **Ein Knoten, der gerade beschäftigt ist,** wird fünf Minuten später noch einmal gefragt.
- **Ein Computer hält eine fällige Sicherung zurück,** solange er auf Akku läuft, in einem getakteten Netz hängt, von jemandem an ihm pausiert wurde oder den Ort seiner Sicherungen nicht erreicht. Seine Karte zeigt dann **Sicherung wartet** mit dem Grund, etwa **Läuft auf Akku**, neben **Letzte Sicherung**.
- **Während die Heiminstanz die alten Sicherungen eines Knotens aufräumt**, startet der Knoten nichts, bis sie fertig ist. Auf dem Empfangsserver und auf dem Knoten selbst öffnet sich dieses Fenster jeden Sonntag um 03:00 und dauert bis zu sechs Stunden. An einem Speicherort richtet es sich nach dem Plan der Off-site-Kopie, den die Heiminstanz für diesen Ort hat. Die Heiminstanz behält die Sicherungen nach ihrer eigenen Regel für den Bereich unter **Wie lange aufheben**, oder nach der Regel des Speicherorts, wo er eine hat.
- **In der Liste der Läufe des Knotens** stehen die Sicherungen und Wiederherstellungen, die die Heiminstanz gestartet hat, als von ihr gestartet.

## Deine Knoten im Blick {#watch}

Die Karte **Knoten** in der Übersicht fasst deine Knoten zusammen: wie viele verbunden sind und welche Fehler oder offene Anomalien haben oder inaktiv sind. Sie erscheint, sobald du einen Knoten hast. Ein Klick führt zu **Instanzen**, wo jeder Knoten eine eigene Karte mit seiner letzten Sicherung und seinen Fehlern hat.

![Die Karte Knoten in der Übersicht: einer von drei Knoten verbunden, zwei Fehler, eine Anomalie und ein inaktiver Knoten.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![Die Karte Knoten in der Übersicht: einer von drei Knoten verbunden, zwei Fehler, eine Anomalie und ein inaktiver Knoten.](assets/screenshots/nodes/overview-card-light.png#only-light)

Die Heiminstanz schickt über ihre [Benachrichtigungskanäle](notifications.md) einen Alarm pro Vorfall und den nächsten erst, wenn dieser Vorfall vorbei ist:

- **Eine Sicherung ist fehlgeschlagen**, etwa *BombVault: vps-helsinki: backup failed*, mit dem Eintrag und dem Grund. Klappt eine spätere Sicherung dieses Eintrags, ist der Vorfall vorbei.
- **Der Knoten ist nicht erreichbar**, etwa *BombVault: vps-helsinki is out of reach*. Die Heiminstanz wartet so lange, wie der kürzeste Totmannschalter der Repositories des Knotens vorgibt: 26 Stunden, wenn du nichts änderst, oder 6 Stunden, solange der Knoten noch kein Ziel hat.
- **Eine Off-site-Kopie ist fehlgeschlagen**, etwa *BombVault: vps-helsinki: off-site copy failed*, wenn die Heiminstanz die Sicherungen des Knotens nicht an einen ihrer Speicherorte kopieren konnte. Geht die nächste Kopie durch, ist der Vorfall vorbei.

Die Empfänger-Überwachung der Heiminstanz kümmert sich außerdem um jedes Repository eines Knotens, mit einem Totmannschalter und einem täglichen `restic check` um 04:00, siehe [Empfänger und Abholer](offsite-recovery.md#receiver).

## Die Einträge eines Knotens {#entries}

Unter **Sicherungen** haben die Listen Container und Ordner unter deinen eigenen Einträgen einen Abschnitt für jeden Knoten, ein Computer nur in der Liste Ordner. Der eigene Container des Knotens fehlt darin. **Jetzt sichern** im Menü eines Eintrags startet seine Sicherung auf dem Knoten, und **Öffnen** öffnet seine Seite.

Im Abschnitt eines Knotens in der Liste Ordner legst du mit **Ordner-Set hinzufügen** ein Ordner-Set auf dem Knoten an, und mit **Bearbeiten** im Menü eines Sets änderst du es. Beides öffnet dasselbe Fenster wie bei deinen eigenen Sets. Die Ordnerauswahl darin zeigt die Ordner des Knotens, neue Ordner legt sie dort aber nicht an.

![Der Abschnitt des Knotens vps-falkenstein in der Liste Container: nextcloud, nextcloud-db, caddy und uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![Der Abschnitt des Knotens vps-falkenstein in der Liste Container: nextcloud, nextcloud-db, caddy und uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

Die Seite eines Eintrags auf einem Knoten sagt **Auf** und den Namen des Knotens und listet seine Sicherungen. **Wiederherstellen** bei einer davon stellt den Eintrag auf dem Knoten wieder her und ersetzt, was jetzt dort ist. Ein Container wird dafür angehalten, wie auf der Heiminstanz.

![Die Seite von nextcloud auf vps-falkenstein mit seinen Sicherungen und einem Knopf Wiederherstellen neben jeder.](assets/screenshots/nodes/entry-dark.png#only-dark)
![Die Seite von nextcloud auf vps-falkenstein mit seinen Sicherungen und einem Knopf Wiederherstellen neben jeder.](assets/screenshots/nodes/entry-light.png#only-light)

Über die Heiminstanz erreichst du eine feste Liste von Routen des Knotens: seine Container, Ordner-Sets, Läufe und Anomalien und das Sichern und Wiederherstellen davon. Einstellungen, Schlüssel und Speicher des Knotens bleiben außer Reichweite, und nichts auf dieser Liste löscht etwas. Siehe [Knoten in der API](api.md#nodes).

## Neu verbinden und freigeben {#replace-release}

**Neu verbinden** auf der Karte eines Knotens zeigt die zwölf Wörter noch einmal, nach einer Anmeldung mit dem Passwort. Das brauchst du, wenn der Knoten neu aufgesetzt wurde, auf demselben Server oder auf einem anderen: Installiere dort BombVault, gib die Wörter unter **Einstellungen, Kopplung** ein und fahre den alten Server herunter, falls er noch läuft. Der Knoten bekommt seinen Schlüssel über die Verbindung der Gruppe zurück und findet seine Sicherungen. Die Heiminstanz bewahrt von jedem Knoten die Ordner-Sets auf, dazu seine Container mit allem, was es zum Neuerstellen braucht, und seine Läufe, und gibt ihm all das vor der nächsten Sicherung zurück. So kann er auch einen Container wiederherstellen, den es nicht mehr gibt. Auf einem neuen Server beginnt ein Knoten, der seine Sicherungen selbst aufbewahrt, mit leeren Repositories. Seine früheren Sicherungen bleiben in den Kopien, die die Heiminstanz geholt hat.

Ein BombVault, das vorher allein lief und den Platz des Knotens einnimmt, macht nach seinem eigenen Plan weiter, und seine Karte zeigt, dass es auf die Planung wartet. Sobald du **Von diesem Server planen lassen** einschaltest, gehen seine Sicherungen dorthin, wo die des alten Knotens lagen, und die Heiminstanz gibt zurück, was sie aufbewahrt hat.

Ein Knoten, der mit einer Compose-Datei hinzugefügt wurde, kommt mit genau dieser Datei zurück: Derselbe `APP_KEY` und dasselbe `NODE_HOME` machen ihn wieder zu demselben Knoten. Zwei Server mit demselben `APP_KEY` zählen als ein Knoten, lass also nie beide laufen.

**Freigeben** lässt einen Knoten gehen. Er nimmt keine Aufträge der Heiminstanz mehr an und sichert nichts mehr für sie. Seine Sicherungen bleiben, wo sie sind, ebenso jede Kopie, die die Heiminstanz geholt hat. Sein Login auf dem Empfangsserver fällt weg, und die Heiminstanz überwacht seine Repositories nicht mehr. Ist ein Knoten beim Freigeben nicht da, behält er seine Karte als **Wird freigegeben**, bis er davon erfährt. Soll die Heiminstanz ihn wieder planen, füge ihn mit **Hinzufügen** als neuen Knoten hinzu.

## Sicherheit {#security}

Wird die Heiminstanz übernommen, steuert der Angreifer auch ihre Knoten, und ein Server-Knoten hat Docker auf seinem Server in der Hand, also Root. Schütze die Heiminstanz mit einem Passwort und halte sie vom Internet fern. Wird ein Knoten übernommen, bekommt der Angreifer keinen anderen Knoten und kein Repository eines anderen Knotens und kann auf dem Empfangsserver keine bisherigen Sicherungen löschen. Die Einzelheiten stehen unter [Knoten im Sicherheitsmodell](configuration.md#nodes).

Das [Recovery-Kit](offsite-recovery.md#recovery-kit) hat ein Kapitel **Nodes** mit dem Schlüssel jedes Knotens, seinem restic-Passwort und seinen Repositories. Damit holst du einen Knoten zurück oder stellst seine Sicherungen mit schlichtem restic wieder her.
