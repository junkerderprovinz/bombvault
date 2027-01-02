package errcode

// plain is the explanation of each code in one or two sentences, with the next
// step, for the messages BombVault sends outside the interface. The interface
// and the phone app carry their own translated text for the same codes.
var plain = map[string]string{
	RepoLocked:          "Another job is using the storage location right now. Wait a few minutes and try again, and clear the lock under Settings, Verify, if it stays.",
	WrongPassword:       "The storage location does not accept the saved password. Check the password of the location in Storage.",
	RepoMissing:         "There is no repository at this storage location yet, or it moved. Check the path in Storage, the first backup creates it.",
	DiskFull:            "The disk is full. Free some space on the storage location or add a bigger one.",
	NearlyFull:          "The copy stopped because the storage location is almost full. Send fewer entries there or keep fewer backups there. What is already there can still be restored.",
	PermissionDenied:    "BombVault is not allowed to read or write a folder. Check the permissions of the folder and of the share it sits on.",
	DNSFailed:           "The address of the server could not be looked up. Check the host name and the DNS server of this machine.",
	NetworkFailed:       "The server could not be reached. Check that it is on and that the network and the port are open.",
	Timeout:             "The server took too long to answer. Try again later, and check the connection if it keeps happening.",
	BucketMissing:       "The bucket does not exist on the server. Create it there or fix the name in Storage.",
	StorageAccess:       "The server refused the access key. Check the key, the secret and the rights of the account in Storage.",
	SSHAuth:             "The SSH login was refused. Authorize the BombVault key on the host, or check the user name.",
	SSHHostKey:          "The host key of the server changed. If you trust the change, pin the new key in the connection settings.",
	ContainerMissing:    "The container does not exist on this host any more. Remove it from the backups or restore it.",
	ContainerNotRunning: "The container is not running, so the backup could not talk to it. Start it and run the job again.",
	DockerUnreachable:   "BombVault cannot reach Docker. Check that the Docker socket is mounted and Docker is running.",
	PortInUse:           "A port the container needs is already taken. Stop the other program that uses it or pick another port.",
	VMUnreachable:       "BombVault cannot reach libvirt on the host. Check the SSH connection under Settings, Integrations.",
	VMMissing:           "The VM does not exist on this host. Check its name or remove it from the backups.",
	DBDumpLogin:         "The database refused the login. Check the user and password in the container settings.",
	DBDumpFailed:        "The database dump failed. The files backup is not affected, see the details for the database's own message.",
	SnapshotDamaged:     "A snapshot in the repository is damaged. Run a check under Settings, Verify, and remove the damaged snapshot.",
	RepoDamaged:         "Part of the stored backups is damaged, often by a failing disk or an interrupted transfer. Your own files are not affected. Check the disk of this storage location first. The manual then shows the repair under 'A check found damage'.",
	SourceUnreachable:   "The folders to back up are not reachable. Check that the share is mounted and the path is right.",
	StorageGone:         "The storage location went away during the job. Check that the drive or share is connected, then run it again.",
	Interrupted:         "BombVault was restarted during the job. Run it again.",
	CloudSignIn:         "The sign-in to the cloud service expired. Sign in again in Storage.",
	Certificate:         "The certificate of the server is not trusted. Check the certificate of the server or its address.",
}

// Plain returns the English explanation of a code, or "" for an unknown one.
func Plain(code string) string {
	return plain[code]
}

// Codes lists every code Classify can return.
func Codes() []string {
	out := make([]string, 0, len(plain))
	for c := range plain {
		out = append(out, c)
	}
	return out
}

// Explain puts the explanation of the raw error first and keeps the raw text
// after it, or returns the raw text alone when its kind is not known.
func Explain(raw string) string {
	code := Classify(raw)
	if code == "" {
		return raw
	}
	return plain[code] + " Details: " + raw
}
