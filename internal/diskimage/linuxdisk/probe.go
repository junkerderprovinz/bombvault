package linuxdisk

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Runner runs a program and returns what it printed on stdout.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// ProbeOptions tune what Probe lists.
type ProbeOptions struct {
	// Loops lists loop devices as disks, for tests on image files.
	Loops bool
	// Images are loop devices over image files to list as disks.
	Images []string
}

// Probe reads the stack of every disk of the machine: lsblk for the
// devices, the LVM reports, the LUKS headers, the ZFS pools and a few files
// that tell the distribution, the boot loader and the initramfs tool. root
// is the running system's file system, os.DirFS("/") outside of tests.
func Probe(ctx context.Context, run Runner, root fs.FS, opts ProbeOptions) (Stack, error) {
	s := Stack{Version: StackVersion}
	out, err := run(ctx, "lsblk", "-J", "-O", "-b")
	if err != nil {
		return s, fmt.Errorf("lsblk: %w", err)
	}
	if s.Devices, err = parseLsblk(out, opts); err != nil {
		return s, err
	}
	// lsblk takes the type from udev, which may not have read a file system
	// made a moment ago. The kernel already lists where it is mounted.
	for i, d := range s.Devices {
		if d.FSType != "" || len(d.Mounts) == 0 {
			continue
		}
		// blkid fails when it recognizes nothing, which leaves the type unknown.
		if out, err := run(ctx, "blkid", "-p", "-o", "export", d.Path); err == nil {
			blkidInto(&s.Devices[i], out)
		}
	}
	for i, d := range s.Devices {
		if d.FSType != "btrfs" || len(d.Mounts) == 0 {
			continue
		}
		if s.Devices[i].Subvolumes, err = probeSubvolumes(ctx, run, d.Mounts[0].Target); err != nil {
			return s, err
		}
	}
	if slices.ContainsFunc(s.Devices, func(d Device) bool { return d.FSType == "LVM2_member" }) {
		if s.Groups, err = probeLVM(ctx, run, s.Devices); err != nil {
			return s, err
		}
	}
	for _, d := range s.Devices {
		if d.FSType != "crypto_LUKS" {
			continue
		}
		c, err := probeLUKS(ctx, run, d)
		if err != nil {
			return s, err
		}
		for _, child := range s.Children(d.Name) {
			if child.Kind == KindCrypt {
				c.Mapper = child.Name
			}
		}
		s.Crypts = append(s.Crypts, c)
	}
	for _, d := range s.Devices {
		if d.Kind != KindRaid {
			continue
		}
		out, err := run(ctx, "mdadm", "--detail", "--export", d.Path)
		if err != nil {
			return s, fmt.Errorf("mdadm: %w", err)
		}
		s.Arrays = append(s.Arrays, parseArray(d, out))
	}
	if slices.ContainsFunc(s.Devices, func(d Device) bool { return d.FSType == "zfs_member" }) {
		if s.Pools, err = probeZFS(ctx, run, s.Devices); err != nil {
			return s, err
		}
	}
	if b, err := fs.ReadFile(root, "etc/crypttab"); err == nil {
		s.Crypttab = ParseCrypttab(b)
	}
	if b, err := fs.ReadFile(root, "etc/fstab"); err == nil {
		s.Fstab = ParseFstab(b)
	}
	if b, err := fs.ReadFile(root, "proc/swaps"); err == nil {
		s.SwapFiles = parseSwaps(b)
	}
	s.System = probeSystem(root)
	return s, nil
}

// blkidInto fills in the type, UUID and label of d that blkid -o export
// reports and lsblk left empty.
func blkidInto(d *Device, b []byte) {
	for line := range strings.Lines(string(b)) {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch {
		case k == "TYPE" && d.FSType == "":
			d.FSType = v
		case k == "UUID" && d.UUID == "":
			d.UUID = v
		case k == "LABEL" && d.Label == "":
			d.Label = v
		}
	}
}

