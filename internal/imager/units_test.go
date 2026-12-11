package imager

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestSocketOpensToTheOneUserOnly(t *testing.T) {
	s := SocketUnit(1000)
	for _, want := range []string{"ListenStream=" + Socket, "SocketUser=1000", "SocketMode=0600", "WantedBy=sockets.target"} {
		if !strings.Contains(s, want) {
			t.Errorf("socket unit lacks %q:\n%s", want, s)
		}
	}
}

func TestServiceRunsTheRootOwnedCopyInItsOwnMountNamespace(t *testing.T) {
	s := ServiceUnit(1000)
	for _, want := range []string{"ExecStart=" + Binary + " serve --uid 1000", "PrivateMounts=yes", "Requires=" + Unit + ".socket"} {
		if !strings.Contains(s, want) {
			t.Errorf("service unit lacks %q:\n%s", want, s)
		}
	}
}

func TestPolicyIsWellFormedAndNamesTheAction(t *testing.T) {
	var p struct {
		Action struct {
			ID       string `xml:"id,attr"`
			Defaults struct {
				Any    string `xml:"allow_any"`
				Active string `xml:"allow_active"`
			} `xml:"defaults"`
		} `xml:"action"`
	}
	d := xml.NewDecoder(strings.NewReader(Policy))
	d.Strict = false
	if err := d.Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.Action.ID != Action || p.Action.Defaults.Any != "no" || p.Action.Defaults.Active != "yes" {
		t.Fatalf("policy = %+v", p)
	}
}
