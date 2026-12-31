package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/programs"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

type planOnlyKey struct{}

// planOnly marks a restore that is only being checked. Its preparation
// resolves and validates everything the restore would, and skips what changes
// something: creating the target folder, the ZFS safety snapshot, adopting a
// foreign item and pinning the host key.
func planOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, planOnlyKey{}, true)
}

func isPlanOnly(ctx context.Context) bool {
	on, _ := ctx.Value(planOnlyKey{}).(bool)
	return on
}

// The kinds of restore a check describes, one per restore endpoint.
const (
	checkContainer      = "container"
	checkContainerFiles = "containerFiles"
	checkContainerTo    = "containerTo"
	checkVM             = "vm"
	checkFileSet        = "fileSet"
	checkFileSetFiles   = "fileSetFiles"
	checkZFS            = "zfs"
	checkForeign        = "foreign"
	checkFlash          = "flash"
	checkConfig         = "config"
	checkDBImport       = "dbImport"
	checkStack          = "stack"
)

// RestoreCheckRequest describes a restore with what its own endpoint takes.
// Name is the container, the VM, the file set id, the ZFS item id, the compose
// project of a stack or, for a foreign restore, the item.
type RestoreCheckRequest struct {
	Kind       string            `json:"kind"`
	Name       string            `json:"name"`
	SnapshotID string            `json:"snapshotId"`
	Source     string            `json:"source"`
	Paths      []string          `json:"paths"`
	TargetPath string            `json:"targetPath"`
	ZFS        ZFSRestoreRequest `json:"zfs"`
	Session    string            `json:"session"`
	Domain     string            `json:"domain"`
	Overwrite  bool              `json:"overwrite"`
	ZvolPool   string            `json:"zvolPool"`
	WholeTree  bool              `json:"wholeTree"`
	// Network is the network a foreign container is restored onto when this
	// host lacks its own.
	Network string `json:"network"`
	// Target is "beside" for a container, VM or file set restored next to the
	// original, and empty for the restore its endpoint does otherwise.
	Target string `json:"target"`
	// BackupFirst asks a restore that replaces the original to back up the
	// current state first.
	BackupFirst bool `json:"backupFirst"`
	// ToFolder is a foreign container's or VM's files restored into
	// TargetPath instead of the item recreated.
	ToFolder bool `json:"toFolder"`
	// StackDirSource is where a stack's project folder comes from, empty for
	// Source.
	StackDirSource string `json:"stackDirSource"`
}

// Check line ids, statuses and the reasons the page turns into sentences.
const (
	lineRepository = "repository"
	lineKey        = "key"
	lineSnapshot   = "snapshot"
	lineSpace      = "space"
	lineNetwork    = "network"
	lineProgram    = "program"

	lineOK   = "ok"
	lineFail = "fail"
	lineSkip = "skip"

	reasonUnencrypted   = "unencrypted"
	reasonNoRepo        = "no-repository"
	reasonNoSnapshot    = "no-snapshot"
	reasonNoDefinition  = "no-definition"
	reasonDownload      = "download"
	reasonNothing       = "nothing-written"
	reasonUnmeasured    = "unmeasured"
	reasonShort         = "short"
	reasonRefused       = "refused"
	reasonParentMissing = "parent-missing"
	reasonNoPool        = "pool-missing"
	reasonNoNetwork     = "network-missing"
	reasonNetworkGone   = "network-gone"
	reasonNetworkUnread = "network-unreadable"
	reasonSharedGone    = "shared-network-gone"
	reasonGone          = "gone"
	reasonEmpty         = "empty"
	reasonProgramOpen   = "program-open"
	reasonProgramUnseen = "program-unseen"
)

// CheckLine is one line of the pre-flight checklist. Detail carries the
// server's own words for a failure; Need and Free are bytes.
type CheckLine struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	Detail string `json:"detail,omitempty"`
	Need   int64  `json:"need,omitempty"`
	Free   int64  `json:"free,omitempty"`
}

// RestoreCheck is the answer to a check: the checklist, whether the restore
// may start, and what it would do. A stack answers with one entry per member
// instead of a checklist of its own.
type RestoreCheck struct {
	Ready   bool               `json:"ready"`
	Checks  []CheckLine        `json:"checks"`
	Plan    *RestorePlan       `json:"plan,omitempty"`
	Members []StackMemberCheck `json:"members,omitempty"`
}

