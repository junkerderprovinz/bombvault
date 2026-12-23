// The desktop app's first start, in the main window before the app itself:
// this computer backs up on its own, or it joins a server with the server's
// twelve words. Either can follow the other later, and every screen can be
// skipped straight into the app.
import { useEffect, useId, useState, type ReactNode } from "react";
import { useLocation, useNavigate } from "react-router-dom";

import { Button } from "../components/Button";
import { IconDesktop, IconLink } from "../components/glyphs";
import { IconFolder, IconRecovery } from "../components/navGlyphs";
import { DeskWelcomePicture } from "../components/welcomeArt";
import { finishDesktopStart, getGroup, joinGroup, type GroupState } from "../lib/api";
import { DISK_ADD_PATH, DISK_IMAGES, diskFree } from "../lib/backupList";
import { withinBase } from "../lib/base";
import { useT } from "../lib/i18n";
import { emergencyPath } from "../lib/restorePlan";
import { Choice, refusalText } from "./settings/pairing/ThisInstanceCard";
import { usePhraseEntry } from "./settings/pairing/PhraseInput";

/** StartCard is BombVault's sign-in card, the way into this computer's
 *  BombVault as the sign-in is into the server's, standing in the middle of
 *  the window. Every step has the welcome's size, so going from one to the
 *  next moves nothing but what they say. A picture takes the logo's place. */
function StartCard({
  title,
  picture,
  onSkip,
  back,
  children,
}: {
  title: string;
  picture?: ReactNode;
  onSkip?: () => void;
  back?: ReactNode;
  children: ReactNode;
}) {
  const { t } = useT();
  return (
    <div className="glim-signin glim-signin--centred">
      <div className="glim-card glim-signin-card glim-start-card">
        <div className="glim-signin-head">
          {picture ? (
            <div data-start-picture className="glim-start-picture glim-pic">
              {picture}
            </div>
          ) : (
            <span className="glim-signin-logo" aria-hidden="true">
              <img src={withinBase("/logo.svg")} alt="" draggable={false} />
            </span>
          )}
          <h1 className="glim-signin-name">{title}</h1>
        </div>
        <div className="glim-signin-form">{children}</div>
        {onSkip && (
          <div className="flex flex-wrap items-center justify-between gap-2" data-start-footer>
            <Button label={t("desk.skip")} labelKey="desk.skip" tone="subtle" onClick={onSkip} />
            {back}
          </div>
        )}
      </div>
    </div>
  );
}

type Screen = "ways" | "alone" | "join";

// bv-convention-exception: page-uses-page-shell: the first start stands in
// place of the app and its shell, as the sign-in does.
/** FirstStart leads a new computer into the app. onDone lets the app show,
 *  at the page the first start sent it to. */
