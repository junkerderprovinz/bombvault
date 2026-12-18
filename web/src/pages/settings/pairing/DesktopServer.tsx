// The desktop app's card on the Pairing page of Settings, in the form of the
// server's phrase card: the tile that takes the server's twelve words, or the
// server it joined and the way to leave it. Joining changes nothing on its
// own: the computer keeps its plan until the server is allowed to plan it.
import { useCallback, useEffect, useId, useState } from "react";

import { Button } from "../../../components/Button";
import { IconUnlink } from "../../../components/glyphs";
import { Rows, SettingRow } from "../../../components/storage/rows";
import { getGroup, joinGroup, leaveGroup, type GroupMember, type GroupState } from "../../../lib/api";
import { useT } from "../../../lib/i18n";
import { useToast } from "../../../lib/toast";
import { useConfirm } from "../../../lib/useConfirm";
import { Card } from "../shared";
import { WaitingCard } from "./WaitingCard";
import { Choice, JoinWindow, refusalText } from "./PhraseCard";
import { PhrasePicture } from "./pairingArt";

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
  const id = useId();
  const [entering, setEntering] = useState(false);
  const [busy, setBusy] = useState(false);

  async function join(phrase: string): Promise<string | null> {
    setBusy(true);
    try {
      const res = await joinGroup(phrase);
      if (!res.ok) return refusalText(t, lang, res);
      setEntering(false);
      onJoined(res);
      return null;
    } catch (err) {
      return err instanceof Error ? err.message : t("pairing.actionError");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card title={t("pairing.phraseTitle")} hint={t("desktop.joinIntro")} hueIndex={hueIndex}>
      <div data-server="join" className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <Choice picture={<PhrasePicture kind="enter" />} title={t("pairing.enter")} sub={t("desk.enterSub")} onClick={() => setEntering(true)} />
      </div>
      {entering && (
        <JoinWindow
          id={`join-${id}`}
          title={t("pairing.enter")}
          hint={t("desktop.joinIntro")}
          label={t("desk.joinLabel")}
          tip={t("desk.joinTip")}
          busy={busy}
          hueIndex={hueIndex}
          onPair={join}
          onClose={() => setEntering(false)}
          t={t}
        />
      )}
    </Card>
  );
}

function JoinedCard({ server, plans, onLeft, hueIndex }: { server: GroupMember; plans: boolean; onLeft: () => void; hueIndex: number }) {
  const { t } = useT();
  const { leave, confirmDialog } = useLeaveServer(onLeft);
  return (
    <Card title={t("desk.connectedTo").replace("{home}", () => server.name)} hueIndex={hueIndex}>
      <div data-server="joined">
        <Rows>
          <SettingRow
            label={t("desk.plannedBy")}
            note={t(plans ? "desktop.plannedByServer" : "desktop.plansItself").replaceAll("{server}", server.name)}
          >
            <span data-planned-by={plans ? "server" : "here"} className="text-sm font-semibold text-stone-text">
              {plans ? server.name : t("desk.plannedHere")}
            </span>
          </SettingRow>
          <SettingRow label={t("desk.leaveRow").replace("{server}", () => server.name)}>
            <Button label={t("desktop.leave")} labelKey="desktop.leave" glyph={<IconUnlink />} tone="neutral" onClick={() => void leave(server)} />
          </SettingRow>
        </Rows>
      </div>
      {confirmDialog}
    </Card>
  );
}

/** How often the card asks for the server a computer joined until it is in
 *  reach. */
const SERVER_POLL_MS = 2000;

/** DesktopServer is the card under the steps of the Pairing page in the
 *  desktop app. After the join it waits for the server, a member only once
 *  the two let each other in, and offers to let in a server that waits for
 *  this computer. */
export function DesktopServer({ hueIndex }: { hueIndex: number }) {
  const { t } = useT();
  const { push } = useToast();
  const [group, setGroup] = useState<GroupState | null>(null);
  const [joining, setJoining] = useState(false);

  const read = useCallback(() => {
    getGroup()
      .then(setGroup)
      .catch(() => undefined);
  }, []);
  useEffect(read, [read]);

  const server = joinedServer(group);
  const alone = !!group?.active && !server;
  useEffect(() => {
    if (!alone) return;
    const timer = window.setInterval(read, SERVER_POLL_MS);
    return () => window.clearInterval(timer);
  }, [alone, read]);

  useEffect(() => {
    if (!joining || !server) return;
    setJoining(false);
    push(t("desktop.joined").replace("{server}", () => server.name), "success");
  }, [joining, server, push, t]);

  if (!group) return null;
  if (server) return <JoinedCard server={server} plans={!!group.plannedBy} onLeft={read} hueIndex={hueIndex} />;
  if (alone && group.waiting?.length) return <WaitingCard group={group} onGroup={setGroup} t={t} hueIndex={hueIndex} />;
  if (alone && joining)
    return (
      <Card title={t("pairing.phraseTitle")} hueIndex={hueIndex}>
        <p role="status" className="text-sm text-stone-textSub">
          {t("dashboard.checking")}
        </p>
      </Card>
    );
  return (
    <JoinCard
      onJoined={(joined) => {
        setJoining(true);
        setGroup(joined);
      }}
      hueIndex={hueIndex}
    />
  );
}
