# Notfall-Assistent

Nimm ihn, wenn dein Server weg ist oder neu aufgesetzt wurde.

Eines davon reicht: das Anmeldepasswort des alten Servers, sein [Recovery-Kit](recovery-kit.md) oder ein [Schlüsselhüter](key-keeper.md), also ein anderer Server, der den Schlüssel für dich verwahrt.

## Schritt für Schritt {#emergency}

![Der Notfall-Assistent im ersten Schritt. Er fragt nach dem Passwort des alten Servers und danach, wo dessen Sicherungen liegen.](assets/screenshots/offsite/emergency-dark.png#only-dark)
![Der Notfall-Assistent im ersten Schritt. Er fragt nach dem Passwort des alten Servers und danach, wo dessen Sicherungen liegen.](assets/screenshots/offsite/emergency-light.png#only-light)

1. Installiere BombVault auf dem neuen Server und klicke auf **Ich habe schon Sicherungen**. Auf einem laufenden Server nimmst du **Wiederherstellung > Notfall**.
2. **Öffnen:** Gib das **Passwort des alten Servers** ein und sag, wo die Sicherungen liegen. Bei einer Platte reicht es, die Platte zu nennen. Oder wähle **Ich habe das Recovery-Kit** oder **Meine Gruppe fragen**. Klicke dann auf **Öffnen**.
3. **Warten.** BombVault übernimmt den alten Schlüssel und die alten Einstellungen und startet neu. Du meldest dich weiter mit dem Passwort dieses Servers an. Passkeys musst du neu einrichten.
4. **Zurückholen:** Die Liste zeigt, was gefunden wurde. Alle Container und VMs, die es auf diesem Server noch nicht gibt, sind schon ausgewählt. Ändere die Auswahl, wenn du willst, und klicke auf **Zurückholen**.
5. Starte zuerst deine Datenbanken, dann die Apps. **Danach gestoppt lassen** ist eingeschaltet, also startet nichts von allein.
6. **Lade ein neues Recovery-Kit herunter.** Das alte gehört zur alten Installation.

ZFS-Datasets holst du später auf der Seite **Wiederherstellung** zurück.

Ins Passwortfeld passt auch der 64 Zeichen lange Schlüssel des alten Servers.

## Wenn es hakt {#stops}

| Meldung | Was du tust |
|---|---|
| Ein Speicherort hat sich nicht geöffnet | Behebe, was er meldet, und klicke auf **Erneut versuchen**, oder mach ohne ihn weiter. |
| Eine Anmeldung fehlt | Gib sie ein, dann **Erneut versuchen**. |
| Dieser Server ist schon eingerichtet | Entscheide, ob die alten Einstellungen seine eigenen ersetzen dürfen. |
| Dieser Server hat eigene Sicherungen | Er behält seinen Schlüssel. Nimm stattdessen [Aus einem alten Sicherungsordner](restore-other-server.md#old-backup-folder). |

**Übernahme rückgängig machen** holt den eigenen Schlüssel dieses Servers zurück, solange noch keine Sicherung gelaufen ist.

## Beispiel: ein neuer Server aus dem Recovery-Kit {#example-emergency}

TOWER ist mitsamt seinen Platten gestorben. Er hatte 23 Container und 2 VMs mit Kopien bei Backblaze B2. Du hast das Recovery-Kit und eine neue Unraid-Kiste.

1. Installiere BombVault. Für die VMs braucht es eine Verbindung zum Server selbst (**Host-SSH**). [Richte sie zuerst ein](vm-backup-ssh-setup.md), das dauert etwa fünf Minuten.
2. Klicke auf **Ich habe schon Sicherungen**, dann auf **Ich habe das Recovery-Kit**, und lege die Datei ab.
3. Der Assistent meldet, dass sich der lokale Ordner nicht geöffnet hat, weil die Platte weg ist. B2 ist offen, also klicke auf **Weiter**.
4. Warte den Neustart ab. Speicherorte, Zeitpläne und Regeln sind wieder da.
5. Die Liste zeigt 23 Container und 2 VMs. Klicke auf **Zurückholen**. Am Ende steht da **25 wiederhergestellt, 0 fehlgeschlagen**.
6. Lade das neue Recovery-Kit herunter und klicke auf **Fertig**.
7. Starte die Datenbanken, dann die Apps. Öffne die **Übersicht** und erledige, was unter **Braucht dich** steht. Läuft alles, klicke dort auf **Jetzt alles sichern**.

## Wenn die Selbstsicherung fehlt {#no-self-backup}

Dann kommen deine Einstellungen nicht zurück, und du richtest Zeitpläne und Regeln neu ein. Aus einer Off-site-Kopie kommen Container und VMs **nur als Dateien** zurück, weil ihre Einstellungen in der Selbstsicherung stecken. Beuge deshalb vor: Schalte unter **Einstellungen > Speicherorte** für die **Selbstsicherung** auch einen Ort außer Haus ein.

Nach so einem Neuaufbau kopiert BombVault noch nichts an deine anderen Speicherorte, bis du die [Kopien freigibst](offsite-copies.md#after-a-rebuild).

## Absichtlich auf einen neuen Server umziehen {#planned-move}

Läuft der alte Server noch, exportiere seine [Einstellungsdatei](settings-file.md) und importiere sie auf dem neuen.
