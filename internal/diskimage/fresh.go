package diskimage

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
)

// IDChange is what FreshIDs wrote in place of the IDs of the disk in the
// image: the GPT disk GUID or the MBR signature, and the GPT partition
// GUIDs from old to new. Boot repair rewrites the references to them.
type IDChange struct {
	Scheme     string            `json:"scheme"`
	OldDisk    string            `json:"oldDisk"`
	NewDisk    string            `json:"newDisk"`
	Partitions map[string]string `json:"partitions,omitempty"`
}

// FreshIDs gives the disk the plan writes new IDs, so the copy can sit next
// to the disk it was imaged from without Windows changing them on its own.
func (p *Plan) FreshIDs() (IDChange, error) {
	switch p.Scheme {
	case SchemeGPT:
		return p.freshGPT()
	case SchemeMBR:
		return p.freshMBR()
	}
	return IDChange{}, errors.New("a disk without a partition table has no IDs to change")
}

func (p *Plan) freshGPT() (IDChange, error) {
	t, err := parseGPT(p.head, p.sector())
	if err != nil {
		return IDChange{}, err
	}
	c := IDChange{Scheme: SchemeGPT, OldDisk: t.diskGUID(), Partitions: map[string]string{}}
	copy(t.header[56:72], newGUID())
	c.NewDisk = t.diskGUID()
	for i := range t.numEntries() {
		if !t.used(i) {
			continue
		}
		e := t.entry(i)
		old := guidString(e[16:32])
		copy(e[16:32], newGUID())
		c.Partitions[old] = guidString(e[16:32])
	}
	for i := range p.Partitions {
		if g, ok := c.Partitions[p.Partitions[i].GUID]; ok {
			p.Partitions[i].GUID = g
		}
	}
	p.head, p.tail = t.render(p.head, p.Target.Size)
	return c, nil
}

func (p *Plan) freshMBR() (IDChange, error) {
	old := binary.LittleEndian.Uint32(p.head[440:])
	sig := old
	for sig == old || sig == 0 {
		sig = binary.LittleEndian.Uint32(newGUID())
	}
	binary.LittleEndian.PutUint32(p.head[440:], sig)
	return IDChange{Scheme: SchemeMBR, OldDisk: fmt.Sprintf("%08X", old), NewDisk: fmt.Sprintf("%08X", sig)}, nil
}

func (p *Plan) sector() int {
	if s := p.man.Identity.Sector; s > 0 {
		return s
	}
	return 512
}

// newGUID returns a random version 4 GUID in the byte order GPT stores.
func newGUID() []byte {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[7] = b[7]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return b
}
