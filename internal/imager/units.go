package imager

import (
	"fmt"
	"strconv"
)

// Files the setup writes outside LibDir.
const (
	ServicePath = "/etc/systemd/system/" + Unit + ".service"
	SocketPath  = "/etc/systemd/system/" + Unit + ".socket"
	PolicyPath  = "/usr/share/polkit-1/actions/" + Action + ".policy"
)

// ServiceUnit is the system unit that runs the helper for the user uid.
// Its mounts stay in a namespace of its own, so the snapshots it mounts
// for a backup show up nowhere else.
func ServiceUnit(uid int) string {
	return fmt.Sprintf(`[Unit]
Description=BombVault disk image helper
Documentation=https://github.com/junkerderprovinz/bombvault
Requires=%[1]s.socket
After=%[1]s.socket

[Service]
ExecStart=%[2]s serve --uid %[3]d
PrivateMounts=yes
RuntimeDirectory=%[1]s
RuntimeDirectoryMode=0700
StateDirectory=%[1]s
StateDirectoryMode=0700
`, Unit, Binary, uid)
}

// SocketUnit is the socket the helper starts on, open to the user uid only.
func SocketUnit(uid int) string {
	return fmt.Sprintf(`[Unit]
Description=BombVault disk image helper socket

[Socket]
ListenStream=%s
SocketUser=%s
SocketMode=0600
RemoveOnStop=yes

[Install]
WantedBy=sockets.target
`, Socket, strconv.Itoa(uid))
}

// Policy is the polkit action every connection is checked against. The
// person at the computer passes without a prompt, so scheduled images run
// while the screen is locked.
const Policy = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE policyconfig PUBLIC "-//freedesktop//DTD PolicyKit Policy Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/PolicyKit/1/policyconfig.dtd">
<policyconfig>
  <vendor>BombVault</vendor>
  <vendor_url>https://github.com/junkerderprovinz/bombvault</vendor_url>
  <action id="` + Action + `">
    <description>Back up whole disks</description>
    <description xml:lang="de">Ganze Platten sichern</description>
    <message>BombVault wants to read your disks to back them up whole</message>
    <message xml:lang="de">BombVault möchte deine Platten lesen, um sie ganz zu sichern</message>
    <defaults>
      <allow_any>no</allow_any>
      <allow_inactive>yes</allow_inactive>
      <allow_active>yes</allow_active>
    </defaults>
  </action>
</policyconfig>
`
