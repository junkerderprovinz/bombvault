package androidapps

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

// WifiPackage is the name the saved Wi-Fi networks go by where an app's name
// would stand. No real package has a name without a dot.
const WifiPackage = "wifi"

// WifiStores are the files Android keeps the saved networks in, by release.
var WifiStores = []string{
	"/data/misc/apexdata/com.android.wifi/WifiConfigStore.xml",
	"/data/misc/wifi/WifiConfigStore.xml",
}

// WifiNetwork is one saved network. Security is the word cmd wifi takes.
type WifiNetwork struct {
	SSID       string `json:"ssid"`
	Security   string `json:"security"`
	Passphrase string `json:"passphrase,omitempty"`
}

// String leaves the passphrase out, so a network that is printed by mistake
// does not give it away.
func (n WifiNetwork) String() string { return n.SSID + " (" + n.Security + ")" }

// GoString is String for %#v.
func (n WifiNetwork) GoString() string { return n.String() }

var configKeySecurity = map[string]string{"NONE": "open", "WPA_PSK": "wpa2", "SAE": "wpa3"}

// ParseWifiStore reads the networks from a WifiConfigStore.xml. Networks it
// cannot add again, such as enterprise ones or one whose name is a hex string,
// are counted in skipped.
func ParseWifiStore(r io.Reader) (nets []WifiNetwork, skipped int, err error) {
	dec := xml.NewDecoder(r)
	var rel int
	var inNetwork bool
	var fields map[string]string
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nets, skipped, nil
		}
		if err != nil {
			return nil, 0, fmt.Errorf("WifiConfigStore.xml: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if !inNetwork {
				if t.Name.Local == "WifiConfiguration" {
					inNetwork, fields, rel = true, map[string]string{}, 0
				}
				continue
			}
			if rel == 0 && t.Name.Local == "string" {
				var value string
				if err := dec.DecodeElement(&value, &t); err != nil {
					return nil, 0, err
				}
				fields[attr(t, "name")] = value
				continue
			}
			rel++
		case xml.EndElement:
			if !inNetwork {
				continue
			}
			if rel > 0 {
				rel--
				continue
			}
			inNetwork = false
			if n, ok := networkOf(fields); ok {
				nets = append(nets, n)
			} else {
				skipped++
			}
		}
	}
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func unquote(s string) (string, bool) {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1], true
	}
	return s, false
}

func networkOf(f map[string]string) (WifiNetwork, bool) {
	ssid, quoted := unquote(f["SSID"])
	if !quoted || ssid == "" {
		return WifiNetwork{}, false
	}
	key := f["ConfigKey"]
	security, ok := configKeySecurity[strings.TrimPrefix(key, `"`+ssid+`"`)]
	if !ok {
		return WifiNetwork{}, false
	}
	n := WifiNetwork{SSID: ssid, Security: security}
	if security != "open" {
		pass, quoted := unquote(f["PreSharedKey"])
		if !quoted || pass == "" {
			return WifiNetwork{}, false
		}
		n.Passphrase = pass
	}
	return n, true
}

// ReadWifiNetworks reads the saved networks from the first of stores that
// can be read, the defaults when stores is empty.
func ReadWifiNetworks(stores []string) (nets []WifiNetwork, skipped int, err error) {
	if len(stores) == 0 {
		stores = WifiStores
	}
	for _, p := range stores {
		f, openErr := os.Open(p) //nolint:gosec // G304: the system's own store, from a fixed list
		if openErr != nil {
			continue
		}
		defer f.Close() //nolint:errcheck // read only
		return ParseWifiStore(f)
	}
	return nil, 0, errors.New("the saved Wi-Fi networks cannot be read")
}

const wifiFile = "networks.json"

func (e *Engine) backupWifi(ctx context.Context) (PartResult, error) {
	nets, _, err := ReadWifiNetworks(e.WifiStores)
	if err != nil {
		return PartResult{}, err
	}
	if len(nets) == 0 {
		return PartResult{Skipped: true}, nil
	}
	body, err := json.Marshal(nets)
	if err != nil {
		return PartResult{}, err
	}
	return e.backupScratchFile(ctx, e.Scratch+"/wifi", wifiFile, body, Tags(WifiPackage, PartWifi))
}

var listSplit = regexp.MustCompile(`\s{2,}`)

// knownNetworks lists the names cmd wifi reports. A phone that cannot list
// them reports none, and adding then decides.
func (e *Engine) knownNetworks(ctx context.Context) map[string]bool {
	known := map[string]bool{}
	out, err := e.Runner.Run(ctx, sysBin+"cmd", "wifi", "list-networks")
	if err != nil {
		return known
	}
	for _, line := range strings.Split(out, "\n") {
		fields := listSplit.Split(strings.TrimSpace(line), -1)
		if len(fields) >= 2 && fields[0] != "Network Id" {
			known[fields[1]] = true
		}
	}
	return known
}

// restoreWifi adds the saved networks the phone does not know yet. It never
// switches Wi-Fi and leaves the system's own store alone.
func (e *Engine) restoreWifi(ctx context.Context, snapshot string) error {
	raw, err := e.restoreScratchFile(ctx, snapshot, wifiFile)
	if err != nil {
		return fmt.Errorf("restoring the Wi-Fi networks: %w", err)
	}
	var nets []WifiNetwork
	if err := json.Unmarshal(raw, &nets); err != nil {
		return errors.New("reading the Wi-Fi backup failed")
	}
	known := e.knownNetworks(ctx)
	var failed []string
	for _, n := range nets {
		if known[n.SSID] {
			continue
		}
		args := []string{"wifi", "add-network", n.SSID, n.Security}
		if n.Security != "open" {
			args = append(args, n.Passphrase)
		}
		if _, err := e.Runner.Run(ctx, sysBin+"cmd", args...); err != nil {
			// The system's answer may repeat the arguments, so it is not passed on.
			if strings.Contains(err.Error(), "Unknown command") {
				e.note("This Android version cannot add Wi-Fi networks from outside, so none was restored. Android 11 or newer is needed.")
				return nil
			}
			failed = append(failed, n.SSID)
		}
	}
	if len(failed) > 0 {
		e.note("The system did not take these Wi-Fi networks: %s", strings.Join(failed, ", "))
	}
	return nil
}
