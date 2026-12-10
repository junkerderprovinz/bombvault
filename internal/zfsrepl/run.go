package zfsrepl

import (
	"cmp"
	"context"
	"log"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/zfs"
)

// Run replicates one entry. It takes one recursive replica snapshot on the
// source and brings every member up to it on the target, one at a time. The
// error is for a run that could not start; how each member fared is in the
// result.
func Run(ctx context.Context, source, target End, e Entry) (Result, error) {
	tree, err := listTree(ctx, source, e.Root)
	if err != nil {
		return Result{}, err
	}
	copies, err := receivedCopies(ctx, source, e.Root)
	if err != nil {
		return Result{}, err
	}
	if copies[e.Root] {
		return Result{}, &Refusal{Code: "received-copy", Detail: e.Root + " is a copy another run replicates here"}
	}
	// One descendant whose name does not fit fails the recursive snapshot of
	// the whole tree, excluded or not.
	for _, d := range tree {
		if !zfs.ReplicaNameFits(d.Name) {
			return Result{}, &Refusal{Code: "name-too-long", Detail: d.Name}
		}
	}
	snap := zfs.ReplicaSnapshotName(e.Now())
	if e.ReserveName != nil {
		var free func()
		snap, free = e.ReserveName(e.Now())
		defer free()
	}
	args, err := zfs.ReplicaSnapshotArgs(e.Root, snap)
	if err != nil {
		return Result{}, err
	}
	var thaw func()
	if e.Freeze != nil {
		if thaw, err = e.Freeze(ctx); err != nil {
			return Result{}, err
		}
	}
	_, err = source.Run(ctx, args)
	if thaw != nil {
		thaw()
	}
	if err != nil {
		return Result{}, &Refusal{Code: "snapshot-failed", Detail: e.Root + "@" + snap, Err: err}
	}

	r := &run{src: source, dst: target, e: e, snap: snap, placeholders: map[string]bool{}, own: map[string]bool{snap: true}}
	for _, p := range e.Placeholders {
		r.placeholders[p] = true
	}
	// Every snapshot of this entry is on its root, so the names there tell
	// its own leftovers on an excluded dataset from another entry's.
	if pts, err := points(ctx, source, e.Root); err == nil {
		for _, p := range snapshots(pts) {
			if zfs.IsReplicaSnapshot(p.Name) {
				r.own[p.Name] = true
			}
		}
	}
	// Whatever the run leaves on the source has to go although it was
	// cancelled, or every cancelled run adds a snapshot that pins blocks.
	cleanup := context.WithoutCancel(ctx)
	res := Result{Snapshot: snap}
	for _, d := range tree {
		switch {
		case RestoreLanding(d.Name, e.Root):
			r.destroyNew(cleanup, d.Name)
		case excluded(d.Name, e.Excluded):
			r.sweepExcluded(cleanup, d.Name)
		case copies[d.Name]:
			// Sending it on would add a snapshot its source does not know and
			// thin the history that source still needs.
			r.sweepExcluded(cleanup, d.Name)
			r.finished(&res, MemberResult{Dataset: d.Name, Target: r.target(d.Name), Code: "received-copy", Err: &Refusal{Code: "received-copy", Detail: d.Name}})
		case ctx.Err() != nil:
			r.destroyNew(cleanup, d.Name)
			r.finished(&res, MemberResult{Dataset: d.Name, Target: r.target(d.Name), Code: "not-reached", Err: ctx.Err()})
		default:
			r.finished(&res, r.member(ctx, d))
		}
	}
	res.Created = r.created
	return res, nil
}

type run struct {
	src, dst     End
	e            Entry
	snap         string
	placeholders map[string]bool
	created      []string
	own          map[string]bool
}

func (r *run) target(dataset string) string { return r.e.TargetBase + "/" + dataset }

func (r *run) finished(res *Result, m MemberResult) {
	res.Members = append(res.Members, m)
	if r.e.Finished != nil {
		r.e.Finished(m)
	}
}

