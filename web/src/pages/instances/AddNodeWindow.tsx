// Adding a node takes four steps: whether it is a server or a computer, its
// name, which makes its APP_KEY, where and when its backups are to go, and the
// compose file that starts a server or the pairing code a computer's tray takes.
// The window then waits until the node answers, and only then sends it where
// its backups go, since a node takes that from the home it has adopted.

import { useEffect, useState } from "react";
import { addNode, listNodes, placeNode, setNodeSchedule, type NodeCompose, type NodeKind, type NodeView } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { secretsSentence } from "../../lib/secretsRefusal";
import { useOwnLogin } from "../../lib/useOwnLogin";
import { BusyRing } from "../../components/BusyRing";
import { Button } from "../../components/Button";
import { CheckDraw } from "../../components/CheckDraw";
import { Choice, Choices } from "../../components/entry/Choice";
import { IconLaptop } from "../../components/glyphs";
import { withinBase } from "../../lib/base";
import { StepBar } from "../../components/restore/StepBar";
import { Rows, SettingRow } from "../../components/storage/rows";
import { ComposeView, PairingView } from "./NodeCompose";
import { parseCadenceString } from "../../components/CadenceBuilder";
import { TimePicker } from "../../components/TimePicker";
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

const INPUT = "rounded-control bg-stone-surface2 text-stone-text text-sm px-3 py-1.5 glim-field-focus";

/** How often the window asks whether the node has come online. */
export const ADOPT_POLL_MS = 3000;

type Placed = { state: "waiting" } | { state: "sending" } | { state: "done"; failures: string[] } | { state: "failed"; error: string };

/** KindPicture is the mark of each kind in the first step: the logo for a
 *  server that runs BombVault, a laptop for a computer. */
function KindPicture({ kind }: { kind: NodeKind }) {
  return (
    <span className="grid h-10 w-10 place-items-center [&>svg]:h-7 [&>svg]:w-7">
      {kind === "server" ? (
        <img src={withinBase("/logo.svg")} alt="" aria-hidden="true" draggable={false} className="h-10 w-10 object-contain" />
      ) : (
        <IconLaptop />
      )}
    </span>
  );
}

