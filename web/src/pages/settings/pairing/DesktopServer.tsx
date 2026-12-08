// The desktop app's card on the Pairing page of Settings: the field to join
// a server with the server's twelve words, or the server it joined and the
// way to leave it. Joining changes nothing on its own: the computer keeps its plan
// until someone on the server lets the server plan it.
import { useCallback, useEffect, useId, useState } from "react";

import { Button } from "../../../components/Button";
import { IconUnlink } from "../../../components/glyphs";
import { Rows, SettingRow } from "../../../components/storage/rows";
import { getGroup, joinGroup, leaveGroup, type GroupMember, type GroupState } from "../../../lib/api";
import { useT } from "../../../lib/i18n";
import { useToast } from "../../../lib/toast";
import { useConfirm } from "../../../lib/useConfirm";
import { Card, CardFoot } from "../shared";
import { refusalText } from "./PhraseCard";
import { usePhraseEntry } from "./PhraseInput";

/** joinedServer is the server a computer's group holds, if it joined one. */
export function joinedServer(group: GroupState | null): GroupMember | undefined {
  return group?.active ? group.members.find((m) => m.kind !== "android") : undefined;
}

/** useLeaveServer asks before this computer leaves its server, and then
 *  leaves it. */
export function useLeaveServer(onLeft: () => void) {
  const { t } = useT();
  const { push } = useToast();
  const { confirm, confirmDialog } = useConfirm();

  async function leave(server: GroupMember) {
    if (!(await confirm(t("desktop.leaveAsk").replace("{server}", () => server.name), { confirmKey: "desktop.leave" }))) return;
    const res = await leaveGroup().catch((err: unknown) => ({ ok: false, error: err instanceof Error ? err.message : undefined }));
    if (!res.ok) push(res.error ?? t("settings.error"), "fail");
    onLeft();
  }

  return { leave, confirmDialog };
}

function JoinCard({ onJoined, hueIndex }: { onJoined: (group: GroupState) => void; hueIndex: number }) {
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
    <Card title={t("desk.join")} hueIndex={hueIndex}>
      <div data-server="join" className="flex flex-col gap-4">
        <p className="text-sm text-stone-textSub">{t("desktop.joinIntro")}</p>
        {field}
        <CardFoot>
          {paste}
          {pair}
        </CardFoot>
      </div>
    </Card>
  );
}

function JoinedCard({ server, plans, onLeft, hueIndex }: { server: GroupMember; plans: boolean; onLeft: () => void; hueIndex: number }) {
  const { t } = useT();
  const { leave, confirmDialog } = useLeaveServer(onLeft);
  return (
    <Card title={t("desk.connectedTo").replace("{home}", () => server.name)} hueIndex={hueIndex}>
      <div data-server="joined" className="flex flex-col gap-4">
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
        <CardFoot>
          <Button label={t("desktop.leave")} labelKey="desktop.leave" glyph={<IconUnlink />} tone="neutral" onClick={() => void leave(server)} />
        </CardFoot>
      </div>
      {confirmDialog}
    </Card>
  );
}

/** DesktopServer is the card under the steps of the Pairing page in the
 *  desktop app. */
export function DesktopServer({ hueIndex }: { hueIndex: number }) {
  const [group, setGroup] = useState<GroupState | null>(null);

  const read = useCallback(() => {
    getGroup()
      .then(setGroup)
      .catch(() => undefined);
  }, []);
  useEffect(read, [read]);

  if (!group) return null;
  const server = joinedServer(group);
  return server ? (
    <JoinedCard server={server} plans={!!group.plannedBy} onLeft={read} hueIndex={hueIndex} />
  ) : (
    <JoinCard onJoined={setGroup} hueIndex={hueIndex} />
  );
}
