// The quick search: one window, opened with Ctrl+K (Cmd+K on a Mac) or from
// the head of a page on a phone, that finds a page, a setting or an entry and runs
// what is picked. Backing up starts the same backups the Backups page does, and a
// restore only opens the entry with its newest backup, which still asks before
// it writes. A pick that asks first turns its row into the question, and a
// second pick runs it.
import { useAndroid, useNavHost } from "../lib/usePlatform";
import { useCallback, useEffect, useId, useMemo, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { CONFIRM_ARMED_MS } from "@glimstone/core";
import { useNavigate } from "react-router-dom";
import type { Settings } from "../lib/api";
import { acknowledgeStop, stopAsk } from "./BackupButton";
import { startEntryBackup, startFullBackup } from "../lib/entryBackup";
import { useT } from "../lib/i18n";
import { destinations } from "../lib/navModel";
import { useNavPins } from "../lib/navPins";
import { QUICK_SEARCH_EVENT } from "../lib/quickSearchOpen";
import { buildQuickItems, searchQuick, type QuickItem } from "../lib/quickSearch";
import { useToast } from "../lib/toast";
import { useBackCloses } from "../lib/useBackCloses";
import { useBackupItems } from "../lib/useBackupItems";
import { useIsDesktop } from "../lib/useMediaQuery";
import { SETTINGS_PAGES, shownPages } from "../pages/settings/settingsPages";
import { Badge } from "./Badge";
import { KindGlyph } from "./backups/kinds";
import { IconEye, IconSearch } from "./glyphs";
import { IconBackupNow, IconClose, IconGear, IconRecovery, IconRestore } from "./navGlyphs";
import { useDialogKeys } from "./useConfirm";

function glyphOf(item: QuickItem): ReactNode {
  if (item.icon) return <item.icon />;
  if (item.kind === "setting") return <IconGear />;
  if (item.kind === "action") return item.target.do === "backUpEverything" ? <IconBackupNow /> : <IconRecovery />;
  if (item.target.do === "backUp") return <IconBackupNow />;
  if (item.target.do === "go" && item.target.to.endsWith("?restore=newest")) return <IconRestore />;
  return item.entryKind ? <KindGlyph kind={item.entryKind} /> : <IconEye />;
}

export function QuickSearch({ settings, desktopApp }: { settings: Settings | null; desktopApp: boolean }) {
  const { t } = useT();
  const navigate = useNavigate();
  const { push } = useToast();
  const isDesktop = useIsDesktop();
  const phone = useAndroid();
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLElement | null>(null);

  const show = useCallback(() => {
    const active = document.activeElement;
    // Opened again while open, the window keeps the control it first came from.
    if (!opener.current) opener.current = active instanceof HTMLElement && active !== document.body ? active : null;
    setOpen(true);
  }, []);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key.toLowerCase() !== "k" || !(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return;
      e.preventDefault();
      show();
    }
    document.addEventListener("keydown", onKey);
    window.addEventListener(QUICK_SEARCH_EVENT, show);
    return () => {
      document.removeEventListener("keydown", onKey);
      window.removeEventListener(QUICK_SEARCH_EVENT, show);
    };
  }, [show]);

  const close = useCallback(() => {
    setOpen(false);
    const back = opener.current;
    opener.current = null;
    if (back && document.contains(back)) back.focus();
  }, []);

  function askOf({ target }: QuickItem): Ask {
    if (target.do === "backUp") return stopAsk(target.item.kind, t);
    // On a phone the corner is one tap from the thumb, so it asks first. The
    // phone app backs up no containers.
    if (target.do === "backUpEverything" && !isDesktop) {
      return { question: t("home.everythingAsk"), warning: phone ? undefined : t("home.everythingWarn") };
    }
    return {};
  }

  async function run(item: QuickItem) {
    close();
    const { target } = item;
    if (target.do === "go") {
      // The page takes the entry the window held for Back.
      navigate(target.to, { replace: true, state: target.jump && { jump: target.jump } });
    } else if (target.do === "backUp") {
      if (target.item.kind === "container") acknowledgeStop();
      await startEntryBackup(target.item, push, t);
    } else {
      await startFullBackup(push, t);
    }
  }

  const pins = useNavPins(settings);
  const host = useNavHost();
  const pages = useMemo(() => destinations(settings, pins, host), [settings, pins, host]);

  return (
    <>
      {open && <QuickWindow pages={pages} desktopApp={desktopApp} askOf={askOf} onClose={close} onRun={(item) => void run(item)} />}
    </>
  );
}

type Ask = { question?: string; warning?: string };

