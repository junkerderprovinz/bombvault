# Assistenten in der Cloud

ChatGPT, claude.ai, Grok und Le Chat rufen BombVault aus dem Internet auf. BombVault braucht dafür eine öffentliche https-Adresse mit vertrauenswürdigem Zertifikat. Die bekommst du mit einem Reverse Proxy, einem Dienst, der Anfragen an BombVault weiterreicht. Wie du ihn einstellst, steht unter [Zertifikate](mcp-clients.md#tls).

Verlangt der Proxy selbst eine Anmeldung, nimm `/mcp` davon aus. BombVault prüft den Schlüssel selbst.

- **Grok, Le Chat:** Sie nutzen einen Schlüssel. Richte sie über **Client wählen** ein.
- **ChatGPT, claude.ai:** Sie melden sich per OAuth an, wie unten beschrieben.

## Anmeldung über OAuth {#oauth}

1. Setze unter **Einstellungen > Sicherheit** ein Anmeldepasswort.
2. Der Proxy muss die ganze Adresse an BombVault weiterreichen, nicht nur `/mcp`. Im Nginx-Beispiel schreibst du dafür `location /`. Verlangt er eine Anmeldung, nimm auch `/oauth/` und `/.well-known/` davon aus. Nur für `/oauth/authorize` darf er sie weiter verlangen.
3. Trage beim BombVault-Container in die Variable [`TRUSTED_PROXY`](configuration.md#environment-variables) die IP-Adresse des Proxys ein.
4. Schalte unter **Einstellungen > Anbindungen > MCP-Server** die **Anmeldung über OAuth** ein und trage die **Öffentliche Adresse** ein, etwa `https://backup.example.com`.
5. Klicke auf **Client wählen**, suche deinen aus und kopiere die **Connector-URL**.
6. Füge sie im Assistenten ein:
    - **ChatGPT:** Schalte unter **Einstellungen > Apps & Connectors > Erweiterte Einstellungen** den Entwicklermodus ein, klicke auf **Erstellen** und wähle OAuth.
    - **claude.ai:** **Einstellungen > Connectors > Benutzerdefinierten Connector hinzufügen**. Lass Client-ID und Secret leer.
7. BombVault bittet dich, dich anzumelden. Entscheide über **Sicherungen starten erlauben** und klicke auf **Erlauben**.

Jede Anmeldung hat eine Zeile mit **Widerrufen**. Bleibt eine 30 Tage ungenutzt, läuft sie ab. Änderst du die öffentliche Adresse, muss sich jeder Client neu anmelden. Bis zu 10 Clients können angemeldet sein.
