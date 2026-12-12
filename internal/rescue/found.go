package rescue

import (
	"cmp"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

// FoundComputer is a computer whose images a search found, in the shape of
// the interface's FoundComputer.
type FoundComputer struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	OS     string      `json:"os"`
	Sets   []SetView   `json:"sets"`
	Images []ImageView `json:"images"`
	// Locked says the twelve words found the computer and its recovery code
	// still has to open its deposit, which Member keeps.
	Locked bool   `json:"locked,omitempty"`
	Member string `json:"member,omitempty"`
}

// SetView is a disk set as far as its images tell, in the shape of the
// interface's DiskSet.
type SetView struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Disks       []string  `json:"disks"`
	LinuxMode   string    `json:"linuxMode"`
	Schedule    string    `json:"schedule"`
	Keep        [5]int    `json:"keep"`
	Target      string    `json:"target"`
	NoTPM       bool      `json:"noTpm"`
	LastImage   int64     `json:"lastImage"`
	LastOK      bool      `json:"lastOk"`
	StoredBytes int64     `json:"storedBytes"`
	ImageCount  int       `json:"imageCount"`
	Drills      setDrills `json:"drills"`
}

type drillView struct {
	At int64 `json:"at"`
	OK bool  `json:"ok"`
}

type setDrills struct {
	Image drillView `json:"image"`
	Boot  drillView `json:"boot"`
}

// ImageView is one image, in the shape of the interface's DiskImage.
type ImageView struct {
	ID         string     `json:"id"`
	SetID      string     `json:"setId"`
	At         int64      `json:"at"`
	AddedBytes int64      `json:"addedBytes"`
	Disks      []DiskView `json:"disks"`
	System     string     `json:"system,omitempty"`
	// Together says the disks come back only all at once, as those of a
	// Linux system kept as files do.
	Together bool `json:"together,omitempty"`
}

func imageView(img Image) ImageView {
	v := ImageView{ID: img.ID, SetID: img.SetID, At: img.At.Unix(), AddedBytes: img.Added, Disks: []DiskView{}}
	for _, l := range img.Disks {
		v.Disks = append(v.Disks, layoutView(l))
		if v.System == "" {
			v.System = l.System["windows.name"]
		}
		v.Together = v.Together || len(img.Disks) > 1 && l.System["linux.mode"] == linuxdisk.ModeFiles
	}
	return v
}

// groupComputers sorts images into the computers that wrote them, by restic
// host, each with its sets newest image first. name names the computers whose
// images carry no name of their own.
func groupComputers(images []Image, name string) []FoundComputer {
	byHost := map[string]*FoundComputer{}
	var order []string
	for _, img := range images {
		c, ok := byHost[img.Host]
		if !ok {
			c = &FoundComputer{ID: img.Host, Name: cmp.Or(img.Computer, name, img.Host), Sets: []SetView{}, Images: []ImageView{}}
			byHost[img.Host] = c
			order = append(order, img.Host)
		}
		iv := imageView(img)
		c.Images = append(c.Images, iv)
		for _, d := range iv.Disks {
			if d.OS != "" && c.OS == "" {
				c.OS = d.OS
			}
		}
	}
	out := make([]FoundComputer, 0, len(order))
	for _, host := range order {
		c := byHost[host]
		slices.SortFunc(c.Images, func(a, b ImageView) int { return cmp.Compare(b.At, a.At) })
		c.Sets = setsOf(c.Images, images)
		c.OS = osName(c.OS)
		out = append(out, *c)
	}
	slices.SortFunc(out, func(a, b FoundComputer) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func osName(os string) string {
	switch os {
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	}
	return os
}

// setsOf builds the sets the images, newest first, belong to.
func setsOf(views []ImageView, images []Image) []SetView {
	names := map[string]string{}
	for _, img := range images {
		if img.SetName != "" {
			names[img.SetID] = img.SetName
		}
	}
	bySet := map[string]*SetView{}
	var order []string
	for _, iv := range views {
		set, ok := bySet[iv.SetID]
		if !ok {
			set = &SetView{ID: iv.SetID, Name: cmp.Or(names[iv.SetID], iv.SetID), Disks: []string{}, LinuxMode: "files", LastImage: iv.At, LastOK: true}
			for _, d := range iv.Disks {
				set.Disks = append(set.Disks, d.ID)
			}
			bySet[iv.SetID] = set
			order = append(order, iv.SetID)
		}
		set.ImageCount++
		set.StoredBytes += iv.AddedBytes
	}
	out := make([]SetView, 0, len(order))
	for _, id := range order {
		out = append(out, *bySet[id])
	}
	return out
}

// mergeComputers makes one computer of what the kit of one install opened:
// its repositories may hold images under more than one host when the install
// took over the key of another.
func mergeComputers(id, name string, found []FoundComputer) FoundComputer {
	m := FoundComputer{ID: id, Name: name, Sets: []SetView{}, Images: []ImageView{}}
	for _, c := range found {
		m.Name = cmp.Or(m.Name, c.Name)
		m.OS = cmp.Or(m.OS, c.OS)
		m.Sets = append(m.Sets, c.Sets...)
		m.Images = append(m.Images, c.Images...)
	}
	slices.SortFunc(m.Images, func(a, b ImageView) int { return cmp.Compare(b.At, a.At) })
	return m
}
