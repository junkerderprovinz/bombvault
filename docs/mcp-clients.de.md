# Einen MCP-Client einrichten

Öffne **Einstellungen > Anbindungen** und klicke in der Karte **MCP-Server** auf **Client wählen**. Das Fenster legt den Schlüssel an und zeigt die genauen Schritte für deinen Client, also das Programm mit dem KI-Assistenten. Mehr dazu unter [Einen Assistenten verbinden](mcp.md#switch-on). Diese Seite erklärt den Hintergrund.

![Das Fenster zur Auswahl des Clients, geordnet in Gruppen wie Editor und Terminal.](assets/screenshots/integrations/mcp-clients-dark.png#only-dark)
![Das Fenster zur Auswahl des Clients, geordnet in Gruppen wie Editor und Terminal.](assets/screenshots/integrations/mcp-clients-light.png#only-light)

## Clients {#clients}

Jeder Client hebt den Schlüssel woanders auf. Wie du ihn dort einträgst, steht im Fenster **Client wählen**.

| Wo der Schlüssel liegt | Clients |
|---|---|
| Umgebungsvariable `BOMBVAULT_MCP_KEY`, ein Wert, den dein System den Programmen mitgibt | Antigravity, Codex CLI, Cursor, Gemini CLI, Goose, Mistral Vibe, opencode, Qwen Code, Roo Code, Windsurf |
| Eine Schlüsseldatei | Claude Code, Claude Desktop, Perplexity (Mac) |
| Die Datei `.continue/.env` in deinem Benutzerordner | Continue |
| Eine verdeckte Eingabe | GitHub Copilot in VS Code |
| Die Konfigurationsdatei des Clients | AnythingLLM, Cline, Copilot CLI, JetBrains, Kimi Code, LM Studio, Visual Studio, Warp, Zed |
| Die Einstellungen der App | Jan, Msty, n8n, Open WebUI |
| Die Server des Anbieters | Grok, Le Chat, siehe [Assistenten in der Cloud](mcp-cloud.md) |
| Kein Schlüssel, stattdessen Anmeldung | ChatGPT, claude.ai, siehe [Assistenten in der Cloud](mcp-cloud.md) |

Landet ein Schlüssel lesbar in einer Konfigurationsdatei, gib ihm nur Lesezugriff.

## Claude Code {#claude-code}

Installiere zuerst das kostenlose [Node.js](https://nodejs.org).

1. Lege in BombVault mit **Client wählen** einen Schlüssel an. Speichere ihn so in einer Textdatei, die nur du lesen kannst:

    ```text
    X-API-Key: <your key>
    ```

2. Öffne BombVault unter der Adresse, die du in Schritt 3 verwendest, und dort **Einstellungen > Anbindungen**. Klicke in der Karte **MCP-Server** auf **Diese Adresse ins Zertifikat eintragen**, falls es da steht, und dann auf **Zertifikat herunterladen**.
3. Führe das mit deinen Pfaden und deiner Adresse aus:

    ```bash
    claude mcp add bombvault --scope user -e "NODE_EXTRA_CA_CERTS=<path of bombvault-cert.pem>" -- npx -y mcp-remote@latest https://192.168.1.10:3443/mcp --header-file "<path of the key file>"
    ```

4. Prüfe es mit `/mcp` in Claude Code.

Vertraut dein Computer dem Zertifikat schon, lass den `-e`-Teil weg. Schreib den Schlüssel nicht in die Befehlszeile, dort können andere Programme ihn lesen.

## Claude Desktop {#claude-desktop}

Du brauchst Node.js und die Schlüsseldatei von oben.

1. Öffne **Settings > Developer > Edit Config**.
2. Trage das ein:

    ```json
    {
      "mcpServers": {
        "bombvault": {
          "command": "npx",
          "args": ["-y", "mcp-remote@latest", "https://192.168.1.10:3443/mcp", "--header-file", "<path of the key file>"],
          "env": {
            "NODE_EXTRA_CA_CERTS": "<path of bombvault-cert.pem>"
          }
        }
      }
    }
    ```

3. Starte Claude Desktop neu.

Unter Windows schreib Pfade mit Schrägstrichen nach vorn und ohne Leerzeichen, etwa `C:/Users/sam/bombvault-key.txt`.

## Jeder andere Client {#other-clients}

Meist reichen Adresse und Schlüssel. Den Rest brauchst du nur, wenn dein Client danach fragt oder du selbst einen programmierst.

| | |
|---|---|
| Adresse | Die Weboberfläche plus `/mcp`, etwa `https://192.168.1.10:3443/mcp` |
| Transport | Streamable HTTP, nur `POST` |
| Schlüssel | `Authorization: Bearer <key>` oder `X-API-Key: <key>` |
| Header | `Content-Type: application/json`, `Accept: application/json, text/event-stream` |
| Protokollversionen | 2026-07-28, 2025-11-25, 2025-06-18, 2025-03-26 |

Schick eine Nachricht pro Anfrage. Mehrere auf einmal (Batches) lehnt BombVault ab.

## Zertifikate {#tls}

Das eigene Zertifikat von BombVault gilt für `localhost`. Unter einer anderen Adresse lehnen es die meisten Clients ab. Wähle einen Weg:

1. **Adresse eintragen.** Öffne BombVault unter der Adresse, die der Client nutzt. Geh zur Karte **MCP-Server**, klicke auf **Diese Adresse ins Zertifikat eintragen**, dann auf **Zertifikat herunterladen** und gib es dem Client. Clients mit einem älteren Download brauchen die neue Datei.
2. **Ein Reverse Proxy**, also ein Dienst, der Anfragen an BombVault weiterreicht, mit vertrauenswürdigem Zertifikat, etwa Nginx Proxy Manager, SWAG, Caddy oder Traefik.
3. **Tailscale** mit `tailscale serve`.
4. **`HTTP_ONLY=true`**, nur hinter einem Proxy oder in einem Netzwerk, dem du vertraust. Der Schlüssel geht unverschlüsselt über die Leitung.

Setze nie `NODE_TLS_REJECT_UNAUTHORIZED=0`. Das schaltet alle Zertifikatsprüfungen ab.

Ein Proxy muss den Header mit dem Schlüssel durchreichen und darf `/mcp` nicht puffern. Für Nginx:

```nginx
location /mcp {
    proxy_pass https://192.168.1.10:3443;
    proxy_ssl_verify on;
    proxy_ssl_trusted_certificate /data/bombvault-cert.pem;
    proxy_ssl_name localhost;
    proxy_http_version 1.1;
    proxy_buffering off;
    proxy_set_header Host $host;
}
```

Trage die IP-Adresse des Proxys beim Container von BombVault in die Variable [`TRUSTED_PROXY`](configuration.md#environment-variables) ein. Sonst sperrt ein Client mit falschem Schlüssel alle für eine Minute aus.
