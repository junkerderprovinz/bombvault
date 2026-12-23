// What the tile of a page with its own place in the app is made of: the switch
// that puts the page in the sidebar, and the row that leads to it.
import type { ReactNode } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Button } from "../../components/Button";
import { IconForward } from "../../components/glyphs";
import { useT, type TranslationKey } from "../../lib/i18n";
import { setNavPin, useNavPins, type NavPin } from "../../lib/navPins";
import { Card, ToggleRow } from "./shared";
import { useSettings } from "./settingsStore";

export function PinRow({ pin, hueIndex }: { pin: NavPin; hueIndex?: number }) {
  const { t } = useT();
  const { settings } = useSettings();
  const pins = useNavPins(settings);
  return (
    <ToggleRow
      label={t("tile.sidebar.show")}
      hint={t("tile.sidebar.showHint")}
      checked={pins[pin]}
      onChange={(on) => setNavPin(pin, on)}
      hueIndex={hueIndex}
      newId="settings-pin"
    />
  );
}

interface PageLink {
  to: string;
  label: string;
  sub?: string;
  glyph: ReactNode;
}

/** PageLinkRow names a page and opens it, with a line on what stands there. */
export function PageLinkRow({ to, label, sub, glyph }: PageLink) {
  const { t } = useT();
  const navigate = useNavigate();
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
      <span className="flex h-(--btn-h) w-(--btn-h) shrink-0 items-center justify-center rounded-control bg-stone-surface2 text-accentGlyph">
        {glyph}
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="text-sm font-semibold text-stone-text">{label}</span>
        {sub && <span className="text-xs text-stone-textMuted wrap-break-word">{sub}</span>}
      </div>
      {/* The page may be out of the sidebar, and then this is the way to it
          that What's new marks. */}
      <span data-new-way={to} className="ms-auto flex">
        <Button label={t("instances.open")} labelKey="instances.open" glyph={<IconForward />} tone="accent" onClick={() => navigate(to)} />
      </span>
    </div>
  );
}

/** PageLinkCard is that row on a card of its own, with the sidebar switch
 *  under it for a page that has one. The search finds it under the page's
 *  name. */
export function PageLinkCard({ pin, hueIndex, ...link }: PageLink & { pin?: NavPin; hueIndex: number }) {
  return (
    <Card hueIndex={hueIndex}>
      <div data-search-card={link.label} className="flex flex-col gap-4">
        <PageLinkRow {...link} />
        {pin && <PinRow pin={pin} />}
      </div>
    </Card>
  );
}

/**
 * PageSentence is a sentence that names a settings page as a link. The
 * translation marks the place with {page}, so each language puts the name
 * where its grammar wants it.
 */
export function PageSentence({ text, page, to }: { text: TranslationKey; page: TranslationKey; to: string }) {
  const { t } = useT();
  const [before, after = ""] = t(text).split("{page}");
  return (
    <p className="text-xs text-stone-textMuted">
      {before}
      <Link to={to} className="underline decoration-stone-border underline-offset-[3px] hover:text-stone-text">
        {t(page)}
      </Link>
      {after}
    </p>
  );
}
