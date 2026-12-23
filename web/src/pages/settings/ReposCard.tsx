import { useEffect, useState } from "react";
import { EmptyState } from "@glimstone/react/EmptyState";
import { Card } from "./shared";
import { Button } from "../../components/Button";
import { IconSave } from "../../components/glyphs";
import { IconAdd, IconClose } from "../../components/navGlyphs";
import { LOCATION_ROWS, LocationRow } from "../../components/storage/LocationList";
import { Rows, SettingRow } from "../../components/storage/rows";
import { useToast } from "../../lib/toast";
import { createRepo, listRepos, type NamedRepo } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { keptText } from "../../lib/directRepo";
import { placementErrorText } from "../../lib/placementCodes";
import { reposChanged } from "../../lib/useNamedRepos";
import { storageLocationsChanged, useStorageLocationsOnDemand } from "../../lib/useStorageLocations";
import { EmptyArt } from "../../components/emptyArt";
import { InstanceWindow } from "../instances/InstanceWindow";

function AddRepoWindow({ onAdded, onClose }: { onAdded: () => void; onClose: () => void }) {
  const { t, lang } = useT();
  const { push } = useToast();
  const [name, setName] = useState("");
  const [repo, setRepo] = useState("");
  const [busy, setBusy] = useState(false);
  const [shake, setShake] = useState(0);

  async function save() {
    setBusy(true);
    try {
      const r = await createRepo({ name: name.trim(), repo: repo.trim(), enabled: true });
      if (!r.ok) {
        push(placementErrorText(t, lang, r, "settings.error"), "fail");
        setShake((n) => n + 1);
        return;
      }
      reposChanged();
      storageLocationsChanged();
      onAdded();
      onClose();
    } finally {
      setBusy(false);
    }
  }

  return (
    <InstanceWindow
      closeOnBackdrop={false}
      title={t("repos.add")}
      onClose={onClose}
      footer={
        <>
          <Button label={t("common.cancel")} labelKey="common.cancel" glyph={<IconClose />} tone="neutral" onClick={onClose} />
          <Button
            key={shake}
            label={t("settings.save")}
            labelKey="settings.save"
            glyph={<IconSave />}
            tone="accent"
            busy={busy}
            disabled={busy || name.trim() === "" || repo.trim() === ""}
            onClick={() => void save()}
            className={shake ? "glim-shake" : ""}
          />
        </>
      }
    >
      <Rows>
        <SettingRow label={t("repos.name")} htmlFor="repo-name">
          <input
            id="repo-name"
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t("repos.namePlaceholder")}
            className="w-72 max-w-full rounded-control bg-stone-surface2 text-stone-text text-sm px-3 py-1.5 glim-field-focus"
          />
        </SettingRow>
        <SettingRow label={t("repos.location")} hint={t("repos.locationHint")} htmlFor="repo-location">
          <input
            id="repo-location"
            type="text"
            value={repo}
            onChange={(e) => setRepo(e.target.value)}
            placeholder={t("repos.locationPlaceholder")}
            dir="ltr"
            spellCheck={false}
            className="w-72 max-w-full rounded-control bg-stone-surface2 text-stone-text text-sm font-mono px-3 py-1.5 glim-field-focus text-start"
          />
        </SettingRow>
      </Rows>
    </InstanceWindow>
  );
}

// ReposCard is where the named repositories of #204 are written down: a
// location written once and picked per item, instead of the same bucket path
// typed into ten containers. Each row opens the repository's own page, which
// holds its settings and its removal. A direct repository is listed with the
// storage location of its target, so the card holds only the ones made here.
//
// Two refusals carry the weight of a repository, and both come from the same
// fact: nothing ever re-homes a backup that has been written. The location of
// a repository in use cannot move, and one in use cannot be deleted. The
// in-use count is on every row, so the reason is visible before the attempt.
export function ReposCard({ hueIndex }: { hueIndex?: number }) {
  const { t, lang } = useT();
  const { locations } = useStorageLocationsOnDemand();
  const [repos, setRepos] = useState<NamedRepo[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [adding, setAdding] = useState(false);

  // A failed list leaves the card empty and loaded, the same answer the picker
  // gives, rather than stuck on its loading state with nothing to say why.
  async function reload() {
    try {
      const r = await listRepos();
      setRepos(r.ok ? (r.repos ?? []) : []);
    } catch {
      setRepos([]);
    } finally {
      setLoaded(true);
    }
  }

  useEffect(() => {
    void reload();
  }, []);

  const rows = repos.flatMap((r) => {
    const location = r.companionOf === "" ? locations.find((l) => l.id === `repo:${r.id}`) : undefined;
    return location ? [{ repo: r, location }] : [];
  });

  return (
    <Card
      title={t("repos.title")}
      hint={t("repos.intro")}
      hueIndex={hueIndex}
      foot={<Button label={t("repos.add")} labelKey="repos.add" glyph={<IconAdd />} onClick={() => setAdding(true)} />}
    >
      <div className="flex flex-col gap-3">
        {loaded && rows.length === 0 && <EmptyState nested glyph={<EmptyArt name="shelf" />} title={t("repos.empty")} />}

        {rows.length > 0 && (
          <ul className={LOCATION_ROWS}>
            {rows.map(({ repo: r, location }) => (
              <LocationRow key={r.id} location={location} note={r.companionLost ? `${keptText(t, lang, r)} · ${t("repos.companionLost")}` : keptText(t, lang, r)} />
            ))}
          </ul>
        )}
      </div>
      {adding && <AddRepoWindow onAdded={() => void reload()} onClose={() => setAdding(false)} />}
    </Card>
  );
}
