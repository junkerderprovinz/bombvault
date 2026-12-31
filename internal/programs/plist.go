package programs

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"unicode/utf16"
)

// plistTexts are the texts directly in the dictionary of a property list,
// which Apple writes as XML or in a binary form of its own.
func plistTexts(raw []byte) map[string]string {
	if bytes.HasPrefix(raw, []byte("bplist00")) {
		return binaryTexts(raw)
	}
	var list struct {
		Dict struct {
			Values []struct {
				XMLName xml.Name
				Text    string `xml:",chardata"`
			} `xml:",any"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal(raw, &list); err != nil {
		return nil
	}
	texts := map[string]string{}
	key := ""
	for _, v := range list.Dict.Values {
		switch v.XMLName.Local {
		case "key":
			key = v.Text
		case "string":
			texts[key] = v.Text
		}
	}
	return texts
}

// binaryList is a property list in the binary form: the objects, a table with
// the place of each, and at the end the width of the numbers in both.
type binaryList struct {
	raw []byte
	// place is the width of a place in the table, and ref that of the number of
	// an object.
	place, ref uint64
	table      uint64
}

func binaryTexts(raw []byte) map[string]string {
	const tail = 32
	if len(raw) < tail {
		return nil
	}
	end := raw[len(raw)-tail:]
	b := binaryList{raw: raw, place: uint64(end[6]), ref: uint64(end[7]), table: binary.BigEndian.Uint64(end[24:])}
	kind, pairs, at := b.object(binary.BigEndian.Uint64(end[16:]))
	if kind != 0xd {
		return nil
	}
	texts := map[string]string{}
	for i := range pairs {
		key, isKey := b.text(b.number(at+i*b.ref, b.ref))
		value, isText := b.text(b.number(at+(pairs+i)*b.ref, b.ref))
		if isKey && isText {
			texts[key] = value
		}
	}
	return texts
}

// bytes are the n bytes at a place, or nil where the file does not reach.
func (b binaryList) bytes(at, n uint64) []byte {
	size := uint64(len(b.raw))
	if at > size || n > size-at {
		return nil
	}
	return b.raw[at : at+n]
}

// nowhere is a place no file reaches.
const nowhere = 1 << 63

func (b binaryList) number(at, width uint64) uint64 {
	raw := b.bytes(at, width)
	if len(raw) == 0 || width > 8 {
		return nowhere
	}
	var n uint64
	for _, digit := range raw {
		n = n<<8 | uint64(digit)
	}
	return n
}

// object says what kind an object is, how many parts it has and where they
// start.
func (b binaryList) object(index uint64) (kind byte, parts, at uint64) {
	size := uint64(len(b.raw))
	if index > size {
		return 0, 0, 0
	}
	at = b.number(b.table+index*b.place, b.place)
	head := b.bytes(at, 1)
	if head == nil {
		return 0, 0, 0
	}
	kind, parts = head[0]>>4, uint64(head[0]&0xf)
	at++
	// A number too large for the first byte stands behind it as an object.
	if parts == 0xf {
		long := b.bytes(at, 1)
		if long == nil {
			return 0, 0, 0
		}
		width := uint64(1) << (long[0] & 0xf)
		parts = b.number(at+1, width)
		at += 1 + width
	}
	if parts > size {
		return 0, 0, 0
	}
	return kind, parts, at
}

func (b binaryList) text(index uint64) (string, bool) {
	kind, length, at := b.object(index)
	switch kind {
	case 5:
		return string(b.bytes(at, length)), true
	case 6:
		raw := b.bytes(at, 2*length)
		units := make([]uint16, len(raw)/2)
		for i := range units {
			units[i] = binary.BigEndian.Uint16(raw[2*i:])
		}
		return string(utf16.Decode(units)), true
	}
	return "", false
}
