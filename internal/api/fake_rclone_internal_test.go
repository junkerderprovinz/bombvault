package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/remotes"
)

// fakeRcloneEnv makes the test binary answer as rclone instead of running the
// tests, so a test can reach the code that calls the binary on a host without
// one. TestMain looks for it.
const fakeRcloneEnv = "BOMBVAULT_TEST_FAKE_RCLONE"

// useFakeRclone points the service at the test binary as its rclone.
func useFakeRclone(t *testing.T, s *Service) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeRcloneEnv, "1")
	s.rcloneOnce.Do(func() { s.rclone = &remotes.Rclone{Bin: exe, Config: s.rcloneConfPath()} })
}

// runFakeRclone answers the calls the service makes. It describes the
// backends of rclone 1.76.1, obscures a password by putting "obscured-" in
// front of it, and lists no folders in a saved remote. A draft lists its own
// settings as folders named option=value, so a test sees what rclone was
// handed. A remote whose host is "down" refuses the listing, and one described
// as "signed out" or with the password "wrong" the sign-in. Like rclone it
// writes back what a listing refreshes: a token that starts with "rotate-" is
// replaced by a new one, and a Mega sign-in without a session opens one.
// `config update` plays the setup of OneDrive, Jottacloud, Zoho, Internxt,
// SugarSync and iCloud Drive, and `authorize` a sign-in that whoever opens its address has passed.
func runFakeRclone(args []string) int {
	draft := "RCLONE_CONFIG_" + remotes.DraftName + "_"
	switch {
	case len(args) >= 2 && args[0] == "config" && args[1] == "providers":
		raw, err := os.ReadFile("../remotes/testdata/rclone-1.76.1-providers.json")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		_, _ = os.Stdout.Write(raw)
	case len(args) >= 1 && args[0] == "obscure":
		plain, _ := io.ReadAll(os.Stdin)
		fmt.Print("obscured-" + string(plain))
	case len(args) >= 1 && args[0] == "lsjson":
		remote, dir, _ := strings.Cut(args[len(args)-1], ":")
		options := fakeRemoteOptions(remote)
		if options["host"] == "down" {
			fmt.Fprintln(os.Stderr, "2026/01/01 00:00:00 ERROR : error listing: connection refused")
			return 1
		}
		if options["description"] == "signed out" || options["password"] == "obscured-wrong" {
			fmt.Fprintln(os.Stderr, "2026/01/01 00:00:00 ERROR : error listing: 401 Unauthorized")
			return 1
		}
		if token, ok := strings.CutPrefix(options["token"], "rotate-"); ok {
			fakeRcloneSets(remote, map[string]string{"token": "rotated-" + token})
		}
		if options["type"] == "mega" && options["session_id"] == "" {
			fakeRcloneSets(remote, map[string]string{"session_id": "session-of-" + options["user"], "master_key": "key"})
		}
		// The sign-in comes first, so a folder that is not there fails after
		// a refresh.
		if dir == "missing" {
			fmt.Fprintln(os.Stderr, "2026/01/01 00:00:00 ERROR : error listing: directory not found")
			return 1
		}
		entries := []map[string]string{}
		for _, kv := range os.Environ() {
			if setting, ok := strings.CutPrefix(kv, draft); ok && remote == remotes.DraftName && !strings.HasPrefix(setting, "TYPE=") {
				name, value, _ := strings.Cut(setting, "=")
				entries = append(entries, map[string]string{"Name": strings.ToLower(name) + "=" + value})
			}
		}
		out, _ := json.Marshal(entries)
		_, _ = os.Stdout.Write(out)
	case len(args) >= 3 && args[0] == "config" && args[1] == "update":
		return fakeRcloneSetup(args[2], args[3:])
	case len(args) >= 3 && args[0] == "authorize":
		return fakeRcloneSignIn(args[1])
	default:
		fmt.Fprintln(os.Stderr, "the fake rclone does not know:", args)
		return 2
	}
	return 0
}

// fakeRemoteOptions are a remote's settings as rclone sees them: the config
// file, with the environment over it.
func fakeRemoteOptions(remote string) map[string]string {
	conf, _ := os.ReadFile(os.Getenv("RCLONE_CONFIG")) //nolint:gosec // G703: the config the test wrote
	options, _ := remoteOptions(string(conf), remote)
	if options == nil {
		options = map[string]string{}
	}
	options["type"] = remoteType(string(conf), remote)
	prefix := "RCLONE_CONFIG_" + strings.ToUpper(remote) + "_"
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(k, prefix) {
			options[strings.ToLower(strings.TrimPrefix(k, prefix))] = v
		}
	}
	return options
}

