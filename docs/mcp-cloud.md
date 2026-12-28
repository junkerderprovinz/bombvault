# Assistants in the cloud

ChatGPT, claude.ai, Grok and Le Chat call BombVault from the internet. For this, BombVault needs a public https address with a trusted certificate. You get one with a reverse proxy, a service that passes requests on to BombVault. [Certificates](mcp-clients.md#tls) says how to set it up.

If the proxy itself asks for a login, exempt `/mcp` from it. BombVault checks the key itself.

- **Grok, Le Chat:** they use a key. Set them up with **Choose a client**.
- **ChatGPT, claude.ai:** they sign in with OAuth, as below.

## Sign in with OAuth {#oauth}

1. Set a login password under **Settings > Security**.
2. The proxy has to pass the whole address on to BombVault, not only `/mcp`. In the Nginx example, write `location /` for that. If it asks for a login, exempt `/oauth/` and `/.well-known/` from it too. It may still ask at `/oauth/authorize`.
3. In the BombVault container, set the variable [`TRUSTED_PROXY`](configuration.md#environment-variables) to the proxy's IP address.
4. Under **Settings > Integrations > MCP server**, switch on **Sign-in through OAuth** and enter the **Public address**, such as `https://backup.example.com`.
5. Click **Choose a client**, pick yours and copy the **Connector URL**.
6. Paste it in the assistant:
    - **ChatGPT:** switch on Developer mode under **Settings > Apps & Connectors > Advanced settings**, click **Create** and choose OAuth.
    - **claude.ai:** **Settings > Connectors > Add custom connector**. Leave client ID and secret empty.
7. BombVault asks you to sign in. Decide about **Allow starting backups** and click **Allow**.

Each sign-in has a row with **Revoke**. One that nobody uses for 30 days expires. After you change the public address, every client has to sign in again. Up to 10 clients can be signed in.
