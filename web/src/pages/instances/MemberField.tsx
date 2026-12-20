// MemberField picks the instance a receiver or pull source belongs to, from
// the members of this instance's pairing group, and offers the repository
// locations that member reports so nobody has to copy one across by hand.
// The member's restic password never reaches the browser: the server fetches
// it over the group when the form is saved.
import { useEffect, useId, useState } from "react";
import { SelectField } from "../../components/SelectField";
import { SettingRow } from "../../components/storage/rows";
import { getGroup, memberRepos, type GroupMember, type MemberRepo } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { routeBadge } from "./route";

type T = ReturnType<typeof useT>["t"];

const inputCls = "rounded-control bg-stone-surface2 text-stone-text text-sm px-3 py-1.5 glim-field-focus";

export function MemberField({
  t,
  label,
  value,
  onChange,
  keepOption,
  onPickLocation,
}: {
  t: T;
  label: string;
  /** The chosen member id, or "" for none or keep. */
  value: string;
  onChange: (id: string) => void;
  /** Offers "keep the current pairing" as the empty choice, for editing a
   *  row that is already paired. */
  keepOption: boolean;
  onPickLocation: (location: string) => void;
}) {
  const id = useId();
  const { lang } = useT();
  const [members, setMembers] = useState<GroupMember[] | null>(null);
  const [repos, setRepos] = useState<MemberRepo[]>([]);

  useEffect(() => {
    getGroup()
      .then((g) => setMembers(g.ok ? g.members : []))
      .catch(() => setMembers([]));
  }, []);

  useEffect(() => {
    if (value === "") {
      setRepos([]);
      return;
    }
    let live = true;
    memberRepos(value)
      .then((res) => {
        if (live) setRepos(res.ok ? (res.repos ?? []) : []);
      })
      .catch(() => {
        if (live) setRepos([]);
      });
    return () => {
      live = false;
    };
  }, [value]);

  if (members === null) return null;

  const options = [
    { value: "", label: keepOption ? t("pairing.memberKeep") : t("pairing.memberChoose") },
    ...members.map((m) => ({
      value: m.id,
      label: `${m.name || m.id} (${routeBadge(m, lang).word})`,
    })),
  ];

  return (
    <>
      {members.length === 0 && !keepOption ? (
        <SettingRow label={label} hint={t("pairing.memberHint")} note={t("pairing.memberNone")} />
      ) : (
        <SettingRow label={label} hint={t("pairing.memberHint")} htmlFor={id}>
          <SelectField id={id} value={value} onChange={onChange} label={label} options={options} className={inputCls} />
        </SettingRow>
      )}
      {repos.length > 0 && (
        <div className="flex flex-col gap-1 py-3">
          <span className="text-caption text-stone-textSub">{t("pairing.memberRepos")}</span>
          <ul className="flex flex-col gap-1">
            {repos.map((r, i) => (
              <li key={i}>
                <button
                  type="button"
                  onClick={() => onPickLocation(r.location)}
                  className="w-full rounded-control bg-stone-surface2 px-3 py-1.5 text-start hover:bg-hover glim-field-focus"
                >
                  <span className="block text-caption text-stone-textSub">{r.name || r.domain}</span>
                  <span dir="ltr" className="block font-mono text-xs text-stone-text break-all">
                    {r.location}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </>
  );
}