func (r *run) member(ctx context.Context, d zfs.ListEntry) MemberResult {
	m := MemberResult{
		Dataset: d.Name,
		Target:  r.target(d.Name),
		Volume:  d.Type == "volume",
		Raw:     d.Encryption != "off",
	}
	src, tgt, sent, err := r.replicate(ctx, &m)
	if err != nil {
		m.Code, m.Err = Code(err), err
		if ctx.Err() != nil {
			m.Code = "not-reached"
		}
		// A stream that merely stopped leaves a partial receive for the next
		// run to resume. Any other failure with one on the target keeps its
		// cause, which the next run would run into again.
		if r.keepOrDrop(context.WithoutCancel(ctx), m, sent) && (m.Code == "zfs-error" || m.Code == "not-reached") {
			m.Code = "stream-cut"
		}
		log.Printf("zfs replica: %s to %s failed: %v", m.Dataset, m.Target, err)
		return m
	}
	if r.e.Mount && !m.Volume {
		m.Mount = r.mount(context.WithoutCancel(ctx), m.Target)
	}
	r.clear(context.WithoutCancel(ctx), m.Dataset, src)
	// A target that prunes itself does so after this receive, so a bookmark
	// whose snapshot it drops now goes with the next run.
	if _, self := r.dst.(SelfPruning); !self {
		m.Pruned = r.prune(ctx, m.Target, tgt)
	}
	r.pruneBookmarks(context.WithoutCancel(ctx), m.Dataset, src, tgt, m.Pruned)
	return m
}

// replicate brings one member up to the run's snapshot and returns the replica
// points both sides had for the housekeeping after it. sent reports whether
// the stream towards the snapshot started, also when it then failed.
func (r *run) replicate(ctx context.Context, m *MemberResult) (src, tgt []zfs.ReplicaPoint, sent bool, err error) {
	if src, err = points(ctx, r.src, m.Dataset); err != nil {
		return nil, nil, false, err
	}
	fresh, ok := find(src, r.snap)
	if !ok {
		return nil, nil, false, &Refusal{Code: "snapshot-failed", Detail: m.Dataset + "@" + r.snap + " is not on the source"}
	}
	m.GUID = fresh.GUID

	view, err := r.view(ctx, m.Target)
	if err != nil {
		return nil, nil, false, err
	}
	if view.inUse {
		return nil, nil, false, &Refusal{Code: "target-written", Detail: m.Target + " is mounted writable"}
	}
	if view.token != "" {
		if view, err = r.resume(ctx, m, view, src); err != nil {
			return nil, nil, false, err
		}
	}

	send := zfs.SendSpec{Member: m.Dataset, Snap: r.snap, Raw: m.Raw}
	recv := zfs.ReceiveSpec{Target: m.Target, Volume: m.Volume}
	base, newer := commonBase(src, view.snaps, r.snap)
	switch {
	case !view.exists:
		recv.Full = true
		if m.Dataset == r.e.Root {
			if err := r.ensureParents(ctx, path.Dir(m.Target)); err != nil {
				return nil, nil, false, err
			}
		}
	case base != nil:
		send.Base, send.FromBookmark = base.Name, base.Bookmark
	case len(view.snaps) == 0 && r.placeholders[m.Target]:
		recv.Full, recv.Replace = true, true
	default:
		return nil, nil, false, &Refusal{Code: "no-common-base", Detail: m.Target + " shares no replica snapshot with " + m.Dataset}
	}
	m.Base, m.FromBookmark = send.Base, send.FromBookmark

	sendArgs, err := zfs.SendArgs(send)
	if err != nil {
		return nil, nil, false, err
	}
	estArgs, err := zfs.EstimateArgs(send)
	if err != nil {
		return nil, nil, false, err
	}
	recvArgs, err := zfs.ReceiveArgs(recv)
	if err != nil {
		return nil, nil, false, err
	}
	n, err := r.stream(ctx, m.Dataset, sendArgs, recvArgs, estimate(ctx, r.src, estArgs))
	m.Bytes += n
	if err != nil {
		// zfs says the same for a newer snapshot and for writes. With a newer
		// snapshot the way out is rolling the target back to the base, so the
		// error names it. Writes are someone's work and no such advice applies.
		if send.Base != "" && Code(err) == "target-changed" {
			if newer {
				err = &Refusal{Code: "target-changed", Detail: m.Target + " holds snapshots newer than " + m.Target + "@" + send.Base, Err: err}
			} else {
				err = writtenTo(m.Target, err)
			}
		}
		return nil, nil, true, err
	}

	if tgt, err = r.landed(ctx, m.Target, fresh); err != nil {
		return nil, nil, true, err
	}
	m.Snapshot = r.snap
	if err := r.anchor(ctx, m.Dataset, r.snap); err != nil {
		return nil, nil, true, err
	}
	return src, tgt, true, nil
}

