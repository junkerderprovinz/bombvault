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
