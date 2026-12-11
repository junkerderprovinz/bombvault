package linuxdisk

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// probeZFS reads every imported pool: its vdevs from zpool status, its
// properties and its datasets with the properties set on each.
func probeZFS(ctx context.Context, run Runner, devs []Device) ([]Pool, error) {
	out, err := run(ctx, "zpool", "list", "-H", "-o", "name")
	if err != nil {
		return nil, fmt.Errorf("zpool list: %w", err)
	}
	mounts := map[string]string{}
	if b, err := run(ctx, "findmnt", "-J", "-l", "-t", "zfs", "-o", "TARGET,SOURCE"); err == nil {
		var m struct {
			Filesystems []struct {
				Target string `json:"target"`
				Source string `json:"source"`
			} `json:"filesystems"`
		}
		if json.Unmarshal(b, &m) == nil {
			for _, f := range m.Filesystems {
				if _, seen := mounts[f.Source]; !seen {
					mounts[f.Source] = f.Target
				}
			}
		}
	}
	byPath := map[string]string{}
	for _, d := range devs {
		byPath[d.Path] = d.Name
	}
	var pools []Pool
	for _, name := range strings.Fields(string(out)) {
		p := Pool{Name: name}
		status, err := run(ctx, "zpool", "status", "-P", "-L", name)
		if err != nil {
			return nil, fmt.Errorf("zpool status %s: %w", name, err)
		}
		p.Vdevs = parseZpoolStatus(status, name, byPath)
		props, err := run(ctx, "zpool", "get", "-H", "-p", "-o", "property,value,source", "all", name)
		if err != nil {
			return nil, fmt.Errorf("zpool get %s: %w", name, err)
		}
		p.GUID, p.Props = parsePoolProps(props)
		list, err := run(ctx, "zfs", "list", "-H", "-p", "-r", "-t", "filesystem,volume", "-o",
			"name,type,mountpoint,encryptionroot,encryption,keyformat,volsize", name)
		if err != nil {
			return nil, fmt.Errorf("zfs list %s: %w", name, err)
		}
		local, err := run(ctx, "zfs", "get", "-H", "-p", "-r", "-s", "local", "-t", "filesystem,volume", "-o", "name,property,value", "all", name)
		if err != nil {
			return nil, fmt.Errorf("zfs get %s: %w", name, err)
		}
		p.Datasets = parseDatasets(list, local, mounts, poolAltroot(props))
		pools = append(pools, p)
	}
	return pools, nil
}

var groupVdev = regexp.MustCompile(`^(mirror|raidz[1-3]?|draid[0-9:a-z]*)-[0-9]+$`)

// parseZpoolStatus reads the config tree of zpool status -P: the pool at
// the top, below it the vdevs, each class (logs, cache, spares, special,
// dedup) as a heading of its own, and each indented two more spaces.
func parseZpoolStatus(b []byte, pool string, byPath map[string]string) []Vdev {
	var vdevs []Vdev
	class := ""
	inConfig := false
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := sc.Text()
		if !inConfig {
			inConfig = strings.HasPrefix(strings.TrimSpace(line), "NAME") && strings.Contains(line, "STATE")
			continue
		}
		if strings.TrimSpace(line) == "" {
			if len(vdevs) > 0 || class != "" {
				break
			}
			continue
		}
		body := strings.TrimPrefix(line, "\t")
		depth := (len(body) - len(strings.TrimLeft(body, " "))) / 2
		name := strings.Fields(body)[0]
		dev := byPath[name]
		if dev == "" {
			dev = strings.TrimPrefix(name, "/dev/")
		}
		switch {
		case depth == 0 && name == pool:
			class = ""
		case depth == 0:
			class = map[string]string{"logs": "log", "cache": "cache", "spares": "spare", "special": "special", "dedup": "dedup"}[name]
		case depth == 1 && groupVdev.MatchString(name):
			typ := name[:strings.LastIndexByte(name, '-')]
			if typ == "raidz" {
				typ = "raidz1"
			}
			vdevs = append(vdevs, Vdev{Class: class, Type: typ})
		case depth == 1:
			vdevs = append(vdevs, Vdev{Class: class, Devices: []string{dev}})
		case depth == 2 && len(vdevs) > 0 && vdevs[len(vdevs)-1].Type != "":
			last := &vdevs[len(vdevs)-1]
			last.Devices = append(last.Devices, dev)
		}
	}
	return vdevs
}

// parsePoolProps keeps the pool properties set on the pool, apart from the
// ones that only describe where it is imported.
func parsePoolProps(b []byte) (string, map[string]string) {
	guid := ""
	props := map[string]string{}
	for _, f := range tabLines(b) {
		if len(f) < 3 {
			continue
		}
		switch {
		case f[0] == "guid":
			guid = f[1]
		case f[2] != "local", f[0] == "cachefile", f[0] == "altroot":
		default:
			props[f[0]] = f[1]
		}
	}
	return guid, props
}

// poolAltroot is the folder a pool is imported under, empty for none.
func poolAltroot(props []byte) string {
	for _, f := range tabLines(props) {
		if len(f) >= 2 && f[0] == "altroot" && strings.HasPrefix(f[1], "/") {
			return f[1]
		}
	}
	return ""
}

// parseDatasets reads the datasets of a pool. ZFS shows every mount point
// below the pool's altroot, so that is taken off again: the restored pool
// gets the mount points the system itself uses.
func parseDatasets(list, local []byte, mounts map[string]string, altroot string) []Dataset {
	inPool := func(p string) string {
		if altroot == "" || altroot == "/" {
			return p
		}
		if p == altroot {
			return "/"
		}
		if rest, ok := strings.CutPrefix(p, altroot+"/"); ok {
			return "/" + rest
		}
		return p
	}
	props := map[string]map[string]string{}
	for _, f := range tabLines(local) {
		if len(f) < 3 {
			continue
		}
		if props[f[0]] == nil {
			props[f[0]] = map[string]string{}
		}
		if f[1] == "mountpoint" {
			f[2] = inPool(f[2])
		}
		props[f[0]][f[1]] = f[2]
	}
	var out []Dataset
	for _, f := range tabLines(list) {
		if len(f) < 7 {
			continue
		}
		ds := Dataset{Name: f[0], Type: f[1], Props: props[f[0]]}
		if t, ok := mounts[f[0]]; ok {
			ds.Target = inPool(t)
		}
		if ds.Type == "filesystem" {
			ds.Mountpoint = inPool(f[2])
		} else {
			ds.VolSize = num(f[6])
		}
		if f[3] == ds.Name && f[4] != "off" && f[4] != "-" {
			ds.Encryption, ds.KeyFormat = f[4], f[5]
		}
		out = append(out, ds)
	}
	return out
}

func tabLines(b []byte) [][]string {
	var out [][]string
	for _, line := range strings.Split(string(b), "\n") {
		if line != "" {
			out = append(out, strings.Split(line, "\t"))
		}
	}
	return out
}
