package dbdump_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/dbdump"
)

func TestParseEngine(t *testing.T) {
	tests := []struct {
		in     string
		want   dbdump.Engine
		wantOK bool
	}{
		{"postgres", dbdump.EnginePostgres, true},
		{"mysql", dbdump.EngineMySQL, true},
		{"mariadb", dbdump.EngineMariaDB, true},
		{"mongodb", dbdump.EngineMongoDB, true},
		{"redis", dbdump.EngineRedis, true},
		{"valkey", dbdump.EngineValkey, true},
		{"Postgres", dbdump.EngineNone, false},
		{" mysql", dbdump.EngineNone, false},
		{"pg", dbdump.EngineNone, false},
		{"", dbdump.EngineNone, false},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got, ok := dbdump.ParseEngine(tc.in)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("ParseEngine(%q) = %q, %v, want %q, %v", tc.in, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestComplete(t *testing.T) {
	const pgEnd = "-- PostgreSQL database cluster dump complete\n"
	tests := []struct {
		name   string
		engine dbdump.Engine
		tail   string
		want   bool
	}{
		{"postgres", dbdump.EnginePostgres, "...\n--\n" + pgEnd + "--\n", true},
		{"postgres cut short", dbdump.EnginePostgres, "...\nCOPY public.assets", false},
		{"mysql", dbdump.EngineMySQL, "...\n-- Dump completed on 2026-01-02  3:04:05\n", true},
		{"mariadb", dbdump.EngineMariaDB, "...\n-- Dump completed\n", true},
		{"mongodb", dbdump.EngineMongoDB, "...\xff\xff\xff\xff", true},
		{"mongodb cut short", dbdump.EngineMongoDB, "\xff\xff\xff\xff...", false},
		{"redis", dbdump.EngineRedis, "...\xff12345678", true},
		{"valkey cut short", dbdump.EngineValkey, "...\xff1234567", false},
		{"no engine", dbdump.EngineNone, pgEnd, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.engine.Complete(tc.tail); got != tc.want {
				t.Errorf("Complete(%q) = %v, want %v", tc.tail, got, tc.want)
			}
		})
	}
}

func TestFileExt(t *testing.T) {
	for engine, want := range map[dbdump.Engine]string{
		dbdump.EnginePostgres: ".sql", dbdump.EngineMySQL: ".sql", dbdump.EngineMariaDB: ".sql",
		dbdump.EngineMongoDB: ".archive", dbdump.EngineRedis: ".rdb", dbdump.EngineValkey: ".rdb",
	} {
		if got := engine.FileExt(); got != want {
			t.Errorf("%q.FileExt() = %q, want %q", engine, got, want)
		}
	}
}

func TestDataMountMatchesAncestor(t *testing.T) {
	tests := []struct {
		name   string
		engine dbdump.Engine
		env    []string
		mounts []dbdump.Mount
		want   string
		wantOK bool
	}{
		{
			name:   "pgdata below the volume",
			engine: dbdump.EnginePostgres,
			env:    []string{"PGDATA=/var/lib/postgresql/data/pgdata"},
			mounts: []dbdump.Mount{{Source: "/mnt/user/appdata/immich-pg", Destination: "/var/lib/postgresql/data"}},
			want:   "/mnt/user/appdata/immich-pg/pgdata",
			wantOK: true,
		},
		{
			name:   "pgdata below a bind outside the image layout",
			engine: dbdump.EnginePostgres,
			env:    []string{"PGDATA=/data/pg"},
			mounts: []dbdump.Mount{{Source: "/mnt/user/databases", Destination: "/data"}},
			want:   "/mnt/user/databases/pg",
			wantOK: true,
		},
		{
			name:   "volume on the data directory itself",
			engine: dbdump.EnginePostgres,
			mounts: []dbdump.Mount{{Source: "/mnt/user/appdata/pg", Destination: "/var/lib/postgresql/data"}},
			want:   "/mnt/user/appdata/pg",
			wantOK: true,
		},
		{
			name:   "deepest of two candidates wins",
			engine: dbdump.EnginePostgres,
			mounts: []dbdump.Mount{
				{Source: "/mnt/user/appdata/pg-home", Destination: "/var/lib/postgresql"},
				{Source: "/mnt/user/appdata/pg-data", Destination: "/var/lib/postgresql/data/"},
			},
			want:   "/mnt/user/appdata/pg-data",
			wantOK: true,
		},
		{
			name:   "mysql data directory",
			engine: dbdump.EngineMariaDB,
			mounts: []dbdump.Mount{{Source: "/mnt/user/appdata/nextcloud-db", Destination: "/var/lib/mysql"}},
			want:   "/mnt/user/appdata/nextcloud-db",
			wantOK: true,
		},
		{
			name:   "linuxserver config directory",
			engine: dbdump.EngineMariaDB,
			mounts: []dbdump.Mount{{Source: "/mnt/user/appdata/mariadb", Destination: "/config"}},
			want:   "/mnt/user/appdata/mariadb",
			wantOK: true,
		},
		{
			name:   "mongodb data directory",
			engine: dbdump.EngineMongoDB,
			mounts: []dbdump.Mount{
				{Source: "/mnt/user/appdata/mongo/config", Destination: "/data/configdb"},
				{Source: "/mnt/user/appdata/mongo/db", Destination: "/data/db"},
			},
			want:   "/mnt/user/appdata/mongo/db",
			wantOK: true,
		},
		{
			name:   "redis data directory",
			engine: dbdump.EngineRedis,
			mounts: []dbdump.Mount{{Source: "/mnt/user/appdata/redis", Destination: "/data"}},
			want:   "/mnt/user/appdata/redis",
			wantOK: true,
		},
		{
			name:   "valkey data directory",
			engine: dbdump.EngineValkey,
			mounts: []dbdump.Mount{{Source: "/mnt/user/appdata/valkey", Destination: "/data"}},
			want:   "/mnt/user/appdata/valkey",
			wantOK: true,
		},
		{
			name:   "no mount holds the data",
			engine: dbdump.EnginePostgres,
			mounts: []dbdump.Mount{{Source: "/mnt/user/appdata/pg-backup", Destination: "/backup"}},
		},
		{
			name:   "no mounts at all",
			engine: dbdump.EngineMySQL,
		},
		{
			name:   "no engine",
			mounts: []dbdump.Mount{{Source: "/mnt/user/appdata/pg", Destination: "/var/lib/postgresql/data"}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := dbdump.DataMount(tc.engine, tc.env, tc.mounts)
			if got.Source != tc.want || ok != tc.wantOK {
				t.Errorf("DataMount() = %q, %v, want %q, %v", got.Source, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestDataMountNamesTheFolderInTheContainer(t *testing.T) {
	got, _ := dbdump.DataMount(dbdump.EnginePostgres, []string{"PGDATA=/var/lib/postgresql/18/docker"},
		[]dbdump.Mount{{Source: "/mnt/user/appdata/pg", Destination: "/var/lib/postgresql"}})
	if want := (dbdump.Mount{Source: "/mnt/user/appdata/pg/18/docker", Destination: "/var/lib/postgresql/18/docker"}); got != want {
		t.Errorf("DataMount() = %+v, want %+v", got, want)
	}
}
