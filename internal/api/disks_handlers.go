package api

import (
	"cmp"
	"context"
	"net/http"
)

func (h *Handler) registerDiskRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/disks", h.handleListDisks)
	mux.HandleFunc("GET /api/disks/imager", h.handleImagerState)
	mux.HandleFunc("POST /api/disks/imager/install", h.handleInstallImager)
	mux.HandleFunc("GET /api/disks/sets", h.handleListDiskSets)
	mux.HandleFunc("POST /api/disks/sets", h.handleCreateDiskSet)
	mux.HandleFunc("PUT /api/disks/sets/{id}", h.handleUpdateDiskSet)
	mux.HandleFunc("DELETE /api/disks/sets/{id}", h.handleDeleteDiskSet)
	mux.HandleFunc("POST /api/disks/sets/{id}/backup", h.handleBackupDiskSet)
	mux.HandleFunc("POST /api/disks/sets/{id}/drill", h.handleDiskDrill)
	mux.HandleFunc("GET /api/disks/sets/{id}/drill/boot", h.handleDiskBootDrill)
	mux.HandleFunc("GET /api/disks/sets/{id}/drill/boot/screen", h.handleDiskBootScreen)
	mux.HandleFunc("GET /api/disks/images", h.handleListDiskImages)
	mux.HandleFunc("GET /api/disks/images/{id}/files", h.handleListDiskImageFiles)
	mux.HandleFunc("POST /api/disks/images/{id}/extract", h.handleExtractDiskImageFiles)
	mux.HandleFunc("GET /api/disks/images/{id}/download", h.handleDownloadDiskImageFile)
	mux.HandleFunc("POST /api/disks/images/{id}/mount", h.handleMountImage)
	mux.HandleFunc("GET /api/disks/mounts", h.handleMountState)
	mux.HandleFunc("DELETE /api/disks/mounts/{id}", h.handleUnmountImage)
	mux.HandleFunc("POST /api/disks/restore/plan", h.handlePlanDiskRestore)
	mux.HandleFunc("POST /api/disks/restore", h.handleStartDiskRestore)
	mux.HandleFunc("POST /api/disks/restore/partition/targets", h.handlePartitionTargets)
	mux.HandleFunc("POST /api/disks/restore/partition/plan", h.handlePlanPartitionRestore)
	mux.HandleFunc("POST /api/disks/restore/partition", h.handleStartPartitionRestore)
	mux.HandleFunc("GET /api/disks/restore/{id}", h.handleDiskRestoreJob)
	mux.HandleFunc("POST /api/disks/clone/plan", h.handlePlanDiskClone)
	mux.HandleFunc("POST /api/disks/clone", h.handleStartDiskClone)
	mux.HandleFunc("GET /api/disks/clone/{id}", h.handleDiskRestoreJob)
	mux.HandleFunc("POST /api/disks/clone/{id}/cancel", h.handleCancelDiskClone)
}

func diskFail(err error) map[string]any {
	env := failEnvelope(err)
	if reason := diskReason(err); reason != "" {
		env["reason"] = reason
	}
	return env
}

func (h *Handler) handleListDisks(w http.ResponseWriter, r *http.Request) {
	disks, err := h.svc.ListDisks(r.Context())
	if err != nil {
		env := diskFail(err)
		env["disks"] = []diskView{}
		writeJSON(w, http.StatusOK, env)
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"disks": disks}))
}

func (h *Handler) handleListDiskSets(w http.ResponseWriter, _ *http.Request) {
	sets, err := h.svc.ListDiskSets()
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"sets": sets}))
}

func (h *Handler) handleCreateDiskSet(w http.ResponseWriter, r *http.Request) {
	var body diskSetView
	if !decodeBody(w, r, &body) {
		return
	}
	set, err := h.svc.CreateDiskSet(r.Context(), body)
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"set": set}))
}

func (h *Handler) handleUpdateDiskSet(w http.ResponseWriter, r *http.Request) {
	var body diskSetView
	if !decodeBody(w, r, &body) {
		return
	}
	set, err := h.svc.UpdateDiskSet(r.Context(), r.PathValue("id"), body)
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"set": set}))
}

