package dbdump_test

import (
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/dbdump"
)

func TestServerEnvReadsTheServersOwnArguments(t *testing.T) {
	tests := []struct {
		name    string
		engine  dbdump.Engine
		command []string
		env     []string
		want    []string
	}{
		{"nothing set", dbdump.EngineRedis, []string{"redis-server"}, nil, nil},
		{
			"password and port",
			dbdump.EngineRedis,
			[]string{"redis-server", "--requirepass", "s3 cr$t", "--port", "6380"},
			nil,
			[]string{"BV_SERVER_PASSWORD=s3 cr$t", "BV_SERVER_PORT=6380"},
		},
		{
			"config file and socket",
			dbdump.EngineValkey,
			[]string{"valkey-server", "/usr/local/etc/valkey.conf", "--unixsocket", "/run/valkey.sock"},
			nil,
			[]string{"BV_SERVER_SOCKET=/run/valkey.sock", "BV_SERVER_CONFIG=/usr/local/etc/valkey.conf"},
		},
		{
			"a shell line with a variable",
			dbdump.EngineRedis,
			[]string{"sh", "-c", `exec redis-server --save "" --requirepass "$REDIS_PW"`},
			[]string{"REDIS_PW=pa ss"},
			[]string{"BV_SERVER_PASSWORD=pa ss"},
		},
		{
			"a shell line with braces, a default and single quotes",
			dbdump.EngineRedis,
			[]string{"/bin/sh", "-c", `redis-server --requirepass ${REDIS_PW:-fallback} --port '6390'`},
			nil,
			[]string{"BV_SERVER_PASSWORD=fallback", "BV_SERVER_PORT=6390"},
		},
		{
			"a password read from a secret file",
			dbdump.EngineRedis,
			[]string{"sh", "-c", `redis-server --requirepass "$(cat /run/secrets/redis_pw)"`},
			nil,
			[]string{"BV_SERVER_PASSWORD_FILE=/run/secrets/redis_pw"},
		},
		{"an empty password", dbdump.EngineRedis, []string{"redis-server", "--requirepass", ""}, nil, nil},
		{"a flag without its value", dbdump.EngineRedis, []string{"redis-server", "--requirepass"}, nil, nil},
		{
			"mongod port",
			dbdump.EngineMongoDB,
			[]string{"mongod", "--replSet", "rs0", "--port=27018"},
			nil,
			[]string{"BV_SERVER_PORT=27018"},
		},
		{"an engine that needs none", dbdump.EnginePostgres, []string{"postgres", "--port", "5433"}, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := dbdump.ServerEnv(tc.engine, tc.command, tc.env); !slices.Equal(got, tc.want) {
				t.Errorf("ServerEnv = %q, want %q", got, tc.want)
			}
		})
	}
}