function QuickWindow({
  pages,
  desktopApp,
  askOf,
  onClose,
  onRun,
}: {
  pages: ReturnType<typeof destinations>;
  desktopApp: boolean;
  /** What a pick asks before it runs, if anything. */
  askOf: (item: QuickItem) => Ask;
  onClose: () => void;
  onRun: (item: QuickItem) => void;
}) {
  const { t, lang } = useT();
  const { items } = useBackupItems();
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const card = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const listId = useId();
  const titleId = useId();

  useDialogKeys(true, card, onClose);
  useBackCloses(true, onClose);
  useEffect(() => {
    field.current?.focus();
  }, []);

  const all = useMemo(
    () => buildQuickItems({ t, lang, pages, settingsPages: shownPages(SETTINGS_PAGES, desktopApp), items }),
    [t, lang, pages, desktopApp, items],
  );
  const { hits, total } = useMemo(() => searchQuick(all, query), [all, query]);
  const at = Math.min(active, Math.max(hits.length - 1, 0));
  const [armed, setArmed] = useState<string | null>(null);
  const asking = armed !== null && hits[at]?.id === armed ? askOf(hits[at]) : null;

  useEffect(() => {
    if (armed === null) return;
    const timer = setTimeout(() => setArmed(null), CONFIRM_ARMED_MS);
    return () => clearTimeout(timer);
  }, [armed]);

  // Reaching another row takes the question back.
  function reach(index: number) {
    if (index !== at) setArmed(null);
    setActive(index);
  }

  function pick(hit: QuickItem) {
    if (askOf(hit).question && armed !== hit.id) {
      setArmed(hit.id);
      return;
    }
    onRun(hit);
  }

  useEffect(() => {
    list.current?.querySelector(`[id="${listId}-${at}"]`)?.scrollIntoView?.({ block: "nearest" });
  }, [at, listId]);

  function onKeyDown(e: ReactKeyboardEvent<HTMLInputElement>) {
    if (hits.length === 0) return;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const step = e.key === "ArrowDown" ? 1 : -1;
      reach((at + step + hits.length) % hits.length);
    } else if (e.key === "Enter") {
      e.preventDefault();
      pick(hits[at]);
    }
  }

  return createPortal(
    <div
      className="glim-modal-backdrop fixed inset-0 z-50 flex items-start justify-center p-4 pt-[12vh]"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        ref={card}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className="glim-modal-card relative flex max-h-[70vh] w-full max-w-xl flex-col rounded-card bg-overlay shadow-(--elevation-modal)"
      >
        <h2 id={titleId} className="sr-only">
          {t("quick.title")}
        </h2>
        <div className="p-3">
          <div className="flex h-(--btn-h) items-center gap-2 rounded-control bg-stone-surface2 ps-3 pe-1 glim-field-focus-within">
            <span className="shrink-0 text-stone-textMuted [&_svg]:h-4 [&_svg]:w-4">
              <IconSearch />
            </span>
            <input
              ref={field}
              type="text"
              role="combobox"
              aria-expanded
              aria-controls={listId}
              aria-autocomplete="list"
              aria-activedescendant={hits.length > 0 ? `${listId}-${at}` : undefined}
              aria-label={t("quick.placeholder")}
              placeholder={t("quick.placeholder")}
              value={query}
              spellCheck={false}
              autoComplete="off"
              onChange={(e) => {
                setQuery(e.target.value);
                setActive(0);
                setArmed(null);
              }}
              onKeyDown={onKeyDown}
              className="h-full min-w-0 flex-1 bg-transparent text-sm text-stone-text outline-none placeholder:text-fieldPlaceholder"
            />
            <Badge as="button" size="icon" tone="neutral" tip={t("common.close")} onClick={onClose}>
              <IconClose />
            </Badge>
          </div>
        </div>
        <div
          ref={list}
          id={listId}
          role="listbox"
          aria-label={t("settings.search.results")}
          // A press on a result would take the focus from the field first.
          onMouseDown={(e) => e.preventDefault()}
          className="min-h-0 flex-1 overflow-y-auto pb-2"
        >
          {hits.length === 0 && (
            <p className="px-4 py-6 text-center text-xs text-stone-textMuted">{t("settings.search.noMatch")}</p>
          )}
          {hits.map((hit, index) => {
            const asks = index === at ? asking : null;
            return (
              <div
                key={hit.id}
                id={`${listId}-${index}`}
                role="option"
                aria-selected={index === at}
                onMouseEnter={() => reach(index)}
                onClick={() => pick(hit)}
                className={`flex cursor-pointer items-center gap-3 px-4 py-2 text-sm ${
                  index === at ? "bg-hover text-stone-text" : "text-stone-textSub"
                }`}
              >
                <span className="shrink-0 text-stone-textMuted [&_svg]:h-4 [&_svg]:w-4">
                  {glyphOf(hit)}
                </span>
                <span className="flex min-w-0 flex-col gap-0.5">
                  <span className="truncate">{asks ? asks.question : hit.label}</span>
                  {asks?.warning ? (
                    <span className="text-meta text-stone-textMuted" aria-hidden="true">
                      {asks.warning}
                    </span>
                  ) : (
                    hit.hint && <span className="truncate text-meta text-stone-textMuted">{hit.hint}</span>
                  )}
                </span>
              </div>
            );
          })}
        </div>
        <span role="status" className="sr-only">
          {asking ? [asking.question, asking.warning, t("confirmButton.armed")].filter(Boolean).join(" ") : ""}
        </span>
        <span aria-live="polite" className="sr-only">
          {query.trim() === ""
            ? ""
            : total === 1
              ? t("settings.search.countOne")
              : t("settings.search.count").replace("{n}", String(total))}
        </span>
      </div>
    </div>,
    document.body,
  );
}
