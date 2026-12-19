import { useState, useCallback, useEffect, useRef } from "react";
import { Window, type WindowAction } from "@glimstone/react/Window";
import { browse, createFolder } from "../lib/api";
import { useT } from "../lib/i18n";
import { inNode } from "../lib/nodeScope";
import { useRemembered } from "../lib/remember";
import { useBackCloses } from "../lib/useBackCloses";
import { InfoBubble } from "./InfoBubble";
import { Button } from "./Button";
import { FolderPanel, type FolderCrumb } from "./glim-local/FolderPanel";
import { Toggle } from "./Toggle";
import { IconApply } from "./glyphs";
import { IconFolder } from "./navGlyphs";
import { useToast } from "../lib/toast";
import { usePortalHue } from "../lib/portalHue";
import { hostPath } from "../lib/hostPath";
import { useAndroidShortcuts } from "../lib/useAndroidShortcuts";
import { useAndroid } from "../lib/usePlatform";

const isBoolean = (value: unknown): value is boolean => typeof value === "boolean";

/** The folders that lead to a browsed path, each with the path that opens it.
 *  The head is the host root and opens the top of the listing. */
function crumbsOf(root: string, path: string): FolderCrumb[] {
  const head = hostPath(root, "");
  const names = path.split("/").filter(Boolean);
  return [
    { label: head.length > 1 ? head.replace(/[\\/]$/, "") : head, path: "" },
    ...names.map((name, i) => ({ label: name, path: names.slice(0, i + 1).join("/") })),
  ];
}

export interface FolderBrowserProps {
  label: string;
  value: string;
  hostMountRoot: string;
  onChange: (v: string) => void;
  /** Example path shown while the field is empty. Defaults to "user/appdata",
   *  which exists on every Unraid box, and to "DCIM/Camera" on a phone. */
  placeholder?: string;
  /** One-line explanation of the field, shown as an (i) beside the label. */
  hint?: string;
  /** False when the caller renders the label itself, as PathModeSwitch does on
   *  the row it shares with its Local/Remote selector. */
  renderLabel?: boolean;
  /** Render in place instead of as a dialog, for call sites that are already
   *  inside one. */
  inDialog?: boolean;
  /** The row's rainbow position for the Browse button, where several folder
   *  rows stand in one card and would otherwise share its colour. */
  hueIndex?: number;
  /** The node whose folders are browsed, absent for this instance's own. */
  node?: string;
}

