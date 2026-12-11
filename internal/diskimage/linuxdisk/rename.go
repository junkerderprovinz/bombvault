package linuxdisk

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Rename is a volume group or pool that comes back under a new name,
// because one of the same name is attached already.
type Rename struct {
	Kind string `json:"kind"`
	From string `json:"from"`
	To   string `json:"to"`
}

// Kinds of Rename.
const (
	RenameGroup = "group"
	RenamePool  = "pool"
)

const (
	groupRenamedText = "This computer already uses a volume group named %s, so the restored one is called %s. BombVault set up the restored system to use the new name."
	poolRenamedText  = "This computer already has a ZFS pool named %s imported, so the restored one is called %s. BombVault set up the restored system to use the new name."
)

// newGroup is how a volume group comes back when it can't keep its name or
// the IDs of its physical volumes.
type newGroup struct {
	name string
	pvs  map[string]string
}

// freeName is base with a suffix that none of taken has.
func freeName(base string, taken ...[]string) string {
	for i := 1; ; i++ {
		name := base + "_restored"
		if i > 1 {
			name += strconv.Itoa(i)
		}
		if !slices.ContainsFunc(taken, func(names []string) bool { return slices.Contains(names, name) }) {
			return name
		}
	}
}

// lvmID turns a UUID into the form LVM writes its IDs in.
func lvmID(uuid string) string {
	h := strings.ReplaceAll(uuid, "-", "")
	h += strings.Repeat("0", max(0, 32-len(h)))
	return strings.Join([]string{h[0:6], h[6:10], h[10:14], h[14:18], h[18:22], h[22:26], h[26:32]}, "-")
}

// renameGroup gives g new IDs, and a new name when named, in a copy of its
// metadata, since another attached disk holds a group of its name or one
// of its physical volumes.
func (r *restorer) renameGroup(g VolumeGroup, named bool) error {
	rec, ok := r.o.Records["lvm/"+g.Name+".vg"]
	if !ok {
		return fmt.Errorf("the image holds no metadata of volume group %s", g.Name)
	}
	meta := string(rec)
	if g.UUID != "" {
		meta = strings.ReplaceAll(meta, g.UUID, lvmID(r.o.NewUUID()))
	}
	ng := newGroup{name: g.Name, pvs: map[string]string{}}
	for _, pv := range g.PVs {
		id := lvmID(r.o.NewUUID())
		ng.pvs[pv.UUID] = id
		meta = strings.ReplaceAll(meta, pv.UUID, id)
	}
	if named {
		var own []string
		for _, o := range r.s.Groups {
			own = append(own, o.Name)
		}
		ng.name = freeName(g.Name, r.o.Taken.Groups, own)
		meta = regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(g.Name)+` \{`).ReplaceAllLiteralString(meta, ng.name+" {")
		r.renamed = append(r.renamed, Rename{Kind: RenameGroup, From: g.Name, To: ng.name})
		r.notes = append(r.notes, Note{
			Code: NoteGroupRenamed, Text: fmt.Sprintf(groupRenamedText, g.Name, ng.name),
			Args: map[string]string{"from": g.Name, "to": ng.name},
		})
	}
	r.groups[g.Name] = ng
	r.records["lvm/"+ng.name+".vg"] = []byte(meta)
	return nil
}

// renamePool has p come back under a name no imported pool has.
func (r *restorer) renamePool(p Pool) {
	var own []string
	for _, o := range r.s.Pools {
		own = append(own, o.Name)
	}
	to := freeName(p.Name, r.o.Taken.Pools, own)
	r.pools[p.Name] = to
	r.renamed = append(r.renamed, Rename{Kind: RenamePool, From: p.Name, To: to})
	r.notes = append(r.notes, Note{
		Code: NotePoolRenamed, Text: fmt.Sprintf(poolRenamedText, p.Name, to),
		Args: map[string]string{"from": p.Name, "to": to},
	})
}

// groupName is the name volume group name comes back under.
func (r *restorer) groupName(name string) string {
	if g, ok := r.groups[name]; ok {
		return g.name
	}
	return name
}

// dataset is the name dataset name comes back under.
func (r *restorer) dataset(name string) string {
	pool, rest, _ := strings.Cut(name, "/")
	to, ok := r.pools[pool]
	if !ok {
		return name
	}
	if rest == "" {
		return to
	}
	return to + "/" + rest
}

// hasRecord tells whether the plan or the image holds the record name.
func (r *restorer) hasRecord(name string) bool {
	_, own := r.records[name]
	_, kept := r.o.Records[name]
	return own || kept
}

// dmName is how device mapper writes a group or volume name: every dash
// doubled.
func dmName(s string) string { return strings.ReplaceAll(s, "-", "--") }

// renameRules are the rewrites that point a system's files at the new name
// of rn.
func renameRules(rn Rename) [][2]string {
	from := regexp.QuoteMeta(rn.From)
	if rn.Kind == RenameGroup {
		return [][2]string{
			{`/dev/` + from + `/`, `/dev/` + rn.To + `/`},
			{`/dev/mapper/` + regexp.QuoteMeta(dmName(rn.From)) + `-([^-])`, `/dev/mapper/` + dmName(rn.To) + `-${1}`},
			{`rd\.lvm\.lv=` + from + `/`, `rd.lvm.lv=` + rn.To + `/`},
			{`(?m)(rd\.lvm\.vg=)` + from + `([\s,"']|$)`, `${1}` + rn.To + `${2}`},
		}
	}
	return [][2]string{{`(?m)(^|[\s=:,"'])` + from + `(/|[\s,"']|$)`, `${1}` + rn.To + `${2}`}}
}

// applyRename points the files under root that name disks at the new name
// of rn.
func applyRename(root string, rn Rename) error {
	var res []*regexp.Regexp
	var tos []string
	for _, rule := range renameRules(rn) {
		res = append(res, regexp.MustCompile(rule[0]))
		tos = append(tos, rule[1])
	}
	err := eachFixupFile(root, func(p string) error {
		return rewriteFile(p, func(b []byte) []byte {
			for i, re := range res {
				// A match takes the separator after the name with it, so a
				// second pass finds a name that directly follows another.
				b = re.ReplaceAll(re.ReplaceAll(b, []byte(tos[i])), []byte(tos[i]))
			}
			return b
		})
	})
	if err != nil || rn.Kind != RenamePool {
		return err
	}
	cache := filepath.Join(root, "etc", "zfs", "zfs-list.cache")
	if err := os.Rename(filepath.Join(cache, rn.From), filepath.Join(cache, rn.To)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