// StackMemberCheck is the check of one container of a stack restore, or of the
// stack's project folder, named by its path.
type StackMemberCheck struct {
	Name   string       `json:"name"`
	Ready  bool         `json:"ready"`
	Checks []CheckLine  `json:"checks"`
	Plan   *RestorePlan `json:"plan,omitempty"`
}

// restoreScope is what a prepared restore reads and where it writes, which is
// everything a check needs to know about it.
type restoreScope struct {
	ref        repoRef
	snapshotID string
	steps      []restic.PreviewStep
	inPlace    bool
	// written are the live folders an in-place restore writes into, as
	// container paths.
	written []string
	// owner is the container the restore is for, left out of the
	// shared-folder warning.
	owner     string
	container *model.Inspect
	vmName    string
	vmXML     string
	// fixedNeed is what a restore without a dry run of its own writes at
	// fixedAt, negative when it could not be measured.
	fixedNeed int64
	fixedAt   string
	download  bool
	// newDataset is the ZFS dataset a restore creates. It is empty until the
	// restore writes into it, so the dry run compares against an empty folder
	// and the plan lists the files under the dataset's name.
	newDataset string
	// images are the disks a changed-block VM restore rebuilds from their
	// segments. restic has no dry run for that, so the plan names each file
	// and counts it at the most it can take.
	images []backup.VMRestoreImage
	// zvols are the zvol disks a VM restore writes whole, which no dry run
	// covers.
	zvols []backup.VMRestoreBlockDisk
	// beside is where a restore next to the original puts its copy.
	beside *BesidePlan
	// extraFiles are small files the restore writes itself, as container paths.
	extraFiles []string
	// leftOut are the host paths of folders the backup holds and the restore
	// does not write.
	leftOut []string
	// program is the program whose folder the restore writes, and setAside
	// where the folder that is there moves first.
	program  *programs.Program
	setAside string
}