// parseArray reads what mdadm --detail --export says about the array d.
func parseArray(d Device, b []byte) Array {
	a := Array{Device: d.Name}
	roles := map[string]int{}
	for line := range strings.Lines(string(b)) {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch k {
		case "MD_LEVEL":
			a.Level = v
		case "MD_METADATA":
			a.Metadata = v
		case "MD_DEVICES":
			a.Devices, _ = strconv.Atoi(v)
		case "MD_UUID":
			a.UUID = v
		case "MD_NAME":
			a.Name = v
		}
		if dev, ok := strings.CutSuffix(k, "_ROLE"); ok && strings.HasPrefix(dev, "MD_DEVICE_dev_") {
			// A spare has no number and goes last.
			n, err := strconv.Atoi(v)
			if err != nil {
				n = math.MaxInt
			}
			roles[strings.TrimPrefix(dev, "MD_DEVICE_dev_")] = n
		}
	}
	a.Members = slices.Clone(d.Parents)
	slices.SortStableFunc(a.Members, func(x, y string) int { return roles[x] - roles[y] })
	return a
}

// probeSubvolumes lists the subvolumes of the btrfs file system mounted at
// target. Without -a, btrfs names the ones below a mounted subvolume from
// there.
func probeSubvolumes(ctx context.Context, run Runner, target string) ([]Subvolume, error) {
	all, err := run(ctx, "btrfs", "subvolume", "list", "-a", target)
	if err != nil {
		return nil, fmt.Errorf("btrfs subvolume list %s: %w", target, err)
	}
	ro, err := run(ctx, "btrfs", "subvolume", "list", "-a", "-r", target)
	if err != nil {
		return nil, fmt.Errorf("btrfs subvolume list -r %s: %w", target, err)
	}
	return parseSubvolumes(all, ro), nil
}

// parseSubvolumes reads the output of btrfs subvolume list -a, all of them
// and the read-only ones.
func parseSubvolumes(all, ro []byte) []Subvolume {
	paths := func(b []byte) []string {
		var out []string
		for line := range bytes.Lines(b) {
			_, p, ok := strings.Cut(strings.TrimRight(string(line), "\r\n"), " path ")
			if ok {
				out = append(out, "/"+strings.TrimPrefix(p, "<FS_TREE>/"))
			}
		}
		return out
	}
	readOnly := paths(ro)
	var out []Subvolume
	for _, p := range paths(all) {
		out = append(out, Subvolume{Path: p, ReadOnly: slices.Contains(readOnly, p)})
	}
	return out
}

// parseSwaps reads the swap files out of /proc/swaps.
func parseSwaps(b []byte) []string {
	var out []string
	for line := range bytes.Lines(b) {
		if f := strings.Fields(string(line)); len(f) > 1 && f[1] == "file" {
			out = append(out, unescapeMount(f[0]))
		}
	}
	return out
}

