package remotes

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// Question is a choice rclone's own setup of a backend leaves to the person
// setting it up, such as which of several drives a sign-in opens. The answer
// goes back as the setting Name. Without choices it is typed in, such as the
// code a service sent to another device.
type Question struct {
	Name    string    `json:"name"`
	Choices []Example `json:"choices"`
}

// setupStep is the part of rclone's interactive setup a form cannot do for
// one backend.
type setupStep struct {
	// due says whether a draft still needs the step.
	due func(settings map[string]string) bool
	// answers are the questions the form answers without asking.
	answers map[string]string
	// asked maps a question of the setup to the setting that answers it. The
	// setting stays out of the config the setup starts from.
	asked map[string]string
	// typed marks a setup that asks for a code the service sends once the setup
	// began. It goes on where it stopped, since a new start sends a new code.
	typed bool
}

// Pause is where a setup waits for the answer to Question.
type Pause struct{ Question, State string }

func hasToken(s map[string]string) bool { return strings.TrimSpace(s["token"]) != "" }

var setupSteps = map[string]setupStep{
	// Jottacloud signs in with a personal login token, which only its setup
	// trades for the OAuth token and the client it belongs to.
	"jottacloud": {
		due: func(s map[string]string) bool {
			return hasToken(s) && !strings.HasPrefix(strings.TrimSpace(s["token"]), "{")
		},
		answers: map[string]string{"config_type": "standard", "config_non_standard": "false"},
		asked:   map[string]string{"config_login_token": "token"},
	},
	// OneDrive needs the drive the token opens, which the setup looks up.
	"onedrive": {
		due: func(s map[string]string) bool { return hasToken(s) && (s["drive_id"] == "" || s["drive_type"] == "") },
		answers: map[string]string{
			"config_refresh_token": "false", "config_type": "onedrive", "config_drive_ok": "true",
		},
	},
	// Internxt keeps the token and the mnemonic its sign-in makes, and a
	// remote without them cannot connect. An account with two-factor sign-in
	// answers the setup's question with the code of the form.
	"internxt": {
		due:   func(s map[string]string) bool { return !hasToken(s) },
		asked: map[string]string{"config_2fa": "2fa"},
	},
	// SugarSync trades the login for a token and keeps neither.
	"sugarsync": {
		due: func(s map[string]string) bool {
			return s["refresh_token"] == "" && s["username"] != "" && s["password"] != ""
		},
		asked: map[string]string{"config_username": "username", "config_password": "password"},
	},
	// iCloud Drive opens with the session of a two-factor sign-in, which a form
	// without room for the code takes from another machine.
	"iclouddrive": {
		due:   func(s map[string]string) bool { return s["trust_token"] == "" },
		typed: true,
	},
	// Zoho WorkDrive needs the workspace to work in.
	"zoho": {
		due:     func(s map[string]string) bool { return hasToken(s) && s["root_folder_id"] == "" },
		answers: map[string]string{"config_refresh_token": "false"},
	},
}

// SetupDue says whether rclone's own setup still has to run for a draft
// before the remote can be reached.
func SetupDue(d Draft) bool {
	step, ok := setupSteps[d.Backend]
	return ok && (d.Asks || !step.typed) && step.due(known(d))
}

// configOut is what `rclone config --non-interactive` prints: the next
// question, or an empty state once the setup is done.
type configOut struct {
	State  string
	Error  string
	Option *struct {
		Name     string
		Help     string
		Examples []struct{ Value, Help string }
	}
}

