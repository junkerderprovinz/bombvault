package autorun

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// RemoveEverywhere takes BombVault's entry out of every hive loaded under
// HKEY_USERS, so an uninstall by another administrator does not leave the
// installing person's entry behind. Other people's hives need an elevated
// process.
func RemoveEverywhere() error {
	users, err := registry.OpenKey(registry.USERS, "", registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return err
	}
	defer users.Close() //nolint:errcheck // the handle only
	hives, err := users.ReadSubKeyNames(-1)
	if err != nil {
		return err
	}
	var errs []error
	for _, hive := range hives {
		k, err := registry.OpenKey(registry.USERS, hive+`\`+Key, registry.SET_VALUE)
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("autorun: %s: %w", hive, err))
			continue
		}
		if err := k.DeleteValue(Value); err != nil && !errors.Is(err, registry.ErrNotExist) {
			errs = append(errs, fmt.Errorf("autorun: %s: %w", hive, err))
		}
		_ = k.Close()
	}
	return errors.Join(errs...)
}