// resume finishes the stream an earlier run left on the target. A token whose
// snapshot is gone from the source, or that does not stand for a stream of this
// member, is dropped with receive -A, and the member carries on from what the
// target holds then.
func (r *run) resume(ctx context.Context, m *MemberResult, view targetView, src []zfs.ReplicaPoint) (targetView, error) {
	sendArgs, err := zfs.ResumeSendArgs(view.token)
	if err != nil {
		return view, err
	}
	estArgs, err := zfs.EstimateResumeArgs(view.token)
	if err != nil {
		return view, err
	}
	recvArgs, err := zfs.ReceiveArgs(zfs.ReceiveSpec{Target: m.Target, Full: len(view.snaps) == 0, Volume: m.Volume})
	if err != nil {
		return view, err
	}
	// The target hands out the token, so the source reads what it stands for
	// before it sends anything: another dataset, or an encrypted member without
	// the raw flag, would stream data the target must never see.
	out, err := r.src.Run(ctx, estArgs)
	foreign := ""
	if err == nil {
		if foreign = tokenMismatch(out, *m, src); foreign == "" {
			total, _ := zfs.ParseEstimate(out)
			var n int64
			n, err = r.stream(ctx, m.Dataset, sendArgs, recvArgs, total)
			m.Bytes += n
		}
	}
	switch {
	case foreign != "":
		log.Printf("zfs replica: the interrupted stream into %s is no stream of %s, dropping it: %s", m.Target, m.Dataset, foreign)
	case err == nil:
		m.Resumed = true
	case Code(err) == "resume-token-stale":
		log.Printf("zfs replica: the interrupted stream into %s cannot be resumed, dropping it: %v", m.Target, err)
	case Code(err) == "target-changed":
		return view, writtenTo(m.Target, err)
	default:
		return view, err
	}
	if !m.Resumed {
		abort, err := zfs.AbortReceiveArgs(m.Target)
		if err != nil {
			return view, err
		}
		if _, err := r.dst.Run(ctx, abort); err != nil {
			return view, err
		}
	}
	if view, err = r.view(ctx, m.Target); err != nil {
		return view, err
	}
	// The resumed snapshot is the base of what follows. Its bookmark keeps it
	// one if the snapshot goes before the next run.
	if m.Resumed {
		if last, ok := newestReplica(view.snaps); ok {
			if p, ok := find(src, last.Name); ok && p.GUID == last.GUID {
				if err := bookmarkOn(ctx, r.src, m.Dataset, last.Name); err != nil {
					log.Printf("zfs replica: bookmarking %s@%s failed: %v", m.Dataset, last.Name, err)
				}
			}
		}
	}
	return view, nil
}

