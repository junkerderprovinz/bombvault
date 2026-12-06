package jobimport

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// borgmaticSections are the sections of the older format. borgmatic reads
// their options as if they stood at the top.
var borgmaticSections = []string{"location", "storage", "retention", "consistency", "output", "hooks"}

// borgmaticOptionsNoted are the options BombVault has no counterpart for, in
// the order the note names them.
var borgmaticOptionsNoted = []string{
	"exclude_caches", "exclude_if_present", "exclude_nodump", "one_file_system", "read_special",
	"before_everything", "before_actions", "before_backup", "after_backup", "after_actions", "after_everything",
	"on_error", "commands", "zfs", "btrfs", "lvm",
}

var borgmaticDatabases = []string{
	"postgresql_databases", "mariadb_databases", "mysql_databases", "mongodb_databases",
	"sqlite_databases", "influxdb_databases", "openldap_databases",
}

// Borgmatic reads one borgmatic configuration file and makes a job of each
// repository it backs up to. name is the file's name, which names the jobs,
// and read reaches the files it includes or takes patterns from.
func Borgmatic(config []byte, name string, read Reader) ([]Job, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(config, &doc); err != nil {
		return nil, fmt.Errorf("not a borgmatic configuration: %w", err)
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("not a borgmatic configuration: it holds no options")
	}
	root := doc.Content[0]
	if err := borgmaticInclude(root, read, "", nil); err != nil {
		return nil, err
	}
	opts := map[string]*yaml.Node{}
	borgmaticOptions(root, opts)
	borgmaticConstants(opts)
	repos := opts["repositories"]
	if repos == nil || repos.Kind != yaml.SequenceNode || len(repos.Content) == 0 {
		return nil, errors.New("not a borgmatic configuration: it names no repository")
	}

	base := Job{Tool: ToolBorgmatic, Enabled: true}
	for _, s := range scalars(opts["source_directories"]) {
		base.Sources = append(base.Sources, slashPath(s))
	}
	base.borgPatterns(scalars(opts["patterns"]))
	base.borgExcludes(scalars(opts["exclude_patterns"]))
	for _, f := range scalars(opts["patterns_from"]) {
		if data, err := read(f); err == nil {
			base.borgPatterns(strings.Split(string(data), "\n"))
		} else {
			base.note(NoteFilter, "patterns_from "+f)
		}
	}
	for _, f := range scalars(opts["exclude_from"]) {
		if data, err := read(f); err == nil {
			base.borgExcludes(strings.Split(string(data), "\n"))
		} else {
			base.note(NoteFilter, "exclude_from "+f)
		}
	}
	base.borgmaticNotes(opts)

	stem := strings.TrimSuffix(path.Base(slashPath(name)), path.Ext(name))
	passphrase := scalar(opts["encryption_passphrase"]) != "" || scalar(opts["encryption_passcommand"]) != ""
	var jobs []Job
	for i, r := range repos.Content {
		repoPath, label, encryption := scalar(r), "", ""
		if r.Kind == yaml.MappingNode {
			repoPath, label, encryption = scalar(field(r, "path")), scalar(field(r, "label")), scalar(field(r, "encryption"))
		}
		job := base
		job.Notes = slices.Clone(base.Notes)
		job.Name = stem
		if len(repos.Content) > 1 {
			if label == "" {
				label = strconv.Itoa(i + 1)
			}
			job.Name += "-" + label
		}
		if passphrase || (encryption != "" && encryption != "none") {
			job.note(NoteEncryptionKey, "")
		}
		// borgmatic leaves the schedule to cron or a systemd timer.
		job.note(NoteNoSchedule, "")
		var notes []Note
		job.Dest, notes = borgDestination(repoPath)
		job.Notes = append(job.Notes, notes...)
		jobs = append(jobs, job)
	}
	return jobs, nil
}

func (j *Job) borgmaticNotes(opts map[string]*yaml.Node) {
	for key, v := range opts {
		if strings.HasPrefix(key, "keep_") && v.ShortTag() != "!!null" && v.Value != "" && v.Value != "0" {
			j.note(NoteRetention, "")
			break
		}
	}
	var left []string
	for _, key := range borgmaticOptionsNoted {
		v := opts[key]
		switch {
		case v == nil:
		case key == "exclude_if_present":
			if names := scalars(v); len(names) > 0 {
				left = append(left, key+" "+strings.Join(names, " "))
			}
		case v.Kind == yaml.ScalarNode && v.ShortTag() == "!!bool":
			if v.Value == "true" {
				left = append(left, key)
			}
		case v.Kind == yaml.SequenceNode && len(v.Content) == 0:
		default:
			left = append(left, key)
		}
	}
	if len(left) > 0 {
		j.note(NoteOptions, strings.Join(left, ", "))
	}
	var dbs []string
	for _, key := range borgmaticDatabases {
		v := opts[key]
		if v == nil {
			continue
		}
		for _, db := range v.Content {
			if n := scalar(field(db, "name")); n != "" {
				dbs = append(dbs, strings.TrimSuffix(key, "_databases")+" "+n)
			}
		}
	}
	if len(dbs) > 0 {
		j.note(NoteDatabases, strings.Join(dbs, ", "))
	}
}

