# ZFS-Replik

Eine Replik ist eine Kopie deiner Datasets auf einem zweiten ZFS-Server, die mit `zfs send` aktuell gehalten wird. Fällt der erste Server aus, kannst du sie sofort nutzen.

Mach trotzdem Sicherungen, denn eine Replik hält nur die letzten paar Stände.

![Die Karte Replik eines ZFS-Eintrags.](assets/screenshots/zfs/replica-dark.png#only-dark)
![Die Karte Replik eines ZFS-Eintrags.](assets/screenshots/zfs/replica-light.png#only-light)

## Zwei Wege {#two-ways}

| Ziel | Wann |
|---|---|
| **ZFS-Server über SSH** | Jeder Rechner mit ZFS. BombVault muss dort nicht laufen. BombVault darf dort schreiben und auch löschen. |
| **Gekoppelte Instanz** | Dort läuft BombVault auch. Der Absender kann darauf nichts löschen. |

## An einen ZFS-Server senden {#replica-push}

1. Öffne den Eintrag unter **Sicherungen** und dann **Einstellungen**. Klicke auf der Karte **Replik** auf **ZFS-Server hinzufügen**.
2. Gib Adresse, Benutzer und Port ein.
3. Trage den angezeigten Schlüssel auf dem Server bei diesem Benutzer ein. Auf Unraid geht das unter **Users > root > SSH keys**, auf TrueNAS unter **Credentials > Users**. Das ist ein anderer Schlüssel als der für Host-SSH.
4. Teste die Verbindung und wähle einen Pool.
5. Wähle den Server bei **Repliziert nach** und klicke auf **Jetzt replizieren**.

Mit einem anderen Benutzer als root führe die erste Zeile auf dem Ziel aus und die zweite auf diesem Server:

```sh
zfs allow <user> receive,create,mount,rollback,destroy,userprop,readonly,canmount <pool>
zfs allow <user> send,snapshot,hold,release,bookmark,destroy,mount <dataset>
```

Installierst du das Ziel neu, klicke auf seiner Seite auf **Host-Schlüssel vergessen**.

## An eine gekoppelte Instanz senden {#replica-receive}

1. Wähle auf der Karte **Replik** die [gekoppelte](pairing.md) Instanz.
2. Öffne auf dieser Instanz **Instanzen** und bei der Anfrage **Details**. Wähle den Pool und wie viele Snapshots bleiben, dann klicke auf **Erlauben**.

Die gekoppelte Instanz muss über HTTPS erreichbar sein. Sie nimmt nichts mehr an, wenn ihr Pool sonst zu über neun Zehnteln voll wäre. **Freigabe entziehen** beendet das dort, und die Kopien bleiben.

## Einstellungen {#replica-retention}

| Einstellung | Was sie macht |
|---|---|
| **Wann** | **Nach jeder Sicherung** oder **Eigener Plan** |
| **Auf dem Ziel behalten** | Von Haus aus 7 tägliche und 3 wöchentliche Snapshots |
| **Auf diesem Server behalten** | Wie viele Snapshots der Replik für den schnellen Zugriff auch hier bleiben. Sie belegen Platz. |
| **Nur Replik, keine Sicherung** | Gilt für alle ZFS-Einträge: Sie senden nur Repliken und werden nicht gesichert. |

**Mehr > Alle jetzt replizieren** auf der Seite **Sicherungen** sendet alle Repliken.

## Wo die Kopie liegt {#replica-target}

Unter `<root>/<server>/<pool>/<path>`, zum Beispiel `backup/bombvault-replica/tower/cache/appdata`. Sie ist nur lesbar und nicht eingehängt. Bei einem ZFS-Server über SSH hängt **Auf dem Server nur lesend einhängen** sie ein.

Hast du BombVault neu eingerichtet, führt **Ordner übernehmen** die alte Kopie weiter. Tu das nur, wenn kein anderes BombVault dorthin schreibt.

## Was mitkommt {#replica-contents}

Alles im Eintrag, auch Volumes. Mountpoint, Freigabe-Einstellungen und Reservierungen bleiben zurück. Verschlüsselte Datasets werden verschlüsselt gesendet, also bewahre ihren Schlüssel auf.

Hat ein anderes BombVault ein Dataset als Kopie hierher geschickt, sendet dein Eintrag es nicht weiter und meldet das. Schalte dieses Dataset im Eintrag aus.

## Beispiel: eine Replik auf eine zweite Unraid-Kiste {#example-replica}

`tower` hat `cache/appdata`. Die zweite Kiste unter `192.168.1.20` hat einen Pool `backup` und kein BombVault.

1. Öffne **Sicherungen**, klicke auf `cache/appdata` und dann auf **Einstellungen**. Klicke bei **Replik** auf **ZFS-Server hinzufügen**.
2. Gib `192.168.1.20`, `root` und `22` ein.
3. Füge auf der zweiten Kiste den Schlüssel unter **Users > root > SSH keys** ein und klicke auf **Apply**.
4. Teste, wähle den Pool `backup` und behalte den vorgeschlagenen Ordner.
5. Setze **Auf diesem Server behalten** auf `7`.
6. Klicke auf **Jetzt replizieren**. Für 300 GB braucht es über 1 Gbit/s mindestens 40 Minuten.

Danach zeigt die Karte **Repliziert** mit dem Zeitpunkt. Wie du Daten herausholst, steht unter [Eine Replik nutzen](zfs-replica-use.md).