// unescapeMount turns the octal escapes mountinfo writes for spaces, tabs,
// newlines and backslashes back into the characters.
func unescapeMount(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+4 <= len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

type lsblkNode struct {
	Name      string      `json:"name"`
	Path      string      `json:"path"`
	Type      string      `json:"type"`
	Size      int64       `json:"size"`
	Start     *int64      `json:"start"`
	PartN     *int        `json:"partn"`
	PartType  *string     `json:"parttype"`
	PartUUID  *string     `json:"partuuid"`
	PartLabel *string     `json:"partlabel"`
	FSType    *string     `json:"fstype"`
	UUID      *string     `json:"uuid"`
	Label     *string     `json:"label"`
	Mounts    []*string   `json:"mountpoints"`
	FSRoots   []*string   `json:"fsroots"`
	Serial    *string     `json:"serial"`
	Model     *string     `json:"model"`
	Tran      *string     `json:"tran"`
	RM        bool        `json:"rm"`
	Hotplug   bool        `json:"hotplug"`
	PTType    *string     `json:"pttype"`
	PTUUID    *string     `json:"ptuuid"`
	LogSec    int         `json:"log-sec"`
	PhySec    int         `json:"phy-sec"`
	Children  []lsblkNode `json:"children"`
	BlockDevs []lsblkNode `json:"blockdevices"`
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// parseLsblk flattens lsblk's tree into devices, parents before children.
// A device that lies on several others, such as a logical volume spread
// over two physical volumes, appears once with all of them as parents.
func parseLsblk(b []byte, opts ProbeOptions) ([]Device, error) {
	var root lsblkNode
	if err := json.Unmarshal(b, &root); err != nil {
		return nil, fmt.Errorf("lsblk: %w", err)
	}
	var out []Device
	index := map[string]int{}
	var walk func(n lsblkNode, parent string)
	walk = func(n lsblkNode, parent string) {
		if i, ok := index[n.Name]; ok {
			if parent != "" && !slices.Contains(out[i].Parents, parent) {
				out[i].Parents = append(out[i].Parents, parent)
			}
			return
		}
		d := Device{
			Name: n.Name, Path: n.Path, Kind: n.Type, Size: n.Size,
			PartType: str(n.PartType), PartUUID: str(n.PartUUID), PartLabel: str(n.PartLabel),
			FSType: str(n.FSType), UUID: str(n.UUID), Label: str(n.Label),
			Serial: str(n.Serial), Model: str(n.Model), Tran: str(n.Tran),
			PTType: str(n.PTType), PTUUID: str(n.PTUUID), LogSec: n.LogSec, PhySec: n.PhySec,
			Removable: n.RM || n.Hotplug,
		}
		if parent != "" {
			d.Parents = []string{parent}
		}
		switch {
		case d.Kind == "loop":
			d.Kind = KindDisk
		case d.Kind == "md" || strings.HasPrefix(d.Kind, "raid"):
			d.Kind = KindRaid
		}
		if n.Start != nil {
			d.Start = *n.Start * 512
		}
		if n.PartN != nil {
			d.PartN = *n.PartN
		}
		for i, m := range n.Mounts {
			if m == nil || *m == "" {
				continue
			}
			if *m == "[SWAP]" {
				d.Swap = true
				continue
			}
			mt := Mount{Target: *m}
			if i < len(n.FSRoots) && n.FSRoots[i] != nil {
				mt.Root = *n.FSRoots[i]
			}
			d.Mounts = append(d.Mounts, mt)
		}
		index[n.Name] = len(out)
		out = append(out, d)
		for _, c := range n.Children {
			walk(c, n.Name)
		}
	}
	for _, n := range root.BlockDevs {
		switch {
		// ZFS volumes show up as disks but live inside a pool.
		case n.Type == "rom", strings.HasPrefix(n.Name, "zram"), strings.HasPrefix(n.Name, "zd"):
			continue
		case n.Type == "loop" && !opts.Loops && !slices.Contains(opts.Images, n.Name):
			continue
		}
		walk(n, "")
	}
	return out, nil
}

type lvmReport[T any] struct {
	Report []map[string][]T `json:"report"`
}

func lvmRows[T any](b []byte, key string) ([]T, error) {
	var r lvmReport[T]
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	var out []T
	for _, part := range r.Report {
		out = append(out, part[key]...)
	}
	return out, nil
}

func num(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(s), "B"), 10, 64)
	return n
}

