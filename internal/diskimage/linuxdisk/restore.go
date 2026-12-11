package linuxdisk

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Kinds of restore steps.
const (
	// StepRun runs Cmd. An argument "@<record>" stands for the record of
	// that name, written to a file first.
	StepRun = "run"
	// StepBlocks writes the image's blocks of Disk onto Target.
	StepBlocks = "blocks"
	// StepFiles restores file set Set of the plan into Target.
	StepFiles = "files"
	// StepFixup rewrites the old UUIDs of Changed in the system under Root.
	StepFixup = "fixup"
)

// Step is one step of a restore.
type Step struct {
	Kind   string   `json:"kind"`
	Do     string   `json:"do"`
	Cmd    []string `json:"cmd,omitempty"`
	Stdin  []byte   `json:"-"`
	Disk   string   `json:"disk,omitempty"`
	Target string   `json:"target,omitempty"`
	Set    int      `json:"set,omitempty"`
	Root   string   `json:"root,omitempty"`
	// Optional steps may fail without stopping the restore.
	Optional bool `json:"optional,omitempty"`
}

// RestorePlan is what a restore does, in order. Cleanup runs after the
// steps whatever happened, failures and all.
type RestorePlan struct {
	Steps   []Step            `json:"steps"`
	Cleanup []Step            `json:"cleanup"`
	Changed map[string]string `json:"changed,omitempty"`
	// Notes are what the person restoring should know about the result.
	Notes []Note `json:"notes,omitempty"`
	// Secrets are the passphrases the restore takes from its Keys.
	Secrets []Secret `json:"secrets,omitempty"`
	// Renamed are the groups and pools that come back under a new name,
	// and Records the records the plan wrote for them, which go before the
	// image's own.
	Renamed []Rename          `json:"renamed,omitempty"`
	Records map[string][]byte `json:"records,omitempty"`
}

// Secret is a passphrase a restore needs: of a LUKS container by its UUID,
// or of an encrypted ZFS dataset by its name. Name is what the person knows
// it by, the folder it holds or the dataset.
type Secret struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (sec Secret) what() string {
	if sec.Kind == SecretZFS {
		return "the encrypted dataset " + sec.Name
	}
	return "the encrypted volume that holds " + sec.Name
}

// Kinds of Secret.
const (
	SecretLUKS = "luks"
	SecretZFS  = "zfs"
)

// Note is one thing to know about a restore, Code for the app to word it
// and Text in plain English.
type Note struct {
	Code string `json:"code"`
	Text string `json:"text"`
	// Args are what the note names, for the app to fill into its words.
	Args map[string]string `json:"args,omitempty"`
}

// Codes of the notes a restore leaves.
const (
	// NoteFirmwareFallback says the firmware got no boot entry for the
	// restored system and finds it through the fallback path instead.
	NoteFirmwareFallback = "firmware-fallback"
	// NoteOtherHardware says the initramfs carries every storage driver for
	// the new machine, and what it leaves for after the first start.
	NoteOtherHardware = "other-hardware"
	// NoteInitramfsKept says the system's initramfs could not be rebuilt for
	// the new machine and stays as it was.
	NoteInitramfsKept = "initramfs-kept"
	// NoteSubvolumesLeftOut names the btrfs subvolumes the image holds no
	// copy of.
	NoteSubvolumesLeftOut = "subvolumes-left-out"
	// NoteGroupRenamed and NotePoolRenamed name a volume group or pool that
	// came back under a new name.
	NoteGroupRenamed = "group-renamed"
	NotePoolRenamed  = "pool-renamed"
)

// Taken is what other attached disks hold already, which the restored
// stack must not collide with.
type Taken struct {
	UUIDs  []string
	Groups []string
	PVs    []string
	Pools  []string
}

// RestoreOptions are the choices of one restore.
type RestoreOptions struct {
	// Targets maps each disk of the set to the device it is restored onto.
	Targets map[string]string
	// Sizes are the sizes of the target devices; a missing one counts as
	// the original size.
	Sizes   map[string]int64
	Records map[string][]byte
	// Keys holds the passphrase of each LUKS container by UUID and of each
	// encrypted ZFS dataset by name, "*" for any without its own.
	Keys map[string][]byte
	// Mount is the folder the restored system is assembled under.
	Mount string
	Taken Taken
	// NewUUID makes a UUID for a file system whose own is taken; nil uses a
	// random one.
	NewUUID func() string
	// FirmwareEntry writes the UEFI boot entry of a repaired system into the
	// firmware of the machine the restore runs on. Set it only when that is
	// the machine the disks boot in, started with UEFI.
	FirmwareEntry bool
	// OtherHardware rebuilds the initramfs of a restored system with every
	// storage driver, for disks that boot in another machine than the one
	// they were imaged on.
	OtherHardware bool
}

// PartPath is the device name of partition n of disk, the way the kernel
// names it: a "p" goes between a disk name ending in a digit and n.
func PartPath(disk string, n int) string {
	if disk != "" && disk[len(disk)-1] >= '0' && disk[len(disk)-1] <= '9' {
		return disk + "p" + strconv.Itoa(n)
	}
	return disk + strconv.Itoa(n)
}