// tokenMismatch reads the token's contents off a resumed dry run and says why
// they are not a stream of m towards one of its replica snapshots, "" when they
// are.
func tokenMismatch(out string, m MemberResult, src []zfs.ReplicaPoint) string {
	fields := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), " = "); ok {
			fields[k] = v
		}
	}
	ds, snap, _ := strings.Cut(fields["toname"], "@")
	if ds != m.Dataset || !zfs.IsReplicaSnapshot(snap) {
		return "it continues " + strconv.Quote(fields["toname"])
	}
	to, ok := find(src, snap)
	if !ok || to.Bookmark || "0x"+strconv.FormatUint(to.GUID, 16) != fields["toguid"] {
		return "its guid is not that of " + m.Dataset + "@" + snap
	}
	if from, ok := fields["fromguid"]; ok && !slices.ContainsFunc(src, func(p zfs.ReplicaPoint) bool {
		return zfs.IsReplicaSnapshot(p.Name) && "0x"+strconv.FormatUint(p.GUID, 16) == from
	}) {
		return "it starts from no replica snapshot of " + m.Dataset
	}
	if _, raw := fields["rawok"]; raw != m.Raw {
		return "its raw flag does not match the member's encryption"
	}
	return ""
}

func writtenTo(target string, err error) error {
	return &Refusal{Code: "target-written", Detail: target + " changed since its newest snapshot", Err: err}
}

type targetView struct {
	exists bool
	inUse  bool
	token  string
	snaps  []zfs.ReplicaPoint
}

func (r *run) view(ctx context.Context, target string) (targetView, error) {
	st, err := state(ctx, r.dst, target)
	if zfs.IsNotFound(err) {
		return targetView{}, nil
	}
	if err != nil {
		return targetView{}, err
	}
	pts, err := points(ctx, r.dst, target)
	if err != nil {
		return targetView{}, err
	}
	return targetView{exists: true, inUse: st.InUse(), token: st.ResumeToken, snaps: snapshots(pts)}, nil
}

// ensureParents creates the missing levels above the entry's root on the
// target, top down, so each one is known to be BombVault's own.
func (r *run) ensureParents(ctx context.Context, dataset string) error {
	var missing []string
	for d := dataset; ; d = path.Dir(d) {
		_, err := state(ctx, r.dst, d)
		if err == nil {
			break
		}
		if !zfs.IsNotFound(err) || !strings.Contains(d, "/") {
			return err
		}
		missing = append(missing, d)
	}
	for i := len(missing) - 1; i >= 0; i-- {
		args, err := zfs.CreateParentArgs(missing[i], r.e.Owner)
		if err != nil {
			return err
		}
		if _, err := r.dst.Run(ctx, args); err != nil {
			return err
		}
		r.created = append(r.created, missing[i])
		r.placeholders[missing[i]] = true
	}
	return nil
}

// landed checks that the target holds the snapshot the source sent, by guid,
// because only that proves the stream arrived whole.
func (r *run) landed(ctx context.Context, target string, sent zfs.ReplicaPoint) ([]zfs.ReplicaPoint, error) {
	pts, err := points(ctx, r.dst, target)
	if err != nil {
		return nil, err
	}
	if p, ok := find(pts, sent.Name); !ok || p.Bookmark || p.GUID != sent.GUID {
		return nil, &Refusal{Code: "zfs-error", Detail: target + "@" + sent.Name + " is not on the target after the receive"}
	}
	return snapshots(pts), nil
}

// anchor makes the member's new snapshot the base of its next run: a bookmark
// that survives the snapshot, and a hold so nobody destroys it by accident.
func (r *run) anchor(ctx context.Context, dataset, snap string) error {
	if err := bookmarkOn(ctx, r.src, dataset, snap); err != nil {
		return err
	}
	args, err := zfs.HoldArgs(dataset, snap)
	if err != nil {
		return err
	}
	_, err = r.src.Run(ctx, args)
	return ignore(err, zfs.IsExists)
}

// keepOrDrop decides about a failed member's new snapshot on the source. It
// stays while the target holds it or may still resume towards it, which only
// a stream that started towards it can have left, and goes otherwise, so a
// member that keeps failing does not pile up snapshots. It reports whether the
// target holds a partial receive.
func (r *run) keepOrDrop(ctx context.Context, m MemberResult, sent bool) (resumable bool) {
	if !sent {
		r.destroyNew(ctx, m.Dataset)
	}
	view, err := r.view(ctx, m.Target)
	if err != nil {
		if sent {
			log.Printf("zfs replica: keeping %s@%s, the target could not be read: %v", m.Dataset, r.snap, err)
		}
		return false
	}
	if view.token != "" {
		return true
	}
	if _, ok := find(view.snaps, r.snap); sent && !ok {
		r.destroyNew(ctx, m.Dataset)
	}
	return false
}

