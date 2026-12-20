// Package remotes knows the storage products an off-site destination can be,
// how rclone describes the settings each one takes, and how to reach one
// before it is saved.
package remotes

import (
	"sort"
	"strings"
)

// Provider is a product somebody looks for, as opposed to the rclone backend
// that reaches it: Nextcloud, ownCloud and OpenCloud are three products and
// one webdav backend.
type Provider struct {
	// ID is stable and is what the interface sends back. Display names are
	// not translated, but some are spelled with characters an id should not
	// carry.
	ID      string `json:"id"`
	Name    string `json:"name"`
	Backend string `json:"backend"`
	Group   Group  `json:"group"`
	Route   Route  `json:"route"`

	// Preset is written into the remote without anybody being asked, such as
	// the vendor that makes WebDAV work properly against a self-hosted cloud.
	// For an S3 service it is rclone's own spelling of the provider; rclone
	// treats an unknown one as plain S3 without saying so.
	Preset map[string]string `json:"preset,omitempty"`

	// Unasked names options the form leaves out and a draft drops, because
	// they would replace how BombVault signs in: another key or an ssh
	// command in place of BombVault's own key.
	Unasked []string `json:"unasked,omitempty"`

	// Shares means the top of the remote lists the server's shares. Only the
	// server makes them, so a destination has to sit inside one.
	Shares bool `json:"shares,omitempty"`

	// Defaults are what the form fills in when the provider is picked, where
	// the product's own default differs from rclone's. Unlike a preset they
	// can be changed.
	Defaults map[string]string `json:"defaults,omitempty"`

	// Mark names the logo the interface draws. Empty draws a generic glyph,
	// which beats a mark of the wrong service.
	Mark string `json:"mark,omitempty"`

	// URLHint is the shape of the address where it is not the one people have
	// in their browser.
	URLHint string `json:"urlHint,omitempty"`

	Auth AuthStyle `json:"auth,omitempty"`

	// Lock says the service can keep old versions even from someone holding
	// the credentials: object lock, a bucket or container immutability policy,
	// or an append-only server.
	Lock bool `json:"lock,omitempty"`

	// SelfHosted marks a cloud that runs on somebody's own server, which is
	// as fast as that server rather than throttled like a consumer service.
	SelfHosted bool `json:"selfHosted,omitempty"`

	// StorageClasses are the S3 storage classes the service takes. A service
	// that answers a class it does not know with an error gets none: the
	// destination would save and then every upload would fail.
	StorageClasses []string `json:"storageClasses,omitempty"`
}

// Group is the section a provider is listed in.
type Group string

const (
	// GroupStorage is a hosted bucket store.
	GroupStorage Group = "storage"
	// GroupSelfS3 is an S3 server somebody runs on their own hardware.
	GroupSelfS3 Group = "selfs3"
	// GroupServer is a machine, a share or an address somebody types in.
	GroupServer Group = "server"
	// GroupCloud is a service for documents and photos, signed into by name.
	GroupCloud Group = "cloud"
)

// Route is how restic reaches a destination.
type Route string

const (
	// RouteS3 uses restic's own S3 backend, which is what lets a storage class
	// and object lock apply. The rclone remote of the same settings is used
	// only to look inside before saving.
	RouteS3 Route = "s3"
	// RouteRest is a rest-server, reached by restic directly.
	RouteRest Route = "rest"
	// RouteRclone goes through the rclone binary BombVault ships.
	RouteRclone Route = "rclone"
	// RoutePath is a folder under the host data mount.
	RoutePath Route = "path"
)

// AuthStyle is how a product wants to be signed into. The set is closed,
// because every value needs a sentence in every language.
type AuthStyle string

const (
	// AuthAppPassword is generated in the account's security settings and used
	// instead of the login password, which stops working once two-factor
	// sign-in is on.
	AuthAppPassword AuthStyle = "apppassword"
	// AuthToken is a browser sign-in, done with rclone authorize on a machine
	// that has a browser and pasted in as a token.
	AuthToken AuthStyle = "token"
	// AuthLoginToken is a personal login token made in the account's security
	// settings, which rclone trades for a sign-in once.
	AuthLoginToken AuthStyle = "logintoken"
	// AuthAPIKey is a key created in the service's own console.
	AuthAPIKey AuthStyle = "apikey"
	// AuthAccessKey is a key id and a secret, as S3 has them.
	AuthAccessKey AuthStyle = "accesskey"
	// AuthLogin is the ordinary user name and password.
	AuthLogin AuthStyle = "login"
	// AuthSSHKey is BombVault's own SSH key, put into the server's authorized
	// keys once.
	AuthSSHKey AuthStyle = "sshkey"
	// AuthTrustToken is the login password plus the session of a two-factor
	// sign-in that only rclone config can run, done on another machine and
	// pasted in as a trust token and cookies. iCloud Drive ends that session
	// after 30 days.
	AuthTrustToken AuthStyle = "trusttoken"
)