export function AddNodeWindow({ onClose, onChanged }: { onClose: () => void; onChanged: () => void }) {
  const { t } = useT();
  const ownLogin = useOwnLogin();
  const { sources, reload } = usePlacementSources();
  const [step, setStep] = useState(1);
  const [kind, setKind] = useState<NodeKind>("server");
  const computer = kind === "computer";
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [created, setCreated] = useState<{ node: NodeView; compose: NodeCompose; pairing?: string } | null>(null);
  const [choice, setChoice] = useState<PlacementChoice | null>(null);
  const [adopted, setAdopted] = useState(false);
  const [placed, setPlaced] = useState<Placed>({ state: "waiting" });
  // The node arrives with both sections daily at the time this instance
  // picked for it, half an hour after its own containers.
  const [startAt, setStartAt] = useState("");

  useEffect(() => {
    // The sources often arrive before the kind is picked, and a computer
    // cannot keep its backups itself.
    if (sources && (!choice || (computer && choice.kind === "node"))) setChoice(firstChoice(sources, undefined, computer));
  }, [sources, choice, computer]);

  // Nothing but the node starting tells the window it is there, so it asks.
  const nodeId = created?.node.id;
  useEffect(() => {
    if (step !== 4 || !nodeId || adopted) return;
    const timer = window.setInterval(() => {
      listNodes()
        .then((res) => {
          if (res.nodes?.some((n) => n.id === nodeId && n.adoptedAt > 0)) setAdopted(true);
        })
        .catch(() => undefined);
    }, ADOPT_POLL_MS);
    return () => window.clearInterval(timer);
  }, [step, nodeId, adopted]);

  const placeable = !!sources && !!choice && placementReady(choice, sources);
  const nowhere = !!sources && !sources.receiver && sources.locations.length === 0;

  useEffect(() => {
    if (!adopted || !nodeId || !choice || !placeable || placed.state !== "waiting") return;
    setPlaced({ state: "sending" });
    onChanged();
    placeNode(nodeId, placementOf(choice))
      .then(async (res) => {
        if (!res.ok) return setPlaced({ state: "failed", error: placeError(t, res) });
        const failures = reachFailures(t, res.reach);
        const refused = choice.copyOnward ? await saveCopyOnward(nodeId, true, t) : null;
        setPlaced({ state: "done", failures: refused ? [...failures, refused] : failures });
      })
      .catch((err: unknown) => setPlaced({ state: "failed", error: err instanceof Error ? err.message : t("settings.error") }))
      .finally(onChanged);
  }, [adopted, nodeId, choice, placeable, placed.state, onChanged, t]);

  async function create() {
    if (created) {
      setStep(3);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const res = await addNode(name.trim(), kind);
      if (res.node && res.compose) {
        setCreated({ node: res.node, compose: res.compose, pairing: res.pairing });
        setStartAt(parseCadenceString(computer ? res.node.filesCadence : res.node.containersCadence).time);
        onChanged();
        setStep(3);
        return;
      }
      if (ownLogin.handled(res)) return;
      setError(secretsSentence(t, res.code) ?? res.error ?? t("settings.error"));
    } catch (err) {
      setError(err instanceof Error ? err.message : t("settings.error"));
    } finally {
      setBusy(false);
    }
  }

  async function confirmPlacement() {
    if (!choice || !sources || !created) return;
    setBusy(true);
    setError(null);
    try {
      const daily = `daily ${startAt}`;
      const saved = await setNodeSchedule(created.node.id, computer ? { files: daily } : { containers: daily, files: daily }).catch((err: unknown) => ({
        ok: false as const,
        error: err instanceof Error ? err.message : undefined,
      }));
      let refused = saved.ok ? null : (saved.error ?? t("settings.error"));
      if (!refused && placeable) refused = await saveAddress(choice, sources, t);
      if (refused) setError(refused);
      else setStep(4);
    } finally {
      setBusy(false);
    }
  }

  const go = (next: number) => {
    setError(null);
    setStep(next);
  };
  const target = choice && sources && placeable ? placementTarget(choice, sources) : "";
  const nodeName = created?.node.name ?? name.trim();

  const footer =
    step === 1 ? (
      <>
        <Button label={t("common.cancel")} labelKey="common.cancel" tone="neutral" onClick={onClose} />
        <Button label={t("nodes.next")} labelKey="nodes.next" tone="accent" onClick={() => go(2)} />
      </>
    ) : step === 2 ? (
      <>
        <Button label={t("common.back")} labelKey="common.back" tone="neutral" onClick={() => go(1)} disabled={busy} />
        <Button label={t("nodes.next")} labelKey="nodes.next" tone="accent" onClick={() => void create()} busy={busy} disabled={busy || name.trim() === ""} />
      </>
    ) : step === 3 ? (
      <>
        <Button label={t("common.back")} labelKey="common.back" tone="neutral" onClick={() => go(2)} disabled={busy} />
        <Button
          label={t("nodes.next")}
          labelKey="nodes.next"
          tone="accent"
          onClick={() => void confirmPlacement()}
          busy={busy}
          disabled={busy || (!placeable && !nowhere)}
        />
      </>
    ) : (
      <>
        <Button label={t("common.back")} labelKey="common.back" tone="neutral" onClick={() => go(3)} disabled={adopted} />
        <Button label={t("common.done")} labelKey="common.done" tone="accent" onClick={onClose} />
      </>
    );

  return (
    <InstanceWindow title={t("nodes.add")} hint={t("nodes.tip")} onClose={onClose} footer={footer}>
      <StepBar
        steps={[t("nodes.step.kind"), t("nodes.step.name"), t("nodes.step.placement"), t(computer ? "nodes.step.pair" : "nodes.step.compose")]}
        current={step}
        reach={created ? (step === 4 || placeable || nowhere ? 4 : 3) : 2}
        label={t("nodes.steps")}
        onGo={(next) => (next === 4 ? void confirmPlacement() : go(next))}
      />

      {step === 1 && (
        <>
          <p className="text-sm text-stone-textSub">{t("nodes.kindIntro")}</p>
          <Choices label={t("nodes.step.kind")}>
            {(["server", "computer"] as const).map((k) => (
              <Choice
                key={k}
                on={kind === k}
                title={t(k === "server" ? "nodes.kindServer" : "nodes.kindComputer")}
                text={t(k === "server" ? "nodes.kindServerText" : "nodes.kindComputerText")}
                picture={<KindPicture kind={k} />}
                onPick={() => !created && setKind(k)}
              />
            ))}
          </Choices>
        </>
      )}

      {step === 2 && (
        <>
          <p className="text-sm text-stone-textSub">{t(computer ? "nodes.computerNameIntro" : "nodes.nameIntro")}</p>
          <Rows>
            <SettingRow label={t("nodes.step.name")} hint={t(computer ? "nodes.computerNameTip" : "nodes.nameTip")} htmlFor="bv-node-name">
              <input
                id="bv-node-name"
                type="text"
                value={name}
                onChange={(e) => setName(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && name.trim() !== "" && !busy) void create();
                }}
                placeholder={computer ? "work-laptop" : "vps-falkenstein"}
                maxLength={64}
                disabled={!!created}
                spellCheck={false}
                autoComplete="off"
                autoFocus
                className={`${INPUT} w-72 max-w-full`}
              />
            </SettingRow>
          </Rows>
        </>
      )}

      {step === 3 && sources && choice && (
        <PlacementFields choice={choice} sources={sources} onChange={setChoice} onReload={reload} computer={computer} />
      )}
      {step === 3 && sources && startAt && (
        <Rows>
          <SettingRow label={t("nodes.startAt")} hint={t(computer ? "nodes.computerStartAtTip" : "nodes.startAtTip")} narrow>
            <TimePicker value={startAt} onChange={setStartAt} label={t("nodes.startAt")} />
          </SettingRow>
        </Rows>
      )}
      {step === 3 && !sources && <p className="text-sm text-stone-textMuted">{t("dashboard.checking")}</p>}

      {step === 4 && created && (
        <>
          {created.pairing ? <PairingView code={created.pairing} name={nodeName} /> : <ComposeView values={created.compose} />}
          <div role="status" data-testid="node-adoption" className="flex flex-col gap-1.5 rounded-card bg-stone-surface2 p-3">
            {adopted ? (
              <span className="inline-flex items-center gap-1.5 text-sm text-statusOk">
                <CheckDraw />
                {t("nodes.online").replace("{name}", () => nodeName)}
              </span>
            ) : (
              <span className="inline-flex items-center gap-2 text-sm text-stone-textSub">
                <BusyRing />
                {t(created.pairing ? "nodes.waitingForPair" : "nodes.waitingFor").replace("{name}", () => nodeName)}
              </span>
            )}
            {target && placed.state === "waiting" && (
              <span className="text-xs text-stone-textMuted">{choice && placedSentence(t, choice, target, true)}</span>
            )}
            {!target && <span className="text-xs text-stone-textMuted">{t("nodes.placementWaits")}</span>}
            {placed.state === "sending" && (
              <span className="inline-flex items-center gap-2 text-xs text-stone-textSub">
                <BusyRing />
                {t("nodes.placing")}
              </span>
            )}
            {placed.state === "done" && placed.failures.length === 0 && (
              <span className="inline-flex items-center gap-1.5 text-xs text-statusOk">
                <CheckDraw />
                {choice && placedSentence(t, choice, target)}
              </span>
            )}
            {placed.state === "done" &&
              placed.failures.map((failure) => (
                <span key={failure} className="text-xs text-statusWarn wrap-break-word">
                  {failure}
                </span>
              ))}
            {placed.state === "failed" && <span className="text-xs text-statusFail wrap-break-word">{placed.error}</span>}
          </div>
        </>
      )}

      {error && (
        <p role="alert" className="text-sm text-statusFail wrap-break-word">
          {error}
        </p>
      )}
      {ownLogin.dialog}
    </InstanceWindow>
  );
}
