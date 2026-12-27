# ZFS-Datasets

BombVault sichert ein Dataset samt allem darunter aus einem einzigen Snapshot. Du kannst die Sicherungen durchsehen und einzelne Dateien wiederherstellen.

## Bevor du anfängst {#requirements}

- Die [SSH-Verbindung zum Server](vm-backup-ssh-setup.md), dieselbe wie für VMs.
- Unraid 6.12 oder neuer, oder TrueNAS SCALE.
- **Host Data** auf `/mnt` mit dem Access Mode **Read/Write - Slave**, das ist die Vorgabe.

## Ein Dataset hinzufügen {#items-and-children}

1. Schalte unter **Einstellungen > Allgemein** die **ZFS-Datasets** ein.
2. Öffne auf der Seite **Sicherungen** den Punkt **Mehr > ZFS-Verbindung zu diesem Server** und teste die Verbindung.
3. Klicke auf **Hinzufügen > Ein ZFS-Dataset** und wähle das oberste Dataset, zum Beispiel `cache/appdata`.
4. Schalte untergeordnete Datasets aus, die du nicht willst.

    ![Das Fenster zum Hinzufügen von ZFS-Datasets: Eines ist ausgewählt, eines seiner Unter-Datasets ausgeschaltet.](assets/screenshots/zfs/add-dark.png#only-dark)
    ![Das Fenster zum Hinzufügen von ZFS-Datasets: Eines ist ausgewählt, eines seiner Unter-Datasets ausgeschaltet.](assets/screenshots/zfs/add-light.png#only-light)

5. Öffne den Tab **Einstellungen** des Eintrags und klicke auf **Snapshot-Zugriff testen**.

Neue untergeordnete Datasets kommen von selbst dazu. Ein Dataset, das BombVault nicht lesen kann, wird übersprungen und im Lauf genannt. Was dann zu tun ist, sagen dir die [Fehlercodes](zfs-problems.md#reason-codes).

**Ein Dataset kann nur in einem Eintrag stecken.**{#overlap} Um Einträge zusammenzuführen, lösche die kleinen, behalte ihre Sicherungen und füge das Dataset darüber hinzu. Der Verlauf geht weiter.

## Apps für den Snapshot stoppen {#consistency}

Im Tab **Einstellungen** des Eintrags:

- **Diese Container für den Snapshot stoppen** hält sie für ein paar Sekunden an. Lässt sich einer nicht stoppen, schlägt die Sicherung fehl, und die anderen starten wieder.
- **Ein Befehl vor und nach dem Snapshot** läuft in einem Container deiner Wahl, zum Beispiel für den Dump einer Datenbank. Schlägt der erste Befehl fehl, wird nichts gesichert.

!!! warning "Hier gibt es keine automatischen Datenbank-Dumps"
    Dumps laufen nur mit der Sicherung des Containers selbst. Sicherst du eine Datenbank nur über ihr Dataset, stoppe sie oder gib ihr einen Befehl.

Ein Container, der auch für sich gesichert wird, ist doppelt gespeichert.

## Was in der Sicherung steckt {#contents}

Dateien, Ordner, Eigentümer, Rechte, Zeiten, erweiterte Attribute und die ZFS-Eigenschaften, die du gesetzt hast.

Nicht dabei sind:

- **Volumes (zvols).**{#volumes} Das Volume einer VM wird mit der VM gesichert. Andere Volumes sichert BombVault nicht.
- Deine eigenen ZFS-Snapshots.
- Eigentümer und Rechte des obersten Ordners jedes Datasets.
- **Der Image-Speicher von Docker.** Füge die Datasets darunter hinzu, etwa `appdata`.

Prüfe selbst, ob die NFSv4-ACLs von SMB-Freigaben auf TrueNAS so zurückkommen, wie du sie brauchst. Bestätigt ist das noch nicht.

## Verschlüsselte Datasets {#encryption}

Sie werden nur gesichert, solange ihr Schlüssel geladen ist. Führe `zfs load-key` aus und hänge sie ein. Die Daten in der Sicherung schützt die Verschlüsselung von BombVault, falls sie eingeschaltet ist.

## Auf TrueNAS {#truenas}

- Der SSH-Dienst muss laufen, und der Host-SSH-Schlüssel muss unter **Credentials > Users** bei **root** stehen.
- **Host Data** muss ein Pfad auf dem Host oberhalb der Datasets sein, etwa `/mnt/tank`. Siehe [Installation auf TrueNAS SCALE](install-truenas.md).
- Für einen anderen Benutzer als root führe das auf dem obersten Dataset aus:

    ```sh
    zfs allow <user> snapshot,destroy,mount <dataset>
    ```

    Für das Wiederherstellen in ein neues Dataset braucht es außerdem `create` auf dem Dataset darüber.

## Mehr {#replica}

| Du willst | Weiter zu |
|---|---|
| Daten zurückholen | [Ein Dataset wiederherstellen](zfs-restore.md) |
| Datasets auf einen zweiten ZFS-Server kopieren | [ZFS-Replik](zfs-replica.md) |
| ein Problem lösen | [Probleme mit ZFS](zfs-problems.md) |
