# Set up an MCP client

Open **Settings > Integrations** and click **Choose a client** in the **MCP server** card. The window creates the key and shows the exact steps for your client, the program with the AI assistant. See [Connect an assistant](mcp.md#switch-on). This page has the background.

![The Choose a client window, with the clients in groups such as Editor and Terminal.](assets/screenshots/integrations/mcp-clients-dark.png#only-dark)
![The Choose a client window, with the clients in groups such as Editor and Terminal.](assets/screenshots/integrations/mcp-clients-light.png#only-light)

## Clients {#clients}

Each client keeps the key in a different place. The **Choose a client** window shows how to enter it there.

| Where the key is kept | Clients |
|---|---|
| Environment variable `BOMBVAULT_MCP_KEY`, a value your system hands to programs | Antigravity, Codex CLI, Cursor, Gemini CLI, Goose, Mistral Vibe, opencode, Qwen Code, Roo Code, Windsurf |
| A key file | Claude Code, Claude Desktop, Perplexity (Mac) |
| The file `.continue/.env` in your user folder | Continue |
| A masked prompt | GitHub Copilot in VS Code |
| The client's configuration file | AnythingLLM, Cline, Copilot CLI, JetBrains, Kimi Code, LM Studio, Visual Studio, Warp, Zed |
| The app's settings | Jan, Msty, n8n, Open WebUI |
| The vendor's servers | Grok, Le Chat, see [Assistants in the cloud](mcp-cloud.md) |
| No key, sign-in instead | ChatGPT, claude.ai, see [Assistants in the cloud](mcp-cloud.md) |

If a key ends up readable in a configuration file, give it read access only.

## Claude Code {#claude-code}

First install [Node.js](https://nodejs.org), which is free.

1. Create a key in BombVault with **Choose a client**. Save it like this in a text file only you can read:

    ```text
    X-API-Key: <your key>
    ```

2. Open BombVault at the address you use in step 3 and go to **Settings > Integrations**. In the **MCP server** card, click **Add this address to the certificate** if it is there, then **Download certificate**.
3. Run this with your paths and address:

    ```bash
    claude mcp add bombvault --scope user -e "NODE_EXTRA_CA_CERTS=<path of bombvault-cert.pem>" -- npx -y mcp-remote@latest https://192.168.1.10:3443/mcp --header-file "<path of the key file>"
    ```

4. Check it with `/mcp` in Claude Code.

Behind a certificate your computer trusts, leave out the `-e` part. Do not put the key on the command line, where other programs can read it.

## Claude Desktop {#claude-desktop}

You need Node.js and the key file from above.

1. Open **Settings > Developer > Edit Config**.
2. Add this:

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

3. Restart Claude Desktop.

On Windows, write paths with forward slashes and without spaces, such as `C:/Users/sam/bombvault-key.txt`.

## Any other client {#other-clients}

Address and key are usually enough. You need the rest only if your client asks for it or you write one yourself.

| | |
|---|---|
| Address | The web interface plus `/mcp`, such as `https://192.168.1.10:3443/mcp` |
| Transport | Streamable HTTP, `POST` only |
| Key | `Authorization: Bearer <key>` or `X-API-Key: <key>` |
| Headers | `Content-Type: application/json`, `Accept: application/json, text/event-stream` |
| Protocol versions | 2026-07-28, 2025-11-25, 2025-06-18, 2025-03-26 |

Send one message per request. BombVault refuses several at once (batches).

## Certificates {#tls}

BombVault's own certificate is made for `localhost`. Most clients refuse it at another address. Pick one:

1. **Add the address.** Open BombVault at the address the client uses. Go to the **MCP server** card, click **Add this address to the certificate**, then **Download certificate** and give it to the client. Clients with an older download need the new file.
2. **A reverse proxy**, a service that passes requests on to BombVault, with a trusted certificate, such as Nginx Proxy Manager, SWAG, Caddy or Traefik.
3. **Tailscale** with `tailscale serve`.
4. **`HTTP_ONLY=true`**, only behind a proxy or on a network you trust. The key is sent unencrypted.

Never set `NODE_TLS_REJECT_UNAUTHORIZED=0`. It switches all certificate checks off.

A proxy has to pass on the key's header and must not buffer `/mcp`. For Nginx:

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

Enter the proxy's IP address in the variable [`TRUSTED_PROXY`](configuration.md#environment-variables) of the BombVault container. Otherwise one client with a wrong key locks out all of them for a minute.
