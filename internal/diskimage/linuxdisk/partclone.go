package linuxdisk

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// partcloneFS are the file systems a partclone program can map, by the name
// blkid gives them.
var partcloneFS = map[string]string{
	"ext2": "extfs", "ext3": "extfs", "ext4": "extfs",
	"xfs": "xfs", "btrfs": "btrfs", "vfat": "fat", "exfat": "exfat",
	"ntfs": "ntfs", "f2fs": "f2fs", "nilfs2": "nilfs2", "hfsplus": "hfsp",
}

// PartcloneCan tells whether partclone maps the used blocks of fstype.
func PartcloneCan(fstype string) bool {
	_, ok := partcloneFS[fstype]
	return ok
}

// PartcloneUsed runs partclone on the unmounted file system at dev and
// returns the ranges its domain map marks as used, relative to the start of
// dev. dir holds partclone.<fs>; empty looks it up on PATH.
func PartcloneUsed(ctx context.Context, dir, dev, fstype string) ([]Range, error) {
	name, ok := partcloneFS[fstype]
	if !ok {
		return nil, fmt.Errorf("partclone cannot map %s", fstype)
	}
	prog := "partclone." + name
	if dir != "" {
		prog = filepath.Join(dir, prog)
	}
	tmp, err := os.MkdirTemp("", "bombvault-domain-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp) //nolint:errcheck // a temporary folder
	out := filepath.Join(tmp, "domain")
	cmd := exec.CommandContext(ctx, prog, "-D", "-s", dev, "-O", out) //nolint:gosec // G204: a fixed program on a device the stack names
	log.Printf("imager: run %s -D -s %s", prog, dev)                  //nolint:gosec // G706: a device path from the stack
	start := time.Now()
	msg, err := cmd.CombinedOutput()
	log.Printf("imager: exit %d %s in %s", cmd.ProcessState.ExitCode(), prog, time.Since(start).Round(time.Millisecond)) //nolint:gosec // G706: a program path of the helper
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %s", prog, err, lastLine(msg))
	}
	f, err := os.Open(out) //nolint:gosec // G304: the file partclone just wrote
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read only
	return ParseDomain(f)
}

// ParseDomain reads a ddrescue domain map, as partclone -D writes it, and
// returns the ranges marked finished ('+'), sorted and joined.
func ParseDomain(r io.Reader) ([]Range, error) {
	sc := bufio.NewScanner(r)
	var out []Range
	status := false
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		// The first line that is not a comment is the copy's position.
		if !status {
			status = true
			continue
		}
		if len(f) < 3 {
			return nil, fmt.Errorf("domain map line %d: %q", n, line)
		}
		pos, err1 := strconv.ParseInt(f[0], 0, 64)
		size, err2 := strconv.ParseInt(f[1], 0, 64)
		if err1 != nil || err2 != nil || pos < 0 || size < 0 {
			return nil, fmt.Errorf("domain map line %d: %q", n, line)
		}
		if f[2] == "+" {
			out = append(out, Range{Off: pos, Len: size})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return merge(out), nil
}

func lastLine(b []byte) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