type restorer struct {
	s       Stack
	p       Plan
	o       RestoreOptions
	steps   []Step
	cleanup []Step
	changed map[string]string
	mappers map[string]string
	made    map[string]bool
	notes   []Note
	secrets []Secret
	groups  map[string]newGroup
	pools   map[string]string
	renamed []Rename
	records map[string][]byte
}

// PlanRestore lays out how the disk set s, imaged by plan p, comes back on
// the targets. A block image only needs its blocks and fresh LVM metadata;
// file mode rebuilds the stack from the bottom, partitions, physical
// volumes, volume groups, LUKS and file systems, each with its old UUID, so
// crypttab, fstab and the boot entries match without edits, and restores the
// files on top.
func PlanRestore(s Stack, p Plan, o RestoreOptions) (RestorePlan, error) {
	r := &restorer{
		s: s, p: p, o: o, changed: map[string]string{}, mappers: map[string]string{}, made: map[string]bool{},
		groups: map[string]newGroup{}, pools: map[string]string{}, records: map[string][]byte{},
	}
	if r.o.NewUUID == nil {
		r.o.NewUUID = randomUUID
	}
	if err := r.check(); err != nil {
		return RestorePlan{}, err
	}
	for _, d := range s.Disks() {
		r.run(StepBlocks, "Write the image of "+d.Name, nil)
		r.steps[len(r.steps)-1].Disk = d.Name
		r.steps[len(r.steps)-1].Target = o.Targets[d.Name]
		if d.PTType != "" {
			if err := r.table(d); err != nil {
				return RestorePlan{}, err
			}
		}
	}
	var err error
	if p.Mode == ModeBlock {
		err = r.blockGroups()
	} else {
		err = r.rebuild()
	}
	if err != nil {
		return RestorePlan{}, err
	}
	r.closeAll()
	if c := r.poolCache(); c != "" {
		r.cleanup = append(r.cleanup, Step{Kind: StepRun, Do: "Remove the pool cache of the restore", Cmd: []string{"rm", "-f", c}})
	}
	out := RestorePlan{Steps: r.steps, Cleanup: r.cleanup, Notes: r.notes, Secrets: r.secrets, Renamed: r.renamed}
	if len(r.changed) > 0 {
		out.Changed = r.changed
	}
	if len(r.records) > 0 {
		out.Records = r.records
	}
	return out, nil
}

func (r *restorer) run(kind, do string, cmd []string) *Step {
	r.steps = append(r.steps, Step{Kind: kind, Do: do, Cmd: cmd})
	return &r.steps[len(r.steps)-1]
}

func (r *restorer) check() error {
	for _, d := range r.s.Disks() {
		t := r.o.Targets[d.Name]
		if t == "" {
			return fmt.Errorf("no target disk for %s", d.Name)
		}
		if size, ok := r.o.Sizes[d.Name]; ok && size < d.Size {
			return fmt.Errorf("%s is smaller than %s was; a smaller disk is not supported yet", t, d.Name)
		}
	}
	for _, g := range r.s.Groups {
		named := slices.Contains(r.o.Taken.Groups, g.Name)
		pvs := slices.ContainsFunc(g.PVs, func(pv PhysicalVolume) bool { return slices.Contains(r.o.Taken.PVs, pv.UUID) })
		switch {
		case !named && !pvs:
			continue
		case r.p.Mode != ModeBlock:
			if err := r.renameGroup(g, named); err != nil {
				return err
			}
		case named:
			return fmt.Errorf("a volume group named %s is attached already, so detach that disk before restoring", g.Name)
		default:
			return fmt.Errorf("a physical volume of %s is attached already, so detach that disk before restoring", g.Name)
		}
	}
	for _, p := range r.s.Pools {
		if slices.Contains(r.o.Taken.Pools, p.Name) {
			r.renamePool(p)
		}
	}
	return nil
}

// path is where device name of the old stack appears once restored.
func (r *restorer) path(name string) string {
	d, ok := r.s.Device(name)
	if !ok {
		return ""
	}
	switch d.Kind {
	case KindDisk:
		return r.o.Targets[name]
	case KindPart:
		if len(d.Parents) == 1 {
			return PartPath(r.path(d.Parents[0]), d.PartN)
		}
	case KindLVM:
		if lv, g, ok := r.s.volume(name); ok {
			return "/dev/" + r.groupName(g.Name) + "/" + lv.Name
		}
	case KindRaid:
		return "/dev/md/" + name
	case KindCrypt:
		if m, ok := r.mappers[name]; ok {
			return "/dev/mapper/" + m
		}
		return "/dev/mapper/" + name
	}
	return ""
}

