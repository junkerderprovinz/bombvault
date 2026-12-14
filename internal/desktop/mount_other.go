//go:build (!windows && !linux) || (windows && cgo)

package desktop

import "github.com/junkerderprovinz/bombvault/internal/api"

func wireMounts(*api.Service) {}
