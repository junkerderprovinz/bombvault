// The words are the group's phrase, so the new instance brings its own name
// and key. The window adopts it once it has joined and only then sends it
// where its backups go. A ZFS server runs no BombVault, so picking it hands
// over to the window that reaches one over SSH.

import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  adoptMember,
  listNodeCandidates,
  listNodes,
  placeNode,
  setNodePlanned,
  setNodeSchedule,
  type NodeCandidate,
  type NodeKind,
  type NodeView,
} from "../../lib/api";
import { useT, type TranslationKey } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { isComputer } from "../../lib/useNodes";
import { BusyRing } from "../../components/BusyRing";
import { Button } from "../../components/Button";
import { CheckDraw } from "../../components/CheckDraw";
import { Choice, Choices } from "../../components/entry/Choice";
import { IconDesktop, IconServer } from "../../components/glyphs";
import { IconZFS } from "../../components/navGlyphs";
import { StepBar } from "../../components/restore/StepBar";
import { Rows, SettingRow } from "../../components/storage/rows";
import { Toggle } from "../../components/Toggle";
import { parseCadenceString } from "../../components/CadenceBuilder";
import { TimePicker } from "../../components/TimePicker";
import { JoinPhrase } from "./NodePhrase";
import { InstanceWindow } from "./InstanceWindow";
import {
  PlacementFields,
  firstChoice,
  placeError,
  placedSentence,
  placementOf,
  placementReady,
  placementTarget,
  reachFailures,
  saveAddress,
  saveCopyOnward,
  usePlacementSources,
  type PlacementChoice,
} from "./NodePlacement";

/** How often the window asks whether the new instance has joined. */
export const ADOPT_POLL_MS = 3000;

type AddKind = NodeKind | "zfs";

/** joining is the instance of the group the window adopts: one of the kind
 *  that is open to this server and joined after the window opened. A computer
 *  joins only to be planned, and a server this one let go is added again, so
 *  either counts when it was there before. */
function joining(candidates: NodeCandidate[], before: Set<string>, kind: NodeKind): NodeCandidate | undefined {
  return candidates.find(
    (c) =>
      c.state === "open" &&
      (c.deployment === "desktop") === (kind === "computer") &&
      (kind === "computer" || c.released || !before.has(c.memberId)),
  );
}

const KINDS: Record<AddKind, { title: TranslationKey; text: TranslationKey; glyph: ReactNode }> = {
  computer: { title: "nodes.kindComputer", text: "nodes.kindComputerText", glyph: <IconDesktop /> },
  server: { title: "nodes.kindServerBombVault", text: "nodes.kindServerText", glyph: <IconServer /> },
  zfs: { title: "nodes.kindZfs", text: "nodes.kindZfsText", glyph: <IconZFS /> },
};

