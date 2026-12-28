# Build from source

BombVault is one Go program with its web interface (React) inside. You need Git, Go 1.27, Node.js 24 and golangci-lint. Enter this in a Bash terminal:

```bash
git clone https://github.com/junkerderprovinz/bombvault.git
cd bombvault
npm --prefix web ci
npm --prefix web run build     # writes web/dist, which the binary embeds
export APP_KEY=$(openssl rand -hex 32)
go test ./...
golangci-lint run ./...
go run ./cmd/bombvault         # serves https://localhost:3443
```

Without the interface build, the binary answers `500 SPA index not found`.

The tests cannot cover Docker, libvirt and Unraid. So try your change on a real server before you hand it in as a pull request. The **Host Integration** card on the overview shows whether the mounted folders, restic and the VM link work. Your browser shows the same at `https://<host>:3443/api/spike`.
