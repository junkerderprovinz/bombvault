package api

import (
	"context"
	"log"

	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// includeNewContainers puts the containers without an entry into the schedule
// while new ones are backed up on their own. The entry is written as soon as a
// container is seen, so a later change to it finds it in the schedule.
func (s *Service) includeNewContainers(ctx context.Context, infos []dockercli.ContainerInfo) {
	settings, err := s.store.GetSettings()
	if err != nil || !settings.IncludeNewContainers {
		return
	}
	s.newContainersMu.Lock()
	defer s.newContainersMu.Unlock()
	targets, err := s.store.ListTargets()
	if err != nil {
		log.Printf("api: new containers: %v", err)
		return
	}
	declined, err := s.store.DeclinedBackups()
	if err != nil {
		log.Printf("api: new containers: %v", err)
		return
	}
	known := map[string]bool{"": true, s.selfContainerName(ctx): true}
	for _, t := range targets {
		known[t.ContainerName] = true
	}
	for _, c := range infos {
		if known[c.Name] || declined[store.BackupEntry{Kind: "container", Key: c.Name}] || passingContainer(c) {
			continue
		}
		in, err := s.docker.Inspect(ctx, c.ID)
		if err != nil {
			log.Printf("api: new containers: inspect %q: %v", c.Name, err) //nolint:gosec // G706: %q-quoted
			continue
		}
		if in.HostConfig.AutoRemove {
			continue
		}
		if err := s.SetInclude(ctx, c.Name, true); err != nil {
			log.Printf("api: new containers: %q: %v", c.Name, err) //nolint:gosec // G706: %q-quoted
			continue
		}
		log.Printf("api: %q is new and in the schedule from now on", c.Name) //nolint:gosec // G706: %q-quoted
	}
}

// passingContainer reports whether a container is there for a moment only: a
// copy a restore or a start test made, or a one-off run of a compose service.
func passingContainer(c dockercli.ContainerInfo) bool {
	return c.Labels[restoredFromLabel] != "" || c.Labels[dockercli.StartTestLabel] != "" ||
		c.Labels["com.docker.compose.oneoff"] == "True"
}

// IncludeNewContainers looks for new containers ahead of a scheduled round.
func (s *Service) IncludeNewContainers(ctx context.Context) {
	settings, err := s.store.GetSettings()
	if err != nil || !settings.IncludeNewContainers {
		return
	}
	infos, err := s.docker.List(ctx)
	if err != nil {
		log.Printf("api: new containers: %v", err)
		return
	}
	s.includeNewContainers(ctx, infos)
}
