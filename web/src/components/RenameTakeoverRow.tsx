import { useEffect, useRef, useState, type ReactNode } from "react";
import { useT as useTranslation, type TranslationKey, type useT } from "../lib/i18n";
import { formatRecent } from "../lib/reltime";
import { backupFacts, newerSide, takeoverWarning, useTakeOver, type BackupFacts, type TakeoverEntry } from "../lib/useTakeOver";
import { Badge } from "./Badge";
import { Button } from "./Button";
import { ConfirmButton } from "./ConfirmButton";
import { IconConfirm } from "./glyphs";
import { IconDatabase } from "./navGlyphs";
import { InfoBubble } from "./InfoBubble";

type T = ReturnType<typeof useT>["t"];

export const TAKEOVER_REASONS: Record<string, TranslationKey> = {
  "docker-id": "takeover.reason.dockerId",
  "appdata-bind": "takeover.reason.appdataBind",
  "compose-service": "takeover.reason.composeService",
  "template-lineage": "takeover.reason.templateLineage",
  "libvirt-uuid": "takeover.reason.libvirtUuid",
};

// Pairs of [old name, new name] the user said are not a rename.
const DISMISSED_KEY = "bombvault.renameSuggestionsDismissed";

function isDismissed(from: string, name: string): boolean {
  try {
    const pairs: [string, string][] = JSON.parse(localStorage.getItem(DISMISSED_KEY) ?? "[]");
    return pairs.some(([o, n]) => o === from && n === name);
  } catch {
    return false;
  }
}

function rememberDismissed(from: string, name: string) {
  try {
    const pairs: [string, string][] = JSON.parse(localStorage.getItem(DISMISSED_KEY) ?? "[]");
    localStorage.setItem(DISMISSED_KEY, JSON.stringify([...pairs, [from, name]]));
  } catch {
    // Without storage the row stays hidden until the page is loaded again.
  }
}

const FOCUSABLE_SELECTOR =
  'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

/** The first focusable control on the card after row, so dismissing it hands
 *  focus onward instead of losing it to <body> once the row unmounts. */
function nextCardFocus(row: HTMLElement): HTMLElement | null {
  const card = row.parentElement;
  if (!card) return null;
  const rest = Array.from(card.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter((el) => !row.contains(el));
  const after = rest.find((el) => (row.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0);
  return after ?? rest[rest.length - 1] ?? null;
}

function Side({
  label,
  name,
  facts,
  reason,
  newer,
  other,
  children,
  t,
  lang,
}: {
  label: string;
  name: string;
  facts: BackupFacts | null;
  reason?: string;
  newer: boolean;
  /** What the other side holds, so a value that differs is marked. */
  other: BackupFacts | null;
  children: ReactNode;
  t: T;
  lang: string;
}) {
  const differs = (own: number | undefined, theirs: number | undefined) => own !== undefined && theirs !== undefined && own !== theirs;
  const mark = (marked: boolean, text: string) => (marked ? <mark className="glim-side-mark">{text}</mark> : text);
  return (
    <div className={`glim-side ${newer ? "glim-side-newer" : ""}`}>
      <div className="flex min-w-0 flex-col gap-2">
        <span className="glim-side-label">{label}</span>
        <span className="flex flex-wrap items-center gap-2">
          <span dir="ltr" className="glim-side-name">
            {name}
          </span>
          {newer && <Badge tone="ok">{t("renameSides.newer")}</Badge>}
        </span>
        <dl className="glim-side-facts">
          {facts && (
            <>
              <dt>{t("renameSides.factBackups")}</dt>
              <dd>{mark(differs(facts.count, other?.count), String(facts.count))}</dd>
              {facts.latest > 0 && (
                <>
                  <dt>{t("renameSides.factLatest")}</dt>
                  <dd>{mark(differs(facts.latest, other?.latest), formatRecent(facts.latest, lang))}</dd>
                </>
              )}
            </>
          )}
          {reason && (
            <>
              <dt>{t("renameSides.factReason")}</dt>
              <dd>{reason}</dd>
            </>
          )}
        </dl>
      </div>
      {children}
    </div>
  );
}

export function RenameTakeoverRow({
  from,
  reason,
  entry,
  onDone,
  t,
}: {
  /** The not-installed entry this one looks like, by the name its routes take. */
  from: string;
  reason: string;
  entry: TakeoverEntry;
  onDone: () => void;
  t: T;
}) {
  const { lang } = useTranslation();
  // Read once, which holds because the callers key this row by `from`.
  const [dismissed, setDismissed] = useState(() => isDismissed(from, entry.name));
  const [old, setOld] = useState<BackupFacts | null>(null);
  const [current, setCurrent] = useState<BackupFacts | null>(null);
  const [shake, setShake] = useState(0);
  const { takeOver, busy } = useTakeOver(entry, onDone, t);
  const rowRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (dismissed) return;
    let alive = true;
    void backupFacts(entry.api, from).then((facts) => {
      if (alive) setOld(facts);
    });
    void backupFacts(entry.api, entry.name).then((facts) => {
      if (alive) setCurrent(facts);
    });
    return () => {
      alive = false;
    };
  }, [entry.api, entry.name, from, dismissed]);

  if (dismissed) return null;

  const newer = newerSide(old, current);
  const why = TAKEOVER_REASONS[reason] && t(TAKEOVER_REASONS[reason]);

  return (
    <div ref={rowRef} className="glim-sides-card">
      <span className="flex min-w-0 items-center gap-1 text-sm text-stone-textSub">
        {t("takeover.looksLike").replace("{old}", from)}
        <InfoBubble tip={t("takeover.suggestHint")} />
      </span>
      <div className="glim-sides">
        <Side label={t("renameSides.sideOld")} name={from} facts={old} newer={newer === "old"} other={current} t={t} lang={lang}>
          <Button
            label={t("renameSides.keepApart")}
            labelKey={null}
            glyph={<IconDatabase />}
            className="glim-btn-wrap w-full"
            onClick={() => {
              const next = rowRef.current && nextCardFocus(rowRef.current);
              rememberDismissed(from, entry.name);
              setDismissed(true);
              next?.focus();
            }}
          />
        </Side>
        <Side
          label={t("renameSides.sideNew")}
          name={entry.displayName}
          facts={current}
          reason={why || undefined}
          newer={newer === "current"}
          other={old}
          t={t}
          lang={lang}
        >
          <ConfirmButton
            key={shake}
            label={t("renameSides.takeThis")}
            labelKey={null}
            glyph={<IconConfirm />}
            question={t("takeover.acceptAsk").replace("{old}", from)}
            warning={takeoverWarning(t, entry, from, old?.count ?? null)}
            onConfirm={() => void takeOver(from, () => setShake((n) => n + 1))}
            disabled={busy}
            busy={busy}
            className={`glim-btn-wrap w-full ${shake ? "glim-shake" : ""}`}
          />
        </Side>
      </div>
      <p className="glim-sides-foot">{t("renameSides.footApart")}</p>
    </div>
  );
}
