# Recovery-Kit

Das Recovery-Kit öffnet deine Sicherungen, auch wenn BombVault weg ist. Es ist eine einzige Datei mit dem Schlüssel und allen Speicherorten samt Zugangsdaten. Dazu kommen das Passwort und die Befehle für restic, das Programm hinter den Sicherungen.

## So bekommst du es {#recovery-kit}

1. Setze unter **Einstellungen > Sicherheit** ein Anmeldepasswort.
2. Öffne **Einstellungen > Wiederherstellung** und klicke auf **Recovery-Kit herunterladen**.

    ![Die Karte Für den Notfall mit dem Knopf zum Herunterladen des Recovery-Kits.](assets/screenshots/security/recovery-kit-dark.png#only-dark)
    ![Die Karte Für den Notfall mit dem Knopf zum Herunterladen des Recovery-Kits.](assets/screenshots/security/recovery-kit-light.png#only-light)

3. Bewahre es getrennt vom Server auf, zum Beispiel in einem Passwortmanager oder ausgedruckt in einem Safe.
4. Klicke auf der Übersicht auf **Sicher aufbewahrt**.

!!! danger "Ohne Schlüssel sind deine Sicherungen verloren"
    Sind BombVault und sein Schlüssel weg, brauchst du für verschlüsselte Sicherungen eins von dreien: das Kit, einen [hinterlegten Schlüssel](key-keeper.md) oder das [Anmeldepasswort, das die Sicherungen öffnet](encryption.md#password-opens-backups). Wer das Kit hat, kann deine Sicherungen lesen.

Lade es erneut herunter, nachdem du:

- einen Speicherort hinzugefügt oder Zugangsdaten geändert hast
- einen [Knoten](nodes.md) hinzugefügt oder das Ziel seiner Sicherungen geändert hast
- den Notfall-Assistenten benutzt hast

## Nur mit restic wiederherstellen {#restic}

Installiere [restic](https://restic.net) auf einem Rechner, der den Speicherort erreicht, und öffne dort ein Terminal. Das Kit listet die Befehle für jedes Repository, also jeden Ordner mit Sicherungen. Eine Sicherung darin heißt Snapshot. Schau dir die Größen an, bevor du einen wählst:

!!! warning "Der neueste Snapshot ist nicht immer der gute"
    Nach einem Datenverlust kann er fast leer sein. Nach Ransomware kann er verschlüsselte Dateien in der üblichen Größe enthalten. Läuft BombVault noch, nennt dir die Seite [Anomalien](anomalies.md) die letzte gute Sicherung.

Container und VMs kommen nur aus dem ursprünglichen Repository vollständig zurück. Off-site-Kopien und geholte Kopien enthalten nur die Dateien. Die Einstellungen der Container und VMs stecken dann in der Selbstsicherung.

## Der Name eines Servers im Repository {#backup-host}

Jeder Server schreibt unter einem eigenen restic-Host, etwa `bv-3f9a0c41d2e7`. Alte Sicherungen können den Host `bombvault` haben. Die Befehle im Kit geben beide mit `--host` an. Ohne das könnte `latest` die Sicherung eines anderen Servers erwischen.

## Das restic-Passwort selbst ausrechnen {#if-you-do-not-have-the-kit-to-hand}

Ohne das Kit brauchst du dafür den `APP_KEY`, den Schlüssel von BombVault mit 64 Zeichen. Er steht in `/config/app.key`. Mit einem Anmeldepasswort ist diese Datei verschlüsselt, dann hilft nur eine eigene Notiz. Setze ihn in einem Linux-Terminal für `$APP_KEY` ein:

```sh
printf 'bombvault:restic-repo' | openssl dgst -sha256 -mac HMAC -macopt hexkey:$APP_KEY -r | cut -d' ' -f1
echo "bv-$(printf 'bombvault:host' | openssl dgst -sha256 -mac HMAC -macopt hexkey:$APP_KEY -r | cut -c1-12)"
```

Die erste Zeile gibt das restic-Passwort aus, die zweite den Host. Hast du einen alten Server durch einen neuen ersetzt, nimm den Schlüssel des alten.

!!! warning "Für empfangene Sicherungen brauchst du den Schlüssel des Absenders"
    Eine Kopie von einem anderen Server öffnet sich nur mit dessen Schlüssel. Mit dem falschen fragt restic einfach immer wieder nach dem Passwort.

## Ein versiegeltes Kit {#sealing-the-kit}

Das betrifft dich nur, wenn unter **Einstellungen > System** die Zeile **Deine eigenen age-Schlüssel** steht. BombVault verschlüsselt das Kit dann mit dem Programm age und diesen Schlüsseln, und die Datei endet auf `.md.age`. Du kannst es trotzdem ausdrucken oder einfügen. Bewahre deinen privaten age-Schlüssel woanders auf, sonst brauchst du das Kit, um das Kit zu öffnen.