func s3(id, name, provider, mark string, lock bool) Provider {
	return Provider{ID: id, Name: name, Backend: "s3", Group: GroupStorage, Route: RouteS3,
		Preset: map[string]string{"provider": provider}, Mark: mark, Auth: AuthAccessKey, Lock: lock}
}

// awsClasses are the classes restic restores from, all of which AWS has.
var awsClasses = []string{"STANDARD", "STANDARD_IA", "ONEZONE_IA", "INTELLIGENT_TIERING", "GLACIER_IR"}

func withClasses(p Provider, classes ...string) Provider {
	p.StorageClasses = classes
	return p
}

func ownS3(id, name, provider, mark string, lock bool) Provider {
	p := s3(id, name, provider, mark, lock)
	p.Group = GroupSelfS3
	return p
}

func withDefaults(p Provider, defaults map[string]string) Provider {
	p.Defaults = defaults
	return p
}

func cloud(id, name, backend, mark string, auth AuthStyle) Provider {
	return Provider{ID: id, Name: name, Backend: backend, Group: GroupCloud, Route: RouteRclone, Mark: mark, Auth: auth}
}

func webdavCloud(id, name, vendor, mark, hint string) Provider {
	return Provider{ID: id, Name: name, Backend: "webdav", Group: GroupCloud, Route: RouteRclone,
		Preset: map[string]string{"vendor": vendor}, Mark: mark, URLHint: hint, Auth: AuthAppPassword, SelfHosted: true}
}

// sftpOwnKey are the sftp options that would sign in with something other
// than BombVault's key, or leave the host key unchecked: key_pem wins over
// key_file, and an ssh command does its own sign-in and host check.
var sftpOwnKey = []string{"key_pem", "key_file_pass", "pubkey", "pubkey_file", "key_use_agent", "ssh"}