func probeLVM(ctx context.Context, run Runner, devs []Device) ([]VolumeGroup, error) {
	byPath := map[string]string{}
	for _, d := range devs {
		byPath[d.Path] = d.Name
	}
	lvm := []string{"--reportformat", "json", "--units", "b", "--nosuffix"}
	pvOut, err := run(ctx, "pvs", append(lvm, "-o", "pv_name,pv_uuid,vg_name,pe_start")...)
	if err != nil {
		return nil, fmt.Errorf("pvs: %w", err)
	}
	vgOut, err := run(ctx, "vgs", append(lvm, "-o", "vg_name,vg_uuid,vg_extent_size,vg_free")...)
	if err != nil {
		return nil, fmt.Errorf("vgs: %w", err)
	}
	lvOut, err := run(ctx, "lvs", append(lvm, "-a", "--segments", "-o", "vg_name,lv_name,lv_uuid,lv_size,lv_attr,lv_dm_path,origin,segtype,seg_start,seg_size,seg_pe_ranges")...)
	if err != nil {
		return nil, fmt.Errorf("lvs: %w", err)
	}
	pvs, err := lvmRows[map[string]string](pvOut, "pv")
	if err != nil {
		return nil, fmt.Errorf("pvs: %w", err)
	}
	vgs, err := lvmRows[map[string]string](vgOut, "vg")
	if err != nil {
		return nil, fmt.Errorf("vgs: %w", err)
	}
	segs, err := lvmRows[map[string]string](lvOut, "seg")
	if err != nil {
		return nil, fmt.Errorf("lvs: %w", err)
	}
	var groups []VolumeGroup
	for _, v := range vgs {
		g := VolumeGroup{Name: v["vg_name"], UUID: v["vg_uuid"], ExtentSize: num(v["vg_extent_size"]), Free: num(v["vg_free"])}
		pvPath := map[string]PhysicalVolume{}
		for _, p := range pvs {
			if p["vg_name"] != g.Name {
				continue
			}
			pv := PhysicalVolume{Device: byPath[p["pv_name"]], UUID: p["pv_uuid"], PEStart: num(p["pe_start"])}
			if pv.Device == "" {
				pv.Device = strings.TrimPrefix(p["pv_name"], "/dev/")
			}
			pvPath[p["pv_name"]] = pv
			g.PVs = append(g.PVs, pv)
		}
		for _, s := range segs {
			if s["vg_name"] != g.Name {
				continue
			}
			i := slices.IndexFunc(g.LVs, func(lv LogicalVolume) bool { return lv.UUID == s["lv_uuid"] })
			if i < 0 {
				lv := LogicalVolume{
					Name: s["lv_name"], UUID: s["lv_uuid"], Size: num(s["lv_size"]),
					Attr: s["lv_attr"], Origin: s["origin"], Device: byPath[s["lv_dm_path"]],
				}
				g.LVs = append(g.LVs, lv)
				i = len(g.LVs) - 1
			}
			seg := Segment{Type: s["segtype"], LVOff: num(s["seg_start"]), Len: num(s["seg_size"])}
			// A linear segment on one physical volume reads "/dev/sda2:0-1279";
			// anything else keeps no mapping and is read as a whole.
			if ranges := strings.Fields(s["seg_pe_ranges"]); seg.Type == "linear" && len(ranges) == 1 {
				dev, ext, ok := strings.Cut(ranges[0], ":")
				first, _, ok2 := strings.Cut(ext, "-")
				if pv, found := pvPath[dev]; ok && ok2 && found {
					seg.PV = pv.Device
					seg.PVOff = pv.PEStart + num(first)*g.ExtentSize
				}
			}
			g.LVs[i].Segments = append(g.LVs[i].Segments, seg)
		}
		groups = append(groups, g)
	}
	return groups, nil
}

type luks2JSON struct {
	Segments map[string]struct {
		Offset     string `json:"offset"`
		Encryption string `json:"encryption"`
		SectorSize int    `json:"sector_size"`
	} `json:"segments"`
	Keyslots map[string]struct {
		KeySize int `json:"key_size"`
	} `json:"keyslots"`
}

// probeLUKS reads the header of the container on d: the JSON metadata of a
// LUKS2 header, or the text dump of a LUKS1 one.
func probeLUKS(ctx context.Context, run Runner, d Device) (Crypt, error) {
	c := Crypt{Device: d.Name, UUID: d.UUID}
	if out, err := run(ctx, "cryptsetup", "luksDump", "--dump-json-metadata", d.Path); err == nil {
		var m luks2JSON
		if err := json.Unmarshal(out, &m); err != nil {
			return c, fmt.Errorf("LUKS header of %s: %w", d.Path, err)
		}
		c.Type = "luks2"
		if seg, ok := m.Segments["0"]; ok {
			c.DataOffset = num(seg.Offset)
			c.Cipher = seg.Encryption
			c.SectorSize = seg.SectorSize
		}
		for _, k := range m.Keyslots {
			c.KeyBits = k.KeySize * 8
			break
		}
		return c, nil
	}
	out, err := run(ctx, "cryptsetup", "luksDump", d.Path)
	if err != nil {
		return c, fmt.Errorf("LUKS header of %s: %w", d.Path, err)
	}
	var cipher, mode string
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "Version":
			c.Type = "luks" + v
		case "Payload offset":
			c.DataOffset = num(v) * 512
		case "Cipher name":
			cipher = v
		case "Cipher mode":
			mode = v
		case "MK bits":
			c.KeyBits = int(num(v))
		}
	}
	if cipher != "" {
		c.Cipher = cipher + "-" + mode
	}
	c.SectorSize = 512
	return c, nil
}

