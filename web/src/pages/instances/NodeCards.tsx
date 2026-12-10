import { Fragment, useState } from "react";

import { Badge } from "../../components/Badge";
import { Button } from "../../components/Button";
import { IconLink, IconUnlink } from "../../components/glyphs";
import { InfoBubble } from "../../components/InfoBubble";
import { IconPencil } from "../../components/navGlyphs";
import { releaseNode, setNodePlanned, type NodeView } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { WAITING } from "../../lib/nodeWaiting";
import { relativeTime } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { useConfirm } from "../../lib/useConfirm";
import { Facts, Figure, InstanceCard } from "./InstanceCard";
import { Rows, SettingRow } from "../../components/storage/rows";
import { Toggle } from "../../components/Toggle";
import { RejoinWindow } from "./NodePhrase";
import { PlacementWindow } from "./NodePlacement";
import { NodeCardSchedule } from "./NodeSchedule";
import { isAdopted, isComputer, isPlanned } from "../../lib/useNodes";

const PLACEMENT_LABEL = { receiver: "nodes.fig.receiver", location: "nodes.fig.location", node: "nodes.fig.onNode" } as const;

/** hostOf is the host of an address such as https://backup.tower.example.org,
 *  and anything else as it is. */
function hostOf(target: string): string {
  try {
    return new URL(target).host || target;
  } catch {
    return target;
  }
}

/** ComputerFigures are what a computer's card adds: when it last backed up,
 *  and what holds back the backup that is due. */
function ComputerFigures({ node }: { node: NodeView }) {
  const { t } = useT();
  return (
    <>
      <Figure
        value={node.lastBackup ? relativeTime(t, node.lastBackup) : t("containers.never")}
        label={t("nodes.fig.lastBackup")}
      />
      <WaitingFigure node={node} />
    </>
  );
}

/** WaitingFigure says what a node waits for before it backs up. Only an
 *  unreachable target needs someone to act, so only it is marked. */
function WaitingFigure({ node }: { node: NodeView }) {
  const { t } = useT();
  const waiting = node.waiting && WAITING[node.waiting];
  if (!waiting) return null;
  return (
    <Figure
      value={
        <span data-node-waiting={node.waiting} className={`inline-flex items-center gap-1 ${node.waiting === "unreachable" ? "text-statusWarn" : ""}`}>
          {t(waiting.label)}
          <InfoBubble tip={t(waiting.tip).replace("{name}", () => node.name)} />
        </span>
      }
      label={t("nodes.fig.waiting")}
    />
  );
}

/** PlanSwitch lets this server plan an instance that joined with the phrase,
 *  or hands its backups back to the instance's own plan. */
function PlanSwitch({ node, onChanged, onPlanned }: { node: NodeView; onChanged: () => void; onPlanned: () => void }) {
  const { t } = useT();
  const { push } = useToast();
  const { confirm, confirmDialog } = useConfirm();
  const [busy, setBusy] = useState(false);
  const planned = isPlanned(node);

  async function change(on: boolean) {
    if (!on && !(await confirm(t("nodes.planStopAsk").replace("{name}", () => node.name), { confirmKey: "nodes.planStop" }))) return;
    setBusy(true);
    try {
      const res = await setNodePlanned(node.id, on);
      if (!res.ok) throw new Error(res.error ?? t("settings.error"));
      onChanged();
      if (on && !node.placement) onPlanned();
    } catch (err) {
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
    } finally {
      setBusy(false);
    }
  }

  return (
    <SettingRow label={t("nodes.planHere")} hint={t(isComputer(node) ? "nodes.planHereComputerTip" : "nodes.planHereTip").replace("{name}", () => node.name)} narrow>
      <span data-plan-switch={planned ? "on" : "off"} className="flex">
        <Toggle label={t("nodes.planHere")} hideLabel checked={planned} disabled={busy || !isAdopted(node)} onChange={(on) => void change(on)} />
      </span>
      {confirmDialog}
    </SettingRow>
  );
}

/** NodeBadge says whether a node is there, waits for its first start or is
 *  being released. */
export function NodeBadge({ node }: { node: NodeView }) {
  const { t } = useT();
  if (node.state === "releasing") {
    return (
      <Badge tone="warn" size="large">
        {t("nodes.releasing")}
        <InfoBubble tip={t("nodes.releasingTip")} onAccent />
      </Badge>
    );
  }
  if (node.adoptedAt === 0) {
    return (
      <Badge tone="neutral" size="large">
        {t("nodes.waiting")}
      </Badge>
    );
  }
  return (
    <Badge tone={node.online ? "ok" : "neutral"} size="large">
      {t(node.online ? "instances.connected" : "instances.inactive")}
    </Badge>
  );
}

/** NodeCards are the instances that joined this one with the phrase: servers
 *  and computers this instance plans, and computers that still plan their own
 *  backups until someone here allows it. */
