# Verschlüsselung und Schlüssel

restic verschlüsselt deine Sicherungen. Das ist von Anfang an so: **Einstellungen > Sicherheit > Verschlüsselung > Sicherungen verschlüsseln**.

![Die Karte Verschlüsselung: Alles ist verschlüsselt, fünf Wiederherstellungscodes sind noch unbenutzt.](assets/screenshots/security/encryption-dark.png#only-dark)
![Die Karte Verschlüsselung: Alles ist verschlüsselt, fünf Wiederherstellungscodes sind noch unbenutzt.](assets/screenshots/security/encryption-light.png#only-light)

## Was öffnet was {#keys}

| Du hast | Damit öffnest du |
|---|---|
| Das Anmeldepasswort | BombVault, seine Dateien und die Sicherungen |
| Das [Recovery-Kit](recovery-kit.md) | Alle Sicherungen, auch ohne BombVault |
| `APP_KEY` in `/config/app.key` | Alle Sicherungen dieses Servers |
| Einen Wiederherstellungscode aus der Karte **Verschlüsselung** | Die Dateien von BombVault auf einem anderen Rechner, nicht die Sicherungen |
| Den Wiederherstellungscode eines [Schlüsselhüters](key-keeper.md) | Das dort verwahrte Recovery-Kit |

## Das Passwort verschlüsselt die Dateien von BombVault {#one-password}

Einstellungen, Zugangsdaten, Verlauf und Vorlagen in `/config` werden verschlüsselt, sobald du ein Anmeldepasswort setzt.

- **Nach einem Umzug auf andere Hardware** fragt BombVault einmal nach dem Passwort oder einem Wiederherstellungscode. Bis dahin läuft keine Sicherung.
- **Wiederherstellungscodes:** Klicke in der Karte **Verschlüsselung** auf **Codes erstellen**. Du bekommst fünf, und jeder gilt einmal.
- **Zurück auf eine ältere Version:** Entferne zuerst das Passwort und warte, bis die Karte sagt, dass nichts mehr übrig ist. Ältere Versionen können die verschlüsselten Dateien nicht lesen.

Zwei Schlüssel bleiben lesbar, weil BombVault sie vor deiner Anmeldung braucht: den des Zertifikats in `certs/` und den für ZFS-Repliken in `ssh-replica/`.

## Das Passwort öffnet deine Sicherungen {#password-opens-backups}

Nach einem Totalverlust tippst du dein Anmeldepasswort in den [Notfall-Assistenten](emergency.md), und alles kommt zurück.

!!! warning "Nimm ein langes Passwort"
    Wer einen Speicherort kopiert, kann beliebig lange Passwörter daran ausprobieren.

- War ein Speicherort offline, als du das Passwort gesetzt hast, nennt ihn die Karte **Verschlüsselung**. Melde dich noch einmal an, während er erreichbar ist.
- Änderst du das Passwort, nimmt ein Speicherort mit Löschschutz auch das alte noch an.
- Für [Knoten](nodes.md) und [Gemeinsame Repositories](shared-repository.md) gilt das nicht. Nimm dafür das Recovery-Kit.

## Nach der Übernahme eines anderen Servers {#backup-key}

Der Notfall-Assistent legt den Schlüssel des alten Servers neben den eigenen dieses Servers. Änderst du später `APP_KEY`, kann BombVault den alten nicht lesen und hört auf zu sichern. **Braucht dich** sagt das. Setze den Schlüssel zurück, oder lade das Recovery-Kit unter **Wiederherstellung > Notfall** noch einmal.