// ParseCrypttab reads /etc/crypttab.
func ParseCrypttab(b []byte) []CrypttabEntry {
	var out []CrypttabEntry
	for _, f := range tableLines(b) {
		if len(f) < 2 {
			continue
		}
		e := CrypttabEntry{Name: f[0], Device: f[1]}
		if len(f) > 2 && f[2] != "none" && f[2] != "-" {
			e.Key = f[2]
		}
		if len(f) > 3 {
			e.Options = strings.Split(f[3], ",")
		}
		out = append(out, e)
	}
	return out
}

// ParseFstab reads /etc/fstab.
func ParseFstab(b []byte) []FstabEntry {
	var out []FstabEntry
	for _, f := range tableLines(b) {
		if len(f) < 4 {
			continue
		}
		out = append(out, FstabEntry{Spec: f[0], Target: f[1], Type: f[2], Options: f[3]})
	}
	return out
}

func tableLines(b []byte) [][]string {
	var out [][]string
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, strings.Fields(line))
	}
	return out
}

// probeSystem tells what boot repair needs: distribution, boot loader,
// initramfs tool, firmware and the machine.
func probeSystem(root fs.FS) map[string]string {
	sys := map[string]string{}
	exists := func(p string) bool {
		_, err := fs.Stat(root, p)
		return err == nil
	}
	b, err := fs.ReadFile(root, "etc/os-release")
	if err != nil {
		b, err = fs.ReadFile(root, "usr/lib/os-release")
	}
	var like []string
	if err == nil {
		for _, f := range tableLines(b) {
			k, v, _ := strings.Cut(strings.Join(f, " "), "=")
			v = strings.Trim(v, `"'`)
			switch k {
			case "PRETTY_NAME":
				sys["linux.distro"] = v
			case "ID":
				sys["linux.id"] = v
			case "ID_LIKE":
				like = strings.Fields(v)
			}
		}
	}
	firstOf := func(key string, candidates [][2]string) {
		for _, c := range candidates {
			if exists(c[0]) {
				sys[key] = c[1]
				return
			}
		}
	}
	firstOf("linux.bootloader", [][2]string{
		{"boot/grub/grub.cfg", "grub"}, {"boot/grub2/grub.cfg", "grub2"},
		{"boot/efi/loader/loader.conf", "systemd-boot"}, {"efi/loader/loader.conf", "systemd-boot"},
		{"boot/loader/loader.conf", "systemd-boot"}, {"boot/limine.conf", "limine"},
		{"boot/limine/limine.conf", "limine"}, {"boot/refind_linux.conf", "refind"},
	})
	firstOf("linux.initramfs", [][2]string{
		{"usr/sbin/update-initramfs", "initramfs-tools"}, {"usr/bin/dracut", "dracut"},
		{"usr/sbin/dracut", "dracut"}, {"usr/bin/mkinitcpio", "mkinitcpio"},
		{"usr/bin/booster", "booster"},
	})
	if exists("etc/zfs/zpool.cache") {
		sys["linux.zpool-cache"] = "etc/zfs/zpool.cache"
	}
	// Fedora and its relatives boot UEFI machines through the signed grub in
	// the ESP, and their grub2-install refuses EFI targets.
	fedora := sys["linux.id"] == "fedora" || slices.Contains(like, "fedora")
	if exists("usr/lib/grub/x86_64-efi") && !fedora {
		sys["linux.grub-efi"] = "x86_64-efi"
	}
	if exists("sys/firmware/efi") {
		sys["firmware"] = "uefi"
	} else {
		sys["firmware"] = "bios"
	}
	if id := MachineID(root); id != "" {
		sys["machine"] = id
	}
	return sys
}

// MachineID is the firmware's UUID of the machine whose /sys lies under
// root, in lower case, or "" when the firmware tells none.
func MachineID(root fs.FS) string {
	b, err := fs.ReadFile(root, "sys/class/dmi/id/product_uuid")
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(string(b)))
}

// OtherHardware tells whether disks imaged as s now boot in the machine
// with the ID machine, a different one. When either ID is unknown it says
// no.
func OtherHardware(s Stack, machine string) bool {
	was := s.System["machine"]
	return was != "" && machine != "" && !strings.EqualFold(was, machine)
}
