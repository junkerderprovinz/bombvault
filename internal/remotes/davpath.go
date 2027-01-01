package remotes

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/trust"
)

// findPathWithin bounds the search for a server's WebDAV path.
var findPathWithin = 10 * time.Second

// DAVPaths lists where a server of this rclone vendor keeps WebDAV beside its
// web interface, the best place first. It is empty for a vendor whose address
// says nothing about the path.
func DAVPaths(vendor, user string) []string {
	switch vendor {
	case "", "other":
		// Nextcloud and its relatives, OxiCloud, OpenList and Seafile.
		return []string{"remote.php/webdav/", "webdav/", "dav/", "seafdav/"}
	case "nextcloud":
		paths := []string{"remote.php/webdav/"}
		if user = strings.TrimSpace(user); user != "" {
			paths = append([]string{"remote.php/dav/files/" + url.PathEscape(user) + "/"}, paths...)
		}
		return paths
	case "owncloud", "infinitescale":
		return []string{"remote.php/webdav/"}
	}
	return nil
}

// FindPath puts https:// in front of a WebDAV address that names no scheme and
// adds the path a server answers at to one that is the server alone. Without a
// path it stays where the server answers there already, at none of the usual
// places or not at all.
func (r *Rclone) FindPath(ctx context.Context, d *Draft) {
	settings := known(*d)
	server := strings.TrimRight(strings.TrimSpace(settings["url"]), "/")
	if d.Backend != "webdav" || settings["unix_socket"] != "" || server == "" {
		return
	}
	if !strings.Contains(server, "://") {
		server = "https://" + server
		d.keep("url", server)
	}
	at, err := url.Parse(server)
	if err != nil || at.Host == "" || at.Path != "" {
		return
	}
	paths := DAVPaths(settings["vendor"], settings["user"])
	if len(paths) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, findPathWithin)
	defer cancel()
	client := trust.Client(r.CertDir, findPathWithin)
	status := func(path string, login bool) int {
		req, err := http.NewRequestWithContext(ctx, "PROPFIND", server+"/"+path, nil)
		if err != nil {
			return 0
		}
		req.Header.Set("Depth", "0")
		// A stored secret belongs to the address it is stored with. Without
		// one the right path still asks for a login.
		if pass := d.Settings["pass"]; login && strings.TrimSpace(pass) != "" {
			req.SetBasicAuth(strings.TrimSpace(settings["user"]), pass)
		} else if token := strings.TrimSpace(d.Settings["bearer_token"]); login && token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}

	root := status("", true)
	if root == http.StatusUnauthorized {
		// Nextcloud answers a wrong login with 401 even at pages that need none.
		root = status("", false)
	}
	switch root {
	case 0, http.StatusMultiStatus, http.StatusUnauthorized, http.StatusForbidden:
		return
	}
	found := ""
search:
	for _, path := range paths {
		switch status(path, true) {
		case http.StatusMultiStatus:
			found = path
			break search
		case http.StatusUnauthorized:
			// A path that wants another password is still the right one, and
			// the test then says so.
			if found == "" {
				found = path
			}
		}
	}
	if found == "" {
		return
	}
	d.keep("url", server+"/"+found)
	// rclone refuses a Nextcloud address without the user in it unless
	// chunked uploads are off.
	if settings["vendor"] == "nextcloud" && !strings.Contains(found, "/dav/files/") {
		d.keep("nextcloud_chunk_size", "0")
	}
}