// CheckRestore runs the pre-flight checks for a restore and, when they get
// that far, its plan. It changes nothing, so it runs beside a backup and
// never takes the single-flight guard.
func (s *Service) CheckRestore(ctx context.Context, req RestoreCheckRequest) (RestoreCheck, error) {
	switch req.Kind {
	case checkStack:
		return s.checkStack(ctx, req)
	case checkContainer, checkContainerFiles, checkContainerTo, checkVM, checkFileSet, checkFileSetFiles,
		checkZFS, checkForeign, checkFlash, checkConfig, checkDBImport:
	default:
		return RestoreCheck{}, fmt.Errorf("unknown restore kind %q", req.Kind)
	}
	beside, err := restoreTarget(req.Target)
	if err != nil {
		return RestoreCheck{}, err
	}
	if beside && req.Kind != checkContainer && req.Kind != checkVM && req.Kind != checkFileSet {
		return RestoreCheck{}, fmt.Errorf("a %s restore has no target %q", req.Kind, req.Target)
	}
	var out RestoreCheck
	ref, err := s.restoreCheckRepo(req)
	if err != nil {
		out.Checks = append(out.Checks,
			CheckLine{ID: lineRepository, Status: lineFail, Detail: scrubError(err)},
			CheckLine{ID: lineKey, Status: lineSkip, Reason: reasonNoRepo},
			CheckLine{ID: lineSnapshot, Status: lineSkip, Reason: reasonNoRepo},
			CheckLine{ID: lineSpace, Status: lineSkip, Reason: reasonNoRepo})
		return out, nil
	}
	repoLine, keyLine := probeLines(s.engine.RepoOpensErr(ctx, ref.repo, ref.mode), ref.mode)
	out.Checks = append(out.Checks, repoLine, keyLine)
	if repoLine.Status != lineOK || keyLine.Status != lineOK {
		out.Checks = append(out.Checks,
			CheckLine{ID: lineSnapshot, Status: lineSkip, Reason: reasonNoRepo},
			CheckLine{ID: lineSpace, Status: lineSkip, Reason: reasonNoRepo})
		return out, nil
	}

	scope, err := s.restoreCheckScope(planOnly(ctx), req)
	var gone *backup.NetworkGoneError
	var sharedGone *backup.NamespaceGoneError
	var open *programOpenErr
	switch {
	case ctx.Err() != nil:
		return RestoreCheck{}, ctx.Err()
	case zfsParentMissing(err) != "":
		out.Checks = append(out.Checks,
			CheckLine{ID: lineSnapshot, Status: lineOK},
			CheckLine{ID: lineSpace, Status: lineFail, Reason: reasonParentMissing, Detail: zfsParentMissing(err)})
		return out, nil
	case missingNetworkName(err) != "":
		out.Checks = append(out.Checks,
			CheckLine{ID: lineSnapshot, Status: lineOK},
			CheckLine{ID: lineNetwork, Status: lineFail, Reason: reasonNoNetwork, Detail: missingNetworkName(err)})
		return out, nil
	case missingPoolName(err) != "":
		out.Checks = append(out.Checks,
			CheckLine{ID: lineSnapshot, Status: lineOK},
			CheckLine{ID: lineSpace, Status: lineFail, Reason: reasonNoPool, Detail: missingPoolName(err)})
		return out, nil
	case errors.As(err, &gone):
		out.Checks = append(out.Checks,
			CheckLine{ID: lineSnapshot, Status: lineOK},
			CheckLine{ID: lineNetwork, Status: lineFail, Reason: reasonNetworkGone, Detail: gone.Name})
		return out, nil
	case errors.As(err, &sharedGone):
		out.Checks = append(out.Checks,
			CheckLine{ID: lineSnapshot, Status: lineOK},
			CheckLine{ID: lineNetwork, Status: lineFail, Reason: reasonSharedGone, Detail: sharedGone.Container})
		return out, nil
	case errors.As(err, &open):
		out.Checks = append(out.Checks,
			CheckLine{ID: lineSnapshot, Status: lineOK},
			CheckLine{ID: lineProgram, Status: lineFail, Reason: reasonProgramOpen, Detail: open.name})
		return out, nil
	case errors.Is(err, backup.ErrListNetworks):
		out.Checks = append(out.Checks,
			CheckLine{ID: lineSnapshot, Status: lineOK},
			CheckLine{ID: lineNetwork, Status: lineFail, Reason: reasonNetworkUnread, Detail: scrubError(err)})
		return out, nil
	case isDestinationRefusal(err):
		out.Checks = append(out.Checks,
			CheckLine{ID: lineSnapshot, Status: lineOK},
			CheckLine{ID: lineSpace, Status: lineFail, Reason: reasonRefused, Detail: scrubError(err)})
		return out, nil
	case errors.Is(err, errNoDefinition):
		out.Checks = append(out.Checks,
			CheckLine{ID: lineSnapshot, Status: lineFail, Reason: reasonNoDefinition},
			CheckLine{ID: lineSpace, Status: lineSkip, Reason: reasonNoSnapshot})
		return out, nil
	case err != nil:
		out.Checks = append(out.Checks,
			CheckLine{ID: lineSnapshot, Status: lineFail, Detail: scrubError(err)},
			CheckLine{ID: lineSpace, Status: lineSkip, Reason: reasonNoSnapshot})
		return out, nil
	}
	out.Checks = append(out.Checks, CheckLine{ID: lineSnapshot, Status: lineOK, Detail: shortID(scope.snapshotID)})

	plan, measured, err := s.previewRestore(ctx, scope)
	if err != nil {
		return RestoreCheck{}, err
	}
	out.Checks = append(out.Checks, s.spaceLine(scope, measured, plan.Zvols, plan.Partial || plan.Error != ""))
	if p := scope.program; p != nil {
		line := CheckLine{ID: lineProgram, Status: lineOK, Detail: p.Name}
		if !p.Tried() {
			line.Status, line.Reason = lineSkip, reasonProgramUnseen
		}
		out.Checks = append(out.Checks, line)
	}
	if !scope.download {
		s.definitionChanges(ctx, scope, &plan)
		plan.Networks = s.networksToCreate(ctx, scope)
		plan.Shared = s.sharedFolders(ctx, scope)
		plan.Beside = scope.beside
		plan.BackupFirst = s.backupFirstPlan(ctx, req, scope)
		out.Plan = &plan
	}
	out.Ready = true
	for _, c := range out.Checks {
		if c.Status == lineFail {
			out.Ready = false
		}
	}
	if first := plan.BackupFirst; first != nil && first.Status == lineFail {
		out.Ready = false
	}
	return out, nil
}

