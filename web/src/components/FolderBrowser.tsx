import { useRef, useState } from "react";
import { useT } from "../lib/i18n";
import { InfoBubble } from "./InfoBubble";
import { Button } from "./Button";
import { FolderPicker } from "./FolderPicker";
import { IconFolder } from "./navGlyphs";
import { usePortalHue } from "../lib/portalHue";
import { hostPath } from "../lib/hostPath";
import { useAndroid } from "../lib/usePlatform";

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
  // Anchors usePortalHue, so the portalled dialog keeps the hue of the card it
  // was opened from instead of falling back to the global accent.
  const triggerRef = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const phone = useAndroid();
  const trimmed = value.trim();
  const resolved =
    trimmed && !trimmed.startsWith("/") && !trimmed.includes("..")
      ? hostPath(hostMountRoot, trimmed)
      : "";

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
          onClick={() => setOpen(true)}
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
      {open && (
        <FolderPicker
          title={label}
          start={value}
          hostMountRoot={hostMountRoot}
          inPlace={inDialog}
          node={node}
          hue={hue}
          onPick={(path) => {
            onChange(path);
            setOpen(false);
          }}
          onClose={() => setOpen(false)}
        />
      )}
    </div>
  );
}