// Setup runs the part of rclone's own setup a draft still needs, on a config
// file of its own. picked holds the answers to questions asked before. What
// the setup wrote into the remote lands in d.Settings and d.Learned; a choice
// with more than one way to go comes back as a question.
func (r *Rclone) Setup(ctx context.Context, d *Draft, picked map[string]string) (*Question, error) {
	if !SetupDue(*d) {
		return nil, nil
	}
	step := setupSteps[d.Backend]
	settings, err := r.Settings(ctx, *d)
	if err != nil {
		return nil, err
	}
	answers := map[string]string{}
	for question, setting := range step.asked {
		if settings[setting] != "" || !d.Asks {
			answers[question] = settings[setting]
		}
		delete(settings, setting)
	}
	section, err := draftSection(d.Backend, settings)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(filepath.Dir(r.Config), "rclone-setup-")
	if err != nil {
		return nil, fmt.Errorf("make room for rclone's setup: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	conf := filepath.Join(dir, "rclone.conf")
	if err := os.WriteFile(conf, []byte(section), 0o600); err != nil {
		return nil, fmt.Errorf("write the setup's rclone config: %w", err)
	}
	for k, v := range step.answers {
		answers[k] = v
	}
	for k, v := range picked {
		answers[k] = v
	}

	var at resume
	if a, ok := answers[d.Paused.Question]; ok && step.typed {
		at = resume{d.Paused.State, a}
		delete(answers, d.Paused.Question)
	}
	// A choice with a single way to go is taken, and the setup runs again
	// with it; each run starts over from what the last one wrote, unless the
	// setup goes on where it stopped.
	for range 6 {
		q, state, err := r.runSetup(ctx, conf, answers, at)
		if err != nil {
			return nil, err
		}
		if q == nil {
			after := readFile(conf)
			d.learn(after, settings)
			kept := sectionValues(after, DraftName)
			for _, setting := range step.asked {
				if kept[setting] == "" {
					d.forget(setting)
				}
			}
			return nil, nil
		}
		if len(q.Choices) == 0 && !d.Asks {
			return nil, fmt.Errorf("rclone's setup asks for %s, which this form cannot answer", q.Name)
		}
		if len(q.Choices) != 1 {
			if step.typed {
				d.learn(readFile(conf), settings)
				d.Paused = Pause{Question: q.Name, State: state}
			}
			return q, nil
		}
		if step.typed {
			at = resume{state, q.Choices[0].Value}
		} else {
			answers[q.Name] = q.Choices[0].Value
		}
	}
	return nil, errors.New("rclone's setup kept asking")
}

// resume is the state a setup stopped in and the answer it waited for. An
// empty one starts the setup.
type resume struct{ state, result string }

// runSetup runs the setup once and returns its next question with the state it
// stopped in. The answers go on the command line, the only place rclone's
// setup takes them from; the secrets among them are a login token or a code
// the run itself uses up, and an obscured password.
func (r *Rclone) runSetup(ctx context.Context, conf string, answers map[string]string, at resume) (*Question, string, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	args := []string{"config", "update", DraftName}
	keys := make([]string, 0, len(answers))
	for k := range answers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		args = append(args, k+"="+answers[k])
	}
	if at.state == "" {
		args = append(args, "--non-interactive")
	} else {
		args = append(args, "--continue", "--state", at.state, "--result", at.result)
	}
	out, err := r.run(ctx, []string{"RCLONE_CONFIG=" + conf}, "", args...)
	if err != nil {
		return nil, "", err
	}
	var next configOut
	if err := json.Unmarshal(out, &next); err != nil {
		return nil, "", fmt.Errorf("read rclone's setup: %w", err)
	}
	switch {
	case next.Error != "":
		return nil, "", errors.New(firstLine(next.Error))
	case next.State == "" || next.Option == nil:
		return nil, "", nil
	}
	q := &Question{Name: next.Option.Name}
	for _, e := range next.Option.Examples {
		q.Choices = append(q.Choices, Example{Value: e.Value, Help: firstLine(e.Help)})
	}
	return q, next.State, nil
}

// draftSection renders the draft as the remote DraftName of a config file.
func draftSection(backend string, settings map[string]string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "[%s]\ntype = %s\n", DraftName, backend)
	keys := make([]string, 0, len(settings))
	for k := range settings {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if strings.ContainsAny(k+settings[k], "\r\n") || strings.ContainsAny(k, "=[]") {
			return "", fmt.Errorf("the setting %s cannot go into an rclone config", k)
		}
		fmt.Fprintf(&b, "%s = %s\n", k, settings[k])
	}
	return b.String(), nil
}

// UnpackAuthorize replaces a token field that holds what `rclone authorize`
// prints when it is given a config blob, with the settings that blob carries.
// ShareFile puts its endpoint there and Zoho its region, next to the token.
// A setting the form already has is kept.
func UnpackAuthorize(settings map[string]string) {
	raw := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, settings["token"])
	if raw == "" || strings.HasPrefix(raw, "{") {
		return
	}
	decoded, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(raw, "="))
	if err != nil {
		return
	}
	var blob map[string]string
	if json.Unmarshal(decoded, &blob) != nil || blob["token"] == "" {
		return
	}
	for k, v := range blob {
		if k == "token" || strings.TrimSpace(settings[k]) == "" {
			settings[k] = v
		}
	}
}

// known is what a draft holds for a remote: the form's settings over the
// ones a saved remote keeps.
func known(d Draft) map[string]string {
	out := maps.Clone(d.Stored)
	if out == nil {
		out = map[string]string{}
	}
	for k, v := range d.Settings {
		if strings.TrimSpace(v) != "" {
			out[k] = v
		}
	}
	return out
}