/** AddNodeWindow offers a ZFS server as a third kind when onZfs is given. */
export function AddNodeWindow({ onClose, onChanged, onZfs }: { onClose: () => void; onChanged: () => void; onZfs?: () => void }) {
  const { t } = useT();
  const { push } = useToast();
  const { sources, reload } = usePlacementSources();
  const [step, setStep] = useState(1);
  const [picked, setPicked] = useState<AddKind>("server");
  const kind: NodeKind = picked === "computer" ? "computer" : "server";
  const computer = kind === "computer";
  // The instances there were when the window opened, so a new one stands out.
  const [known, setKnown] = useState<Set<string> | null>(null);
  const [members, setMembers] = useState<Set<string> | null>(null);
  // A member is asked once, so a refusal is not repeated on every poll.
  const asked = useRef(new Set<string>());
  const [joined, setJoined] = useState<NodeView | null>(null);
  const [plan, setPlan] = useState(true);
  const [choice, setChoice] = useState<PlacementChoice | null>(null);
  const [startAt, setStartAt] = useState("03:00");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [failures, setFailures] = useState<string[] | null>(null);
  // The page hands a new callback on every render, which would restart the
  // polling before it ever asks.
  const changedRef = useRef(onChanged);
  changedRef.current = onChanged;

  useEffect(() => {
    listNodes()
      .then((res) => setKnown(new Set((res.nodes ?? []).map((n) => n.id))))
      .catch(() => setKnown(new Set()));
    listNodeCandidates()
      .then((res) => setMembers(new Set((res.candidates ?? []).map((c) => c.memberId))))
      .catch(() => setMembers(new Set()));
  }, []);

  useEffect(() => {
    // The sources often arrive before the kind is picked, and a computer
    // cannot keep its backups itself.
    if (sources && (!choice || (computer && choice.kind === "node"))) setChoice(firstChoice(sources, undefined, computer));
  }, [sources, choice, computer]);

  // Nothing but the instance joining tells the window it is there, so it asks.
  useEffect(() => {
    if (step !== 2 || joined || !known || !members) return;
    const timer = window.setInterval(() => {
      listNodeCandidates()
        .then(async (res) => {
          const member = joining(res.candidates ?? [], members, kind);
          if (!member || asked.current.has(member.memberId)) return;
          asked.current.add(member.memberId);
          const adopted = await adoptMember(member.memberId);
          if (!adopted.ok) setError(adopted.error ?? t("settings.error"));
        })
        .catch(() => undefined);
      listNodes()
        .then((res) => {
          const fresh = res.nodes?.find((n) => !known.has(n.id) && n.adoptedAt > 0 && isComputer(n) === computer);
          if (!fresh) return;
          setJoined(fresh);
          const suggested = parseCadenceString(computer ? fresh.filesCadence : fresh.containersCadence).time;
          if (suggested) setStartAt(suggested);
          changedRef.current();
        })
        .catch(() => undefined);
    }, ADOPT_POLL_MS);
    return () => window.clearInterval(timer);
  }, [step, joined, known, members, kind, computer, t]);

  const placeable = !!sources && !!choice && placementReady(choice, sources);
  const nowhere = !!sources && !sources.receiver && sources.locations.length === 0;

  async function finish() {
    if (!joined || failures) return onClose();
    if (!plan) return onClose();
    setBusy(true);
    setError(null);
    try {
      const daily = `daily ${startAt}`;
      const said = await setNodePlanned(joined.id, true);
      if (!said.ok) return setError(said.error ?? t("settings.error"));
      const saved = await setNodeSchedule(joined.id, computer ? { files: daily } : { containers: daily, files: daily });
      if (!saved.ok) return setError(saved.error ?? t("settings.error"));
      if (!placeable || !choice || !sources) return onClose();
      const refused = await saveAddress(choice, sources, t);
      if (refused) return setError(refused);
      const res = await placeNode(joined.id, placementOf(choice));
      if (!res.ok) return setError(placeError(t, res));
      const failed = reachFailures(t, res.reach);
      const copyRefused = choice.copyOnward ? await saveCopyOnward(joined.id, true, t) : null;
      if (copyRefused) failed.push(copyRefused);
      if (failed.length > 0) return setFailures(failed);
      push(placedSentence(t, choice, placementTarget(choice, sources)), "success");
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("settings.error"));
    } finally {
      setBusy(false);
      onChanged();
    }
  }

  const go = (next: number) => {
    setError(null);
    setStep(next);
  };
  const name = joined?.name ?? "";

  const footer =
    step === 1 ? (
      <>
        <Button label={t("common.cancel")} labelKey="common.cancel" tone="neutral" onClick={onClose} />
        <Button label={t("nodes.next")} labelKey="nodes.next" tone="accent" onClick={() => (picked === "zfs" ? onZfs?.() : go(2))} />
      </>
    ) : step === 2 ? (
      <>
        <Button label={t("common.back")} labelKey="common.back" tone="neutral" onClick={() => go(1)} />
        <Button label={t("nodes.next")} labelKey="nodes.next" tone="accent" onClick={() => go(3)} disabled={!joined} />
      </>
    ) : (
      <>
        <Button label={t("common.back")} labelKey="common.back" tone="neutral" onClick={() => go(2)} disabled={busy || !!failures} />
        <Button
          label={t("common.done")}
          labelKey="common.done"
          tone="accent"
          onClick={() => void finish()}
          busy={busy}
          disabled={busy || (plan && !failures && !placeable && !nowhere)}
        />
      </>
    );

  return (
    <InstanceWindow title={t("instances.add")} hint={t("nodes.tip")} onClose={onClose} footer={footer}>
      <StepBar
        steps={[t("nodes.step.kind"), t("nodes.step.phrase"), t("nodes.step.plan")]}
        current={step}
        reach={joined ? 3 : picked === "zfs" ? 1 : 2}
        label={t("nodes.steps")}
        onGo={go}
      />

      {step === 1 && (
        <>
          <p className="text-sm text-stone-textSub">{t("nodes.kindIntro")}</p>
          <Choices label={t("nodes.step.kind")}>
            {(onZfs ? (["computer", "server", "zfs"] as const) : (["computer", "server"] as const)).map((k) => (
              <Choice
                key={k}
                on={picked === k}
                title={t(KINDS[k].title)}
                text={t(KINDS[k].text)}
                picture={<span className="grid h-10 w-10 place-items-center [&>svg]:h-7 [&>svg]:w-7">{KINDS[k].glyph}</span>}
                onPick={() => !joined && setPicked(k)}
              />
            ))}
          </Choices>
        </>
      )}

      {step === 2 && (
        <>
          <JoinPhrase kind={kind} />
          <div role="status" data-testid="node-join" className="flex flex-col gap-1.5 rounded-card bg-stone-surface2 p-3">
            {joined ? (
              <span className="inline-flex items-center gap-1.5 text-sm text-statusOk">
                <CheckDraw />
                {t("nodes.joined").replace("{name}", () => name)}
              </span>
            ) : (
              <span className="inline-flex items-center gap-2 text-sm text-stone-textSub">
                <BusyRing />
                {t(computer ? "nodes.waitingForComputer" : "nodes.waitingForServer")}
              </span>
            )}
          </div>
        </>
      )}

      {step === 3 && joined && (
        <>
          <Rows>
            <SettingRow label={t("nodes.planHere")} hint={t(computer ? "nodes.planHereComputerTip" : "nodes.planHereTip").replace("{name}", () => name)}>
              <Toggle label={t("nodes.planHere")} hideLabel checked={plan} onChange={setPlan} disabled={busy || !!failures} />
            </SettingRow>
          </Rows>
          {plan && sources && choice && (
            <PlacementFields choice={choice} sources={sources} onChange={setChoice} onReload={reload} computer={computer} />
          )}
          {plan && sources && (
            <Rows>
              <SettingRow label={t("nodes.startAt")} hint={t(computer ? "nodes.computerStartAtTip" : "nodes.startAtTip")} narrow>
                <TimePicker value={startAt} onChange={setStartAt} label={t("nodes.startAt")} />
              </SettingRow>
            </Rows>
          )}
          {plan && !sources && <p className="text-sm text-stone-textMuted">{t("dashboard.checking")}</p>}
          {!plan && <p className="text-sm text-stone-textSub">{t("nodes.planOffNote").replace("{name}", () => name)}</p>}
          {failures?.map((failure) => (
            <p key={failure} role="alert" className="text-sm text-statusWarn wrap-break-word">
              {failure}
            </p>
          ))}
        </>
      )}

      {error && (
        <p role="alert" className="text-sm text-statusFail wrap-break-word">
          {error}
        </p>
      )}
    </InstanceWindow>
  );
}