export function NodeCards({
  nodes,
  firstIndex,
  onChanged,
}: {
  nodes: NodeView[];
  firstIndex: number;
  onChanged: () => void;
}) {
  const { t } = useT();
  const { push } = useToast();
  const { confirm, confirmDialog } = useConfirm();
  const [placing, setPlacing] = useState<NodeView | null>(null);
  const [rejoining, setRejoining] = useState<NodeView | null>(null);

  async function release(node: NodeView) {
    const ask = t("nodes.releaseAsk").replace("{name}", () => node.name);
    if (!(await confirm(ask, { confirmKey: "nodes.release" }))) return;
    try {
      const res = await releaseNode(node.id);
      if (!res.ok) {
        push(res.error ?? t("settings.error"), "fail");
        return;
      }
      push(t(res.told ? "nodes.released" : "nodes.releaseLater").replace("{name}", () => node.name), res.told ? "success" : "warn");
    } catch (err) {
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
    }
    onChanged();
  }

  return (
    <>
      {nodes.map((node, i) => {
        const releasing = node.state === "releasing";
        const adopted = isAdopted(node);
        const away = adopted && !node.online;
        const computer = isComputer(node);
        const planned = isPlanned(node);
        const canPlanItself = computer || node.paired === "phrase";
        return (
          <InstanceCard
            key={node.id}
            cardKey={`node:${node.id}`}
            name={node.name}
            kind="node"
            caption={computer ? t("nodes.kindComputer") : undefined}
            os={node.os}
            badges={<NodeBadge node={node} />}
            facts={
              <Facts
                items={[
                  node.version,
                  away && node.lastSeen && t("instances.lastSeen").replace("{time}", () => relativeTime(t, node.lastSeen!)),
                ]}
              />
            }
            figures={
              planned ? (
              <>
                <Figure
                  value={
                    node.placementTarget ? (
                      <bdi dir="ltr" title={node.placementTarget} className="wrap-anywhere">
                        {/* A host wraps after a dot rather than inside a name. */}
                        {hostOf(node.placementTarget)
                          .split(".")
                          .map((part, i) => (
                            <Fragment key={i}>
                              {i > 0 && (
                                <>
                                  .<wbr />
                                </>
                              )}
                              {part}
                            </Fragment>
                          ))}
                      </bdi>
                    ) : (
                      t("nodes.notPlaced")
                    )
                  }
                  label={t(node.placement ? PLACEMENT_LABEL[node.placement] : "nodes.fig.backupsTo")}
                />
                {computer && adopted && <ComputerFigures node={node} />}
                {node.failures > 0 && (
                  <Figure value={<span className="text-statusFail">{node.failures}</span>} label={t("dashboard.statErrors")} />
                )}
                {node.copyOnward && (
                  <Figure
                    value={node.copiesTo?.length ? <bdi className="wrap-anywhere">{node.copiesTo.join(", ")}</bdi> : t("nodes.copiesNowhere")}
                    label={t("nodes.fig.copiesTo")}
                  />
                )}
              </>
              ) : (
                <>
                  <Figure value={t("nodes.ownPlan")} label={t("nodes.fig.plan")} />
                  <WaitingFigure node={node} />
                </>
              )
            }
            actions={
              !releasing && (
                <>
                  {planned && (
                    <span data-new-way="edit-placement" className="flex">
                      <Button
                        label={t("nodes.editPlacement")}
                        labelKey="nodes.editPlacement"
                        glyph={<IconPencil />}
                        tone="neutral"
                        disabled={!adopted}
                        title={adopted ? undefined : t("nodes.placementWaits")}
                        onClick={() => setPlacing(node)}
                      />
                    </span>
                  )}
                  <Button label={t("nodes.rejoin")} labelKey="nodes.rejoin" glyph={<IconLink />} tone="neutral" onClick={() => setRejoining(node)} />
                  <Button label={t("nodes.release")} labelKey="nodes.release" glyph={<IconUnlink />} tone="neutral" onClick={() => void release(node)} />
                </>
              )
            }
            index={firstIndex + i}
          >
            {!releasing && (canPlanItself || planned) && (
              // The switch and the schedules it brings are one setting, so no line parts them.
              <Rows plain>
                {canPlanItself && <PlanSwitch node={node} onChanged={onChanged} onPlanned={() => setPlacing(node)} />}
                {planned && <NodeCardSchedule node={node} onSaved={onChanged} />}
              </Rows>
            )}
          </InstanceCard>
        );
      })}
      {confirmDialog}
      {placing && <PlacementWindow node={placing} onClose={() => setPlacing(null)} onSaved={onChanged} />}
      {rejoining && <RejoinWindow node={rejoining} onClose={() => setRejoining(null)} onChanged={onChanged} />}
    </>
  );
}
