import { useState, useCallback, useEffect, useRef } from "react";
import { Window, type WindowAction } from "@glimstone/react/Window";
import { browse, createFolder } from "../lib/api";
import { useT } from "../lib/i18n";
import { inNode } from "../lib/nodeScope";
import { useRemembered } from "../lib/remember";
import { useBackCloses } from "../lib/useBackCloses";
import { Button } from "./Button";
import { FolderPanel, type FolderCrumb } from "./glim-local/FolderPanel";
import { Toggle } from "./Toggle";
import { IconApply } from "./glyphs";
import { IconFolder } from "./navGlyphs";
import { useToast } from "../lib/toast";
import type { PortalHue } from "../lib/portalHue";
import { hostPath } from "../lib/hostPath";
import { useAndroidShortcuts } from "../lib/useAndroidShortcuts";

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

export interface FolderPickerProps {
  title: string;
  /** The folder it opens in. */
  start: string;
  hostMountRoot: string;
  /** Render in place instead of as a window, for call sites that are already
   *  inside one. */
  inPlace?: boolean;
  /** The node whose folders are browsed, absent for this instance's own. */
  node?: string;
  /** The hue of the card it was opened from, which the window would lose in
   *  its portal. */
  hue: PortalHue;
  onPick: (path: string) => void;
  onClose: () => void;
}

/** FolderPicker browses the server's folders until one is picked. */
export function FolderPicker({ title, start, hostMountRoot, inPlace = false, node, hue, onPick, onClose }: FolderPickerProps) {
  const { t } = useT();
  const { push } = useToast();
  // The directory being listed, not the selected value. It starts at the value
  // so the browser opens in the right folder.
  const [browsePath, setBrowsePath] = useState(start);
  const [dirs, setDirs] = useState<{ name: string; path: string }[]>([]);
  // Shown inline rather than as a toast: a failed listing replaces the whole
  // panel with the manual fallback.
  const [browseError, setBrowseError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [manualFallback, setManualFallback] = useState(false);
  const [creating, setCreating] = useState(false);
  // One choice for every folder window in this browser, since a hidden folder
  // wanted for one field is usually wanted for the next.
  const [hidden, setHidden] = useRemembered("bv-picker-hidden", false, isBoolean);
  const shortcuts = useAndroidShortcuts();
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

  useEffect(() => {
    doFetch(start);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  function showHidden(next: boolean) {
    setHidden(next);
    doFetch(browsePath, next);
  }

  // The window closes itself on Escape, the panel in place needs it from here.
  useEffect(() => {
    if (!inPlace) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        onClose();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [inPlace, onClose]);

  useBackCloses(true, onClose);

  // On a phone the listing is taller than the room left under the field, so
  // the panel would open with its actions under the window's foot. jsdom has
  // no scrollIntoView.
  useEffect(() => {
    if (inPlace) inPlaceRef.current?.scrollIntoView?.({ block: "nearest" });
  }, [inPlace]);

  function handleUp() {
    const parts = browsePath.split("/").filter(Boolean);
    parts.pop();
    doFetch(parts.join("/"));
  }

  function handleSelect() {
    onPick(browsePath);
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
        tall={!inPlace}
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

  if (inPlace) {
    return (
      <div ref={inPlaceRef} className="mt-1 rounded-card bg-stone-ground p-3 flex flex-col gap-2 scroll-mb-4">
        {body}
        <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
          {!manualFallback && <span className="me-auto">{hiddenSwitch}</span>}
          <Button label={t("common.close")} labelKey="common.close" tone="neutral" onClick={onClose} className="shrink-0" />
          {!manualFallback && (
            <Button label={t("folder.use")} labelKey="folder.use" glyph={<IconApply />} tone="accent" onClick={handleSelect} disabled={loading} className="shrink-0 justify-start" />
          )}
        </div>
      </div>
    );
  }
  return (
    <Window
      title={title}
      className={`glim-pick-window glim-pick-window--form ${hue.className}`}
      style={hue.style}
      start={manualFallback ? undefined : hiddenSwitch}
      text={{ cancel: t("common.cancel"), close: t("common.close") }}
      actions={manualFallback ? [] : [useAction]}
      onClose={onClose}
    >
      <div className="flex flex-col gap-3">{body}</div>
    </Window>
  );
}
