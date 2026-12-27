// The emergency window brings a lost or rebuilt server back in two steps: the
// old backups are opened, then the person picks what comes back.
import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  cancelEmergency,
  finishEmergency,
  getEmergency,
  getSettings,
  undoEmergency,
  type EmergencyState,
  type Settings,
} from "../../lib/api";
import { refusalText, sessionKeyInUse, takenOver } from "../../lib/emergency";
import { useT } from "../../lib/i18n";
import type { EmergencyStep, EmergencyWay } from "../../lib/restorePlan";
import { useToast } from "../../lib/toast";
import { useOwnLogin } from "../../lib/useOwnLogin";
import { InstanceWindow } from "../../pages/instances/InstanceWindow";
import { Button } from "../Button";
import { IconBack, IconConfirm } from "../glyphs";
import { EmergencyOpen } from "./EmergencyOpen";
import { Note } from "./EmergencyParts";
import { EmergencyRestore, type RestorePhase } from "./EmergencyRestore";
import { StepBar } from "./StepBar";

export function EmergencyWindow({
  start,
  way,
  onClose,
  onOldFolder,
  onPairing,
}: {
  start: EmergencyStep;
  /** The way into the first step a link names. */
  way?: EmergencyWay | null;
  onClose: () => void;
  /** Opens the window that reads another install's backups read-only. */
  onOldFolder?: () => void;
  /** Leads to the page where this install joins a group. */
  onPairing?: () => void;
}) {
  const { t } = useT();
  const { push } = useToast();
  const ownLogin = useOwnLogin();
  const [step, setStep] = useState<1 | 2>(start === "selection" || start === "restore" ? 2 : 1);

  const [settings, setSettings] = useState<Settings | null>(null);
  const [hostMountRoot, setHostMountRoot] = useState("/host/user");
  const [emergency, setEmergency] = useState<EmergencyState | null>(null);
  const [known, setKnown] = useState(false);
  const session = emergency?.session;
  const taken = takenOver(emergency);
  // The key was shown and is neither taken over nor the one in use, so no
  // backup can be read with it yet.
  const undecided = session !== undefined && !sessionKeyInUse(emergency);

  const [footer, setFooter] = useState<HTMLElement | null>(null);
  const [leaving, setLeaving] = useState(false);
  const [held, setHeld] = useState(false);
  const [phase, setPhase] = useState<RestorePhase>("picking");
  const [withoutSettings, setWithoutSettings] = useState(false);
  // The kit's sign-ins were stored before its key was taken over.
  const signInsSaved = useRef(false);

  useEffect(() => {
    getSettings()
      .then((res) => {
        if (!res.ok) return;
        setSettings(res.settings);
        if (res.hostMountRoot) setHostMountRoot(res.hostMountRoot);
      })
      .catch(() => undefined);
    getEmergency()
      .then((res) => {
        if (res.ok && res.emergency) setEmergency(res.emergency);
      })
      .catch(() => undefined)
      .finally(() => setKnown(true));
  }, []);

  /** Ends an emergency whose key was not taken over. Sign-ins it stored in
   *  place of this server's go back with an undo, which would also give up a
   *  key taken over earlier. */
  async function drop(id: string) {
    const undo = signInsSaved.current && emergency?.backupKey === "own";
    signInsSaved.current = false;
    const res = await (undo ? undoEmergency() : cancelEmergency(id)).catch(() => null);
    setEmergency((prev) => res?.emergency ?? (prev && { ...prev, session: undefined }));
  }

  // Closing ends the emergency. A key that was taken over is kept unless the
  // person undoes it, which works until the first backup under it.
  function leave() {
    if (held) return;
    if (taken && emergency?.undoable) {
      setLeaving(true);
      return;
    }
    if (session) void (taken ? finishEmergency(session.id).catch(() => undefined) : drop(session.id));
    onClose();
  }

  // After the restart a settings restore ends in there is no session, and
  // finishing only clears what the restore could not bring over.
  async function finish() {
    await finishEmergency(session?.id ?? "").catch(() => undefined);
    onClose();
  }

  async function undoAndClose() {
    try {
      const res = await undoEmergency();
      if (res.emergency) setEmergency(res.emergency);
      if (!res.ok) {
        if (!ownLogin.handled(res)) push(refusalText(t, res.code, res.error), "fail");
        setLeaving(false);
        // A backup ran since the window read whether the key can be given back.
        const now = await getEmergency();
        if (now.ok && now.emergency) setEmergency(now.emergency);
        return;
      }
      push(t("emergency.undone"), "success");
      onClose();
    } catch (err) {
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
    }
  }

  function stayWhileRestoring() {
    push(t("restoreMany.held").replace("{stop}", t("restoreMany.stop")), "warn");
  }

  let foot: ReactNode;
  if (leaving) {
    foot = (
      <>
        <Button label={t("common.back")} labelKey="common.back" glyph={<IconBack />} tone="subtle" onClick={() => setLeaving(false)} />
        <Button label={t("emergency.undo")} labelKey="emergency.undo" onClick={() => void undoAndClose()} />
        <Button label={t("emergency.keep")} labelKey={null} glyph={<IconConfirm />} tone="accent" onClick={() => void finish()} />
      </>
    );
  } else if (step === 2 && phase === "finished") {
    foot = <Button label={t("common.done")} labelKey="common.done" glyph={<IconConfirm />} tone="accent" onClick={() => void finish()} />;
  } else {
    foot = (
      <>
        {!(step === 2 && phase === "running") && (
          <Button label={t("common.cancel")} labelKey="common.cancel" tone="subtle" onClick={leave} disabled={held} />
        )}
        {/* On a phone the buttons of a foot share its width. */}
        <span ref={setFooter} className="contents max-md:[&>*]:grow" />
      </>
    );
  }

  const running = step === 2 && phase === "running";
  return (
    <InstanceWindow title={t("emergency.title")} onClose={running ? stayWhileRestoring : leave} footer={foot} closeOnBackdrop={step === 2}>
      <StepBar
        steps={[t("instances.open"), t("emergency.step.restore")]}
        current={step}
        reach={running || leaving || held ? 0 : undecided ? 1 : 2}
        label={t("emergency.title")}
        onGo={(n) => {
          if (n === step) return;
          setPhase("picking");
          setStep(n === 2 ? 2 : 1);
        }}
      />
      {leaving && <Note tone="warn">{t("emergency.leaveAsk")}</Note>}
      {/* Hidden rather than gone, so Back finds the step as it was left. */}
      <div hidden={leaving} className={leaving ? "" : "contents"}>
        {step === 1 && known && (
          <EmergencyOpen
            emergency={emergency}
            onEmergency={setEmergency}
            settings={settings}
            hostMountRoot={hostMountRoot}
            footer={leaving ? null : footer}
            start={way ?? (start === "settings" ? "settings" : null)}
            onHold={setHeld}
            onSignInsSaved={() => {
              signInsSaved.current = true;
            }}
            onDrop={drop}
            onDone={(came) => {
              setWithoutSettings(!came.settings);
              setStep(2);
            }}
            onOldFolder={
              onOldFolder &&
              (() => {
                if (session) void drop(session.id);
                onOldFolder();
              })
            }
            onPairing={onPairing}
          />
        )}
        {step === 2 && (
          <EmergencyRestore
            settings={settings}
            hostMountRoot={hostMountRoot}
            lost={emergency?.lost}
            withoutSettings={withoutSettings}
            footer={leaving ? null : footer}
            onPhase={setPhase}
          />
        )}
      </div>
      {ownLogin.dialog}
    </InstanceWindow>
  );
}
