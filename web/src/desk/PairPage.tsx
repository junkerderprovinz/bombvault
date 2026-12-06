import { useId, useState } from "react";

import { BusyRing } from "../components/BusyRing";
import { Button } from "../components/Button";
import { CheckDraw } from "../components/CheckDraw";
import { IconLink } from "../components/glyphs";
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
    <main className="flex flex-1 flex-col justify-center gap-5">
      <div className="flex flex-col items-start gap-3">
        <span className="grid h-12 w-12 place-items-center rounded-card bg-accent text-accentContrast [&>svg]:h-6 [&>svg]:w-6">
          <IconLink />
        </span>
        <h1 className="text-status font-semibold text-stone-text">{t("desk.pairTitle")}</h1>
        <p className="text-sm text-stone-textSub">{t("desk.pairIntro")}</p>
      </div>
      <div className="flex flex-col gap-2">
        <label htmlFor={fieldId} className="text-sm text-stone-text">
          {t("desk.pairCode")}
        </label>
        <textarea
          id={fieldId}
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
          className="w-full resize-none rounded-control bg-stone-surface2 px-3 py-2 text-start font-mono text-xs leading-relaxed text-stone-text break-all glim-field-focus"
        />
        {said && (
          <p id={`${fieldId}-problem`} role="alert" className="text-xs text-statusWarn">
            {t(said)}
          </p>
        )}
      </div>
      <div className="flex flex-wrap justify-end gap-2">
        <Button label={t("desk.paste")} labelKey="desk.paste" tone="neutral" onClick={() => void paste()} disabled={busy} />
        <Button
          key={shake}
          label={busy ? t("desk.connecting") : t("desk.connect")}
          labelKey={busy ? "desk.connecting" : "desk.connect"}
          glyph={<IconLink />}
          tone="accent"
          busy={busy}
          disabled={busy}
          onClick={() => void connect()}
          className={shake ? "glim-shake" : ""}
        />
      </div>
    </main>
  );
}

/** Paired is the moment after the code went through: which home the computer
 *  backs up for now, and that the window may close. */
export function Paired({ home, onDone }: { home: string; onDone: () => void }) {
  const { t } = useT();
  return (
    <main className="flex flex-1 flex-col justify-center gap-4">
      <span className="grid h-12 w-12 place-items-center rounded-card bg-statusOkWash text-statusOk [&>svg]:h-6 [&>svg]:w-6">
        <CheckDraw />
      </span>
      <h1 role="status" className="text-status font-semibold text-stone-text">
        {t("desk.connectedTo").replace("{home}", () => home)}
      </h1>
      <p className="text-sm text-stone-textSub">{t("desk.connectedText").replace("{home}", () => home)}</p>
      <div className="flex justify-end">
        <Button label={t("desk.showStatus")} labelKey="desk.showStatus" tone="accent" onClick={onDone} autoFocus />
      </div>
    </main>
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
