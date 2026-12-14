//go:build !linux && !windows

package desktop

import "github.com/junkerderprovinz/bombvault/internal/api"

func wireVault(*api.Service) {}

func vaultCommand([]string) (int, bool) { return 0, false }
