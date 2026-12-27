# Off-site und Notfall

Eine Sicherung auf demselben Server hilft nicht, wenn der Server brennt, geklaut oder verschlüsselt wird. Diese Seite bringt dich an die richtige Stelle.

## Bevor es passiert {#before}

1. [Füge einen Speicherort](storage-locations.md) außer Haus hinzu und schick [Kopien](offsite-copies.md) dorthin.
2. Sorg mit dem [Löschschutz](delete-protection.md) dafür, dass ein Angreifer sie nicht löschen kann.
3. [Lad das Recovery-Kit herunter](recovery-kit.md) und bewahr es nicht auf dem Server auf.
4. Mach einmal eine [Probe-Wiederherstellung](delete-protection.md#dr-drills).

## Wenn ein Server verloren ist {#emergency}

Installiere BombVault auf dem neuen Server, klicke auf **Ich habe schon Sicherungen** und folge dem [Notfall-Assistenten](emergency.md). Du brauchst dein altes Anmeldepasswort oder das Recovery-Kit.

![Der Notfall-Assistent beim Schritt Wiederherstellen. Die gefundenen Container, VMs und Ordner sind eingeschaltet.](assets/screenshots/offsite/emergency-restore-dark.png#only-dark)
![Der Notfall-Assistent beim Schritt Wiederherstellen. Die gefundenen Container, VMs und Ordner sind eingeschaltet.](assets/screenshots/offsite/emergency-restore-light.png#only-light)

## Ein Thema finden {#topics}

| Thema | Seite |
|---|---|
| NAS, S3, SFTP oder Cloud-Laufwerk hinzufügen | [Speicherort hinzufügen](storage-locations.md) |
| Wann Kopien laufen, Tempo, Wachstum | [Off-site-Kopien](offsite-copies.md) |
| Wie viele Sicherungen bleiben | [Wie lange aufheben](retention.md) |
| Direkt auf ein NAS oder einen Bucket schreiben | [Den eigenen Ordner eines Bereichs verschieben](own-folder.md) |
| Einen Eintrag woandershin schicken | [Wohin ein Eintrag geht](placement.md) |
| Kopien warten nach einem Neuaufbau | [Nach einem Neuaufbau](offsite-copies.md#after-a-rebuild) |
| Sicherungen eines anderen BombVault | [Von einem anderen Server wiederherstellen](restore-other-server.md) |
| Einen Datenbank-Dump von Hand einspielen | [Einen Dump ohne BombVault holen](database-dumps.md#without-bombvault) |

## Mehrere Server {#roles}

Zwei oder mehr Server können die Kopien voneinander aufbewahren. Fang mit [Server koppeln](pairing.md) an und verteil dann die [Rollen](roles.md). Das [Beispiel mit zwei Servern](example-two-servers.md) zeigt alles von Anfang bis Ende.

## Schlüsselhüter {#key-keeper}

Ein zweiter Server kann eine versiegelte Kopie deines Recovery-Kits aufbewahren. Siehe [Schlüsselhüter](key-keeper.md).

## Andere Apps in der Gruppe {#fortress}

ShipLog, TowerTorch, FireSquire und TollRoll können derselben Gruppe beitreten. Siehe [Andere Apps in der Gruppe](group-apps.md).