// sweepExcluded removes this entry's replica snapshots from an excluded
// dataset, the run's own and any a run that stopped early left there. Another
// entry's names stay, and so does a held one: the base of a dataset this entry
// replicated before it was excluded.
func (r *run) sweepExcluded(ctx context.Context, dataset string) {
	pts, err := points(ctx, r.src, dataset)
	if err != nil {
		log.Printf("zfs replica: listing the snapshots of %s failed: %v", dataset, err)
		r.destroyNew(ctx, dataset)
		return
	}
	for _, p := range snapshots(pts) {
		if !r.own[p.Name] {
			continue
		}
		args, err := zfs.DestroyReplicaArgs(dataset, p.Name)
		if err == nil {
			_, err = r.src.Run(ctx, args)
		}
		if err = ignore(err, func(err error) bool { return zfs.IsNotFound(err) || zfs.IsBusy(err) }); err != nil {
			log.Printf("zfs replica: removing %s@%s failed: %v", dataset, p.Name, err)
		}
	}
}

func (r *run) destroyNew(ctx context.Context, dataset string) {
	args, err := zfs.DestroyReplicaArgs(dataset, r.snap)
	if err == nil {
		_, err = r.src.Run(ctx, args)
	}
	if err = ignore(err, zfs.IsNotFound); err != nil {
		log.Printf("zfs replica: removing %s@%s failed: %v", dataset, r.snap, err)
	}
}

// clear thins the replica snapshots of a member on the source down to the
// newest Entry.KeepOnSource, the run's own among them. The run's own keeps its
// hold as the base of the next run; the older ones that stay lose theirs, so
// they can be rolled back to or destroyed by hand. Bookmarks stay: they cost
// nothing and are the base once a snapshot is gone. A replica name that is
// neither on the root nor bookmarked here is no snapshot of this entry.
func (r *run) clear(ctx context.Context, dataset string, pts []zfs.ReplicaPoint) {
	var older []zfs.ReplicaPoint
	for _, p := range snapshots(pts) {
		if p.Name != r.snap && zfs.IsReplicaSnapshot(p.Name) && (r.own[p.Name] || bookmarked(pts, p.Name)) {
			older = append(older, p)
		}
	}
	slices.SortStableFunc(older, func(a, b zfs.ReplicaPoint) int { return cmp.Compare(b.CreateTxg, a.CreateTxg) })
	for i, p := range older {
		if err := release(ctx, r.src, dataset, p.Name); err != nil {
			log.Printf("zfs replica: releasing %s@%s failed: %v", dataset, p.Name, err)
			continue
		}
		if i < r.e.KeepOnSource-1 {
			continue
		}
		args, err := zfs.DestroyReplicaArgs(dataset, p.Name)
		if err == nil {
			_, err = r.src.Run(ctx, args)
		}
		if err = ignore(err, zfs.IsNotFound); err != nil {
			log.Printf("zfs replica: removing %s@%s failed: %v", dataset, p.Name, err)
		}
	}
}

// prune applies the entry's retention to the target's replica snapshots of one
// member, which end with the run's own.
func (r *run) prune(ctx context.Context, target string, snaps []zfs.ReplicaPoint) []string {
	names := make([]string, 0, len(snaps))
	for _, p := range snaps {
		names = append(names, p.Name)
	}
	var pruned []string
	for _, name := range Expired(names, r.e.Keep, r.snap, time.Local) {
		args, err := zfs.DestroyReplicaArgs(target, name)
		if err == nil {
			_, err = r.dst.Run(ctx, args)
		}
		if err = ignore(err, zfs.IsNotFound); err != nil {
			log.Printf("zfs replica: pruning %s@%s failed: %v", target, name, err)
			continue
		}
		pruned = append(pruned, name)
	}
	return pruned
}

