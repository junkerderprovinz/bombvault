# Eine Replik nutzen

Klicke im Tab **Sicherungen** des Eintrags auf die Zeile **ZFS-Replik**. Sie listet die Snapshots auf dem Ziel und zeigt diese Befehle mit deinen echten Namen.

## Eine Datei holen {#file}

Liegt der Snapshot dank **Auf diesem Server behalten** auch hier, kopierst du die Datei direkt:

```sh
cp /mnt/cache/appdata/.zfs/snapshot/bombvault-replica-20261103014100/plex/Preferences.xml /mnt/user/restore/
```

Auf dem Ziel erstellst du einen Klon und schaust hinein. Er belegt keinen Platz, und `zfs destroy` entfernt ihn wieder:

```sh
zfs clone backup/bombvault-replica/tower/cache/appdata@bombvault-replica-20261006014100 backup/bombvault-replica/clone-appdata
```

## Ein Dataset zurückholen {#bring-back}

Klicke auf **Als neues Dataset zurückholen**. BombVault schickt es als `<dataset>-bombvault-restore-<time>` neben das Original zurück. Das Original bleibt unberührt.

## Auf dem Ziel weiterarbeiten, wenn der Server weg ist {#replica-use}

Damit wird aus der Kopie ein normales, beschreibbares Dataset:

```sh
zfs inherit -r readonly backup/bombvault-replica/tower/cache/appdata && zfs list -rH -o name -t filesystem backup/bombvault-replica/tower/cache/appdata | xargs zfs set canmount=on && zfs mount -a
```

!!! warning "Hier endet die Replik"
    In eine Kopie, die du verändert hast, schreibt BombVault nicht. Willst du wieder dorthin replizieren, rette, was du brauchst, und zerstöre sie auf dem Ziel. Der nächste Lauf sendet alles neu.

## Beide Seiten zurücksetzen {#rollback}

!!! danger "Das zerstört jeden neueren Snapshot"
    Willst du nur nachsehen, nimm einen Klon oder **Als neues Dataset zurückholen**.

1. Gib auf diesem Server den neuesten Snapshot der Replik frei und setze zurück:

    ```sh
    zfs release -r bombvault-replica cache/appdata@bombvault-replica-20261008014200
    zfs rollback -r cache/appdata@bombvault-replica-20261006014100
    ```

2. Klicke auf **Jetzt replizieren**. Der Lauf bricht ab und nennt den Snapshot, den beide Seiten haben.
3. Setze auf dem Ziel auf den genannten Snapshot zurück. Er kann älter sein, weil das Ziel eigene Aufbewahrungsregeln hat:

    ```sh
    zfs rollback -r backup/bombvault-replica/tower/cache/appdata@bombvault-replica-20261005014000
    ```

4. Wiederhole das für jedes untergeordnete Dataset, das du zurückhaben willst, und klicke dann auf **Jetzt replizieren**.

Zum Zurücksetzen auf den neuesten Snapshot der Replik reicht `zfs rollback` auf diesem Server.

## Snapshots der Replik von Hand entfernen {#remove}

Schaltest du die Replik aus oder löschst den Eintrag, verschwinden ihre Snapshots auf diesem Server. War der Server nicht erreichbar, mach es selbst:

```sh
zfs release -r bombvault-replica <dataset>@<snapshot>
zfs destroy <dataset>@<snapshot>
```