// checkStack checks every member the stack restore would restore, each from
// its latest backup the way RestoreStack takes it. The members share the time
// budget of one check, and a folder two members share is left out of the
// warning, since the restore takes both down together.
func (s *Service) checkStack(ctx context.Context, req RestoreCheckRequest) (RestoreCheck, error) {
	members, err := s.prepareRestoreStack(req.Name, req.Source, true)
	if err != nil {
		return RestoreCheck{}, err
	}
	names := make([]string, len(members))
	for i, m := range members {
		names[i] = m.name
	}
	budget := max(previewBudget/time.Duration(len(members)), minMemberBudget)
	out := RestoreCheck{Ready: true, Members: make([]StackMemberCheck, 0, len(members))}
	for _, m := range members {
		res, err := s.CheckRestore(withPreviewBudget(ctx, budget), RestoreCheckRequest{Kind: checkContainer, Name: m.name, SnapshotID: "latest", Source: req.Source})
		if err != nil {
			return RestoreCheck{}, err
		}
		if res.Plan != nil {
			res.Plan.Shared = withoutContainers(res.Plan.Shared, names)
			if plan, err := s.prepareRestore(planOnly(ctx), m.name, "latest", true, req.Source); err == nil {
				res.Plan.DumpOnly = s.memberComesBackEmpty(ctx, m.name, req.Source, plan)
			}
		}
		out.Members = append(out.Members, StackMemberCheck{Name: m.name, Ready: res.Ready, Checks: res.Checks, Plan: res.Plan})
		out.Ready = out.Ready && res.Ready
	}
	folder, err := s.checkStackFolder(withPreviewBudget(ctx, budget), strings.TrimSpace(req.Name), cmp.Or(req.StackDirSource, req.Source), names)
	if err != nil {
		return RestoreCheck{}, err
	}
	if folder != nil {
		out.Members = append(out.Members, *folder)
		out.Ready = out.Ready && folder.Ready
	}
	return out, nil
}

// checkStackFolder checks the restore of a stack's project folder, or returns
// nil for a stack whose backups hold it inside the members.
func (s *Service) checkStackFolder(ctx context.Context, project, source string, members []string) (*StackMemberCheck, error) {
	d, err := s.latestStackDir(ctx, project, source)
	if err != nil {
		return &StackMemberCheck{Name: project, Checks: []CheckLine{{ID: lineRepository, Status: lineFail, Detail: scrubError(err)}}}, nil
	}
	if !d.found || len(d.snap.Paths) == 0 {
		return nil, nil
	}
	dir := d.snap.Paths[0]
	lines := []CheckLine{{ID: lineSnapshot, Status: lineOK, Detail: shortID(d.snap.ID)}}
	if err := s.guardStackDir(project, d); err != nil {
		lines = append(lines, CheckLine{ID: lineSpace, Status: lineFail, Reason: reasonRefused, Detail: scrubError(err)})
		return &StackMemberCheck{Name: s.toHostPath(dir), Checks: lines}, nil
	}
	scope := restoreScope{
		ref: repoRef{d.repo, d.mode}, snapshotID: d.snap.ID, inPlace: true, written: []string{dir},
		steps: []restic.PreviewStep{{SnapshotID: d.snap.ID, Subtree: dir, Target: dir}},
	}
	plan, measured, err := s.previewRestore(ctx, scope)
	if err != nil {
		return nil, err
	}
	space := s.spaceLine(scope, measured, nil, plan.Partial || plan.Error != "")
	plan.Definition = []DefinitionChange{}
	plan.Shared = withoutContainers(s.sharedFolders(ctx, scope), members)
	return &StackMemberCheck{Name: s.toHostPath(dir), Ready: space.Status != lineFail, Checks: append(lines, space), Plan: &plan}, nil
}

// withoutContainers drops the named containers from each shared folder, and a
// folder no other container is left on.
func withoutContainers(shared []SharedFolder, names []string) []SharedFolder {
	out := shared[:0]
	for _, f := range shared {
		f.Containers = slices.DeleteFunc(f.Containers, func(c string) bool { return slices.Contains(names, c) })
		if len(f.Containers) > 0 {
			out = append(out, f)
		}
	}
	return out
}

