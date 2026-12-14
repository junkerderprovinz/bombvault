package desktop

import (
	"strings"
	"testing"
)

func TestTheVaultUnitRunsAsRootOnItsOwnProgram(t *testing.T) {
	unit := vaultUnit()
	for _, want := range []string{
		"ExecStart=" + vaultProgram + " serve-vault",
		"StateDirectory=bombvault-vault",
		"StateDirectoryMode=0700",
		"Restart=always",
		"WantedBy=multi-user.target",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("the unit lacks %q:\n%s", want, unit)
		}
	}
	if strings.Contains(unit, "User=") {
		t.Errorf("the unit runs as somebody other than root, who could then be the person it guards against:\n%s", unit)
	}
}
