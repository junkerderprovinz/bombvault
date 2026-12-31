//go:build !windows

package dbdump_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/dbdump"
)

// redisCLI writes a client stub that answers a ping the way a server with the
// given password does and records the login of every other call. An empty
// password is a server without one.
func (c *shellCase) redisCLI(name, password, body string) {
	c.t.Helper()
	calls := filepath.Join(c.records, name+".calls")
	c.write(name, "#!/bin/sh\n"+
		"want='"+password+"'\n"+
		"echo \"auth=${REDISCLI_AUTH:-} args=$*\" >> "+calls+"\n"+
		"if [ \"${REDISCLI_AUTH:-}\" != \"$want\" ]; then\n"+
		"  if [ -z \"${REDISCLI_AUTH:-}\" ]; then echo 'NOAUTH Authentication required.'; else echo 'AUTH failed: WRONGPASS invalid username-password pair'; fi\n"+
		"  exit 1\n"+
		"fi\n"+
		"case \"$*\" in *ping) echo PONG; exit 0 ;; esac\n"+
		body+"\n")
}

func (c *shellCase) lastCall(name string) string {
	c.t.Helper()
	data, err := os.ReadFile(filepath.Join(c.records, name+".calls")) //nolint:gosec // G304: the path is this test's own temp directory
	if err != nil {
		c.t.Fatalf("stub %s was never called: %v", name, err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	return lines[len(lines)-1]
}

func TestRedisScriptFindsThePassword(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  func(c *shellCase) []string
	}{
		{"in the server's arguments", func(*shellCase) []string { return []string{"BV_SERVER_PASSWORD=s3 cr$t"} }},
		{"in a file the arguments name", func(c *shellCase) []string {
			return []string{"BV_SERVER_PASSWORD_FILE=" + c.secretFile("pw", "s3 cr$t\n")}
		}},
		{"in the config file", func(c *shellCase) []string {
			return []string{"BV_SERVER_CONFIG=" + c.secretFile("redis.conf", "# requirepass no\nport 6379\nrequirepass \"s3 cr$t\"\n")}
		}},
		{"in a variable", func(*shellCase) []string { return []string{"REDIS_PASSWORD=s3 cr$t"} }},
		{"behind an outdated variable", func(*shellCase) []string {
			return []string{"REDIS_PASSWORD=old", "REDISCLI_AUTH=s3 cr$t"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newShellCase(t)
			c.redisCLI("redis-cli", "s3 cr$t", "echo dump")

			res := c.dump(dbdump.EngineRedis, tc.env(c))
			if res.exit != 0 || strings.TrimSpace(res.stdout) != "dump" {
				t.Fatalf("exit %d, stdout %q, stderr %q", res.exit, res.stdout, res.stderr)
			}
			if got, want := c.lastCall("redis-cli"), "auth=s3 cr$t args=-h 127.0.0.1 -p 6379 --rdb -"; got != want {
				t.Errorf("last call = %q, want %q", got, want)
			}
			if scopeOf(res.stderr) != "all" {
				t.Errorf("scope = %q, want all", scopeOf(res.stderr))
			}
		})
	}
}

func TestRedisScriptSendsNoPasswordWhereNoneIsWanted(t *testing.T) {
	c := newShellCase(t)
	c.redisCLI("valkey-cli", "", "echo dump")
	c.stub("redis-cli", "exit 1")

	res := c.dump(dbdump.EngineValkey, []string{"VALKEY_PASSWORD=unused", "BV_SERVER_PORT=6380"})
	if res.exit != 0 {
		t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
	}
	if got, want := c.lastCall("valkey-cli"), "auth= args=-h 127.0.0.1 -p 6380 --rdb -"; got != want {
		t.Errorf("last call = %q, want %q", got, want)
	}
}

func TestRedisScriptUsesTheSocketOfAServerWithoutAPort(t *testing.T) {
	c := newShellCase(t)
	c.redisCLI("redis-cli", "", "exit 0")
	conf := c.secretFile("redis.conf", "port 0\nunixsocket /run/redis.sock\n")

	c.dump(dbdump.EngineRedis, []string{"BV_SERVER_CONFIG=" + conf})
	if got, want := c.lastCall("redis-cli"), "auth= args=-s /run/redis.sock --rdb -"; got != want {
		t.Errorf("last call = %q, want %q", got, want)
	}
}

func TestRedisScriptSaysWhichLoginIsMissing(t *testing.T) {
	c := newShellCase(t)
	c.redisCLI("redis-cli", "secret", "exit 0")
	if res := c.dump(dbdump.EngineRedis, nil); res.exit != dbdump.ExitNoCredentials {
		t.Errorf("exit %d without a password, want %d", res.exit, dbdump.ExitNoCredentials)
	}
	if res := c.dump(dbdump.EngineRedis, []string{"REDIS_PASSWORD=wrong"}); !strings.Contains(res.stdout+res.stderr, "WRONGPASS") {
		t.Errorf("stdout %q, stderr %q, want the server's own refusal", res.stdout, res.stderr)
	}

	bare := newShellCase(t)
	bare.onlyStubs = true
	if res := bare.dump(dbdump.EngineRedis, nil); res.exit != dbdump.ExitNoClient {
		t.Errorf("exit %d without a client, want %d", res.exit, dbdump.ExitNoClient)
	}
}

func TestRedisProbeReportsVersionKeysAndFiles(t *testing.T) {
	c := newShellCase(t)
	c.redisCLI("valkey-cli", "", `case "$*" in
  *"info server") echo '# Server'; echo 'redis_version:7.2.4'; echo 'valkey_version:8.0.1' ;;
  *"info keyspace") echo '# Keyspace'; echo 'db0:keys=5,expires=1,avg_ttl=0'; echo 'db3:keys=2,expires=0,avg_ttl=0' ;;
  *"info persistence") echo 'aof_enabled:1'; echo 'rdb_last_load_keys_expired:4' ;;
  *"config get dir") echo dir; echo /data ;;
  *"config get dbfilename") echo dbfilename; echo dump.rdb ;;
  *"config get appendfilename") echo appendfilename; echo appendonly.aof ;;
esac`)
	argv, err := dbdump.ProbeArgv(dbdump.EngineValkey)
	if err != nil {
		t.Fatalf("ProbeArgv: %v", err)
	}
	p := dbdump.ParseProbe(c.run(argv, nil, "").stdout)
	if p.Version != "8.0.1" || !slices.Equal(p.Databases, []string{"db0", "db3"}) || p.Items == nil || *p.Items != 7 {
		t.Errorf("probe = %+v, want version 8.0.1, db0, db3 and 7 keys", p)
	}
	for key, want := range map[string]string{"aof": "1", "expired": "4", "dir": "/data", "dbfilename": "dump.rdb", "appendfilename": "appendonly.aof"} {
		if p.Settings[key] != want {
			t.Errorf("setting %s = %q, want %q", key, p.Settings[key], want)
		}
	}
}

func TestRedisReadyCheckTellsLoadingFromDown(t *testing.T) {
	argv, err := dbdump.ReadyArgv(dbdump.EngineRedis)
	if err != nil {
		t.Fatalf("ReadyArgv: %v", err)
	}
	for answer, want := range map[string]int{
		"PONG": 0,
		"LOADING Redis is loading the dataset in memory":                   dbdump.ExitLoading,
		"Could not connect to Redis at 127.0.0.1:6379: Connection refused": 1,
	} {
		c := newShellCase(t)
		c.write("redis-cli", "#!/bin/sh\necho '"+answer+"'\n")
		if res := c.run(argv, nil, ""); res.exit != want {
			t.Errorf("exit %d for %q, want %d", res.exit, answer, want)
		}
	}
}

// stdinStub is stub with everything the tool read from stdin kept as well.
func (c *shellCase) stdinStub(name, body string) {
	c.t.Helper()
	c.stub(name, "cat > "+filepath.Join(c.records, name+".stdin")+"\n"+body)
}

func TestMongoDBScriptHandsThePasswordOverOnStdin(t *testing.T) {
	const password = `a\n"$b' c`
	c := newShellCase(t)
	c.stdinStub("mongodump", "exit 0")

	res := c.dump(dbdump.EngineMongoDB, []string{
		"MONGO_INITDB_ROOT_USERNAME=root",
		"MONGO_INITDB_ROOT_PASSWORD_FILE=" + c.secretFile("pw", password+"\n"),
		"BV_SERVER_PORT=27018",
	})
	if res.exit != 0 {
		t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
	}
	want := []string{"--host", "127.0.0.1", "--port", "27018", "--numParallelCollections", "1", "--archive",
		"--username", "root", "--authenticationDatabase", "admin"}
	if got := c.call("mongodump"); !slices.Equal(got.args, want) {
		t.Errorf("argv = %q, want %q", got.args, want)
	}
	if got := c.stdinOf("mongodump"); got != password+"\n" {
		t.Errorf("stdin = %q, want the password on a line of its own", got)
	}
}

func TestMongoDBScriptWithoutAccountOrTool(t *testing.T) {
	c := newShellCase(t)
	c.stdinStub("mongodump", "exit 0")
	if res := c.dump(dbdump.EngineMongoDB, nil); res.exit != 0 {
		t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
	}
	if got := c.call("mongodump"); got.hasArg("--username") {
		t.Errorf("argv = %q, want no login", got.args)
	}
	if res := newShellCase(t).dump(dbdump.EngineMongoDB, nil); res.exit != dbdump.ExitNoClient {
		t.Errorf("exit %d without mongodump, want %d", res.exit, dbdump.ExitNoClient)
	}
}

func TestMongoDBImportPutsThePasswordBeforeTheArchive(t *testing.T) {
	argv, err := dbdump.ImportArgv(dbdump.EngineMongoDB)
	if err != nil {
		t.Fatalf("ImportArgv: %v", err)
	}
	c := newShellCase(t)
	c.stdinStub("mongorestore", "exit 3")

	res := c.run(argv, []string{"MONGO_INITDB_ROOT_USERNAME=root", "MONGO_INITDB_ROOT_PASSWORD=pw"}, "archive")
	if res.exit != 3 {
		t.Errorf("exit %d, want the tool's own 3", res.exit)
	}
	if got := c.stdinOf("mongorestore"); got != "pw\narchive" {
		t.Errorf("stdin = %q, want the password line and the archive", got)
	}
	c.run(argv, nil, "archive")
	if got := c.stdinOf("mongorestore"); got != "archive" {
		t.Errorf("stdin = %q, want the bare archive", got)
	}
}

func TestMongoDBProbeReadsTheAnswerBehindThePrompt(t *testing.T) {
	c := newShellCase(t)
	c.write("mongod", "#!/bin/sh\necho 'db version v8.0.4'\necho 'Build Info: {}'\n")
	c.stdinStub("mongosh", `echo 'admin> bombvault-dbdump-set members 1'
echo 'admin> bombvault-dbdump-set host mongo:27017'
echo 'bombvault-dbdump-db rocketchat'
echo 'bombvault-dbdump-items 42'
echo 'admin> '`)
	argv, err := dbdump.ProbeArgv(dbdump.EngineMongoDB)
	if err != nil {
		t.Fatalf("ProbeArgv: %v", err)
	}
	res := c.run(argv, []string{"MONGO_INITDB_ROOT_USERNAME=root", `MONGO_INITDB_ROOT_PASSWORD=a\"b`}, "")
	p := dbdump.ParseProbe(res.stdout)
	if p.Version != "8.0.4" || !slices.Equal(p.Databases, []string{"rocketchat"}) || p.Items == nil || *p.Items != 42 {
		t.Errorf("probe = %+v, want version 8.0.4, rocketchat and 42 collections", p)
	}
	if p.Settings["members"] != "1" || p.Settings["host"] != "mongo:27017" {
		t.Errorf("settings = %v, want one member mongo:27017", p.Settings)
	}
	script := c.stdinOf("mongosh")
	if !strings.Contains(script, `word = "a\\\"b"`) {
		t.Errorf("script = %q, want the password escaped for JavaScript", script)
	}
	if strings.Contains(script, "bombvault-dbdump-") {
		t.Error("the script holds the answer's prefix, so an echo of it would count as an answer")
	}
}

func TestMongoDBReadyCheckWaitsForThePrimary(t *testing.T) {
	argv, err := dbdump.ReadyArgv(dbdump.EngineMongoDB)
	if err != nil {
		t.Fatalf("ReadyArgv: %v", err)
	}
	for answer, want := range map[string]int{"admin> bombvault-dbdump-ready": 0, "admin> ": 1} {
		c := newShellCase(t)
		c.stdinStub("mongosh", "echo '"+answer+"'")
		if res := c.run(argv, []string{"BV_REPLICA_HOST=mongo:27017"}, ""); res.exit != want {
			t.Errorf("exit %d for %q, want %d", res.exit, answer, want)
		}
		if script := c.stdinOf("mongosh"); !strings.Contains(script, `member = "mongo:27017"`) {
			t.Errorf("script = %q, want the member the set had", script)
		}
	}
}