// borgmaticInclude puts the file a !include names in its place. A relative
// name is taken from the folder of the file it stands in.
func borgmaticInclude(n *yaml.Node, read Reader, dir string, seen []string) error {
	if n.Tag == "!include" {
		name := n.Value
		if !IsAnchored(name) && dir != "" {
			name = path.Join(dir, name)
		}
		if slices.Contains(seen, name) {
			return fmt.Errorf("%s includes itself", name)
		}
		data, err := read(name)
		if err != nil {
			return fmt.Errorf("the included file %s cannot be read: %w", name, err)
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(data, &doc); err != nil || len(doc.Content) == 0 {
			return fmt.Errorf("the included file %s holds no options", name)
		}
		included := doc.Content[0]
		incDir := dir
		if !IsAnchored(name) {
			incDir = path.Dir(name)
		}
		if err := borgmaticInclude(included, read, incDir, append(seen, name)); err != nil {
			return err
		}
		*n = *included
		return nil
	}
	for _, c := range n.Content {
		if err := borgmaticInclude(c, read, dir, seen); err != nil {
			return err
		}
	}
	return nil
}

// borgmaticOptions gathers the options of a mapping into opts. What a <<
// merges in comes first and the keys beside it win, except that two lists are
// joined, as borgmatic does unless the later one is marked !retain.
func borgmaticOptions(m *yaml.Node, opts map[string]*yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value != "<<" {
			continue
		}
		merged := []*yaml.Node{m.Content[i+1]}
		if m.Content[i+1].Kind == yaml.SequenceNode {
			merged = m.Content[i+1].Content
		}
		for _, mm := range merged {
			if mm.Kind == yaml.MappingNode {
				borgmaticOptions(mm, opts)
			}
		}
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, val := m.Content[i].Value, m.Content[i+1]
		switch {
		case key == "<<":
		case slices.Contains(borgmaticSections, key) && val.Kind == yaml.MappingNode:
			borgmaticOptions(val, opts)
		default:
			opts[key] = borgmaticMerge(opts[key], val)
		}
	}
}

// borgmaticMerge joins a list to the one it follows. An entry marked !omit
// takes its value out of the earlier list.
func borgmaticMerge(earlier, later *yaml.Node) *yaml.Node {
	if earlier == nil || earlier.Kind != yaml.SequenceNode || later.Kind != yaml.SequenceNode || later.Tag == "!retain" {
		return later
	}
	omit := map[string]bool{}
	for _, c := range later.Content {
		if c.Tag == "!omit" {
			omit[c.Value] = true
		}
	}
	joined := &yaml.Node{Kind: yaml.SequenceNode}
	for _, c := range earlier.Content {
		if !omit[c.Value] {
			joined.Content = append(joined.Content, c)
		}
	}
	for _, c := range later.Content {
		if c.Tag != "!omit" {
			joined.Content = append(joined.Content, c)
		}
	}
	return joined
}

// borgmaticConstants puts the value of each constant where its name stands in
// braces.
func borgmaticConstants(opts map[string]*yaml.Node) {
	constants := opts["constants"]
	if constants == nil || constants.Kind != yaml.MappingNode {
		return
	}
	var pairs []string
	for i := 0; i+1 < len(constants.Content); i += 2 {
		pairs = append(pairs, "{"+constants.Content[i].Value+"}", constants.Content[i+1].Value)
	}
	r := strings.NewReplacer(pairs...)
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.ScalarNode {
			n.Value = r.Replace(n.Value)
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	for key, v := range opts {
		if key != "constants" {
			walk(v)
		}
	}
}

// field is the value of key in a mapping, nil when it has none.
func field(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func scalar(n *yaml.Node) string {
	if n == nil || n.Kind != yaml.ScalarNode || n.ShortTag() == "!!null" {
		return ""
	}
	return n.Value
}

// scalars reads a list of strings, or a single one where borgmatic still
// takes that.
func scalars(n *yaml.Node) []string {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.ScalarNode {
		if v := scalar(n); v != "" {
			return []string{v}
		}
		return nil
	}
	var out []string
	for _, c := range n.Content {
		if v := scalar(c); v != "" {
			out = append(out, v)
		}
	}
	return out
}