func (h *Handler) handleDeleteDiskSet(w http.ResponseWriter, r *http.Request) {
	if !crossOriginGuard(w, r) {
		return
	}
	if err := h.svc.DeleteDiskSet(r.PathValue("id")); err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// handleBackupDiskSet starts an image of the set and answers right away; the
// run shows in the progress feed and the set's last image.
func (h *Handler) handleBackupDiskSet(w http.ResponseWriter, r *http.Request) {
	if !crossOriginGuard(w, r) {
		return
	}
	id := r.PathValue("id")
	if _, err := h.svc.store.GetDiskSet(id); err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	go func() {
		_, _ = h.svc.BackupDiskSet(context.WithoutCancel(r.Context()), id)
	}()
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

func (h *Handler) handleDiskDrill(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind string `json:"kind"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Kind == diskDrillBoot {
		if err := h.svc.StartDiskBootDrill(r.Context(), r.PathValue("id")); err != nil {
			env := diskFail(err)
			env["reason"] = cmp.Or(diskReason(err), env["error"].(string))
			writeJSON(w, http.StatusOK, env)
			return
		}
		writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"running": true}))
		return
	}
	d, err := h.svc.RunDiskDrill(r.Context(), r.PathValue("id"), body.Kind)
	if err != nil {
		env := diskFail(err)
		env["reason"] = env["error"]
		writeJSON(w, http.StatusOK, env)
		return
	}
	view := newDiskDrillView(d)
	out := map[string]any{"ok": d.OK, "drill": view}
	if !d.OK {
		out["error"], out["reason"] = imageDrillMessage(d.Detail), errDiskImageDamaged.Error()
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) handleListDiskImages(w http.ResponseWriter, r *http.Request) {
	images, err := h.svc.ListDiskImages(r.Context(), r.URL.Query().Get("set"))
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"images": images}))
}

func (h *Handler) handlePlanDiskRestore(w http.ResponseWriter, r *http.Request) {
	var ask diskRestoreAsk
	if !decodeBody(w, r, &ask) {
		return
	}
	pr, err := h.svc.planDiskRestore(r.Context(), ask)
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"plan": pr.view}))
}

func (h *Handler) handleStartDiskRestore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		diskRestoreAsk
		Typed string `json:"typed"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	job, err := h.svc.StartDiskRestore(r.Context(), body.diskRestoreAsk, body.Typed)
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"job": job}))
}

func (h *Handler) handlePartitionTargets(w http.ResponseWriter, r *http.Request) {
	var ask diskPartitionAsk
	if !decodeBody(w, r, &ask) {
		return
	}
	targets, err := h.svc.partitionTargets(r.Context(), ask)
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"targets": targets}))
}

func (h *Handler) handlePlanPartitionRestore(w http.ResponseWriter, r *http.Request) {
	var ask diskPartitionAsk
	if !decodeBody(w, r, &ask) {
		return
	}
	pr, err := h.svc.planPartitionRestore(r.Context(), ask)
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"plan": pr.view}))
}

func (h *Handler) handleStartPartitionRestore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		diskPartitionAsk
		Typed string `json:"typed"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	job, err := h.svc.StartPartitionRestore(r.Context(), body.diskPartitionAsk, body.Typed)
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"job": job}))
}

func (h *Handler) handleDiskRestoreJob(w http.ResponseWriter, r *http.Request) {
	job, ok := h.svc.DiskRestoreJob(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no such restore"})
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"job": job}))
}

func (h *Handler) handlePlanDiskClone(w http.ResponseWriter, r *http.Request) {
	var ask diskCloneAsk
	if !decodeBody(w, r, &ask) {
		return
	}
	pc, err := h.svc.planDiskClone(r.Context(), ask)
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	pc.close()
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"plan": pc.view}))
}

func (h *Handler) handleStartDiskClone(w http.ResponseWriter, r *http.Request) {
	var ask diskCloneAsk
	if !decodeBody(w, r, &ask) {
		return
	}
	job, err := h.svc.StartDiskClone(r.Context(), ask)
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"job": job}))
}

func (h *Handler) handleCancelDiskClone(w http.ResponseWriter, r *http.Request) {
	if !h.svc.CancelDiskJob(r.PathValue("id")) {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no such copy"})
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

func (h *Handler) handleListDiskImageFiles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	files, next, err := h.svc.ListDiskImageFiles(r.Context(), r.PathValue("id"), q.Get("path"), q.Get("after"))
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"files": files, "next": next}))
}

func (h *Handler) handleExtractDiskImageFiles(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paths  []string `json:"paths"`
		Target string   `json:"target"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	n, err := h.svc.ExtractDiskImageFiles(r.Context(), r.PathValue("id"), body.Paths, body.Target)
	if err != nil && placementCode(err) != "" {
		placementFail(w, err, nil)
		return
	}
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"count": n}))
}
