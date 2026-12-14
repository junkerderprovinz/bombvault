package desktop

import "time"

// vaultProgram is the root-owned copy of the app the vault's unit runs. The
// copy in the user's folder could be swapped by the very programs the vault
// guards against.
const vaultProgram = "/usr/lib/bombvault-vault/bombvault-desktop"

// vaultUnit is the system unit that keeps the protected folder as root.
func vaultUnit() string {
	return `[Unit]
Description=BombVault protected backup folder
Documentation=https://github.com/junkerderprovinz/bombvault
After=network.target

[Service]
ExecStart=` + vaultProgram + ` serve-vault
Restart=always
RestartSec=10
StateDirectory=bombvault-vault
StateDirectoryMode=0700
NoNewPrivileges=yes
ProtectHome=yes
ProtectSystem=strict

[Install]
WantedBy=multi-user.target
`
}

// vaultStartTimeout is how long installing waits for the service to answer.
const vaultStartTimeout = 30 * time.Second

// windowCap is the longest a maintenance window stays open.
const windowCap = 30 * time.Minute
