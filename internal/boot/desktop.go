package boot

import (
	"context"
	"log"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/conditions"
	"github.com/junkerderprovinz/bombvault/internal/notify"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// FolderScheduler is the scheduler of an instance on a computer: the folder
// sets and the disk sets, their retention and off-site copies, the restore
// drills, the digest and the overdue watchdog. A scheduled backup waits at
// gate while the computer is unfit to start one, and ends without a run once
// ctx does.
func FolderScheduler(ctx context.Context, svc *api.Service, st *store.Repo, gate *conditions.Gate) *schedule.Scheduler {
	rounds := api.NewScheduledRounds()
	scheduler := schedule.New(nil, st.ListTargetsScheduleOrder)
	scheduler.SetHealthchecksAggregator(
		func(domain string) {
			rounds.Begin(domain)
			svc.ScheduledHealthchecksStart(context.Background(), domain)
		},
		func(domain string, attempted, failed int, failures []schedule.ItemFailure) {
			rctx := rounds.End(domain)
			svc.ScheduledHealthchecksResult(rctx, domain, attempted, failed)
			svc.ScheduledNotifyResult(rctx, domain, attempted, failed, failures)
		},
	)
	scheduler.SetFilesJob(heldJob(ctx, gate, "files", func(id string) error {
		bctx := api.WithBulkReplicateSuppressed(notify.WithMessagesSuppressed(notify.WithHealthchecksSuppressed(rounds.Context("files"))))
		_, err := svc.BackupFileSet(bctx, id)
		if api.IsBackupCancelled(err) {
			return nil
		}
		return err
	}), st.ListFileSets)
	scheduler.SetDisksJob(func() error {
		return svc.RunDueDiskSets(ctx, func(id string) error { return gate.Wait(ctx, store.DisksDomain, id) })
	}, svc.NextDiskSetRun)
	scheduler.SetPlannedByHome(svc.PlannedByHome)
	scheduler.SetOffsiteJob(func(domain string) error {
		return svc.ScheduledReplicateOffsite(context.Background(), domain)
	})
	scheduler.SetPruneAfterBulkJob(func(domain string) {
		svc.PruneAfterBulk(context.Background(), domain)
	})
	scheduler.SetOffsiteAfterBulkJob(func(domain string) {
		svc.ReplicateOffsiteAfterBulk(context.Background(), domain)
		svc.TrimResticCache(context.Background())
		svc.MaybeCollectStatsAfterBulk(context.Background(), domain)
	})
	scheduler.SetRunBracket(svc.OpenScheduledRun)
	scheduler.SetDrillJob(func(domain, source, kind string) error {
		_, err := svc.RunRestoreDrill(context.Background(), domain, source, kind, true)
		return err
	})
	scheduler.SetTamperJob(func(domain string) error {
		_, err := svc.RunTamperTest(context.Background(), domain)
		return err
	})
	scheduler.SetAppendOnlyDomains(svc.AppendOnlyDomains)
	scheduler.SetOffsiteInUse(svc.OffsiteInUse)
	scheduler.SetDigestJob(func() error { return svc.SendDigest(context.Background()) })
	// The every-N-days cadences of the drills and the digest read their last
	// run from here, and skip every fire without it.
	scheduler.SetJobRunStore(st)
	scheduler.SetDrillQueue(st)
	scheduler.SetWatchdogJob(func() error { return svc.RunWatchdog(context.Background()) })

	settings, err := st.GetSettings()
	if err != nil {
		log.Printf("scheduler: could not read settings: %v", err)
		return scheduler
	}
	if err := scheduler.ReloadWithGates(settings, schedule.DueGates{Files: schedule.FilesDueGate(st)}); err != nil {
		log.Printf("scheduler: initial reload failed: %v", err)
	}
	return scheduler
}

// heldJob is backup behind gate: it waits while the computer is unfit, and
// returns without backing up once ctx ends, which is no failure of the round.
func heldJob(ctx context.Context, gate *conditions.Gate, domain string, backup func(id string) error) func(id string) error {
	return func(id string) error {
		if gate.Wait(ctx, domain, id) != nil {
			return nil
		}
		return backup(id)
	}
}

// heldWaits lists what gate holds back as the waiting list of the page
// shows it, with each folder or disk set by its name.
func heldWaits(gate *conditions.Gate, st *store.Repo) func() []api.IdleWait {
	return func() []api.IdleWait {
		var out []api.IdleWait
		for _, w := range gate.Waiting() {
			name := w.ID
			if set, err := st.GetFileSet(w.ID); err == nil {
				name = set.Name
			} else if set, err := st.GetDiskSet(w.ID); err == nil {
				name = set.Name
			}
			out = append(out, api.IdleWait{Domain: w.Domain, ID: w.ID, Name: name, Reason: string(w.Reason), Since: w.Since.Unix()})
		}
		return out
	}
}

// HoldOnConditions makes svc list what gate holds back among its waiting
// backups.
func HoldOnConditions(svc *api.Service, st *store.Repo, gate *conditions.Gate) {
	svc.SetHeldWaits(heldWaits(gate, st))
}
