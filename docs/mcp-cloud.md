# Assistants in the cloud

ChatGPT, claude.ai, Grok and Le Chat call BombVault from the internet. BombVault needs a public https address with a trusted certificate.

If your proxy asks for a login, let `/mcp` through without it. BombVault checks the key itself.

- **Grok, Le Chat:** they use a key. Set them up with **Choose a client**.
- **ChatGPT, claude.ai:** they sign in with OAuth, as below.

## Sign in with OAuth {#oauth}

1. Set a login password under **Settings > Security**.
2. In your proxy, let `/mcp`, `/oauth/` and `/.well-known/` through without a login. `/oauth/authorize` may keep it. Name the proxy in [`TRUSTED_PROXY`](configuration.md#environment-variables).
3. On the MCP card, switch on **Sign-in through OAuth** and enter the **Public address**, such as `https://backup.example.com`.
4. Click **Choose a client**, pick yours and copy the **Connector URL**.
5. Paste it in the assistant:
    - **ChatGPT:** switch on Developer mode under **Settings > Apps & Connectors > Advanced settings**, click **Create** and choose OAuth.
    - **claude.ai:** **Settings > Connectors > Add custom connector**. Leave client ID and secret empty.
6. BombVault asks you to sign in. Decide about **Allow starting backups** and click **Allow**.

Each sign-in has a row with **Revoke**. One that nobody uses for 30 days expires. After you change the public address, every client has to sign in again. Up to 10 clients can be signed in.