// probeLines reads `restic cat config`: a wrong key still proves the
// repository answered.
func probeLines(err error, mode restic.Mode) (CheckLine, CheckLine) {
	repo := CheckLine{ID: lineRepository, Status: lineOK}
	key := CheckLine{ID: lineKey, Status: lineOK}
	if !mode.Encrypted {
		key.Reason = reasonUnencrypted
	}
	switch {
	case err == nil:
	case errors.Is(err, restic.ErrWrongPassword):
		key.Status, key.Detail = lineFail, scrubError(err)
	default:
		repo.Status, repo.Detail = lineFail, scrubError(err)
		key.Status, key.Reason = lineSkip, reasonNoRepo
	}
	return repo, key
}

// isDestinationRefusal reports the refusals of the destination guards, which
// say the target cannot take the restore rather than that the backup is wrong.
func isDestinationRefusal(err error) bool {
	var dest *restoreDestErr
	if errors.As(err, &dest) {
		return true
	}
	code, ok := zfsRefusalCode(err)
	return ok && (code == "destination-not-mounted" || code == "not-enough-space")
}

// checkSection is the section whose restore folder a check of kind writes into.
func checkSection(kind string) string {
	switch kind {
	case checkContainerFiles, checkContainerTo:
		return "containers"
	case checkFileSet, checkFileSetFiles:
		return "files"
	case checkZFS:
		return zfsDomain
	}
	return ""
}

// restoreCheckRepo resolves only the repository a restore reads, so a check
// can say whether it answers before the preparation that needs it runs.
func (s *Service) restoreCheckRepo(req RestoreCheckRequest) (repoRef, error) {
	if req.Kind == checkForeign {
		sess, err := s.foreignSession(req.Session)
		if err != nil {
			return repoRef{}, err
		}
		return repoRef{repo: sess.repo, mode: sess.mode}, nil
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return repoRef{}, fmt.Errorf("read settings: %w", err)
	}
	var domain, repo string
	switch req.Kind {
	case checkContainer, checkContainerFiles, checkContainerTo, checkDBImport:
		domain = "containers"
		repo, err = s.containerRepoForName(settings, req.Name, req.Source)
	case checkVM:
		domain = "vms"
		repo, err = s.vmRepoForName(settings, req.Name, req.Source)
	case checkFileSet, checkFileSetFiles:
		domain = "files"
		set, gErr := s.store.GetFileSet(req.Name)
		if gErr != nil {
			return repoRef{}, errFileSetNotFound
		}
		repo, err = s.fileSetRepoFor(settings, set, req.Source)
	case checkZFS:
		domain = zfsDomain
		d, gErr := s.store.GetZFSDataset(req.Name)
		if gErr != nil {
			return repoRef{}, fmt.Errorf("zfs restore: load dataset: %w", gErr)
		}
		repo, err = s.zfsDatasetRepoFor(settings, d, req.Source)
	case checkFlash:
		domain = "flash"
		repo, err = s.repoFor(settings, domain, req.Source)
	case checkConfig:
		domain = "config"
		repo, err = s.repoFor(settings, domain, req.Source)
	}
	if err != nil {
		return repoRef{}, err
	}
	return repoRef{repo: repo, mode: s.repoModeFor(settings, domain, req.Source, repo)}, nil
}

