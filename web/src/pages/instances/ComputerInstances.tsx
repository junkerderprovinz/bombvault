// The Instances page of the desktop app: this computer, and the server it
// joined with the server's twelve words, or the field to join one. Joining
// changes nothing on its own: the computer keeps its plan until someone on
// the server lets the server plan it.
import { useCallback, useEffect, useId, useState, type CSSProperties } from "react";

import { Badge } from "../../components/Badge";
import { Button } from "../../components/Button";
import { IconUnlink } from "../../components/glyphs";
import { Rows, SettingRow } from "../../components/storage/rows";
import { getGroup, getHealth, joinGroup, leaveGroup, type GroupMember, type GroupState } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { useConfirm } from "../../lib/useConfirm";
import { refusalText } from "../settings/pairing/PhraseCard";
import { usePhraseEntry } from "../settings/pairing/PhraseInput";
import { Facts, InstanceCard, ThisInstanceBadge } from "./InstanceCard";

/** JoinCard takes the server's twelve words, in the field the server's own
 *  Pairing page uses. */
function JoinCard({ onJoined, index }: { onJoined: (group: GroupState) => void; index: number }) {
  const { t, lang } = useT();
  const { push } = useToast();
  const id = useId();
  const [busy, setBusy] = useState(false);

  async function join(phrase: string): Promise<string | null> {
    setBusy(true);
    try {
      const res = await joinGroup(phrase);
      if (!res.ok) return refusalText(t, lang, res);
      onJoined(res);
      push(t("desktop.joined").replace("{server}", () => res.members[0]?.name ?? ""), "success");
      return null;
    } catch (err) {
      return err instanceof Error ? err.message : t("pairing.actionError");
    } finally {
      setBusy(false);
    }
  }

  const { field, paste, pair } = usePhraseEntry({
    id: `join-${id}`,
    label: t("desk.joinLabel"),
    tip: t("desk.joinTip"),
    busy,
    onPair: join,
    t,
  });

  return (
    <section
      data-instance="join"
      aria-labelledby={`join-${id}-title`}
      style={{ "--row-i": String(index) } as CSSProperties}
      className="flex flex-col gap-4 glim-card p-5 md:p-7 glim-stagger-row"
    >
      <div className="flex flex-col gap-1">
        <h2 id={`join-${id}-title`} className="font-semibold text-stone-text">
          {t("desk.join")}
        </h2>
        <p className="text-sm text-stone-textSub">{t("desktop.joinIntro")}</p>
      </div>
      {field}
      <div className="flex flex-wrap justify-end gap-2">
        {paste}
        {pair}
      </div>
    </section>
  );
}

/** ServerCard is the server this computer joined, and who plans its backups. */
function ServerCard({ server, plans, onLeft, index }: { server: GroupMember; plans: boolean; onLeft: () => void; index: number }) {
  const { t } = useT();
  const { push } = useToast();
  const { confirm, confirmDialog } = useConfirm();

  async function leave() {
    if (!(await confirm(t("desktop.leaveAsk").replace("{server}", () => server.name), { confirmKey: "desktop.leave" }))) return;
    const res = await leaveGroup().catch((err: unknown) => ({ ok: false, error: err instanceof Error ? err.message : undefined }));
    if (!res.ok) push(res.error ?? t("settings.error"), "fail");
    onLeft();
  }

  return (
    <InstanceCard
      cardKey={`member:${server.id}`}
      name={server.name}
      kind="member"
      os={server.os}
      badges={
        <Badge tone="ok" size="large">
          {t("instances.connected")}
        </Badge>
      }
      facts={<Facts items={[server.version]} />}
      actions={<Button label={t("desktop.leave")} labelKey="desktop.leave" glyph={<IconUnlink />} tone="neutral" onClick={() => void leave()} />}
      index={index}
    >
      <Rows>
        <SettingRow
          label={t("desk.plannedBy")}
          note={t(plans ? "desktop.plannedByServer" : "desktop.plansItself").replaceAll("{server}", server.name)}
        >
          <span data-planned-by={plans ? "server" : "here"} className="text-sm font-semibold text-stone-text">
            {plans ? server.name : t("desk.plannedHere")}
          </span>
        </SettingRow>
      </Rows>
      {confirmDialog}
    </InstanceCard>
  );
}

/** ComputerInstances is what the Instances page holds in the desktop app. */
export function ComputerInstances({ name }: { name: string }) {
  const { t } = useT();
  const [group, setGroup] = useState<GroupState | null>(null);
  const [health, setHealth] = useState<{ version?: string; os?: string }>({});

  const read = useCallback(() => {
    getGroup()
      .then(setGroup)
      .catch(() => undefined);
  }, []);

  useEffect(() => {
    read();
    getHealth()
      .then(setHealth)
      .catch(() => undefined);
  }, [read]);

  const server = group?.active ? group.members.find((m) => m.kind !== "android") : undefined;

  return (
    <div className="@container flex flex-col gap-4 glim-content-fade">
      <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,36rem),1fr))] gap-4">
        <InstanceCard
          cardKey="self"
          name={name || t("instances.thisInstance")}
          kind="self"
          caption={t("nodes.kindComputer")}
          os={health.os}
          badges={<ThisInstanceBadge />}
          facts={<Facts items={[health.version]} />}
          index={0}
        />
        {group && server && <ServerCard server={server} plans={!!group.plannedBy} onLeft={read} index={1} />}
        {group && !server && <JoinCard onJoined={setGroup} index={1} />}
      </div>
    </div>
  );
}
