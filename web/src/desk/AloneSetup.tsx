import { useEffect, useState, type ReactNode } from "react";

import { Button } from "../components/Button";
import { Choice, Choices } from "../components/entry/Choice";
import { IconServer } from "../components/glyphs";
import { IconCloud, IconFolder, IconLocal } from "../components/navGlyphs";
import { StepBar } from "../components/restore/StepBar";
import { Rows, SettingRow } from "../components/storage/rows";
import { TimePicker } from "../components/TimePicker";
import { Toggle } from "../components/Toggle";
import { useT } from "../lib/i18n";
import { deskSetup, openMain, setUpAlone, type DeskSetup, type DeskState, type DeskTarget } from "./api";
import { DeskCard, Loading } from "./FirstStart";

const TARGET_GLYPH: Record<DeskTarget["kind"], () => ReactNode> = {
  disk: IconLocal,
  share: IconServer,
  cloud: IconCloud,
};

/** AloneSetup is the short way in for a computer on its own: the folders of
 *  its profile, the place they go, and the time of day. Everything else
 *  waits in the app with its defaults. */
export function AloneSetup({ onDone, onBack }: { onDone: (state: DeskState) => void; onBack: () => void }) {
  const { t } = useT();
  const [setup, setSetup] = useState<DeskSetup | null>(null);
  const [step, setStep] = useState(1);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [target, setTarget] = useState("");
  const [time, setTime] = useState("12:30");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    deskSetup()
      .then((s) => {
        setSetup(s);
        setPicked(new Set(s.folders.filter((f) => f.picked).map((f) => f.path)));
        setTarget(s.targets[0]?.id ?? "");
        setTime(s.time);
      })
      .catch(() => setError(t("desk.joinUnreachable")));
  }, [t]);

  function flip(path: string, on: boolean) {
    const next = new Set(picked);
    if (on) next.add(path);
    else next.delete(path);
    setPicked(next);
  }

  async function finish() {
    setBusy(true);
    setError(null);
    try {
      const res = await setUpAlone({ folders: [...picked], target, time });
      if (res.ok && res.state) onDone(res.state);
      else setError(res.error ?? t("settings.error"));
    } catch {
      setError(t("desk.joinUnreachable"));
    } finally {
      setBusy(false);
    }
  }

  const ready = step === 1 ? picked.size > 0 : step === 2 ? target !== "" : true;

  return (
    <DeskCard title={t("desk.alone")}>
      <div className="glim-signin-form">
        <StepBar
          steps={[t("desk.setup.folders"), t("desk.setup.target"), t("desk.setup.time")]}
          current={step}
          reach={picked.size === 0 ? 1 : target ? 3 : 2}
          label={t("nodes.steps")}
          onGo={setStep}
        />
        {!setup && !error && <Loading />}

        {setup && step === 1 && (
          <>
            <p className="glim-signin-note">{t("desk.setup.foldersIntro")}</p>
            <Rows>
              {setup.folders.map((f) => (
                <SettingRow key={f.path} glyph={<IconFolder />} label={f.name} note={<bdi dir="ltr">{f.path}</bdi>}>
                  <Toggle label={f.name} hideLabel checked={picked.has(f.path)} onChange={(on) => flip(f.path, on)} />
                </SettingRow>
              ))}
            </Rows>
            <p className="text-xs text-stone-textMuted">{t("desk.setup.foldersMore")}</p>
          </>
        )}

        {setup && step === 2 && (
          <>
            <p className="glim-signin-note">{t("desk.setup.targetIntro")}</p>
            <Choices label={t("desk.setup.target")}>
              {setup.targets.map((tg) => {
                const Glyph = TARGET_GLYPH[tg.kind];
                return (
                  <Choice
                    key={tg.id}
                    on={target === tg.id}
                    title={tg.name}
                    text={tg.detail}
                    picture={
                      <span className="grid h-9 w-9 place-items-center [&>svg]:h-6 [&>svg]:w-6">
                        <Glyph />
                      </span>
                    }
                    onPick={() => setTarget(tg.id)}
                  />
                );
              })}
            </Choices>
            <p className="text-xs text-stone-textMuted">
              {t("desk.setup.targetMore")}{" "}
              <button type="button" className="font-semibold text-accentText underline-offset-2 hover:underline" onClick={() => void openMain()}>
                {t("desk.openApp")}
              </button>
            </p>
          </>
        )}

        {setup && step === 3 && (
          <>
            <p className="glim-signin-note">{t("desk.setup.timeIntro")}</p>
            <Rows>
              <SettingRow label={t("nodes.startAt")} hint={t("nodes.computerStartAtTip")} narrow>
                <TimePicker value={time} onChange={setTime} label={t("nodes.startAt")} />
              </SettingRow>
            </Rows>
          </>
        )}

        {error && (
          <p role="alert" className="glim-signin-error">
            {error}
          </p>
        )}

        <div className="flex flex-wrap justify-end gap-2">
          <Button
            label={t("common.back")}
            labelKey="common.back"
            tone="neutral"
            onClick={() => (step === 1 ? onBack() : setStep(step - 1))}
            disabled={busy}
          />
          {step < 3 ? (
            <Button label={t("nodes.next")} labelKey="nodes.next" tone="accent" onClick={() => setStep(step + 1)} disabled={!ready} />
          ) : (
            <Button label={t("common.done")} labelKey="common.done" tone="accent" onClick={() => void finish()} busy={busy} disabled={busy} />
          )}
        </div>
      </div>
    </DeskCard>
  );
}