export function FolderBrowser({ label, value, hostMountRoot, onChange, placeholder, hint, renderLabel = true, inDialog = false, hueIndex, node }: FolderBrowserProps) {
  const { t } = useT();
  const { push } = useToast();
  // Anchors usePortalHue, so the portalled dialog keeps the hue of the card it
  // was opened from instead of falling back to the global accent.
  const triggerRef = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  // The directory being listed, not the selected value. It starts at the value
  // so the browser opens in the right folder.
  const [browsePath, setBrowsePath] = useState(value);
  const [dirs, setDirs] = useState<{ name: string; path: string }[]>([]);
  // Shown inline rather than as a toast: a failed listing replaces the whole
  // panel with the manual fallback.
  const [browseError, setBrowseError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [manualFallback, setManualFallback] = useState(false);
  const [creating, setCreating] = useState(false);
  // One choice for every folder window in this browser, since a hidden folder
  // wanted for one field is usually wanted for the next.
  const [hidden, setHidden] = useRemembered("bv-picker-hidden", false, isBoolean);
  const shortcuts = useAndroidShortcuts();
  const phone = useAndroid();
  const inPlaceRef = useRef<HTMLDivElement>(null);

  const doFetch = useCallback((path: string, withHidden = hidden) => {
    setLoading(true);
    setBrowseError(null);
    inNode(node ?? null, () => browse(path, withHidden))
      .then((res) => {
        if (!res.ok) {
          setBrowseError(res.error ?? t("folder.couldNotRead"));
          setManualFallback(true);
          return;
        }
        setDirs(res.dirs ?? []);
        setBrowsePath(path);
      })
      .catch((err: unknown) => {
        const msg = err instanceof Error ? err.message : t("folder.browseFailed");
        setBrowseError(msg);
        setManualFallback(true);
      })
      .finally(() => setLoading(false));
  }, [t, node, hidden]);

  function handleOpen() {
    setManualFallback(false);
    setOpen(true);
    doFetch(value);
  }

  function handleClose() {
    setOpen(false);
    setBrowseError(null);
  }

  function showHidden(next: boolean) {
    setHidden(next);
    doFetch(browsePath, next);
  }

  // Bound only while open in place, so the many mounted browsers do not each
  // keep a document listener for a window nobody opened. The window closes
  // itself on Escape.
  useEffect(() => {
    if (!open || !inDialog) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        handleClose();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [open, inDialog]);

  useBackCloses(open, handleClose);

  // On a phone the listing is taller than the room left under the field, so
  // the panel would open with its actions under the window's foot. jsdom has
  // no scrollIntoView.
  useEffect(() => {
    if (open && inDialog) inPlaceRef.current?.scrollIntoView?.({ block: "nearest" });
  }, [open, inDialog]);

  function handleUp() {
    const parts = browsePath.split("/").filter(Boolean);
    parts.pop();
    doFetch(parts.join("/"));
  }

  function handleSelect() {
    onChange(browsePath);
    setOpen(false);
  }

  async function handleCreate(name: string): Promise<boolean> {
    if (creating) return false;
    setCreating(true);
    try {
      const res = await createFolder(browsePath, name);
      if (!res.ok) {
        push(res.error ?? t("folder.createFailed"), "fail");
        return false;
      }
      // Navigate into the new folder so "use this folder" selects it.
      doFetch(res.path ?? browsePath);
      return true;
    } catch (err: unknown) {
      push(err instanceof Error ? err.message : t("folder.createFailed"), "fail");
      return false;
    } finally {
      setCreating(false);
    }
  }

  const trimmed = value.trim();
  const resolved =
    trimmed && !trimmed.startsWith("/") && !trimmed.includes("..")
      ? hostPath(hostMountRoot, trimmed)
      : "";

  // Rendered by both branches below, as a window or in place.
  const body = (
    <>
      {shortcuts.length > 0 && (
        <div className="flex flex-wrap items-center gap-2" role="group" aria-label={t("android.shortcuts")}>
          {shortcuts.map((folder) => (
            <Button
              key={folder}
              label={folder.includes("whatsapp") ? t("android.shortcut.whatsapp") : (folder.split("/").pop() ?? folder)}
              labelKey={null}
              glyph={<IconFolder />}
              tone="subtle"
              onClick={() => doFetch(folder)}
            />
          ))}
        </div>
      )}
      <FolderPanel
      crumbs={crumbsOf(hostMountRoot, browsePath)}
      fullPath={hostPath(hostMountRoot, browsePath)}
      entries={dirs}
      loading={loading}
      error={browseError}
      canUp={browsePath !== ""}
      tall={!inDialog}
      showList={!manualFallback}
      onCrumb={(path) => doFetch(path)}
      onOpen={(d) => doFetch(d.path)}
      onUp={handleUp}
      // Home passes a node no route that makes folders, so a node's folders
      // are only browsed.
      onCreate={node ? undefined : handleCreate}
      creating={creating}
    />
    </>
  );

  const hiddenSwitch = (
    <Toggle checked={hidden} label={t("folderPanel.hidden")} onChange={showHidden} />
  );

  const useAction: WindowAction = {
    label: t("folder.use"),
    labelKey: "folder.use",
    glyph: <IconApply />,
    primary: true,
    disabled: manualFallback || loading,
    onClick: handleSelect,
  };

  const hue = usePortalHue(open, triggerRef);

  return (
    // bv-convention-exception: setting-row-beside-label: a folder browser keeps its name above it, its panel opens inline under the path.
    <div className="flex flex-col gap-1.5" ref={triggerRef}>
      {renderLabel && (
        <label className="flex items-center gap-1 text-xs text-stone-textSub">
          {label}
          {hint && <InfoBubble tip={hint} />}
        </label>
      )}

      {/* The path input refuses to shrink below its intrinsic width (~192px),
          so on a narrow column the row overflowed and the trigger landed on
          neighbouring controls, here and in every other call site of this
          shared component. Under 48rem the input takes the whole line and the
          trigger wraps below it; the single-line row stays the desktop
          layout. */}
      <div className="flex items-center gap-2 max-md:flex-wrap">
        <input
          type="text"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          spellCheck={false}
          placeholder={placeholder ?? (phone ? "DCIM/Camera" : "user/appdata")}
          dir="ltr"
          className="flex-1 rounded-control bg-stone-surface2 text-stone-text text-sm font-mono px-3 py-1.5 glim-field-focus text-start max-md:min-w-full"
        />
        <Button
          label={t("folder.browseTitle")}
          labelKey="folder.browseTitle"
          glyph={<IconFolder />}
          tone="subtle"
          hueIndex={hueIndex}
          onClick={handleOpen}
          className="glim-btn-wrap shrink-0"
        />
      </div>

      {resolved && (
        <p dir="ltr" className="text-xs text-stone-textMuted font-mono break-all text-start">→ {resolved}</p>
      )}
      {!resolved && trimmed && (
        <p className="text-xs text-statusFail">
          {t(phone ? "folder.pathHintPhone" : "folder.pathHint")}
        </p>
      )}

      {/* A window, except when this is already inside one: a second window on
          top of the one being filled in gets in the way. */}
      {open && (inDialog ? (
        <div ref={inPlaceRef} className="mt-1 rounded-card bg-stone-ground p-3 flex flex-col gap-2 scroll-mb-4">
          {body}
          <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
            {!manualFallback && <span className="me-auto">{hiddenSwitch}</span>}
            <Button label={t("common.close")} labelKey="common.close" tone="neutral" onClick={handleClose} className="shrink-0" />
            {!manualFallback && (
              <Button label={t("folder.use")} labelKey="folder.use" glyph={<IconApply />} tone="accent" onClick={handleSelect} disabled={loading} className="shrink-0 justify-start" />
            )}
          </div>
        </div>
      ) : (
        <Window
          title={label}
          className={`glim-pick-window glim-pick-window--form ${hue.className}`}
          style={hue.style}
          start={manualFallback ? undefined : hiddenSwitch}
          text={{ cancel: t("common.cancel"), close: t("common.close") }}
          actions={manualFallback ? [] : [useAction]}
          onClose={handleClose}
        >
          <div className="flex flex-col gap-3">{body}</div>
        </Window>
      ))}
    </div>
  );
}