// pruneBookmarks destroys the source's replica bookmarks that no snapshot left
// on the target shares a guid with, since only such a pair can be the base of
// an increment. The run's own bookmark is newer than src and always stays.
func (r *run) pruneBookmarks(ctx context.Context, dataset string, src, tgt []zfs.ReplicaPoint, pruned []string) {
	kept := make(map[uint64]bool, len(tgt))
	for _, p := range tgt {
		if !slices.Contains(pruned, p.Name) {
			kept[p.GUID] = true
		}
	}
	for _, p := range src {
		if !p.Bookmark || p.Name == r.snap || !zfs.IsReplicaSnapshot(p.Name) || kept[p.GUID] {
			continue
		}
		if err := destroyBookmark(ctx, r.src, dataset, p.Name); err != nil {
			log.Printf("zfs replica: removing the bookmark %s#%s failed: %v", dataset, p.Name, err)
		}
	}
}

func destroyBookmark(ctx context.Context, end End, dataset, name string) error {
	args, err := zfs.DestroyReplicaBookmarkArgs(dataset, name)
	if err != nil {
		return err
	}
	_, err = end.Run(ctx, args)
	return ignore(err, zfs.IsNotFound)
}

// commonBase picks the newest replica point of the source whose guid the
// target holds as a snapshot, the snapshot before its bookmark. newer reports
// whether the target has a snapshot after that one.
func commonBase(src, tgt []zfs.ReplicaPoint, skip string) (base *zfs.ReplicaPoint, newer bool) {
	onTarget := make(map[uint64]uint64, len(tgt))
	var newest uint64
	for _, p := range tgt {
		onTarget[p.GUID] = p.CreateTxg
		newest = max(newest, p.CreateTxg)
	}
	for i := range src {
		p := &src[i]
		if p.Name == skip || !zfs.IsReplicaSnapshot(p.Name) {
			continue
		}
		if _, ok := onTarget[p.GUID]; !ok {
			continue
		}
		if base == nil || p.CreateTxg > base.CreateTxg || (p.CreateTxg == base.CreateTxg && base.Bookmark && !p.Bookmark) {
			base = p
		}
	}
	if base == nil {
		return nil, false
	}
	return base, onTarget[base.GUID] < newest
}

func newestReplica(snaps []zfs.ReplicaPoint) (zfs.ReplicaPoint, bool) {
	var last zfs.ReplicaPoint
	found := false
	for _, p := range snaps {
		if zfs.IsReplicaSnapshot(p.Name) && (!found || p.CreateTxg >= last.CreateTxg) {
			last, found = p, true
		}
	}
	return last, found
}

// find returns the snapshot called name, or its bookmark when the snapshot is
// gone.
func find(pts []zfs.ReplicaPoint, name string) (zfs.ReplicaPoint, bool) {
	var mark zfs.ReplicaPoint
	found := false
	for _, p := range pts {
		if p.Name != name {
			continue
		}
		if !p.Bookmark {
			return p, true
		}
		mark, found = p, true
	}
	return mark, found
}

func bookmarked(pts []zfs.ReplicaPoint, name string) bool {
	return slices.ContainsFunc(pts, func(p zfs.ReplicaPoint) bool { return p.Bookmark && p.Name == name })
}

func snapshots(pts []zfs.ReplicaPoint) []zfs.ReplicaPoint {
	var out []zfs.ReplicaPoint
	for _, p := range pts {
		if !p.Bookmark {
			out = append(out, p)
		}
	}
	return out
}

func excluded(name string, excludes []string) bool {
	for _, ex := range excludes {
		if name == ex || zfs.DescendantOf(name, ex) {
			return true
		}
	}
	return false
}

// ignore drops an error that only says the step was already done.
func ignore(err error, done func(error) bool) error {
	if err != nil && done(err) {
		return nil
	}
	return err
}