// fakeRcloneSets writes values into one remote of the config file, as rclone
// does when it saves a refreshed sign-in.
func fakeRcloneSets(remote string, values map[string]string) {
	path := os.Getenv("RCLONE_CONFIG")
	raw, _ := os.ReadFile(path) //nolint:gosec // G703: the config the test wrote
	text := "[" + remote + "]\n"
	for _, b := range splitRcloneSections(string(raw)) {
		if b.name == remote {
			text = b.text
		}
	}
	for k, v := range values {
		text = setSectionOption(text, k, v)
	}
	_ = os.WriteFile(path, []byte(replaceRcloneSection(string(raw), remote, text)), 0o600) //nolint:gosec // G703: as above
}

func fakeRcloneSignIn(backend string) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return 1
	}
	fmt.Fprintf(os.Stderr, "NOTICE: Please go to the following link: http://%s/auth?state=x\n", l.Addr())
	refused := make(chan string, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { refused <- r.FormValue("error") })} //nolint:gosec // G112: one request of the test itself
	go func() { _ = srv.Serve(l) }()
	why := <-refused
	_ = srv.Shutdown(context.Background())
	if why != "" {
		fmt.Fprintf(os.Stderr, "Error: Auth Error\nDescription: No code returned by remote server: %s\n", why)
		return 1
	}
	blob := fmt.Sprintf(`{"token":"{\"access_token\":\"signed-in-at-%s\"}"}`, backend)
	fmt.Printf("Paste the following into your remote machine --->\n%s\n<---End paste\n", base64.RawStdEncoding.EncodeToString([]byte(blob)))
	return 0
}

// fakeRcloneSetup plays rclone's setup of a remote: it asks for the OneDrive
// drive among two, trades a Jottacloud login token, picks the only Zoho
// workspace there is, and opens iCloud Drive with the code 123456.
func fakeRcloneSetup(remote string, args []string) int {
	answers := map[string]string{}
	state, result := "", ""
	for i, a := range args {
		switch k, v, ok := strings.Cut(a, "="); {
		case a == "--state":
			state = args[i+1]
		case a == "--result":
			result = args[i+1]
		case ok:
			answers[k] = v
		}
	}
	options := fakeRemoteOptions(remote)
	ask := func(name string, choices ...string) int {
		var examples []string
		for _, c := range choices {
			examples = append(examples, fmt.Sprintf(`{"Value":%q,"Help":"drive %s"}`, c, c))
		}
		fmt.Printf(`{"State":"next","Option":{"Name":%q,"Help":"Pick one","Examples":[%s]}}`, name, strings.Join(examples, ","))
		return 0
	}
	switch options["type"] {
	case "onedrive":
		if answers["config_refresh_token"] != "false" {
			fmt.Fprintln(os.Stderr, "the setup would sign in again in a browser")
			return 1
		}
		if answers["config_driveid"] == "" {
			return ask("config_driveid", "personal-drive", "team-drive")
		}
		fakeRcloneSets(remote, map[string]string{"drive_id": answers["config_driveid"], "drive_type": "business"})
	case "jottacloud":
		if options["token"] != "" || answers["config_login_token"] == "" {
			fmt.Fprintln(os.Stderr, "the login token has to answer the setup's question")
			return 1
		}
		fakeRcloneSets(remote, map[string]string{
			"token": `{"access_token":"for-` + answers["config_login_token"] + `"}`, "configVersion": "1", "client_id": "jottacli",
		})
	case "internxt":
		if _, ok := answers["config_2fa"]; !ok && strings.HasPrefix(options["email"], "coded") {
			return ask("config_2fa")
		}
		fakeRcloneSets(remote, map[string]string{
			"mnemonic": "obscured-mnemonic-of-" + options["email"],
			"token":    `{"access_token":"for-` + options["email"] + `-code-` + answers["config_2fa"] + `"}`,
		})
	case "sugarsync":
		if options["password"] != "" {
			fmt.Fprintln(os.Stderr, "the password has to answer the setup's question")
			return 1
		}
		fakeRcloneSets(remote, map[string]string{"refresh_token": "for-" + answers["config_username"] + "-" + answers["config_password"]})
	case "iclouddrive":
		if state == "" {
			fakeRcloneSets(remote, map[string]string{"_auth_session": "session-1"})
			return ask("config_2fa")
		}
		if state != "next" || result != "123456" {
			fmt.Fprintln(os.Stderr, "Error: invalid code")
			return 1
		}
		fakeRcloneSets(remote, map[string]string{"trust_token": "trusted-by-" + options["_auth_session"], "cookies": "c=1", "_auth_session": ""})
	case "zoho":
		if answers["config_workspace"] == "" {
			return ask("config_workspace", "only-workspace")
		}
		fakeRcloneSets(remote, map[string]string{"root_folder_id": answers["config_workspace"]})
	}
	fmt.Print(`{"State":""}`)
	return 0
}
