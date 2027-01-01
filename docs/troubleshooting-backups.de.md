# Probleme mit Sicherungen

## Daten außerhalb von Host Data wurden nicht gesichert {#data-outside-host-data}

Der Container legt Daten dort ab, wo BombVault sie nicht sieht, etwa in einem ixVolume auf TrueNAS. Die Karte **Sicherungsordner** markiert diese Ordner rot.

- **Du brauchst die Daten:** [Host Data](configuration.md#mounts) ist der Ordner deines Servers, den BombVault sieht, meist `/mnt`. Ändere in den Einstellungen des Containers den Host-Pfad auf einen Ordner darunter und verschiebe die Daten dorthin. Ein Docker-Volume darf bleiben. Dafür braucht BombVault das Docker-Recht `SYS_CHROOT`, das auf TrueNAS [unter `cap_add`](install-truenas.md) stehen muss.
- **Du brauchst sie nicht:** Trage bei **Ausschlussmuster** den Pfad ein, der in der Karte links vom Pfeil steht. Dann verschwindet die Warnung.

## Eine Sicherung ist zurückgestellt {#deferred-backups}

Die App ist beschäftigt, und BombVault versucht es von selbst wieder. **Jetzt sichern** wartet nicht. Klappt es nie:

| Problem | Was du tust |
|---|---|
| Plex, Jellyfin oder Emby antwortet nicht | Das Log sagt, warum. Schalte **Sichern, wenn der Server nicht antwortet** ein. |
| Jellyfin oder Emby lehnt ab | Prüfe den API-Schlüssel. |
| Ein pausierter Film blockiert | Setze **Pausierte Sitzungen ignorieren nach**. |
| Die Verkehrsprüfung lässt sie nie durch | Stelle **Beschäftigt ab** höher als das, was die App im Leerlauf sendet. |

Siehe [Wenn die App beschäftigt ist](app-busy.md).

## Das Repository ist schon gesperrt {#a-backup-failed-with-repository-is-already-locked}

Eine Sperre, die nach einem Neustart zurückbleibt, entfernt BombVault nach zehn Minuten selbst und versucht es wieder. Bleibt die Meldung, öffne **Einstellungen > Prüfung > Sicherungen prüfen** und dann beim Bereich **Mehr > Entsperren**. Eine Sperre, die ein anderes Programm noch nutzt, bleibt.

## Eine Prüfung hat Schäden gefunden {#check-found-damage}

Ein Teil der gespeicherten Sicherungen ist beschädigt, oft durch eine defekte Festplatte oder eine abgebrochene Übertragung. Deine eigenen Dateien sind nicht betroffen, und das meiste lässt sich reparieren. Lass dir ruhig Zeit.

**Sieh dir zuerst die Festplatte an.** Prüfe ihr Kabel und ihre SMART-Werte, die zeigen, wie gesund ein Laufwerk ist. In Unraid klickst du dafür auf der Seite **Main** auf die Festplatte. Auf einer defekten Platte macht eine Reparatur den Schaden nur größer. Kopiere in dem Fall zuerst den Speicherort, also den Ordner mit deinen Sicherungen, auf eine gesunde Platte und behalte den Pfad bei, damit BombVault ihn weiter findet. In Unraid bleibt ein Pfad wie `/mnt/user/backups` gleich, egal auf welcher Platte des Arrays der Ordner liegt. Ist die Platte in Ordnung, leg trotzdem eine Kopie des Ordners an, wenn Platz da ist, denn eine Reparatur löscht, was nicht mehr lesbar ist.

**Klicke dann auf Reparieren**, und zwar beim Bereich unter **Einstellungen > Prüfung > Sicherungen prüfen**. BombVault liest alles, rettet, was noch lesbar ist, und sichert dann alles neu. So kommt zurück, was noch auf deinem Server liegt. Das kann Stunden dauern, das Fenster darfst du so lange schließen. Bevor BombVault etwas löscht, zeigt es dir, was wegfällt, und wartet auf deine Antwort. Ist die letzte Prüfung sauber, verschwindet die rote Markierung.

Ist eine der neuen Sicherungen fehlgeschlagen, nennt das Fenster sie. Sieh im Protokoll nach, woran es lag, behebe es und klicke auf **Noch einmal sichern**, bevor du etwas entfernst.

### Von Hand reparieren {#repair-by-hand}

Der Knopf **Reparieren** fehlt, wo BombVault nicht reparieren darf: bei einem Speicherort, der kein Löschen erlaubt, bei einem, in den auch andere Server schreiben, und bei einem empfangenen Repository. Dort machst du es selbst.

Öffne restic, das Programm hinter den Sicherungen. Nimm dir eine Zeit, in der keine geplante Sicherung ansteht, und gib im Terminal deines Servers ein:

```sh
docker exec -it BombVault bash
cd /tmp
export RESTIC_CACHE_DIR=/config/cache/restic
export RESTIC_PASSWORD='<password>'
export RESTIC_REPOSITORY='<repo>'
```

Was du für `<password>` und `<repo>` einsetzt, steht im [Recovery-Kit](recovery-kit.md). Die Anführungszeichen bleiben. Liegen die Sicherungen bei S3 oder auf einem REST-Server, nennt das Kit auch Zeilen für die Anmeldung. Gib jede davon mit `export` davor ein. Sind deine Sicherungen nicht verschlüsselt, gib statt der Passwortzeile `alias restic='restic --insecure-no-password'` ein.

Lass das Terminal offen. Geht es doch zu, gib die Zeilen oben noch einmal ein und mach dort weiter, wo du warst. Halte bitte die Reihenfolge ein. Schritt 6 kürzt alte Sicherungen, die Schritt 5 noch retten könnte.

| Schritt | Was er macht | Löscht er etwas? |
|---|---|---|
| 1. `restic repair index` | Baut die Liste neu auf, in der steht, was wo gespeichert ist. | Nein |
| 2. `restic check --read-data` | Liest alles, das kann Stunden dauern. Steht am Ende `no errors were found`, bist du fertig. Sonst steht in der Ausgabe, ob du Schritt 3 oder 4 brauchst. Nennt sie keinen Befehl, lass beide weg. | Nein |
| 3. `restic --no-cache repair snapshots --forget <ID>` | Nur wenn Schritt 2 `restic repair snapshots --forget` mit einer langen ID dahinter ausgegeben hat. Gib den Befehl so ein, wie er hier steht, mit `--no-cache` und dieser ID. Mehrere IDs trennst du mit einem Leerzeichen. Eine ausgegebene Zeile ohne ID ist Schritt 6 und muss warten. | **Ja,** jede Sicherung, die du nennst. Sie war schon vorher unlesbar. |
| 4. `restic repair packs <IDs>` | Nur wenn Schritt 2 diese Zeile ausgegeben hat. Kopiere sie, wie sie ist. Sie rettet, was in den beschädigten Dateien noch lesbar ist. | **Ja,** die beschädigten Dateien. Eine Kopie von jeder bleibt in `/tmp` im Container, ihr Name beginnt mit `pack-`. Du kannst die Kopien löschen, sobald Schritt 7 sauber ist. |
| 5. **Jetzt alles sichern** in BombVault unter **Sicherungen** | Speichert die fehlenden Teile aus deinen Dateien neu. Warte, bis alles durch ist. Damit werden auch alte Sicherungen wieder ganz. Die Warnung `storing the file again` ist schon die Reparatur. | Nein |
| 6. `restic repair snapshots --forget` | Räumt auf, was Schritt 5 nicht zurückbringen konnte, etwa Dateien, die du nicht mehr hast. Mit `--dry-run` am Ende siehst du vorher, was sich ändern würde. | **Ja.** Er schneidet die verlorenen Teile aus alten Sicherungen heraus. Bleibt von einer Sicherung nichts übrig, verschwindet sie ganz. |
| 7. `restic check --read-data` | Muss mit `no errors were found` enden. | Nein |

Die rote Markierung verschwindet, sobald BombVaults eigene nächste Prüfung nichts mehr findet.

**Der Schaden steckt in einer Off-site-Kopie oder einem empfangenen Repository?** Lass Schritt 5 weg. Klicke zwischen Schritt 6 und 7 unter **Einstellungen > Speicherorte > Off-site-Kopien** auf **Jetzt replizieren**. Bei einem empfangenen Repository machst du das auf dem Server, der es sendet. Das bringt die Sicherungen ganz zurück, solange das Original sie noch hat. Ein empfangenes Repository öffnest du mit dem Passwort aus dem Kit des sendenden Servers.

**Ein REST-Server antwortet mit `403 Forbidden`?** Er erlaubt kein Löschen. Nimm restic auf dem Rechner, auf dem der Ordner liegt, und installiere es dort, falls es fehlt. Gib dort die Zeilen mit `export` ein, mit dem Pfad des Ordners auf diesem Rechner als `<repo>`. Lass die Zeilen für die Anmeldung weg und mach mit dem Schritt weiter, der abgelehnt wurde.

**BombVault läuft nicht in Docker?** Installiere [restic](https://restic.net), öffne ein Terminal in einem leeren Ordner und melde dich an, [wie es das Recovery-Kit beschreibt](recovery-kit.md#restic).

**Schritt 7 findet noch Fehler, oder restic kann den Ordner nicht öffnen?** Behalte den Ordner, richte einen neuen Speicherort ein und sichere dorthin. Ab da sind deine neuen Sicherungen sicher, und ältere sind vielleicht in einer anderen Kopie noch ganz.

## Auf keinem eingehängten Pool oder Share {#no-mounted-pool}

Der Ordner liegt im Arbeitsspeicher und wäre nach einem Neustart weg. Hänge den Pool ein und sichere noch einmal.

## Einer Sicherung ging der Speicher aus {#a-large-backup-was-killed-for-running-out-of-memory}

Setze unter **Einstellungen > System > Leistung** das **Speicherlimit pro Sicherung**. Es muss deutlich unter dem liegen, was der Container von BombVault nutzen darf. Das zeigt `docker stats` im Terminal des Servers in der Spalte `LIMIT`.

## Ein Live-Snapshot einer VM ist nicht gelaufen {#a-live-vm-snapshot-did-not-run}

Der Pfad der Disk muss mit `/mnt/cache` oder `/mnt/diskX` beginnen, nicht mit `/mnt/user`. Stoppe die VM, bearbeite sie in Unraid und trage den Pfad ein, unter dem die Datei wirklich liegt. **Graceful (Herunterfahren)** geht auch mit `/mnt/user`. Siehe [Methode wählen](vm-methods.md#per-vm-method).

## Eine VM-Sicherung nennt eine fehlende Datei {#vm-chain}

Eine Datei eines Snapshots fehlt oder liegt außerhalb von `/mnt`. Prüfe im VM Manager, ob der Snapshot noch da ist.

## Ein Datenbank-Dump ist fehlgeschlagen {#a-database-dump-failed}

Die Sicherung selbst ist in Ordnung. Der Grund steht beim Lauf des Dumps:

| Grund | Was du tust |
|---|---|
| Anmeldung abgelehnt | Prüfe die Passwortvariable am Datenbank-Container, etwa `POSTGRES_PASSWORD`. Bei Redis und Valkey setzt du `REDIS_PASSWORD`. |
| Fehlende Rechte | Setze ein echtes Root-Passwort statt eines zufälligen. |
| Systemtabellen brauchen ein Upgrade | Setze `MARIADB_AUTO_UPGRADE=1` und starte den Container neu. |
| Kein Dump-Werkzeug | Nimm das offizielle Image, oder schalte den Dump aus. |
| Zeitlimit | Erhöhe `DB_DUMP_MAX_HOURS` am Container von BombVault. |
| Kam nicht mehr voran | Meist blockiert die App, der die Datenbank gehört. Die nächste Sicherung versucht es wieder. |
| Container pausiert oder startet neu | Schau in sein Log. |

Ist ein Dump als beschädigt markiert, lösche ihn aus der Liste.

## Ein Import ist fehlgeschlagen {#an-import-failed}

Deine alten Daten liegen sicher in `<data folder>.bombvault-before-import-<timestamp>`. So gehst du zurück:

1. Stoppe den Container.
2. Benenne den aktuellen Datenordner um.
3. Gib dem aufbewahrten Ordner den ursprünglichen Namen.
4. Starte den Container.

Ist der Datenordner ein ZFS-Dataset, verschiebe den Inhalt, statt umzubenennen.

## Eine Wiederherstellung ist nicht gestartet {#a-restore-aborted-before-it-started}

Geändert wurde nichts. Die Meldung nennt den Grund:

- **Port oder IP ist belegt:** Mach ihn frei und versuch es noch einmal.
- **Das Netzwerk fehlt:** Richte `br0` oder ein anderes macvlan-Netzwerk in den Docker-Einstellungen ein. Bei einer gelöschten TrueNAS-App installiere sie zuerst unter demselben Namen neu.

## Alte Sicherungen werden nicht gelöscht {#retention-stopped-deleting-old-backups-of-one-entry}

Eine offene Anomalie behält sie. Sieh sie dir auf der Seite [Anomalien](anomalies.md) an. Fehlen Daten, stelle sie zuerst wieder her. Quittiere die Anomalie danach.

## Ein Eintrag bleibt bei Lernt N/10 {#an-entry-stays-at-learning-n10}

Er braucht 10 erfolgreiche Sicherungen. Die Zählung beginnt neu nach **Als erwartet markieren** oder wenn du seine Ordner änderst. Ein Eintrag ohne Plan lernt nicht.

Sagt die Karte **Anomalien**, dass sich ein Repository nicht lesen ließ, versucht es BombVault einmal am Tag wieder.

## Ein Export ist fehlgeschlagen {#a-plain-export-failed-instead-of-writing-a-file}

Für die Exporte sind eigene Schlüssel des Verschlüsselungsprogramms age eingetragen, und age nimmt sie nicht an. Klicke unter **Einstellungen > System** bei **Deine eigenen age-Schlüssel** auf **Entfernen**. Danach schützt dein Anmeldepasswort die Exporte. Ohne Passwort sind sie nicht verschlüsselt.
