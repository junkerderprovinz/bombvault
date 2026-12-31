package api

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/dbdump"
)

// loadFile is the file a key-value server reads its data from when it starts,
// by its folder below the data folder and its name.
type loadFile struct{ dir, name string }

// loadFileOf picks that file from what the running server reported. With
// append-only on, the server reads the append-only file and ignores the
// snapshot beside it, and it takes a snapshot under that name as well. Without
// it the append-only file is never read. ok is false when that file would lie
// outside the data folder.
func loadFileOf(e dbdump.Engine, settings map[string]string) (f loadFile, ok bool) {
	root := e.DataDirs(nil)[0]
	dir := root
	if settings["dir"] != "" {
		dir = path.Clean(settings["dir"])
	}
	rel, inside := strings.CutPrefix(dir+"/", root+"/")
	if !inside {
		return loadFile{}, false
	}
	key, name := "dbfilename", "dump.rdb"
	if settings["aof"] == "1" {
		key, name = "appendfilename", "appendonly.aof"
	}
	if settings[key] != "" {
		name = settings[key]
	}
	// The name comes from inside the container, and the file is written on the
	// host.
	if name != filepath.Base(name) || name == "." || name == ".." {
		return loadFile{}, false
	}
	return loadFile{dir: strings.TrimSuffix(rel, "/"), name: name}, true
}

// maxServerConfig is how big a config file beside the data may be to come
// along into the fresh data folder.
const maxServerConfig = 1 << 20

// copyServerConfig brings the config and account files people keep in the data
// folder into the fresh one, without which the server does not start or lets
// everybody in.
func copyServerConfig(from, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxServerConfig || (ext != ".conf" && ext != ".acl") {
			continue
		}
		if err := cloneTree(filepath.Join(from, e.Name()), filepath.Join(to, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// writeLoadFile writes a dump as the file the server in dir starts from, with
// the owner of dir and a mode the server can read whoever it runs as.
func (s *Service) writeLoadFile(dir string, f loadFile, write func(io.Writer) error) (err error) {
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	folder := filepath.Join(dir, filepath.FromSlash(f.dir))
	if f.dir != "" {
		if err := recreateDataDir(folder, info, s.dbDumpChownFn()); err != nil {
			return fmt.Errorf("create the data folder: %w", err)
		}
	}
	out, err := os.OpenFile(filepath.Join(folder, f.name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // G304: a name the server reported, inside its own data folder
	if err != nil {
		return err
	}
	defer func() {
		if cErr := out.Close(); err == nil {
			err = cErr
		}
	}()
	if err := write(out); err != nil {
		return fmt.Errorf("write the dump: %w", err)
	}
	if err := out.Chmod(0o644); err != nil {
		return err
	}
	if uid, gid, ok := dirOwner(info); ok {
		return s.dbDumpChownFn()(out, uid, gid)
	}
	return nil
}