// table writes the partition table of d from its sfdisk dump, moved to
// the target: the device names change, and a larger disk ends where the
// target does.
func (r *restorer) table(d Device) error {
	dump, ok := r.o.Records["sfdisk/"+d.Name+".dump"]
	if !ok {
		return fmt.Errorf("the image of %s has no saved partition table", d.Name)
	}
	target := r.o.Targets[d.Name]
	larger := r.o.Sizes[d.Name] > d.Size
	names := map[string]string{}
	var nodes []string
	for _, c := range r.s.Children(d.Name) {
		if c.Kind != KindPart {
			continue
		}
		nodes = append(nodes, PartPath(target, c.PartN))
		if c.Path != "" {
			names[c.Path] = PartPath(target, c.PartN)
		}
	}
	var out bytes.Buffer
	sc := bufio.NewScanner(bytes.NewReader(dump))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "device:"):
			continue
		case larger && strings.HasPrefix(line, "last-lba:"):
			continue
		}
		if old, rest, ok := strings.Cut(line, " :"); ok {
			if n, found := names[strings.TrimSpace(old)]; found {
				line = n + " :" + rest
			}
		}
		out.WriteString(line + "\n")
	}
	st := r.run(StepRun, "Write the partition table of "+target, []string{"sfdisk", "--no-reread", "--no-tell-kernel", "--wipe", "never", "--wipe-partitions", "never", target})
	st.Stdin = out.Bytes()
	// partx adds each partition on its own, which works while udev still
	// holds the disk open from the write. A whole rescan would be refused.
	r.run(StepRun, "Read the new partitions of "+target, []string{"partx", "--update", target})
	if len(nodes) > 0 {
		r.run(StepRun, "Wait for the partitions to appear", append([]string{"udevadm", "wait", "--settle", "--timeout=60"}, nodes...))
	}
	return nil
}

// blockGroups writes fresh metadata into each volume group of a block
// image, whose blocks still hold the snapshots the backup took.
func (r *restorer) blockGroups() error {
	for _, g := range r.s.Groups {
		rec := "lvm/" + g.Name + ".vg"
		if _, ok := r.o.Records[rec]; !ok {
			return fmt.Errorf("the image holds no metadata of volume group %s", g.Name)
		}
		r.run(StepRun, "Restore the metadata of "+g.Name, []string{"vgcfgrestore", "--file", "@" + rec, g.Name})
	}
	return nil
}

// rebuild walks the stack in its order, parents first, and recreates each
// layer that file mode did not keep as blocks.
func (r *restorer) rebuild() error {
	pvDone := map[string]int{}
	poolDone := map[string]int{}
	memberDone := map[string]int{}
	for _, d := range r.s.Devices {
		switch d.FSType {
		case "linux_raid_member":
			a, ok := r.s.ArrayOf(d.Name)
			if !ok {
				continue
			}
			if memberDone[a.Device]++; memberDone[a.Device] == len(a.Members) {
				r.array(a)
			}
		case "zfs_member":
			p, ok := r.s.PoolOf(d.Name)
			if !ok {
				continue
			}
			poolDone[p.Name]++
			if poolDone[p.Name] == len(p.Members()) {
				if err := r.pool(p); err != nil {
					return err
				}
			}
		case "LVM2_member":
			g, ok := r.s.GroupOf(d.Name)
			if !ok {
				continue
			}
			if pvDone[g.Name] == 0 {
				r.clearLabels(g)
			}
			if err := r.physicalVolume(g, d); err != nil {
				return err
			}
			pvDone[g.Name]++
			if pvDone[g.Name] == len(g.PVs) {
				name := r.groupName(g.Name)
				r.run(StepRun, "Restore volume group "+name, []string{"vgcfgrestore", "--file", "@lvm/" + name + ".vg", name})
				r.run(StepRun, "Switch on the volumes of "+name, []string{"vgchange", "--activate", "y", name})
				r.cleanup = append(r.cleanup, Step{Kind: StepRun, Do: "Switch off " + name, Cmd: []string{"vgchange", "--activate", "n", name}})
			}
		case "crypto_LUKS":
			if !r.needsOpen(d) {
				continue
			}
			if err := r.luks(d); err != nil {
				return err
			}
		}
	}
	for _, f := range r.p.Files {
		if err := r.fileSystem(f); err != nil {
			return err
		}
	}
	r.mountAndRestore()
	return r.fixups()
}

// array creates a with its level, metadata, UUID and name over its members,
// so the system's mdadm.conf and boot find it as before.
func (r *restorer) array(a Array) {
	path := r.path(a.Device)
	cmd := []string{"mdadm", "--create", path, "--run", "--level=" + a.Level, "--raid-devices=" + strconv.Itoa(a.Devices), "--metadata=" + a.Metadata, "--uuid=" + a.UUID}
	// mdadm reports the name as host:name but refuses it that way.
	if host, name, ok := strings.Cut(a.Name, ":"); ok {
		cmd = append(cmd, "--homehost="+host, "--name="+name)
	} else if a.Name != "" {
		cmd = append(cmd, "--name="+a.Name)
	}
	if spares := len(a.Members) - a.Devices; spares > 0 {
		cmd = append(cmd, "--spare-devices="+strconv.Itoa(spares))
	}
	for _, m := range a.Members {
		cmd = append(cmd, r.path(m))
	}
	r.run(StepRun, "Create the RAID array "+path, cmd)
	r.cleanup = append(r.cleanup, Step{Kind: StepRun, Do: "Stop " + path, Cmd: []string{"mdadm", "--stop", path}})
}

