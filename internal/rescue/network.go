package rescue

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
)

// NetworkView is how the stick is connected, in the shape of the interface's
// RescueNetwork.
type NetworkView struct {
	Connected bool       `json:"connected"`
	Via       string     `json:"via"`
	Address   string     `json:"address"`
	Wifi      []WifiView `json:"wifi"`
}

// WifiView is a wireless network in reach.
type WifiView struct {
	SSID     string  `json:"ssid"`
	Strength float64 `json:"strength"`
	Locked   bool    `json:"locked"`
}

// terseFields splits a line of nmcli's terse output, where a colon inside a
// value comes escaped.
func terseFields(line string) []string {
	var out []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line):
			i++
			cur.WriteByte(line[i])
		case line[i] == ':':
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(line[i])
		}
	}
	return append(out, cur.String())
}

// Network asks NetworkManager how the stick is connected and which wireless
// networks are in reach.
func (s *Service) Network(ctx context.Context) (NetworkView, error) {
	v := NetworkView{Wifi: []WifiView{}}
	out, err := s.Run.Run(ctx, "nmcli", "--terse", "--fields", "DEVICE,TYPE,STATE,CONNECTION", "device")
	if err != nil {
		return v, err
	}
	for line := range strings.Lines(out) {
		f := terseFields(strings.TrimRight(line, "\n"))
		if len(f) < 4 || f[2] != "connected" || (f[1] != "ethernet" && f[1] != "wifi") {
			continue
		}
		if v.Connected && f[1] == "wifi" {
			continue
		}
		v.Connected, v.Via = true, "cable"
		if f[1] == "wifi" {
			v.Via = f[3]
		}
		if addr, err := s.Run.Run(ctx, "nmcli", "--get-values", "IP4.ADDRESS", "device", "show", f[0]); err == nil {
			first, _, _ := strings.Cut(strings.TrimSpace(addr), " | ")
			v.Address, _, _ = strings.Cut(first, "/")
		}
	}
	list, err := s.Run.Run(ctx, "nmcli", "--terse", "--fields", "SSID,SIGNAL,SECURITY", "device", "wifi", "list")
	if err != nil {
		// A computer without a wireless card lists none.
		return v, nil
	}
	seen := map[string]bool{}
	for line := range strings.Lines(list) {
		f := terseFields(strings.TrimRight(line, "\n"))
		if len(f) < 3 || f[0] == "" || seen[f[0]] {
			continue
		}
		seen[f[0]] = true
		signal, _ := strconv.Atoi(f[1])
		v.Wifi = append(v.Wifi, WifiView{SSID: f[0], Strength: float64(signal) / 100, Locked: f[2] != "" && f[2] != "--"})
	}
	slices.SortStableFunc(v.Wifi, func(a, b WifiView) int { return cmp.Compare(b.Strength, a.Strength) })
	return v, nil
}

// JoinWifi connects to the wireless network ssid. The password goes to
// nmcli on stdin.
func (s *Service) JoinWifi(ctx context.Context, ssid, password string) (NetworkView, error) {
	args := []string{"--wait", "30", "device", "wifi", "connect", ssid}
	input := ""
	if password != "" {
		args = append([]string{"--ask"}, args...)
		input = password + "\n"
	}
	if _, err := s.Run.RunInput(ctx, input, "nmcli", args...); err != nil {
		return NetworkView{}, err
	}
	return s.Network(ctx)
}
