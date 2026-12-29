# Verschlüsselung und Schlüssel

BombVault verschlüsselt deine Sicherungen mit restic. Das ist ab Werk eingeschaltet, du musst nichts tun. Der Schalter **Sicherungen verschlüsseln** steht unter **Einstellungen > Sicherheit > Verschlüsselung** und gilt für neue Speicherorte.

![Die Karte Verschlüsselung: Alles ist verschlüsselt, fünf Wiederherstellungscodes sind noch unbenutzt.](assets/screenshots/security/encryption-dark.png#only-dark)
![Die Karte Verschlüsselung: Alles ist verschlüsselt, fünf Wiederherstellungscodes sind noch unbenutzt.](assets/screenshots/security/encryption-light.png#only-light)

## Was öffnet was {#keys}

| Du hast | Damit öffnest du |
|---|---|
| Das Anmeldepasswort | BombVault, seine Dateien und die Sicherungen |
| Das [Recovery-Kit](recovery-kit.md) | Alle Sicherungen, auch ohne BombVault |
| Den `APP_KEY`, den Schlüssel dieses Servers | Alle Sicherungen dieses Servers |
| Einen der fünf Wiederherstellungscodes aus der Karte **Verschlüsselung** | Die Dateien von BombVault auf einem anderen Rechner. Gibt es einen [Schlüsselhüter](key-keeper.md), auch das dort verwahrte Recovery-Kit und damit alle Sicherungen |

Der `APP_KEY` steht im Recovery-Kit und in der Datei `/config/app.key`. Hast du ein Anmeldepasswort gesetzt, ist diese Datei verschlüsselt, und du kannst ihn dort nicht ablesen. Nimm dann das Kit.

## Das Passwort verschlüsselt die Dateien von BombVault {#one-password}

Einstellungen, Zugangsdaten, Verlauf und Vorlagen in `/config` werden verschlüsselt, sobald du ein Anmeldepasswort setzt.

- **Nach einem Umzug auf andere Hardware** fragt BombVault einmal nach dem Passwort oder einem Wiederherstellungscode. Bis dahin läuft keine Sicherung.
- **Wiederherstellungscodes:** Klicke in der Karte **Verschlüsselung** auf **Codes erstellen**. Du bekommst fünf, und jeder gilt einmal. Sie öffnen auch die Kopie bei einem [Schlüsselhüter](key-keeper.md) und ersetzen den Code aus deiner [Authenticator-App](login.md#two-factor).
- **Zurück auf eine ältere Version:** Entferne zuerst das Passwort und warte, bis auf der Karte **Nicht verschlüsselt** steht. Ältere Versionen können die verschlüsselten Dateien nicht lesen.

Zwei Schlüssel bleiben lesbar, weil BombVault sie vor deiner Anmeldung braucht: den des Zertifikats in `certs/` und den für ZFS-Repliken in `ssh-replica/`.

## Das Passwort öffnet deine Sicherungen {#password-opens-backups}

Nach einem Totalverlust tippst du dein Anmeldepasswort in den [Notfall-Assistenten](emergency.md), und alles kommt zurück.

!!! warning "Nimm ein langes Passwort"
    Wer einen Speicherort kopiert, kann beliebig lange Passwörter daran ausprobieren.

- War ein Speicherort offline, als du das Passwort gesetzt hast, nennt ihn die Karte **Verschlüsselung**. Melde dich noch einmal an, während er erreichbar ist.
- Änderst du das Passwort, lässt sich ein Speicherort mit Löschschutz auch mit dem alten noch öffnen.
- Die Sicherungen von [Knoten](nodes.md) und in [gemeinsamen Repositories](shared-repository.md) öffnet dein Passwort nicht. Nimm dafür das Recovery-Kit.

## Nach der Übernahme eines anderen Servers {#backup-key}

Der Notfall-Assistent legt den Schlüssel des alten Servers neben den eigenen dieses Servers. Änderst du später `APP_KEY`, kann BombVault den alten nicht lesen und hört auf zu sichern. **Braucht dich** sagt das. Setze den Schlüssel zurück, oder lade das Recovery-Kit unter **Wiederherstellung > Notfall** noch einmal.
