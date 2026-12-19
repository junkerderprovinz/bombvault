import { useEffect, useId, useState } from "react";
import { listRepos, type NamedRepo } from "../lib/api";
import { useT } from "../lib/i18n";
import { repoDisplayName } from "../lib/directRepo";
import { offQualifier } from "../lib/placement";
import { SelectField } from "./SelectField";
import { SettingRow } from "./storage/rows";

// RepoPicker chooses the repository a ZFS item's backups go to. Containers,
// VMs and folder sets choose theirs in the placement row. Repositories are
// defined once in Settings and picked here. The empty value, the domain
// repository, is named, because a blank entry reads as an unanswered question.
//
// Locked once the item has backups: they stay where they were written, so
// pointing the item elsewhere would split its history. The server refuses the
// change as well.
export function RepoPicker({
  value,
  onChange,
  locked = false,
  disabled = false,
  emptyLabel,
  hint: hintText,
}: {
  /** The chosen repository's id, or "" for the domain repository. */
  value: string;
  onChange: (next: string) => void;
  /** True once the item has backups: the choice is frozen with a reason. */
  locked?: boolean;
  disabled?: boolean;
  /** Names the empty choice. Defaults to the ZFS wording. */
  emptyLabel?: string;
  /** Explains the field. Defaults to the ZFS wording. */
  hint?: string;
}) {
  const { t } = useT();
  const id = useId();
  const [repos, setRepos] = useState<NamedRepo[]>([]);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    let alive = true;
    listRepos()
      .then((r) => {
        if (!alive) return;
        setRepos(r.ok ? (r.repos ?? []) : []);
        setLoaded(true);
      })
      .catch(() => {
        if (alive) setLoaded(true);
      });
    return () => {
      alive = false;
    };
  }, []);

  // A switched-off repository cannot be picked, but the one already chosen
  // stays listed, or the item would appear to be on the domain repository.
  const options = [
    { value: "", label: emptyLabel ?? t("zfs.repoPlaceholder") },
    ...repos
      .filter((r) => r.enabled || r.id === value)
      .map((r) => ({
        value: r.id,
        // "off", not "not in use": this item may well be on it.
        label: r.enabled ? repoDisplayName(t, r.name, r.directOf) : `${repoDisplayName(t, r.name, r.directOf)} (${offQualifier(t)})`,
        disabled: !r.enabled && r.id !== value,
      })),
  ];
  // A stored id whose repository is gone is listed by its id. The item is not
  // on the domain repository, and its next backup will fail.
  if (value !== "" && !repos.some((r) => r.id === value)) {
    options.push({ value, label: value, disabled: false });
  }

  // One (i) per label: a frozen choice adds its reason to the hint.
  const base = hintText ?? t("zfs.repoHint");
  const hint = locked ? `${base} ${t("zfs.repoLocked")}` : base;
  return (
    <SettingRow label={t("zfs.repo")} hint={hint} htmlFor={id}>
      <SelectField
        id={id}
        value={value}
        onChange={onChange}
        options={options}
        label={t("zfs.repo")}
        disabled={disabled || locked || !loaded}
        className="w-80 max-w-full rounded-control bg-stone-surface2 text-stone-text text-sm px-3 py-1.5 glim-field-focus text-start"
      />
    </SettingRow>
  );
}