// restoreCheckScope prepares the restore the way its own endpoint does, under
// a planOnly context, and reads the scope off the plan.
func (s *Service) restoreCheckScope(ctx context.Context, req RestoreCheckRequest) (restoreScope, error) {
	switch req.Kind {
	case checkContainer:
		if req.Target == targetBeside {
			plan, err := s.prepareRestoreBeside(ctx, req.Name, req.SnapshotID, req.Source)
			if err != nil {
				return restoreScope{}, err
			}
			if err := backup.CheckRestoreNetwork(ctx, s.docker, plan.inspect); err != nil {
				return restoreScope{}, err
			}
			return besideContainerScope(plan, req.Name), nil
		}
		plan, err := s.prepareRestore(ctx, req.Name, req.SnapshotID, true, req.Source)
		if err != nil {
			return restoreScope{}, err
		}
		if err := s.guardRecreateOverRunning(ctx, req.Name, plan); err != nil {
			return restoreScope{}, err
		}
		if err := backup.CheckRestoreNetwork(ctx, s.docker, plan.inspect); err != nil {
			return restoreScope{}, err
		}
		return containerScope(plan, req.Name), nil
	case checkContainerFiles:
		plan, err := s.prepareRestoreFiles(ctx, req.Name, req.Source, req.SnapshotID, req.Paths, req.TargetPath, true)
		if err != nil {
			return restoreScope{}, err
		}
		sc := restoreScope{ref: repoRef{plan.repo, plan.mode}, snapshotID: plan.snapshotID, owner: req.Name, inPlace: plan.resolved == ""}
		for i, p := range pickedSteps(plan.paths, sc.inPlace) {
			sc.steps = append(sc.steps, p.previewStep(plan.snapshotID, plan.target))
			if sc.inPlace {
				sc.written = append(sc.written, plan.paths[i])
			}
		}
		return sc, nil
	case checkContainerTo:
		plan, err := s.prepareRestoreToPath(ctx, req.Name, req.Source, req.SnapshotID, req.TargetPath)
		if err != nil {
			return restoreScope{}, err
		}
		return restoreScope{
			ref: repoRef{plan.repo, plan.mode}, snapshotID: plan.snapshotID, owner: req.Name,
			steps: []restic.PreviewStep{{SnapshotID: plan.snapshotID, Target: plan.target, Include: "/"}},
		}, nil
	case checkVM:
		if req.Target == targetBeside {
			plan, err := s.prepareRestoreVMBeside(ctx, req.Name, req.SnapshotID, req.Source)
			if err != nil {
				return restoreScope{}, err
			}
			return s.besideVMScope(plan), nil
		}
		plan, err := s.prepareRestoreVM(ctx, req.Name, req.SnapshotID, true, req.Source)
		if err != nil {
			return restoreScope{}, err
		}
		return vmScope(plan, req.Name), nil
	case checkFileSet:
		if req.Target == targetBeside {
			plan, err := s.prepareRestoreFileSetBeside(ctx, req.Name, req.SnapshotID, req.Source)
			if err != nil {
				return restoreScope{}, err
			}
			return s.besideFileSetScope(plan), nil
		}
		plan, err := s.prepareRestoreFileSet(ctx, req.Name, req.SnapshotID, req.Source, req.TargetPath, true)
		if err != nil {
			return restoreScope{}, err
		}
		return fileSetScope(plan), nil
	case checkFileSetFiles:
		plan, err := s.prepareRestoreFileSetFiles(ctx, req.Name, req.Source, req.SnapshotID, req.Paths, req.TargetPath, true)
		if err != nil {
			return restoreScope{}, err
		}
		return fileSetFilesScope(plan), nil
	case checkZFS:
		zreq := req.ZFS
		// The confirmations are the dialog's own gates, not something a check
		// can fail on.
		zreq.Confirm, zreq.SafetyOffConfirm = true, true
		plan, _, err := s.prepareRestoreZFS(ctx, req.Name, req.Source, zreq)
		if err != nil {
			return restoreScope{}, err
		}
		return zfsScope(plan), nil
	case checkForeign:
		return s.foreignScope(ctx, req)
	case checkFlash, checkConfig:
		return s.selfScope(ctx, req)
	default:
		return s.dbImportScope(ctx, req)
	}
}

// containerScope mirrors backup.RestoreContainer: each appdata path back onto
// itself, or each remapped subtree into its destination.
func containerScope(plan containerRestorePlan, name string) restoreScope {
	in := plan.inspect
	sc := restoreScope{ref: repoRef{plan.repo, plan.mode}, snapshotID: plan.snapshotID, owner: name, inPlace: true, container: &in, leftOut: plan.leftOut}
	switch {
	case plan.recreateOnly:
	case len(plan.restoreDirs) > 0:
		for _, d := range plan.restoreDirs {
			sc.steps = append(sc.steps, restic.PreviewStep{SnapshotID: plan.snapshotID, Subtree: d.Subtree, Target: d.Target})
			sc.written = append(sc.written, d.Target)
		}
	default:
		for _, p := range plan.appdataPaths {
			sc.steps = append(sc.steps, restic.PreviewStep{SnapshotID: plan.snapshotID, Subtree: p, Target: p})
			sc.written = append(sc.written, p)
		}
	}
	return sc
}

