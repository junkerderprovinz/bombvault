# Assistenten in der Cloud

ChatGPT, claude.ai, Grok und Le Chat rufen BombVault aus dem Internet auf. BombVault braucht eine öffentliche https-Adresse mit vertrauenswürdigem Zertifikat.

Verlangt dein Proxy eine Anmeldung, lass `/mcp` ohne sie durch. BombVault prüft den Schlüssel selbst.

- **Grok, Le Chat:** Sie nutzen einen Schlüssel. Richte sie über **Client wählen** ein.
- **ChatGPT, claude.ai:** Sie melden sich per OAuth an, wie unten beschrieben.

## Anmeldung über OAuth {#oauth}

1. Setze unter **Einstellungen > Sicherheit** ein Anmeldepasswort.
2. Lass in deinem Proxy `/mcp`, `/oauth/` und `/.well-known/` ohne Anmeldung durch. `/oauth/authorize` darf sie behalten. Trage den Proxy in [`TRUSTED_PROXY`](configuration.md#environment-variables) ein.
3. Schalte auf der MCP-Karte **Anmeldung über OAuth** ein und trage die **Öffentliche Adresse** ein, etwa `https://backup.example.com`.
4. Klicke auf **Client wählen**, suche deinen aus und kopiere die **Connector-URL**.
5. Füge sie im Assistenten ein:
    - **ChatGPT:** Schalte unter **Einstellungen > Apps & Connectors > Erweiterte Einstellungen** den Entwicklermodus ein, klicke auf **Erstellen** und wähle OAuth.
    - **claude.ai:** **Einstellungen > Connectors > Benutzerdefinierten Connector hinzufügen**. Lass Client-ID und Secret leer.
6. BombVault bittet dich, dich anzumelden. Entscheide über **Sicherungen starten erlauben** und klicke auf **Erlauben**.

Jede Anmeldung hat eine Zeile mit **Widerrufen**. Bleibt eine 30 Tage ungenutzt, läuft sie ab. Änderst du die öffentliche Adresse, muss sich jeder Client neu anmelden. Bis zu 10 Clients können angemeldet sein.