// providers is kept by hand, since rclone's registry does not know what
// products exist or what they are called. It leaves out what cannot hold a
// restic repository: read-only and media-only backends, rclone's wrappers
// around other remotes, and backends that expire files on their own.
var providers = []Provider{
	s3("b2", "Backblaze B2", "Other", "IconBackblaze", true),
	s3("wasabi", "Wasabi", "Wasabi", "IconWasabi", true),
	s3("hetznerobj", "Hetzner Object Storage", "Hetzner", "IconHetzner", true),
	withClasses(s3("r2", "Cloudflare R2", "Cloudflare", "IconCloudflare", false), "STANDARD", "STANDARD_IA"),
	s3("idrivee2", "IDrive e2", "IDrive", "IconIdrive", true),
	withClasses(s3("scaleway", "Scaleway Object Storage", "Scaleway", "IconScaleway", true), "STANDARD", "ONEZONE_IA"),
	withClasses(s3("ovh", "OVHcloud Object Storage", "OVHcloud", "IconOvh", true), "STANDARD", "STANDARD_IA"),
	s3("ionosobj", "IONOS Object Storage", "IONOS", "IconIonos", true),
	s3("synologyc2", "Synology C2", "Synology", "synologyc2", true),
	s3("spaces", "DigitalOcean Spaces", "DigitalOcean", "IconDigitalOcean", false),
	s3("linode", "Linode Object Storage", "Linode", "IconLinode", false),
	s3("huaweiobs", "Huawei Cloud OBS", "HuaweiOBS", "IconHuaweiCloud", true),
	withClasses(s3("aws", "Amazon S3", "AWS", "aws", true), awsClasses...),
	s3("storj", "Storj", "Storj", "IconStorj", false),
	{ID: "azureblob", Name: "Azure Blob Storage", Backend: "azureblob", Group: GroupStorage, Route: RouteRclone,
		Mark: "IconAzure", Auth: AuthAccessKey, Lock: true},
	{ID: "gcs", Name: "Google Cloud Storage", Backend: "google cloud storage", Group: GroupStorage, Route: RouteRclone,
		Mark: "IconGoogleCloud", Lock: true},
	{ID: "oracle", Name: "Oracle Object Storage", Backend: "oracleobjectstorage", Group: GroupStorage, Route: RouteRclone,
		Mark: "IconOracleCloud"},
	{ID: "swift", Name: "OpenStack Swift", Backend: "swift", Group: GroupStorage, Route: RouteRclone, Mark: "IconOpenstack"},
	{ID: "netstorage", Name: "Akamai NetStorage", Backend: "netstorage", Group: GroupStorage, Route: RouteRclone,
		Mark: "IconAkamai", Auth: AuthAccessKey},
	{ID: "qingstor", Name: "QingStor", Backend: "qingstor", Group: GroupStorage, Route: RouteRclone,
		Mark: "qingstor", Auth: AuthAccessKey},
	{ID: "azurefiles", Name: "Azure Files", Backend: "azurefiles", Group: GroupStorage, Route: RouteRclone,
		Mark: "IconAzure", Auth: AuthAccessKey},
	{ID: "sia", Name: "Sia", Backend: "sia", Group: GroupStorage, Route: RouteRclone, Mark: "sia"},

	// Garage signs for the region set as s3_region in its garage.toml, which
	// its documentation sets to "garage", and refuses us-east-1.
	withDefaults(ownS3("garage", "Garage", "Other", "IconGarage", false), map[string]string{"region": "garage"}),
	ownS3("seaweedfs", "SeaweedFS", "SeaweedFS", "IconSeaweedfs", false),
	ownS3("rustfs", "RustFS", "Other", "rustfs", true),
	ownS3("silo", "Silo", "Minio", "silo", true),
	ownS3("ceph", "Ceph", "Ceph", "IconCeph", true),
	ownS3("juicefs", "JuiceFS", "Other", "juicefs", false),
	ownS3("versity", "Versity S3 Gateway", "Other", "versity", false),
	// Whoever picks plain S3 knows the server and what it takes.
	withClasses(ownS3("s3", "S3 compatible", "Other", "IconBuckets", true), awsClasses...),

	{ID: "rest", Name: "rest-server", Group: GroupServer, Route: RouteRest, Mark: "IconShield", Auth: AuthLogin, Lock: true,
		URLHint: "http://nas:8000/tower"},
	{ID: "storagebox", Name: "Hetzner Storage Box", Backend: "sftp", Group: GroupServer, Route: RouteRclone,
		Mark: "IconHetzner", Auth: AuthSSHKey, Preset: map[string]string{"port": "23"}, Unasked: sftpOwnKey},
	{ID: "sftp", Name: "SFTP", Backend: "sftp", Group: GroupServer, Route: RouteRclone, Mark: "IconServer", Auth: AuthSSHKey,
		Unasked: sftpOwnKey},
	{ID: "smb", Name: "SMB share", Backend: "smb", Group: GroupServer, Route: RouteRclone, Mark: "IconFolder", Auth: AuthLogin,
		Shares: true},
	{ID: "webdav", Name: "WebDAV", Backend: "webdav", Group: GroupServer, Route: RouteRclone, Mark: "IconLink",
		Auth: AuthAppPassword, URLHint: "https://server.example.com/dav/"},
	{ID: "ftp", Name: "FTP", Backend: "ftp", Group: GroupServer, Route: RouteRclone, Mark: "IconTransfer", Auth: AuthLogin},
	{ID: "hdfs", Name: "HDFS", Backend: "hdfs", Group: GroupServer, Route: RouteRclone, Mark: "IconHadoop"},
	{ID: "path", Name: "Mounted path", Group: GroupServer, Route: RoutePath, Mark: "IconDrive"},

	cloud("onedrive", "OneDrive", "onedrive", "IconOnedrive", AuthToken),
	// A pruned pack in the Drive trash keeps counting against the quota for
	// 30 days.
	{ID: "gdrive", Name: "Google Drive", Backend: "drive", Group: GroupCloud, Route: RouteRclone, Mark: "IconGoogleDrive",
		Auth: AuthToken, Preset: map[string]string{"use_trash": "false"}},
	cloud("dropbox", "Dropbox", "dropbox", "IconDropbox", AuthToken),
	cloud("pcloud", "pCloud", "pcloud", "IconPcloud", AuthToken),
	cloud("jottacloud", "Jottacloud", "jottacloud", "IconJottacloud", AuthLoginToken),
	cloud("box", "Box", "box", "IconBox", AuthToken),
	cloud("yandex", "Yandex Disk", "yandex", "IconYandex", AuthToken),
	cloud("mailru", "Mail.ru Cloud", "mailru", "IconMailru", AuthLogin),
	cloud("zoho", "Zoho WorkDrive", "zoho", "IconZoho", AuthToken),
	cloud("hidrive", "IONOS HiDrive", "hidrive", "IconIonos", AuthToken),
	cloud("sharefile", "ShareFile", "sharefile", "IconCitrix", AuthToken),
	cloud("putio", "put.io", "putio", "IconPutio", AuthToken),
	cloud("opendrive", "OpenDrive", "opendrive", "IconOpendrive", AuthLogin),
	cloud("huaweidrive", "Huawei Drive", "huaweidrive", "IconHuaweiCloud", AuthToken),
	cloud("mega", "MEGA", "mega", "IconMega", AuthLogin),
	cloud("protondrive", "Proton Drive", "protondrive", "IconProtonDrive", AuthLogin),
	cloud("filen", "Filen", "filen", "IconFilen", AuthLogin),
	cloud("internxt", "Internxt", "internxt", "IconInternxt", AuthLogin),
	cloud("pikpak", "PikPak", "pikpak", "IconPikpak", AuthLogin),
	cloud("sugarsync", "SugarSync", "sugarsync", "IconSugarsync", AuthAPIKey),
	cloud("quatrix", "Quatrix", "quatrix", "IconQuatrix", AuthAPIKey),
	cloud("filescom", "Files.com", "filescom", "IconFilesCom", AuthAPIKey),
	cloud("ulozto", "Ulož.to", "ulozto", "IconUlozto", AuthLogin),
	cloud("linkbox", "Linkbox", "linkbox", "IconLinkbox", AuthAPIKey),
	cloud("pixeldrain", "Pixeldrain", "pixeldrain", "IconPixeldrain", AuthAPIKey),
	cloud("koofr", "Koofr", "koofr", "IconKoofr", AuthAppPassword),
	cloud("icloud", "iCloud Drive", "iclouddrive", "IconICloud", AuthTrustToken),
	cloud("fichier", "1Fichier", "fichier", "fichier", AuthAPIKey),
	cloud("filefabric", "Enterprise File Fabric", "filefabric", "IconTabStorage", AuthToken),
	cloud("filelu", "FileLu", "filelu", "filelu", AuthAPIKey),
	cloud("drime", "Drime", "drime", "drime", AuthAPIKey),
	cloud("shade", "Shade", "shade", "shade", AuthAPIKey),
	webdavCloud("nextcloud", "Nextcloud", "nextcloud", "IconNextcloud", "https://cloud.example.com/remote.php/dav/files/USER/"),
	webdavCloud("owncloud", "ownCloud", "owncloud", "IconOwncloud", "https://cloud.example.com/remote.php/webdav/"),
	// OpenCloud forked ownCloud Infinite Scale, whose dialect is not that of
	// the older PHP ownCloud.
	webdavCloud("opencloud", "OpenCloud", "infinitescale", "IconOpencloud", "https://cloud.example.com/remote.php/webdav"),
	{ID: "seafile", Name: "Seafile", Backend: "seafile", Group: GroupCloud, Route: RouteRclone, Mark: "IconSeafile",
		Auth: AuthAppPassword, SelfHosted: true, URLHint: "https://seafile.example.com/"},
}

// phoneClouds are services only the phone app offers. They keep big files for
// sharing and download, or are too new for the server's picker.
var phoneClouds = []Provider{
	cloud("dosya", "dosya.dev", "dosya", "", AuthAPIKey),
	cloud("gofile", "Gofile", "gofile", "", AuthAPIKey),
	cloud("kdrive", "kDrive", "kdrive", "", AuthToken),
	cloud("premiumize", "premiumize.me", "premiumizeme", "", AuthToken),
}

var groupRank = map[Group]int{GroupStorage: 0, GroupSelfS3: 1, GroupServer: 2, GroupCloud: 3}

// Providers lists every provider by group, alphabetically within a group.
func Providers() []Provider {
	out := make([]Provider, len(providers))
	copy(out, providers)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return groupRank[out[i].Group] < groupRank[out[j].Group]
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// FindPhoneProvider returns the provider with this id among all the phone app
// offers.
func FindPhoneProvider(id string) (Provider, bool) {
	for _, p := range phoneClouds {
		if p.ID == id {
			return p, true
		}
	}
	return FindProvider(id)
}

// FindProvider returns the provider with this id.
func FindProvider(id string) (Provider, bool) {
	for _, p := range providers {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}
