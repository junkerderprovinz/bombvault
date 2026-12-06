import { useId, useState, type ReactNode } from "react";
import { SignInField } from "@glimstone/react/SignInCard";
import { TextArea } from "@glimstone/react/TextField";

import { BusyRing } from "../components/BusyRing";
import { Button } from "../components/Button";
import { IconLink } from "../components/glyphs";
import { withinBase } from "../lib/base";
import { useT, type TranslationKey } from "../lib/i18n";
import { PAIRING_PREFIX, pairDesk, pairingCode, type DeskState, type PairRefusal } from "./api";

const REFUSAL: Record<PairRefusal, TranslationKey> = {
  "pair-code-invalid": "desk.pairForm",
  "pair-code-used": "desk.pairUsed",
  "pair-home-unreachable": "desk.pairUnreachable",
};

/** PairPage is the tray's first screen: the pairing code home showed when
 *  this computer was added, pasted once. */
export function PairPage({ onPaired }: { onPaired: (state: DeskState) => void }) {
  const { t } = useT();
  const fieldId = useId();
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<TranslationKey | null>(null);
  const [shake, setShake] = useState(0);
  const code = pairingCode(text);
  // A start that is plainly no code is said while typing, a code cut short
  // only on Connect, since the rest may still be arriving.
  const start = text.trim().slice(0, PAIRING_PREFIX.length);
  const looksWrong = start !== "" && !PAIRING_PREFIX.startsWith(start);

  function refuse(key: TranslationKey) {
    setProblem(key);
    setShake((n) => n + 1);
  }

  async function connect() {
    if (!code) return refuse("desk.pairForm");
    setBusy(true);
    setProblem(null);
    try {
      const res = await pairDesk(code);
      if (res.ok && res.state) onPaired(res.state);
      else refuse(REFUSAL[res.code ?? "pair-code-invalid"]);
    } catch {
      refuse("desk.pairUnreachable");
    } finally {
      setBusy(false);
    }
  }

  async function paste() {
    try {
      setText(await navigator.clipboard.readText());
      setProblem(null);
    } catch {
      document.getElementById(fieldId)?.focus();
    }
  }

  const said = problem ?? (looksWrong ? "desk.pairForm" : null);

  return (
    <PairCard title={t("desk.pairTitle")}>
      <form
        className="glim-signin-form"
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          void connect();
        }}
      >
        <p className="glim-signin-note">{t("desk.pairIntro")}</p>
        <SignInField label={t("desk.pairCode")} htmlFor={fieldId}>
          <TextArea
            id={fieldId}
            mono
            value={text}
            onChange={(e) => {
              setText(e.target.value);
              setProblem(null);
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                void connect();
              }
            }}
            rows={3}
            dir="ltr"
            spellCheck={false}
            autoComplete="off"
            autoFocus
            placeholder="bvnode1.…"
            aria-invalid={said !== null}
            aria-describedby={said ? `${fieldId}-problem` : undefined}
            className="break-all"
          />
        </SignInField>
        {said && (
          <p id={`${fieldId}-problem`} role="alert" className="glim-signin-error">
            {t(said)}
          </p>
        )}
        <Button
          key={shake}
          type="submit"
          label={busy ? t("desk.connecting") : t("desk.connect")}
          labelKey={busy ? "desk.connecting" : "desk.connect"}
          glyph={<IconLink />}
          tone="accent"
          busy={busy}
          disabled={busy}
          className={shake ? "glim-shake" : ""}
        />
        <Button label={t("desk.paste")} labelKey="desk.paste" tone="subtle" onClick={() => void paste()} disabled={busy} />
      </form>
    </PairCard>
  );
}

/** PairCard is BombVault's sign-in card, the way into this computer's
 *  BombVault as the sign-in is into the server's. */
function PairCard({ title, children }: { title: string; children: ReactNode }) {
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

/** Paired is the moment after the code went through: which home the computer
 *  backs up for now, and that the window may close. */
export function Paired({ home, onDone }: { home: string; onDone: () => void }) {
  const { t } = useT();
  return (
    <PairCard title={t("desk.connectedTo").replace("{home}", () => home)}>
      <div className="glim-signin-form">
        <p role="status" className="glim-signin-note">
          {t("desk.connectedText").replace("{home}", () => home)}
        </p>
        <Button label={t("desk.showStatus")} labelKey="desk.showStatus" tone="accent" onClick={onDone} autoFocus />
      </div>
    </PairCard>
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
