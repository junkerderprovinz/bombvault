package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/virshcli"
	"github.com/junkerderprovinz/bombvault/internal/zfs"
)

// missingPoolErr refuses a foreign VM restore whose zvol disks sit in a ZFS
// pool this server lacks when no pool to use instead was chosen.
type missingPoolErr struct{ name string }

func (e *missingPoolErr) Error() string {
	return fmt.Sprintf("this server has no ZFS pool %q. Choose the pool the disks of the VM should go to", e.name)
}

// missingPoolName returns the pool err refuses over, or "".
func missingPoolName(err error) string {
	var m *missingPoolErr
	if errors.As(err, &m) {
		return m.name
	}
	return ""
}

// restorePools are the pools a VM's disks can be put into. The boot pool of
// TrueNAS is left out: it holds the system, and an update may replace it.
func restorePools(have []zfs.Pool) []zfs.Pool {
	return slices.DeleteFunc(slices.Clone(have), func(p zfs.Pool) bool {
		return p.Name == "boot-pool" || p.Name == "freenas-boot"
	})
}

func hasPool(pools []zfs.Pool, name string) bool {
	return slices.ContainsFunc(pools, func(p zfs.Pool) bool { return p.Name == name })
}

// missingPool returns the first pool of datasets that is not in have, or "".
func missingPool(datasets []string, have []zfs.Pool) string {
	for _, d := range datasets {
		if pool := zvolPool(d); !hasPool(have, pool) {
			return pool
		}
	}
	return ""
}

// zvolPlaces returns where each zvol of the VM name goes on this server. With
// a pool they all go there and keep their path below it. Without one they stay
// where they were, which is refused when this server lacks that pool.
func (s *Service) zvolPlaces(ctx context.Context, name string, datasets []string, pool string) ([]string, error) {
	have, err := s.ZFSLocalPools(ctx)
	if err != nil {
		return nil, fmt.Errorf("restore vm: the ZFS pools of this server could not be read: %w", err)
	}
	pool = strings.TrimSpace(pool)
	if pool == "" {
		if missing := missingPool(datasets, have); missing != "" {
			return nil, &missingPoolErr{name: missing}
		}
		return datasets, nil
	}
	if !hasPool(restorePools(have), pool) {
		return nil, &zvolRebaseErr{msg: fmt.Sprintf("restore vm: this server has no ZFS pool %q for the disks of %q", pool, name)}
	}
	places := make([]string, len(datasets))
	for i, d := range datasets {
		place, ok := virshcli.RebaseZvolDatasetPool(d, pool)
		if !ok {
			return nil, &zvolRebaseErr{msg: fmt.Sprintf("restore vm: %q: the disk %q cannot be put into the pool %q", name, d, pool)}
		}
		if slices.Contains(places[:i], place) {
			return nil, &zvolRebaseErr{msg: fmt.Sprintf("restore vm: two disks of %q would both be written to %q", name, place)}
		}
		places[i] = place
	}
	return places, nil
}

// ForeignVMPools returns the ZFS pool of a foreign VM's zvol disks when this
// server lacks it, together with the pools they can be restored into instead.
// Both are empty when the VM has no zvols or its pool exists here.
func (s *Service) ForeignVMPools(ctx context.Context, sessionID, item string) (string, []zfs.Pool, error) {
	if !validResourceName(item) {
		return "", nil, errors.New("invalid item name")
	}
	sess, err := s.foreignSession(sessionID)
	if err != nil {
		return "", nil, err
	}
	tg, err := s.foreignVMTarget(sess, item)
	if err != nil {
		return "", nil, err
	}
	var def vmDefinition
	if err := json.Unmarshal([]byte(tg.Definition), &def); err != nil {
		return "", nil, fmt.Errorf("foreign definition for %q is corrupt: %w", item, err)
	}
	domain, err := virshcli.ParseDomain(def.DomainXML)
	if err != nil {
		return "", nil, err
	}
	var datasets []string
	for _, d := range domain.BlockDisks {
		if dataset, ok := virshcli.ZvolDatasetFromDevPath(d.Source); ok {
			datasets = append(datasets, dataset)
		}
	}
	if len(datasets) == 0 {
		return "", nil, nil
	}
	have, err := s.ZFSLocalPools(ctx)
	if err != nil {
		return "", nil, err
	}
	missing := missingPool(datasets, have)
	if missing == "" {
		return "", nil, nil
	}
	return missing, restorePools(have), nil
}

// handleForeignVMPools names the ZFS pool of a foreign VM when this server
// lacks it, with the pools its disks can go into instead.
// POST /api/foreign/vm-pools  body {session, item}
func (h *Handler) handleForeignVMPools(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Session string `json:"session"`
		Item    string `json:"item"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	// The restore refuses a missing pool by itself, so an error here only
	// costs the picker.
	missing, pools, err := h.svc.ForeignVMPools(r.Context(), body.Session, body.Item)
	if err != nil {
		log.Printf("api: foreign vm pools: %v", scrubError(err))
	}
	if pools == nil {
		pools = []zfs.Pool{}
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"missingPool": missing, "pools": pools}))
}