// clearLabels takes the labels the blocks brought along off the physical
// volumes of g, which LVM won't touch while a group they duplicate is
// attached. Once every disk is written, udev may also have switched g on from
// them and holds its volumes open.
func (r *restorer) clearLabels(g VolumeGroup) {
	if _, renamed := r.groups[g.Name]; !renamed {
		r.run(StepRun, "Switch off "+g.Name+" if udev switched it on", []string{"vgchange", "--activate", "n", g.Name}).Optional = true
	}
	for _, pv := range g.PVs {
		r.run(StepRun, "Clear the old label of "+r.path(pv.Device), []string{"wipefs", "--all", "--quiet", r.path(pv.Device)})
	}
}

func (r *restorer) physicalVolume(g VolumeGroup, d Device) error {
	rec := "lvm/" + r.groupName(g.Name) + ".vg"
	if !r.hasRecord(rec) {
		return fmt.Errorf("the image holds no metadata of volume group %s", g.Name)
	}
	for _, pv := range g.PVs {
		if pv.Device != d.Name {
			continue
		}
		id := pv.UUID
		if ng, ok := r.groups[g.Name]; ok {
			id = ng.pvs[pv.UUID]
		}
		r.run(StepRun, "Create physical volume "+r.path(d.Name), []string{"pvcreate", "--force", "--force", "--yes", "--uuid", id, "--restorefile", "@" + rec, r.path(d.Name)})
	}
	return nil
}

// needsOpen tells whether a LUKS container holds what file mode rebuilds: a
// file system it restores as files, a pool or a volume group. Any other
// container came back whole with the blocks.
func (r *restorer) needsOpen(d Device) bool {
	for _, c := range r.s.Children(d.Name) {
		if c.Kind != KindCrypt {
			continue
		}
		if _, inPool := r.s.PoolOf(c.Name); inPool || c.FSType == "LVM2_member" || slices.ContainsFunc(r.p.Files, func(f FileSet) bool { return f.Device == c.Name }) {
			return true
		}
	}
	return false
}

// key is the passphrase of secret, its own or the one for all.
func (r *restorer) key(sec Secret) ([]byte, bool) {
	r.secrets = append(r.secrets, sec)
	key, ok := r.o.Keys[sec.ID]
	if !ok {
		key, ok = r.o.Keys["*"]
	}
	return key, ok
}

// holds names the folder the first file set on top of device name shows up
// at, or "" when none lies there.
func (r *restorer) holds(name string) string {
	for _, f := range r.p.Files {
		for cur, depth := f.Device, 0; cur != "" && depth < 16; depth++ {
			if cur == name {
				return f.Target
			}
			d, ok := r.s.Device(cur)
			if !ok || len(d.Parents) == 0 {
				break
			}
			cur = d.Parents[0]
		}
	}
	return ""
}

func (r *restorer) luks(d Device) error {
	c, ok := r.s.Crypt(d.Name)
	if !ok {
		return fmt.Errorf("no LUKS record of %s", d.Name)
	}
	dev := r.path(d.Name)
	name := r.holds(d.Name)
	if name == "" {
		name = dev
	}
	key, ok := r.key(Secret{Kind: SecretLUKS, ID: c.UUID, Name: name})
	if !ok {
		return fmt.Errorf("the passphrase of the encrypted volume %s is missing", c.UUID)
	}
	rec := "luks/" + c.UUID + ".img"
	if _, ok := r.o.Records[rec]; ok {
		r.run(StepRun, "Restore the LUKS header of "+dev, []string{"cryptsetup", "luksHeaderRestore", "--batch-mode", dev, "--header-backup-file", "@" + rec})
	} else {
		uuid := c.UUID
		if slices.Contains(r.o.Taken.UUIDs, uuid) {
			uuid = r.o.NewUUID()
			r.changed[c.UUID] = uuid
		}
		cmd := []string{"cryptsetup", "luksFormat", "--batch-mode", "--type", cmp(c.Type, "luks2"), "--uuid", uuid}
		if c.Cipher != "" {
			cmd = append(cmd, "--cipher", c.Cipher)
		}
		if c.KeyBits > 0 {
			cmd = append(cmd, "--key-size", strconv.Itoa(c.KeyBits))
		}
		r.run(StepRun, "Encrypt "+dev+" again", append(cmd, dev, "-")).Stdin = key
	}
	mapper := c.Mapper
	for _, e := range r.s.Crypttab {
		if mapper == "" && strings.Contains(e.Device, c.UUID) {
			mapper = e.Name
		}
	}
	if mapper == "" {
		mapper = "luks-" + c.UUID
	}
	for _, child := range r.s.Children(d.Name) {
		if child.Kind == KindCrypt {
			r.mappers[child.Name] = mapper
		}
	}
	r.run(StepRun, "Unlock "+dev, []string{"cryptsetup", "open", "--key-file", "-", dev, mapper}).Stdin = key
	r.cleanup = append([]Step{{Kind: StepRun, Do: "Lock " + mapper, Cmd: []string{"cryptsetup", "close", mapper}}}, r.cleanup...)
	return nil
}

