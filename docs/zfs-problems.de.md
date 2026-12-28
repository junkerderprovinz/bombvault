# Probleme mit ZFS

Der Lauf und die Seite des Eintrags benennen ein Problem mit einem Code. Bei den meisten steht die Lösung gleich daneben.

## Die Verbindung prüfen {#mountinfo}

**Snapshot-Zugriff testen** im Tab **Einstellungen** des Eintrags erstellt einen Snapshot, sucht ihn und entfernt ihn wieder. Willst du selbst nachsehen, gib das im Terminal des Servers ein, in Unraid über das Symbol `>_` oben rechts:

```sh
docker exec BombVault grep zfs /proc/self/mountinfo
```

Zu jedem Dataset sollte es eine Zeile mit `master:` und einer Zahl geben. Wenn nicht, öffne in Unraid im Tab **Docker** die Einstellungen von BombVault (**Edit**). Stelle dort bei **Host Data** den Access Mode auf **Read/Write - Slave** und starte BombVault neu.

## Codes {#reason-codes}

### Verbindung zum Server {#codes-connection}

Alle Felder mit **Host SSH** und das Feld **Host Data** stehen in den Container-Einstellungen von BombVault, in Unraid unter **Docker** > BombVault > **Edit**.

| Code | Was du tust |
|---|---|
| `ssh-missing` | Richte die [SSH-Verbindung](vm-backup-ssh-setup.md) ein. |
| `host-placeholder` | Trage bei **Host SSH: Address** die IP des Servers ein. |
| `host-fallback` | Nichts. Der Platzhalter steht noch drin, aber die Verbindung klappt. |
| `ssh-unreachable` | Prüfe Adresse, Port und ob SSH an ist. |
| `ssh-auth` | Öffne **Sicherungen > Mehr > ZFS-Verbindung zu diesem Server** und führe den Befehl von dort einmal auf dem Server aus. |
| `zfs-not-found` | Richte **Host SSH: Address** auf den Rechner mit den Pools. |
| `zfs-permission` | Trage bei **Host SSH: User** `root` ein, oder [gib dem Benutzer Rechte](zfs-datasets.md#truenas). |
| `uri-mismatch` | Die Variable [`LIBVIRT_URI`](configuration.md#environment-variables) ist die volle Adresse für VMs. Sie nennt einen anderen Server oder Benutzer als die SSH-Felder. Leere **Host SSH: Address** und **Host SSH: User**, dann nimmt BombVault beides aus der Variable. |
| `propagation-missing`, `snapshot-loop` | Stelle **Host Data** auf **Read/Write - Slave** und starte BombVault neu. |
| `zfs-error` | Lies die Meldung in den Details. |

### Ein Dataset wurde übersprungen {#codes-skipped}

| Code | Was du tust |
|---|---|
| `canmount-off` | In Ordnung bei einem Dataset, das nur andere enthält. Liegen Daten darin, führe auf dem Server `zfs set canmount=on <dataset>` und dann `zfs mount <dataset>` aus. |
| `legacy-mount`, `no-mountpoint` | Gib ihm auf dem Server einen Ordner unterhalb von `/mnt`: `zfs set mountpoint=/mnt/<pool>/<name> <dataset>`. |
| `not-mounted` | Führe auf dem Server `zfs mount <dataset>` aus. Damit es nach einem Neustart so bleibt, führe auch `zfs set canmount=on <dataset>` aus. |
| `key-not-loaded` | Führe auf dem Server `zfs load-key <dataset>` und dann `zfs mount <dataset>` aus. |
| `snapdir-disabled` | Führe `zfs set snapdir=hidden <dataset>` aus. |
| `not-visible` | Sein Ordner (Mountpoint) liegt außerhalb von Host Data. Verlege ihn mit `zfs set mountpoint=/mnt/<pool>/<name> <dataset>`. Apps, die ihn nutzen, brauchen dann den neuen Pfad. |
| `shfs-only` | Binde in Unraid `/mnt` als Host Data ein, nicht `/mnt/user`. |
| `snapshot-not-visible` | Nutze **Snapshot-Zugriff testen**. |
| `zvol`, `not-filesystem` | Es ist ein Volume. Siehe [Was in der Sicherung steckt](zfs-datasets.md#volumes). |
| `gone`, `not-found` | Das Dataset gibt es nicht mehr. Seine Sicherungen lassen sich trotzdem wiederherstellen. |

### Einen Eintrag anlegen oder ändern {#codes-entry}

| Code | Was du tust |
|---|---|
| `invalid-name` | Benenne das Dataset um. |
| `name-too-long` | Benenne das Dataset um, das die Meldung nennt. Geht das nicht, nimm statt des ganzen Baums einzelne Datasets mit kürzeren Namen als Einträge. |
| `invalid-exclude` | Korrigiere das Muster. Ein untergeordnetes Dataset lässt du weg, indem du es ausschaltest. |
| `overlaps-item` | Das Dataset steckt schon in [einem anderen Eintrag](zfs-datasets.md#overlap). |
| `docker-storage` | Füge die Datasets darunter hinzu, etwa `appdata`. |
| `container-unknown`, `container-is-self` | Nimm den Container aus der Liste. |

### Die Sicherung ist fehlgeschlagen {#codes-backup}

| Code | Was du tust |
|---|---|
| `nothing-readable` | Schau dir die Codes der übersprungenen Datasets an. |
| `snapshot-failed`, `backup-failed` | Lies die Meldung im Lauf. |
| `containers-busy` | Versuch es später noch einmal. Gerade lief eine Container-Sicherung. |
| `consistency-stop-failed` | Ein Container ließ sich nicht stoppen. Prüfe ihn oder nimm ihn aus der Liste. |
| `pre-snapshot-failed` | Der Befehl, den du beim Eintrag unter **Befehl vor dem Snapshot** eingetragen hast, ist fehlgeschlagen. Der Lauf zeigt seine Ausgabe. |
| `not-reached` | Starte die Sicherung noch einmal. |
| `leftover-snapshots` | Klicke auf **Jetzt entfernen**. Siehe unten. |

### Das Wiederherstellen ist fehlgeschlagen {#codes-restore}

| Code | Was du tust |
|---|---|
| `read-only-mount` | Stelle **Host Data** auf **Read/Write - Slave**, oder stelle in einen Ordner wieder her. |
| `destination-not-mounted` | Wähle einen Ordner auf einem Pool oder einer Freigabe. |
| `not-enough-space` | Schaffe Platz oder wähle einen anderen Ordner. |
| `safety-snapshot-failed` | Lies die Meldung. Es wurde nichts wiederhergestellt. |
| `safety-name-too-long` | Schalte den Sicherheits-Snapshot aus, oder stelle in einen Ordner wieder her. |
| `dataset-exists` | Wähle einen neuen Namen. |
| `create-failed` | Prüfe, ob das Dataset darüber existiert. |
| `new-dataset-not-visible` | Hänge das neue Dataset unter Host Data ein und stelle dorthin wieder her. |
| `set-properties-failed` | Lies die Meldung. Es wurde nichts wiederhergestellt. |
| `set-limits-failed` | Die Dateien sind zurück. Setze Quota oder Reservierung selbst. |

## Übrig gebliebene Snapshots {#leftover-snapshots}

BombVault entfernt seine Sicherungs-Snapshots, etwa `cache/appdata@bombvault-20260924021500`, gleich nach der Sicherung. Bleibt einer stehen, verschwindet er bei der nächsten Sicherung, beim nächsten Start oder wenn du beim Eintrag auf **Jetzt entfernen** klickst. Von Hand geht es so:

```sh
zfs destroy -r cache/appdata@bombvault-20260924021500
```

Namen mit `bombvault-replica-` gehören zu einer [Replik](zfs-replica.md), Namen mit `bombvault-prerestore-` sind [Sicherheits-Snapshots](zfs-restore.md#safety-snapshot). Deine eigenen Snapshots werden nie angefasst.

## Anomalien {#anomalies}

Jedes Dataset wird für sich beobachtet. Ein Dataset, das der letzte Lauf noch lesen konnte und dieser nicht, gilt als geleert. Solange der Befund offen ist, werden nur die alten Sicherungen dieses Datasets aufgehoben. Siehe [Anomalien](anomalies.md).
