import type { SaveState } from "./shared";
import { Card, SubCard } from "../settings/shared";
import { RevealInput } from "../../components/RevealInput";
import { getCloud, setCloud } from "../../lib/api";
import { useEffect, useId, useRef, useState } from "react";
import { useReveal } from "../../lib/useReveal";
import { useT } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { pushSaveWarnings } from "../../lib/placementCodes";
import { SelectField } from "../../components/SelectField";
import { Rows, SettingRow } from "../../components/storage/rows";
import { STORAGE_CLASSES } from "../../lib/storageClasses";

// CloudCard stores the encrypted credentials for off-site restic backends (S3
// and restic REST). Secrets are write-only: blank on load, and a blank save
// keeps the stored value. Field labels are restic's own env var names.
export function CloudCard({
  t,
  hueIndex,
  nested,
}: {
  t: ReturnType<typeof useT>["t"];
  hueIndex?: number;
  /** Passed through to Card; Recovery's step 3 sets it to render this card
   *  inside its own step card. */
  nested?: boolean;
}) {
  const uid = useId();
  const { push } = useToast();
  const [c, setC] = useState({ s3KeyId: "", s3Secret: "", s3Region: "", restUser: "", restPassword: "", s3StorageClass: "" });
  // The form as typed, read by a save that fires after a pause, which the
  // state of the render that scheduled it would not show.
  const cRef = useRef(c);
  // setCloud replaces the whole record, so saves go out one at a time and the
  // last one to land carries every field.
  const saves = useRef(Promise.resolve());
  const [secretSet, setSecretSet] = useState(false);
  const [pwSet, setPwSet] = useState(false);
  const [, setState] = useState<SaveState>("idle");
  const revealS3Secret = useReveal();
  const revealRestPassword = useReveal();
  // Fields save themselves after a pause in typing. The card keeps its own
  // debounce because it has no access to the settings page's.
  const debounceTimers = useRef<Record<string, ReturnType<typeof setTimeout>>>({});
  function debounced(key: string, run: () => void) {
    const existing = debounceTimers.current[key];
    if (existing) clearTimeout(existing);
    debounceTimers.current[key] = setTimeout(run, 800);
  }

  // loaded gates persistPatch: setCloud replaces the whole record, so a save
  // before a successful read would blank the stored key id, region, REST user
  // and storage class.
  const [loaded, setLoaded] = useState(false);
  const [loadErr, setLoadErr] = useState(false);
  function refresh() {
    getCloud()
      .then((r) => {
        if (r.ok) {
          cRef.current = { ...cRef.current, s3KeyId: r.s3KeyId ?? "", s3Region: r.s3Region ?? "", restUser: r.restUser ?? "", s3StorageClass: r.s3StorageClass ?? "" };
          setC(cRef.current);
          setSecretSet(!!r.s3SecretSet);
          setPwSet(!!r.restPasswordSet);
          setLoaded(true);
          setLoadErr(false);
        } else {
          setLoadErr(true);
        }
      })
      .catch(() => setLoadErr(true));
  }
  useEffect(refresh, []);

  function apply(next: typeof c) {
    cRef.current = next;
    setC(next);
  }

  // persistPatch posts the whole form, since setCloud has no partial form;
  // patch only says which secret the save stored.
  //
  // A saved secret's input keeps its text; only the "set" flag follows the
  // save. Clearing it would let the debounce fire during a pause mid-secret,
  // wipe the field under the cursor, and save the rest of the secret as a
  // fragment over the real credential.
  function persistPatch(patch: Partial<typeof c>) {
    if (!loaded) {
      push(t("settings.notLoadedNoSave"), "fail");
      return;
    }
    saves.current = saves.current.then(() => send(patch));
  }

  async function send(patch: Partial<typeof c>) {
    setState("saving");
    try {
      const r = await setCloud(cRef.current);
      if (r.ok) {
        setState("idle");
        if (patch.s3Secret) setSecretSet(true);
        if (patch.restPassword) setPwSet(true);
        push(t("settings.saved"), "success");
        pushSaveWarnings(push, t, r.warnings);
      } else {
        setState("idle");
        push(r.error ?? t("settings.error"), "fail");
      }
    } catch (err) {
      setState("idle");
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
    }
  }

  function set<K extends keyof typeof c>(k: K, v: string) {
    apply({ ...cRef.current, [k]: v });
    debounced(String(k), () => persistPatch({ [k]: v } as Partial<typeof c>));
  }

  // A select changes once per pick rather than per keystroke, so it saves
  // right away.
  function setImmediate<K extends keyof typeof c>(k: K, v: string) {
    apply({ ...cRef.current, [k]: v });
    persistPatch({ [k]: v } as Partial<typeof c>);
  }

  const inputCls =
    "rounded-control bg-stone-surface2 text-stone-text text-sm font-mono px-3 py-1.5 glim-field-focus";
  const textCls = `${inputCls} w-72 max-w-full`;

  return (
    <Card title={t("cloud.title")} hint={t("cloud.hint")} hueIndex={hueIndex} nested={nested}>
      {/* The card refuses to save until the read succeeds, so a failed read
          has to be visible. */}
      {loadErr && <span className="text-xs text-statusFail">{t("settings.notLoadedNoSave")}</span>}

      <SubCard title="Amazon S3">
        <Rows>
          <SettingRow label="AWS_ACCESS_KEY_ID" htmlFor={`${uid}-s3-key`}>
            <input id={`${uid}-s3-key`} value={c.s3KeyId} onChange={(e) => set("s3KeyId", e.target.value)} spellCheck={false} dir="ltr" className={`${textCls} text-start`} />
          </SettingRow>
          <SettingRow label="AWS_SECRET_ACCESS_KEY" htmlFor={`${uid}-s3-secret`}>
            <RevealInput {...revealS3Secret} id={`${uid}-s3-secret`} value={c.s3Secret} onChange={(e) => set("s3Secret", e.target.value)} spellCheck={false}
              placeholder={secretSet ? t("cloud.secretSet") : ""} wrapperClassName="w-72 max-w-full" className={inputCls} />
          </SettingRow>
          <SettingRow label="AWS_DEFAULT_REGION" htmlFor={`${uid}-s3-region`}>
            <input id={`${uid}-s3-region`} value={c.s3Region} onChange={(e) => set("s3Region", e.target.value)} spellCheck={false} placeholder="us-east-1" className={textCls} />
          </SettingRow>
          <SettingRow label={t("cloud.storageClass.label")} hint={t("cloud.storageClass.hint")} htmlFor={`${uid}-s3-class`}>
            <SelectField
              id={`${uid}-s3-class`}
              value={c.s3StorageClass}
              onChange={(v) => setImmediate("s3StorageClass", v)}
              label={t("cloud.storageClass.label")}
              options={[
                { value: "", label: t("cloud.storageClass.default") },
                ...STORAGE_CLASSES.map((sc) => ({ value: sc, label: sc })),
              ]}
              className={inputCls}
            />
          </SettingRow>
        </Rows>
      </SubCard>

      <SubCard title="restic REST server">
        <Rows>
          <SettingRow label="RESTIC_REST_USERNAME" htmlFor={`${uid}-rest-user`}>
            <input id={`${uid}-rest-user`} value={c.restUser} onChange={(e) => set("restUser", e.target.value)} spellCheck={false} dir="ltr" className={`${textCls} text-start`} />
          </SettingRow>
          <SettingRow label="RESTIC_REST_PASSWORD" htmlFor={`${uid}-rest-password`}>
            <RevealInput {...revealRestPassword} id={`${uid}-rest-password`} value={c.restPassword} onChange={(e) => set("restPassword", e.target.value)} spellCheck={false}
              placeholder={pwSet ? t("cloud.secretSet") : ""} wrapperClassName="w-72 max-w-full" className={inputCls} />
          </SettingRow>
        </Rows>
      </SubCard>
    </Card>
  );
}