func cmp(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// fileSystem makes the file system of f again, with its UUID unless another
// attached disk holds it, and its label.
func (r *restorer) fileSystem(f FileSet) error {
	if r.made[f.Device] {
		return nil
	}
	r.made[f.Device] = true
	dev := r.path(f.Device)
	uuid := f.UUID
	if uuid == "" || slices.Contains(r.o.Taken.UUIDs, uuid) {
		uuid = r.o.NewUUID()
		if f.UUID != "" {
			r.changed[f.UUID] = uuid
		}
	}
	var cmd []string
	switch f.FSType {
	case "zfs":
		return nil
	case "ext2", "ext3", "ext4":
		cmd = []string{"mkfs." + f.FSType, "-F", "-q", "-U", uuid}
		if f.Label != "" {
			cmd = append(cmd, "-L", f.Label)
		}
	case "xfs":
		cmd = []string{"mkfs.xfs", "-f", "-q", "-m", "uuid=" + uuid}
		if f.Label != "" {
			cmd = append(cmd, "-L", f.Label)
		}
	case "btrfs":
		cmd = []string{"mkfs.btrfs", "-f", "-q", "-U", uuid}
		if f.Label != "" {
			cmd = append(cmd, "-L", f.Label)
		}
	case "vfat":
		cmd = []string{"mkfs.vfat", "-i", strings.ReplaceAll(uuid, "-", "")}
		if f.Label != "" {
			cmd = append(cmd, "-n", f.Label)
		}
	default:
		return fmt.Errorf("restoring %s file systems is not supported yet", f.FSType)
	}
	r.run(StepRun, "Create the file system on "+dev, append(cmd, dev))
	if f.FSType != "btrfs" {
		return nil
	}
	if d, ok := r.s.Device(f.Device); ok {
		if left := r.s.LeftOutSubvolumes(d); len(left) > 0 {
			list := strings.Join(left, ", ")
			r.notes = append(r.notes, Note{
				Code: NoteSubvolumesLeftOut, Text: fmt.Sprintf(subvolumesLeftOutText, dev, list),
				Args: map[string]string{"device": dev, "subvolumes": list},
			})
		}
	}
	var subvols []string
	for _, o := range r.p.Files {
		if o.Device == f.Device && o.Root != "" && o.Root != "/" {
			subvols = append(subvols, o.Root)
		}
	}
	if len(subvols) == 0 {
		return nil
	}
	tmp := strings.TrimSuffix(r.o.Mount, "/") + ".btrfs-" + uuid[:8]
	r.run(StepRun, "Prepare the subvolumes of "+dev, []string{"mkdir", "-p", tmp})
	r.run(StepRun, "Mount "+dev, []string{"mount", dev, tmp})
	for _, sv := range subvols {
		at := path.Join(tmp, sv)
		if dir := path.Dir(at); dir != tmp {
			r.run(StepRun, "Make the folder of subvolume "+sv, []string{"mkdir", "-p", dir})
		}
		r.run(StepRun, "Create subvolume "+sv, []string{"btrfs", "subvolume", "create", at})
	}
	r.run(StepRun, "Unmount "+dev, []string{"umount", tmp})
	return nil
}

// pool creates p again under its old name with its vdevs, its pool
// properties and its datasets, each with the properties set on it. The
// pool is imported under the restore folder and nothing is mounted until
// mountAndRestore mounts the datasets in their order.
func (r *restorer) pool(p Pool) error {
	if len(p.Datasets) == 0 || p.Datasets[0].Name != p.Name {
		return fmt.Errorf("the image holds no root dataset of the pool %s", p.Name)
	}
	cmd := []string{"zpool", "create", "-f", "-R", r.o.Mount}
	if c := r.poolCache(); c != "" {
		cmd = append(cmd, "-o", "cachefile="+c)
	}
	features := false
	for _, v := range p.Props {
		features = features || v == "disabled"
	}
	if features {
		cmd = append(cmd, "-d")
	}
	for _, k := range sortedKeys(p.Props) {
		v := p.Props[k]
		switch {
		case strings.HasPrefix(k, "feature@"):
			if features && v != "disabled" {
				cmd = append(cmd, "-o", k+"=enabled")
			}
		case k == "bootfs", k == "version":
		default:
			cmd = append(cmd, "-o", k+"="+v)
		}
	}
	root := p.Datasets[0]
	opts, key, err := r.datasetOptions(root)
	if err != nil {
		return err
	}
	for i := 0; i < len(opts); i += 2 {
		cmd = append(cmd, "-O", opts[i+1])
	}
	name := r.dataset(p.Name)
	cmd = append(cmd, name)
	class := ""
	for _, v := range p.Vdevs {
		if v.Class != class {
			class = v.Class
			cmd = append(cmd, class)
		}
		if v.Type != "" {
			cmd = append(cmd, v.Type)
		}
		for _, dev := range v.Devices {
			cmd = append(cmd, r.path(dev))
		}
	}
	r.run(StepRun, "Create the ZFS pool "+name, cmd).Stdin = key
	r.cleanup = append([]Step{{Kind: StepRun, Do: "Export " + name, Cmd: []string{"zpool", "export", name}}}, r.cleanup...)
	r.run(StepRun, "Unmount "+name+" until its turn", []string{"zfs", "unmount", name}).Optional = true
	r.keyLocation(root)
	for _, ds := range p.Datasets[1:] {
		opts, key, err := r.datasetOptions(ds)
		if err != nil {
			return err
		}
		cmd := []string{"zfs", "create"}
		if ds.Type == "volume" {
			cmd = append(cmd, "-V", strconv.FormatInt(ds.VolSize, 10))
		} else {
			cmd = append(cmd, "-u")
		}
		r.run(StepRun, "Create the dataset "+r.dataset(ds.Name), append(append(cmd, opts...), r.dataset(ds.Name))).Stdin = key
		r.keyLocation(ds)
		if slices.Contains(r.p.Volumes, ds.Name) {
			dev := "/dev/zvol/" + r.dataset(ds.Name)
			r.run(StepRun, "Wait for "+dev, []string{"udevadm", "wait", "--settle", "--timeout=60", dev})
			s := r.run(StepBlocks, "Write the image of "+ds.Name, nil)
			s.Disk, s.Target = ds.Name, dev
		}
	}
	if bootfs := p.Props["bootfs"]; bootfs != "" {
		r.run(StepRun, "Set the boot file system of "+name, []string{"zpool", "set", "bootfs=" + r.dataset(bootfs), name})
	}
	return nil
}

// datasetOptions are the -o options that create ds with its properties,
// and the key an encryption root is created with.
func (r *restorer) datasetOptions(ds Dataset) ([]string, []byte, error) {
	var opts []string
	for _, k := range sortedKeys(ds.Props) {
		switch k {
		case "volsize", "keylocation", "encryption", "keyformat":
			continue
		}
		opts = append(opts, "-o", k+"="+ds.Props[k])
	}
	if ds.Encryption == "" {
		return opts, nil, nil
	}
	key, ok := r.key(Secret{Kind: SecretZFS, ID: ds.Name, Name: ds.Name})
	if !ok {
		return nil, nil, fmt.Errorf("the passphrase of the encrypted dataset %s is missing", ds.Name)
	}
	opts = append(opts, "-o", "encryption="+ds.Encryption, "-o", "keyformat="+cmp(ds.KeyFormat, "passphrase"), "-o", "keylocation=prompt")
	return opts, key, nil
}

// keyLocation points an encryption root back at the key file it loaded
// its key from. The restore itself gave the key on stdin.
func (r *restorer) keyLocation(ds Dataset) {
	if loc := ds.Props["keylocation"]; ds.Encryption != "" && loc != "" && loc != "prompt" {
		r.run(StepRun, "Point "+r.dataset(ds.Name)+" at its key", []string{"zfs", "set", "keylocation=" + loc, r.dataset(ds.Name)}).Optional = true
	}
}

func (r *restorer) legacy(name string) bool {
	ds, _ := r.s.Dataset(name)
	return ds.Mountpoint == "legacy"
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// mountAndRestore mounts each file set where it was, parents before
// children, and restores its files right after, so a child file system
// lands on its own mount point and not in its parent.
func (r *restorer) mountAndRestore() {
	idx := make([]int, len(r.p.Files))
	for i := range idx {
		idx[i] = i
	}
	depth := func(t string) int {
		return strings.Count(strings.Trim(t, "/"), "/") + min(len(strings.Trim(t, "/")), 1)
	}
	slices.SortStableFunc(idx, func(a, b int) int { return depth(r.p.Files[a].Target) - depth(r.p.Files[b].Target) })
	var tops []string
	for _, i := range idx {
		f := r.p.Files[i]
		at := path.Join(r.o.Mount, f.Target)
		if !slices.ContainsFunc(tops, func(top string) bool { return at == top || strings.HasPrefix(at, top+"/") }) {
			tops = append(tops, at)
		}
		r.run(StepRun, "Make the mount point "+at, []string{"mkdir", "-p", at})
		cmd := []string{"mount"}
		switch {
		case f.FSType == "zfs" && r.legacy(f.Device):
			cmd = append(cmd, "-t", "zfs", r.dataset(f.Device), at)
		case f.FSType == "zfs":
			cmd = []string{"zfs", "mount", r.dataset(f.Device)}
		case f.FSType == "btrfs" && f.Root != "" && f.Root != "/":
			cmd = append(cmd, "-o", "subvol="+f.Root, r.path(f.Device), at)
		default:
			cmd = append(cmd, r.path(f.Device), at)
		}
		r.run(StepRun, "Mount "+at, cmd)
		st := r.run(StepFiles, "Restore the files of "+f.Target, nil)
		st.Set, st.Target = i, at
	}
	var unmount []Step
	for _, top := range tops {
		unmount = append(unmount, Step{Kind: StepRun, Do: "Unmount " + top, Cmd: []string{"umount", "--recursive", top}})
	}
	r.cleanup = append(unmount, r.cleanup...)
}

// systemRoot is where the restored system's root lies: the file set
// mounted highest up.
func (r *restorer) systemRoot() string {
	best := ""
	for _, f := range r.p.Files {
		if best == "" || len(f.Target) < len(best) {
			best = f.Target
		}
	}
	return best
}

// fixups repairs the boot of the restored system when a UUID could not be
// kept or its root pool is new: it rewrites the old UUIDs, rebuilds the
// initramfs and the boot loader's menu and writes the boot code again,
// which has the old UUID built in.
func (r *restorer) fixups() error {
	generic := r.o.OtherHardware && r.holdsRoot()
	if len(r.changed) == 0 && len(r.renamed) == 0 && !r.rootOnZFS() && !generic {
		return nil
	}
	sys := r.systemRoot()
	if sys == "" {
		return nil
	}
	root := path.Join(r.o.Mount, sys)
	for _, m := range []struct{ src, dst, typ string }{
		{"/dev", "dev", ""}, {"/proc", "proc", "proc"}, {"/sys", "sys", "sysfs"}, {"/run", "run", ""},
	} {
		at := path.Join(root, m.dst)
		if m.typ == "" {
			r.run(StepRun, "Bind "+m.src, []string{"mount", "--bind", m.src, at})
		} else {
			r.run(StepRun, "Mount "+m.src, []string{"mount", "-t", m.typ, m.typ, at})
		}
	}
	efi := ""
	for _, name := range r.p.Raw {
		d, _ := r.s.Device(name)
		if r.s.Role(d) != "esp" {
			continue
		}
		at := r.bootMount(d, root)
		if at == "" {
			continue
		}
		r.run(StepRun, "Make the mount point "+at, []string{"mkdir", "-p", at})
		r.run(StepRun, "Mount the boot partition", []string{"mount", r.path(name), at})
		if efi == "" && r.s.System["linux.grub-efi"] != "" {
			efi = strings.TrimPrefix(at, root)
		}
	}
	if efi != "" && r.o.FirmwareEntry {
		r.run(StepRun, "Mount the firmware variables", []string{"mount", "-t", "efivarfs", "efivarfs", path.Join(root, "sys/firmware/efi/efivars")})
	}
	r.steps = append(r.steps, Step{Kind: StepFixup, Do: "Point the system at its new UUIDs", Root: root})
	if c := r.poolCache(); c != "" {
		r.run(StepRun, "Put the cache of the new pools in place", []string{"cp", c, path.Join(root, r.s.System["linux.zpool-cache"])})
	}
	r.initramfs(root, generic)
	grub := ""
	switch r.s.System["linux.bootloader"] {
	case "grub":
		grub = "grub"
		r.run(StepRun, "Rebuild the boot menu", []string{"chroot", root, "grub-mkconfig", "-o", "/boot/grub/grub.cfg"})
	case "grub2":
		grub = "grub2"
		r.run(StepRun, "Rebuild the boot menu", []string{"chroot", root, "grub2-mkconfig", "-o", "/boot/grub2/grub.cfg"})
	}
	if grub == "" {
		return nil
	}
	for _, disk := range r.s.Disks() {
		if !slices.ContainsFunc(r.s.Children(disk.Name), func(p Device) bool { return r.s.Role(p) == "biosboot" }) {
			continue
		}
		target := r.o.Targets[disk.Name]
		r.run(StepRun, "Write the BIOS boot code to "+target, []string{"chroot", root, grub + "-install", "--target=i386-pc", target})
	}
	if efi == "" {
		return nil
	}
	cmd := []string{"chroot", root, grub + "-install", "--target=" + r.s.System["linux.grub-efi"], "--efi-directory=" + efi}
	r.run(StepRun, "Write the UEFI boot loader", append(slices.Clone(cmd), "--no-nvram"))
	if r.o.FirmwareEntry {
		// The boot loader is in place already. Without efibootmgr in the
		// system the firmware still finds it through the fallback path.
		r.run(StepRun, "Add the boot entry to the firmware", cmd).Optional = true
	} else {
		text := firmwareFallbackText
		if len(r.changed) > 0 {
			text += " " + newUUIDFallbackText
		}
		r.notes = append(r.notes, Note{Code: NoteFirmwareFallback, Text: text})
	}
	return nil
}

// initramfs rebuilds the initramfs of the system under root, with every
// storage driver when generic.
func (r *restorer) initramfs(root string, generic bool) {
	chroot := func(args ...string) []string { return append([]string{"chroot", root}, args...) }
	switch r.s.System["linux.initramfs"] {
	case "initramfs-tools":
		if generic {
			// MODULES=most is what Debian and Ubuntu ship. A system set to
			// MODULES=dep only carries the drivers of the old machine.
			r.run(StepRun, "Have the initramfs carry every storage driver", chroot("tee", genericConf)).Stdin = []byte("MODULES=most\n")
			r.cleanup = append([]Step{{Kind: StepRun, Do: "Remove the setting for the new hardware", Cmd: []string{"rm", "-f", path.Join(root, genericConf)}}}, r.cleanup...)
		}
		r.run(StepRun, "Rebuild the initramfs", chroot("update-initramfs", "-u", "-k", "all"))
	case "dracut":
		cmd := chroot("dracut", "--regenerate-all", "--force")
		if generic {
			cmd = append(cmd, "--no-hostonly")
		}
		r.run(StepRun, "Rebuild the initramfs", cmd)
	case "mkinitcpio":
		cmd := chroot("mkinitcpio", "-P")
		if generic {
			// mkinitcpio hands the arguments after the separator on to the
			// build of every preset.
			cmd = append(cmd, "--", "-S", "autodetect")
		}
		r.run(StepRun, "Rebuild the initramfs", cmd)
	default:
		if generic {
			r.notes = append(r.notes, Note{Code: NoteInitramfsKept, Text: initramfsKeptText})
		}
		return
	}
	if generic {
		r.notes = append(r.notes, Note{Code: NoteOtherHardware, Text: otherHardwareText})
	}
}

// genericConf is where the restore tells initramfs-tools to take every
// driver, sorted after the system's own settings.
const genericConf = "/etc/initramfs-tools/conf.d/zz-bombvault-generic"

const otherHardwareText = "This disk now starts in a different computer from the one it was imaged on, so BombVault rebuilt its initramfs with every storage driver. That way the system finds its disks on the new hardware. " +
	"Drivers the system loads later stay as they were. After the first start, check the graphics driver if it was made for the old card (NVIDIA's own driver, for example), firmware for a new network or Wi-Fi chip, and network settings tied to the old network card's name."

const initramfsKeptText = "This disk now starts in a different computer from the one it was imaged on. BombVault can't rebuild the initramfs of this system, so it stays as it was and may lack the storage driver the new hardware needs. " +
	"If the system doesn't find its disks, start it from its own rescue entry and rebuild the initramfs with every storage driver."

const firmwareFallbackText = "The restore ran on another machine or from the rescue stick, so the computer this disk boots in has no firmware entry for it yet. " +
	"On first start the firmware boots it from the fallback path EFI/BOOT/BOOTX64.EFI, and systems that boot through shim add the entry then."

const newUUIDFallbackText = "A file system on this disk got a new UUID because the old disk was still attached. On systems like Arch, where grub itself sits in the fallback path, that grub still looks for the old UUID and stops at a grub prompt. " +
	"If that happens, pick the grubx64.efi the restore wrote into the system's own folder under EFI in the firmware's boot menu, and once the system is up, run grub-install with --removable."

const subvolumesLeftOutText = "These btrfs subvolumes on %s aren't in the image, so they didn't come back: %s. The image leaves out read-only snapshots, such as snapper's, since each would come back as a full copy. " +
	"It also leaves out a subvolume that holds the swap file in use, because btrfs can't snapshot it, and any subvolume the running system didn't show."

// rootOnZFS tells whether the root file system is a ZFS dataset. Its pool
// comes back with a new GUID, so its boot always needs repair.
func (r *restorer) rootOnZFS() bool {
	return slices.ContainsFunc(r.p.Files, func(f FileSet) bool { return f.Target == "/" && f.FSType == "zfs" })
}

// holdsRoot tells whether the set holds the root file system of the running
// system, the one whose boot facts the stack records.
func (r *restorer) holdsRoot() bool {
	return slices.ContainsFunc(r.p.Files, func(f FileSet) bool { return f.Target == "/" })
}

// poolCache is the file the restored pools write their configuration to
// when the system boots from ZFS and keeps a zpool.cache. Pool creation
// writes it at once, and boot repair copies it into the system.
func (r *restorer) poolCache() string {
	if !r.rootOnZFS() || r.s.System["linux.zpool-cache"] == "" {
		return ""
	}
	return r.o.Mount + ".zpool.cache"
}

// bootMount is where the boot partition d belongs in the restored system
// under root: where it was mounted, or else where the system's fstab puts it.
func (r *restorer) bootMount(d Device, root string) string {
	if len(d.Mounts) > 0 {
		return path.Join(r.o.Mount, d.Mounts[0].Target)
	}
	for _, e := range r.s.Fstab {
		if names(d, e.Spec) {
			return path.Join(root, e.Target)
		}
	}
	return ""
}

// names tells whether an fstab or crypttab spec points at d.
func names(d Device, spec string) bool {
	key, val, ok := strings.Cut(spec, "=")
	if !ok {
		return spec == d.Path
	}
	switch strings.ToUpper(key) {
	case "UUID":
		return d.UUID != "" && strings.EqualFold(val, d.UUID)
	case "PARTUUID":
		return d.PartUUID != "" && strings.EqualFold(val, d.PartUUID)
	case "LABEL":
		return d.Label != "" && val == d.Label
	case "PARTLABEL":
		return d.PartLabel != "" && val == d.PartLabel
	}
	return false
}

func (r *restorer) closeAll() {
	r.run(StepRun, "Write everything to the disks", []string{"sync"})
}

// randomUUID makes a version 4 UUID.
func randomUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
