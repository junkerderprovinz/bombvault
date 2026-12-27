package config_test

import (
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

func androidEnv(extra map[string]string) map[string]string {
	env := map[string]string{
		"APP_KEY":  strings.Repeat("a", 64),
		"PLATFORM": "android",
		"DATA_DIR": "/data/user/0/app/files",
	}
	for k, v := range extra {
		env[k] = v
	}
	return env
}

func TestAndroidRootsTheFoldersAtTheSharedStorage(t *testing.T) {
	c, err := config.Load(androidEnv(map[string]string{"PHONE_STORAGE": "/storage/emulated/10"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.HostMountRoot != "/storage/emulated/10" || c.AndroidStorage != "/storage/emulated/10" {
		t.Fatalf("mount root %q, storage %q", c.HostMountRoot, c.AndroidStorage)
	}
	if c.HostSourceRoot != "/storage/emulated/10" {
		t.Fatalf("source root %q, want the phone path the person sees", c.HostSourceRoot)
	}
	if c.SectionRoot != "BombVault/Backups" || c.RestoreRoot != "BombVault/Restored" {
		t.Fatalf("section root %q, restore root %q", c.SectionRoot, c.RestoreRoot)
	}
}

func TestAndroidStorageDefaultsToTheUsualRoot(t *testing.T) {
	c, err := config.Load(androidEnv(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.HostMountRoot != "/storage/emulated/0" {
		t.Fatalf("mount root %q", c.HostMountRoot)
	}
}

func TestAndroidRootAndToolPathsComeFromTheEnvironment(t *testing.T) {
	c, err := config.Load(androidEnv(map[string]string{
		"PHONE_ROOT": "1", "PHONE_APK": "/data/app/bv/base.apk", "ANDROID_PACKAGE": "org.example.vault", "RESTIC_BINARY": "/lib/libbvrestic.so", "RCLONE_BINARY": "/lib/libbvrclone.so",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !c.AndroidRoot || c.AndroidAPK != "/data/app/bv/base.apk" || c.AndroidPackage != "org.example.vault" || c.ResticBinary != "/lib/libbvrestic.so" || c.RcloneBinary != "/lib/libbvrclone.so" {
		t.Fatalf("%+v", c)
	}
	c, err = config.Load(androidEnv(nil))
	if err != nil || c.AndroidRoot {
		t.Fatalf("without PHONE_ROOT the engine has no root: %+v %v", c.AndroidRoot, err)
	}
}

func TestTheRecordsOfThePhoneAreReachedThroughAnAbstractSocket(t *testing.T) {
	for name, want := range map[string]string{"org.example.vault.records": "@org.example.vault.records", " ": "", "": ""} {
		c, err := config.Load(androidEnv(map[string]string{"PHONE_RECORDS": name}))
		if err != nil || c.AndroidRecords != want {
			t.Errorf("PHONE_RECORDS=%q gives %q, %v; want %q", name, c.AndroidRecords, err, want)
		}
	}
}

func TestHTTPOnlyTakesOneAsWellAsTrue(t *testing.T) {
	for v, want := range map[string]bool{"1": true, "true": true, "TRUE": true, "0": false, "": false, "no": false} {
		c, err := config.Load(androidEnv(map[string]string{"HTTP_ONLY": v}))
		if err != nil || c.HTTPOnly != want {
			t.Errorf("HTTP_ONLY=%q gives %v, %v; want %v", v, c.HTTPOnly, err, want)
		}
	}
}

func TestOtherPlatformsKeepTheirMountRoot(t *testing.T) {
	c, err := config.Load(map[string]string{"APP_KEY": strings.Repeat("a", 64), "PHONE_STORAGE": "/x"})
	if err != nil {
		t.Fatal(err)
	}
	if c.HostMountRoot != "/host/user" || c.SectionRoot != "" {
		t.Fatalf("mount root %q, section root %q", c.HostMountRoot, c.SectionRoot)
	}
}