export function FirstStart({ onDone }: { onDone: () => void }) {
  const { t } = useT();
  const navigate = useNavigate();
  const { pathname, search } = useLocation();
  const [screen, setScreen] = useState<Screen>("ways");
  const [joined, setJoined] = useState<GroupState | null>(null);
  const [leavingTo, setLeavingTo] = useState<string | null>(null);

  // The app shows once the router is at the page the first start sent it to.
  // Before that it would still render the page the app opened on, and that
  // page's redirect would replace the address and drop what it asked for.
  useEffect(() => {
    if (leavingTo === pathname + search) onDone();
  }, [leavingTo, pathname, search, onDone]);

  // A failed write only means the first start shows again next time.
  async function leave(to: string) {
    await finishDesktopStart().catch(() => undefined);
    setLeavingTo(to);
    navigate(to);
  }
  const skip = () => void leave("/backups");
  const back = <Button label={t("common.back")} labelKey="common.back" tone="neutral" onClick={() => setScreen("ways")} />;

  if (joined) return <Joined group={joined} onDone={skip} />;

  if (screen === "alone")
    return (
      <StartCard title={t("desk.alone")} onSkip={skip} back={back}>
        <p className="glim-signin-note">{t("desk.whatIntro")}</p>
        <div className="flex flex-col gap-3" data-start-what>
          <Choice glyph={<IconFolder />} title={t("desk.pickFolder")} sub={t("desk.pickFolderSub")} onClick={() => void leave("/backups?add=files")} />
          <Choice glyph={<IconDesktop />} title={t("desk.pickDisk")} sub={t("desk.pickDiskSub")} onClick={() => void leave(DISK_ADD_PATH)} />
        </div>
      </StartCard>
    );

  if (screen === "join")
    return (
      <JoinScreen
        onSkip={skip}
        back={back}
        onJoined={(group) => {
          void finishDesktopStart().catch(() => undefined);
          setJoined(group);
        }}
      />
    );

  return (
    <StartCard title={t("desk.startTitle")} picture={<DeskWelcomePicture done={t("firstSteps.backedUp")} />} onSkip={skip}>
      <p className="glim-signin-note">{t("desk.startIntro")}</p>
      <div className="flex flex-col gap-3" data-start-ways>
        <Choice
          glyph={<IconDesktop />}
          title={t("desk.alone")}
          sub={t(diskFree("desk.aloneSub"))}
          onClick={() => (DISK_IMAGES ? setScreen("alone") : void leave("/backups?add=files"))}
        />
        <Choice glyph={<IconLink />} title={t("desk.join")} sub={t("desk.joinSub")} onClick={() => setScreen("join")} />
        <Choice glyph={<IconRecovery />} title={t("welcome.haveBackups")} sub={t("welcome.haveBackupsSub")} onClick={() => void leave(emergencyPath("access"))} />
      </div>
    </StartCard>
  );
}

/** JoinScreen takes the twelve words of the server, in the field the
 *  server's own Pairing page uses. */
function JoinScreen({ onJoined, onSkip, back }: { onJoined: (group: GroupState) => void; onSkip: () => void; back: ReactNode }) {
  const { t, lang } = useT();
  const id = useId();
  const [busy, setBusy] = useState(false);

  async function join(phrase: string): Promise<string | null> {
    setBusy(true);
    try {
      const res = await joinGroup(phrase);
      if (!res.ok) return refusalText(t, lang, res);
      onJoined(res);
      return null;
    } catch {
      return t("desk.joinUnreachable");
    } finally {
      setBusy(false);
    }
  }

  const { field, paste, pair } = usePhraseEntry({
    id: `start-phrase-${id}`,
    label: t("desk.joinLabel"),
    tip: t("desk.joinTip"),
    bare: true,
    busy,
    onPair: join,
    t,
  });

  return (
    <StartCard title={t("desk.join")} onSkip={onSkip} back={back}>
      <p className="glim-signin-note">{t("desk.joinIntro")}</p>
      {field}
      <div className="flex flex-wrap justify-end gap-2">
        {paste}
        {pair}
      </div>
    </StartCard>
  );
}

/** How often the joined screen asks for the server until it is in reach. */
const JOINED_POLL_MS = 2000;

/** Joined is the moment after the words went through: which server the
 *  computer belongs to now, and who plans its backups. The server is a member
 *  only once the two let each other in, a moment after the join. */
function Joined({ group, onDone }: { group: GroupState; onDone: () => void }) {
  const { t } = useT();
  const [now, setNow] = useState(group);
  const home = now.members.find((m) => m.kind !== "android")?.name ?? "";

  useEffect(() => {
    if (home) return;
    const timer = window.setInterval(() => {
      getGroup()
        .then(setNow)
        .catch(() => undefined);
    }, JOINED_POLL_MS);
    return () => window.clearInterval(timer);
  }, [home]);

  if (!home)
    return (
      <StartCard title={t("desk.join")} onSkip={onDone}>
        <p role="status" className="glim-signin-note">
          {t("dashboard.checking")}
        </p>
      </StartCard>
    );
  return (
    <StartCard title={t("desk.connectedTo").replace("{home}", () => home)}>
      <p role="status" className="glim-signin-note">
        {t(now.plannedBy ? "desk.joinedPlanned" : "desk.joinedText").replaceAll("{home}", home)}
      </p>
      <Button label={t("desk.continue")} labelKey="desk.continue" tone="accent" onClick={onDone} autoFocus />
    </StartCard>
  );
}