// vmScope mirrors backup.RestoreVM, which restores the folder of each disk.
// The NVRAM and TPM state travel over SSH and have no dry run.
func vmScope(plan vmRestorePlan, name string) restoreScope {
	sc := restoreScope{ref: repoRef{plan.repo, plan.mode}, snapshotID: plan.snapshotID, inPlace: true, vmName: name, vmXML: plan.domainXML, zvols: plan.blockDisks}
	if len(plan.images) > 0 {
		sc.images = plan.images
		for _, img := range plan.images {
			if dir := path.Dir(img.Target); !slices.Contains(sc.written, dir) {
				sc.written = append(sc.written, dir)
			}
		}
		return sc
	}
	if len(plan.restoreDirs) > 0 {
		for _, d := range plan.restoreDirs {
			sc.steps = append(sc.steps, restic.PreviewStep{SnapshotID: plan.snapshotID, Subtree: d.Subtree, Target: d.Target})
			sc.written = append(sc.written, d.Target)
		}
		return sc
	}
	seen := map[string]bool{}
	for _, p := range plan.diskPaths {
		dir := path.Dir(p)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		sc.steps = append(sc.steps, restic.PreviewStep{SnapshotID: plan.snapshotID, Subtree: dir, Target: dir})
		sc.written = append(sc.written, dir)
	}
	return sc
}

// fileSetScope mirrors runRestoreFileSet.
func fileSetScope(plan fileSetRestorePlan) restoreScope {
	sc := restoreScope{ref: repoRef{plan.repo, plan.mode}, snapshotID: plan.snapshotID, program: plan.program, setAside: plan.aside}
	switch {
	case plan.inPlace != "":
		sc.inPlace = true
		sc.written = []string{plan.inPlace}
		sc.steps = []restic.PreviewStep{{SnapshotID: plan.snapshotID, Subtree: plan.inPlace, Target: plan.inPlace}}
	case plan.subtree != "":
		sc.steps = []restic.PreviewStep{{SnapshotID: plan.snapshotID, Subtree: plan.subtree, Target: plan.subtreeTarget()}}
	default:
		sc.steps = []restic.PreviewStep{{SnapshotID: plan.snapshotID, Target: plan.target, Include: "/"}}
	}
	return sc
}

// fileSetFilesScope mirrors runRestoreFileSetFiles.
func fileSetFilesScope(plan fileSetFilesRestorePlan) restoreScope {
	sc := restoreScope{ref: repoRef{plan.repo, plan.mode}, snapshotID: plan.snapshotID, inPlace: plan.target == "", program: plan.program}
	target := plan.target
	if sc.inPlace {
		target = "/"
		sc.written = append(sc.written, plan.paths...)
	}
	for _, p := range pickedSteps(plan.paths, sc.inPlace) {
		sc.steps = append(sc.steps, p.previewStep(plan.snapshotID, target))
	}
	return sc
}

// zfsScope mirrors restoreZFSStep.
func zfsScope(plan zfsRestorePlan) restoreScope {
	sc := restoreScope{ref: repoRef{plan.repo, plan.mode}, snapshotID: plan.snapshotID, inPlace: plan.inPlace, newDataset: plan.newDataset}
	excludes := make([]string, len(plan.covered))
	for i, c := range plan.covered {
		excludes[i] = restic.EscapeGlob(c)
	}
	for _, step := range plan.steps {
		if plan.inPlace {
			sc.written = append(sc.written, step.target)
		}
		if len(plan.paths) == 0 {
			sc.steps = append(sc.steps, restic.PreviewStep{SnapshotID: step.snapshotID, Target: step.target, Excludes: excludes})
			continue
		}
		for _, p := range pickedSteps(plan.paths, plan.inPlace) {
			sc.steps = append(sc.steps, p.previewStep(step.snapshotID, step.target))
		}
	}
	return sc
}

