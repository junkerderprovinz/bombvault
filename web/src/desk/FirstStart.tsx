import { useId, useState, type ReactNode } from "react";

import { BusyRing } from "../components/BusyRing";
import { Button } from "../components/Button";
import { IconDesktop, IconLink } from "../components/glyphs";
import { withinBase } from "../lib/base";
import { useT } from "../lib/i18n";
import { Choice, refusalText } from "../pages/settings/pairing/PhraseCard";
import { usePhraseEntry } from "../pages/settings/pairing/PhraseInput";
import { joinServer, type DeskState } from "./api";

/** DeskCard is BombVault's sign-in card, the way into this computer's
 *  BombVault as the sign-in is into the server's. */
export function DeskCard({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="glim-signin">
      <div className="glim-card glim-signin-card">
        <div className="glim-signin-head">
          <span className="glim-signin-logo" aria-hidden="true">
            <img src={withinBase("/logo.svg")} alt="" draggable={false} />
          </span>
          <h1 className="glim-signin-name">{title}</h1>
        </div>
        {children}
      </div>
    </div>
  );
}

/** FirstStart is the tray's first screen: this computer backs up on its own,
 *  or it joins a server with the server's twelve words. Either can follow
 *  the other later. */
export function FirstStart({ onAlone, onJoin }: { onAlone: () => void; onJoin: () => void }) {
  const { t } = useT();
  return (
    <DeskCard title={t("desk.startTitle")}>
      <div className="glim-signin-form">
        <p className="glim-signin-note">{t("desk.startIntro")}</p>
        <div className="flex flex-col gap-3" data-desk-ways>
          <Choice glyph={<IconDesktop />} title={t("desk.alone")} sub={t("desk.aloneSub")} onClick={onAlone} />
          <Choice glyph={<IconLink />} title={t("desk.join")} sub={t("desk.joinSub")} onClick={onJoin} />
        </div>
      </div>
    </DeskCard>
  );
}

/** JoinPage takes the twelve words of the server, in the field the server's
 *  own Pairing page uses. */
export function JoinPage({ onJoined, onBack }: { onJoined: (state: DeskState) => void; onBack: () => void }) {
  const { t, lang } = useT();
  const id = useId();
  const [busy, setBusy] = useState(false);

  async function join(phrase: string): Promise<string | null> {
    setBusy(true);
    try {
      const res = await joinServer(phrase);
      if (res.ok && res.state) {
        onJoined(res.state);
        return null;
      }
      return refusalText(t, lang, res);
    } catch {
      return t("desk.joinUnreachable");
    } finally {
      setBusy(false);
    }
  }

  const { field, paste, pair } = usePhraseEntry({
    id: `desk-phrase-${id}`,
    label: t("desk.joinLabel"),
    tip: t("desk.joinTip"),
    bare: true,
    busy,
    onPair: join,
    t,
  });

  return (
    <DeskCard title={t("desk.join")}>
      <div className="glim-signin-form">
        <p className="glim-signin-note">{t("desk.joinIntro")}</p>
        {field}
        <div className="flex flex-wrap justify-end gap-2">
          {paste}
          {pair}
        </div>
        <Button label={t("common.back")} labelKey="common.back" tone="subtle" onClick={onBack} disabled={busy} />
      </div>
    </DeskCard>
  );
}

/** Joined is the moment after the words went through: which server the
 *  computer belongs to now, and who plans its backups. */
export function Joined({ state, onDone }: { state: DeskState; onDone: () => void }) {
  const { t } = useT();
  const home = state.home?.name ?? "";
  const text = state.home?.plans ? "desk.joinedPlanned" : "desk.joinedText";
  return (
    <DeskCard title={t("desk.connectedTo").replace("{home}", () => home)}>
      <div className="glim-signin-form">
        <p role="status" className="glim-signin-note">
          {t(text).replaceAll("{home}", home)}
        </p>
        <Button label={t("desk.showStatus")} labelKey="desk.showStatus" tone="accent" onClick={onDone} autoFocus />
      </div>
    </DeskCard>
  );
}

export function Loading() {
  const { t } = useT();
  return (
    <main className="flex flex-1 items-center justify-center gap-2 text-sm text-stone-textMuted">
      <BusyRing />
      {t("dashboard.checking")}
    </main>
  );
}
