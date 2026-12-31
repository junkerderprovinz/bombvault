package dbdump_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/dbdump"
)

const rdbFile = "REDIS0011\xfe\x00\x00\x03key\x05value\xff\x01\x02\x03\x04\x05\x06\x07\x08"

func streamOf(t *testing.T, engine dbdump.Engine, chunk int, out string) (dbdump.Result, string) {
	t.Helper()
	ex := &fakeExecer{run: func(_ context.Context, stdout, _ io.Writer) (int, error) {
		for len(out) > 0 {
			n := min(chunk, len(out))
			if _, err := io.WriteString(stdout, out[:n]); err != nil {
				return 1, err
			}
			out = out[n:]
		}
		return 0, nil
	}}
	var stdout, stderr bytes.Buffer
	res := dbdump.Stream(context.Background(), ex,
		dbdump.StreamOptions{Container: "db", Engine: engine, Max: time.Hour}, &stdout, &stderr)
	return res, stdout.String()
}

// A server that streams the file without writing it to disk first ends it with
// 40 hex characters of its own, which redis-cli copies to stdout. A server that
// reads them at start-up refuses the file.
func TestStreamCutsTheTransferMarkOffAnRDBFile(t *testing.T) {
	mark := strings.Repeat("0123456789abcdef", 3)[:40]
	for _, engine := range []dbdump.Engine{dbdump.EngineRedis, dbdump.EngineValkey} {
		for _, chunk := range []int{1, 7, 1 << 10} {
			for name, out := range map[string]string{"plain": rdbFile, "with a mark": rdbFile + mark} {
				res, got := streamOf(t, engine, chunk, out)
				if !res.OK {
					t.Errorf("%s, %s in chunks of %d: result = %+v, want ok", engine, name, chunk, res)
				}
				if got != rdbFile {
					t.Errorf("%s, %s in chunks of %d: stdout = %q, want the bare file", engine, name, chunk, got)
				}
				if res.Bytes != int64(len(rdbFile)) {
					t.Errorf("%s, %s in chunks of %d: bytes = %d, want %d", engine, name, chunk, res.Bytes, len(rdbFile))
				}
			}
		}
	}
}

func TestStreamRefusesAnRDBFileWithoutItsEnd(t *testing.T) {
	res, got := streamOf(t, dbdump.EngineRedis, 5, rdbFile[:len(rdbFile)-9])
	if res.Reason != dbdump.ReasonIncomplete {
		t.Errorf("reason = %q, want %q", res.Reason, dbdump.ReasonIncomplete)
	}
	if got != rdbFile[:len(rdbFile)-9] {
		t.Errorf("stdout = %q, want everything the server sent", got)
	}
}

func TestStreamKnowsTheEndOfAMongoDBArchive(t *testing.T) {
	const archive = "\x6d\xe2\x99\x81header\xff\xff\xff\xffblock\xff\xff\xff\xff"
	if res, _ := streamOf(t, dbdump.EngineMongoDB, 6, archive); !res.OK {
		t.Errorf("result = %+v, want ok", res)
	}
	if res, _ := streamOf(t, dbdump.EngineMongoDB, 6, archive[:len(archive)-3]); res.Reason != dbdump.ReasonIncomplete {
		t.Errorf("reason = %q, want %q", res.Reason, dbdump.ReasonIncomplete)
	}
}
