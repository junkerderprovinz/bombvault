# Anmeldung

Alles hier findest du unter **Einstellungen > Sicherheit > Anmeldung**.

![Die Karte Anmeldung mit eingerichtetem Passwort, Zwei-Faktor-Anmeldung und einem Passkey.](assets/screenshots/security/sign-in-dark.png#only-dark)
![Die Karte Anmeldung mit eingerichtetem Passwort, Zwei-Faktor-Anmeldung und einem Passkey.](assets/screenshots/security/sign-in-light.png#only-light)

## Ein Passwort setzen {#login}

1. Tippe ein Passwort ein und speichere es. Am besten 12 Zeichen oder mehr.
2. [Lade das Recovery-Kit herunter](recovery-kit.md).

Das Passwort [verschlüsselt auch die Dateien von BombVault](encryption.md) und öffnet deine Sicherungen nach einem Totalverlust. Fünf Fehlversuche sperren eine Adresse für eine Minute. Ein neues Passwort meldet alle ab.

## Zwei-Faktor-Authentifizierung {#two-factor}

Schalte sie ein und scanne den Code mit deiner Authenticator-App. Hast du noch keine [Wiederherstellungscodes](encryption.md#one-password), bekommst du fünf. Sichere sie. Ohne die App meldest du dich mit einem davon an, und jeder gilt einmal.

## Passkeys {#passkeys}

Mit Passkeys meldest du dich per Fingerabdruck, PIN oder Sicherheitsschlüssel an. Sie brauchen einen echten Domainnamen und ein vertrauenswürdiges Zertifikat, unter `https://<ip>:3443` gehen sie also nicht. Beides bekommst du meist über einen [Reverse Proxy](configuration.md#network). Trage bei **Adresse dieser Instanz** die Adresse ein, unter der du BombVault dann öffnest, etwa `https://backup.example.com`.

## Sitzungen und die Passwortabfrage {#sessions}

**Sitzungen** listet jeden angemeldeten Browser. **Alle anderen abmelden** beendet alle außer deiner.

Liegt deine Anmeldung mehr als 10 Minuten zurück, fragt BombVault vor einer heiklen Änderung noch einmal nach dem Passwort, etwa bei einem neuen Passkey oder API-Token. Das stellst du mit **Bei Änderungen nach dem Passwort fragen** ab.

## BombVault ohne Anmeldung öffnen {#no-sign-in}

Schalte **Anmeldung verlangen** aus. Die Dateien von BombVault bleiben verschlüsselt. Das Recovery-Kit und alles andere, worin Schlüssel stehen, etwa Flash-Sicherungen, lässt sich so nicht herunterladen.

!!! warning "Nur in einem Netzwerk, dem du voll vertraust"
    Jeder darin kann dann Sicherungen starten, wiederherstellen und löschen.

## Passwort vergessen {#forgotten}

1. Klicke auf der Anmeldeseite auf **Passwort vergessen?**
2. Öffne das Log des Containers. Auf Unraid: Tab **Docker**, BombVault-Symbol, **Logs**.
3. Gib innerhalb von 10 Minuten den Code mit 12 Zeichen von dort und ein neues Passwort ein.

Das schaltet die Zwei-Faktor-Authentifizierung aus und entfernt Passkeys, API-Tokens (Schlüssel für Skripte und andere Programme) und MCP-Schlüssel (für KI-Assistenten). Was du davon benutzt, legst du danach neu an. Handys melden sich von selbst wieder an.

Auch das Wiederherstellen der Einstellungen von BombVault entfernt Passkeys, API-Tokens und MCP-Schlüssel.