// foreignScope prepares a restore out of another instance's repository the
// way prepareForeignRestore does, without adopting its recipe.
func (s *Service) foreignScope(ctx context.Context, req RestoreCheckRequest) (restoreScope, error) {
	if !foreignItemNameOK(req.Domain, req.Name) {
		return restoreScope{}, errors.New("invalid item name")
	}
	sess, err := s.foreignSession(req.Session)
	if err != nil {
		return restoreScope{}, err
	}
	if req.ToFolder {
		return s.foreignExtractScope(ctx, sess, req)
	}
	ref := repoRef{repo: sess.repo, mode: sess.mode}
	switch req.Domain {
	case "containers":
		tg, err := s.foreignContainerTarget(sess, req.Name)
		if err != nil {
			return restoreScope{}, err
		}
		destBase, err := s.foreignContainerDestBase(req.TargetPath)
		if err != nil {
			return restoreScope{}, err
		}
		plan, err := s.prepareRestoreForTarget(ctx, ref, req.Name, req.SnapshotID, tg, tagIdentity("container:"+req.Name), destBase, req.Overwrite)
		if err != nil {
			return restoreScope{}, err
		}
		if err := s.placeOnNetwork(ctx, &plan, req.Network); err != nil {
			return restoreScope{}, err
		}
		return containerScope(plan, req.Name), nil
	case "vms":
		tg, err := s.foreignVMTarget(sess, req.Name)
		if err != nil {
			return restoreScope{}, err
		}
		destBase, err := s.foreignVMDestBase(req.TargetPath)
		if err != nil {
			return restoreScope{}, err
		}
		plan, err := s.prepareRestoreVMForTarget(ctx, ref, req.Name, req.SnapshotID, tg, tagIdentity("vm:"+req.Name), destBase, req.ZvolPool)
		if err != nil {
			return restoreScope{}, err
		}
		return vmScope(plan, req.Name), nil
	case "files":
		if len(req.Paths) > 0 {
			plan, err := s.prepareForeignFileSetFilesRestore(ctx, sess, req.Name, req.SnapshotID, req.TargetPath, req.Paths)
			if err != nil {
				return restoreScope{}, err
			}
			return fileSetFilesScope(plan), nil
		}
		plan, err := s.prepareForeignFileSetRestore(ctx, sess, req.Name, req.SnapshotID, req.TargetPath)
		if err != nil {
			return restoreScope{}, err
		}
		return fileSetScope(plan), nil
	case zfsDomain:
		plan, err := s.prepareForeignZFSRestore(ctx, sess, req.Name, req.SnapshotID, req.TargetPath, req.Paths, req.WholeTree)
		if err != nil {
			return restoreScope{}, err
		}
		return zfsScope(plan), nil
	default:
		return restoreScope{}, errors.New("unknown domain (must be containers, vms, files or zfs)")
	}
}

// selfScope covers the two restores of the server's own data: the flash
// backup, which only downloads, and the configuration, which is staged in the
// data folder and swapped in on the next start.
func (s *Service) selfScope(ctx context.Context, req RestoreCheckRequest) (restoreScope, error) {
	ref, err := s.restoreCheckRepo(req)
	if err != nil {
		return restoreScope{}, err
	}
	snaps, err := s.engine.Snapshots(ctx, ref.repo, ref.mode)
	if err != nil {
		return restoreScope{}, err
	}
	if req.Kind == checkFlash {
		id, err := resolveFlashSnapshot(snaps, req.SnapshotID)
		return restoreScope{ref: ref, snapshotID: id, download: true}, err
	}
	id, err := resolveConfigSnapshot(snaps, req.SnapshotID)
	if err != nil {
		return restoreScope{}, err
	}
	sc := restoreScope{ref: ref, snapshotID: id, fixedAt: s.cfg.DataDir, fixedNeed: -1}
	for _, sn := range snaps {
		if sn.ID == id {
			if bytes, err := s.snapshotSize(ctx, ref.repo, sn, ref.mode); err == nil {
				sc.fixedNeed = bytes
			}
			break
		}
	}
	return sc, nil
}

// dbImportScope reads an import plan. The previous data folder is set aside,
// not deleted, so the import needs room for the whole dump next to it.
func (s *Service) dbImportScope(ctx context.Context, req RestoreCheckRequest) (restoreScope, error) {
	plan, err := s.prepareImportDBDump(ctx, req.Name, req.Source, req.SnapshotID)
	if err != nil {
		return restoreScope{}, err
	}
	return restoreScope{
		ref: repoRef{plan.src.repo, plan.src.mode}, snapshotID: plan.dump.view.ID, owner: req.Name, inPlace: true,
		written: []string{plan.dataDir}, fixedNeed: plan.dump.view.Bytes, fixedAt: plan.dataDir,
	}, nil
}
