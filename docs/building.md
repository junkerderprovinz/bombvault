# Build from source

BombVault is one static Go binary with an embedded React interface. Build the interface first:

```bash
npm --prefix web ci
npm --prefix web run build     # writes web/dist, which the binary embeds
export APP_KEY=$(openssl rand -hex 32)
go test ./...
golangci-lint run ./...
go run ./cmd/bombvault         # serves https://localhost:3443
```

Without the interface build, the binary answers `500 SPA index not found`.

The tests cannot cover Docker, libvirt and Unraid. Before you open a pull request, check mounts, restic and the VM link on a real host with the **Host Integration** card on the overview, or with `GET /api/spike`.
