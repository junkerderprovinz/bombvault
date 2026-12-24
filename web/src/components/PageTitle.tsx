import { componentText } from "@glimstone/core";
import { IconButton } from "@glimstone/react/IconButton";
import { PageHead, type PageHeadProps } from "@glimstone/react/PageHead";
import { useEffect, useRef } from "react";
import { useNavigate } from "react-router-dom";
import { withinBase } from "../lib/base";
import { useT } from "../lib/i18n";
import { useNavCounts } from "../lib/navCounts";
import { usePageAbove } from "../lib/pageAbove";
import { openQuickSearch } from "../lib/quickSearchOpen";
import { useIsDesktop } from "../lib/useMediaQuery";
import { IconSearch } from "./glyphs";
import { IconGear } from "./navGlyphs";

interface PageTitleProps {
  children: string;
  /** The list a page of one thing belongs to. Left out, a page the bar does
   *  not hold goes back to where it was opened. */
  back?: string;
  /** What the overview puts into the phone's head in place of the defaults. */
  head?: Pick<PageHeadProps, "logo" | "onBack"> & { backText?: string };
  /** The change of What's new that the back button is. */
  backNewId?: string;
}

/**
 * PageTitle names a routed page. Beside the sidebar, whose current entry is
 * visible, only a screen reader hears it. On a phone it is the head of the
 * page, with the logo or the way back, the search and the gear.
 */
export function PageTitle(props: PageTitleProps) {
  // sr-only takes the h1 out of its parent's flex layout, so a page with
  // nothing else in its header still opens flush with the rail's top line.
  return useIsDesktop() ? <h1 className="glim-page-title sr-only">{props.children}</h1> : <PhoneHead {...props} />;
}

function PhoneHead({ children: title, back, head, backNewId }: PageTitleProps) {
  const { t, lang } = useT();
  const navigate = useNavigate();
  const opened = usePageAbove();
  const above = back ?? opened;
  const { anomalies } = useNavCounts();
  // The findings wait on a page behind the gear, so the gear says so.
  const found = anomalies.value > 0;
  const text = componentText(lang).pageHead;
  const { backText = text.back, ...own } = head ?? {};
  // PageHead takes no attributes for the back button it draws.
  const root = useRef<HTMLDivElement>(null);
  const leaves = !!own.onBack;
  useEffect(() => {
    if (leaves && backNewId) root.current?.querySelector(".glim-page-head > .glim-icon-btn")?.setAttribute("data-new", backNewId);
  }, [leaves, backNewId]);
  return (
    <div ref={root}>
      <PageHead
        sidebar={false}
        title={title}
        logo={withinBase("/logo.svg")}
        text={{ back: backText, settings: found ? `${text.settings}, ${anomalies.label}` : text.settings }}
        {...(above === null
          ? {
              settingsHref: withinBase("/settings"),
              onSettings: () => navigate("/settings"),
              settingsAttrs: { "data-new-way": "/settings" },
              settingsGlyph: (
                <span className="relative flex [&_svg]:h-(--glyph-m) [&_svg]:w-(--glyph-m)">
                  <IconGear />
                  {found && (
                    <span
                      data-testid="gear-anomaly-dot"
                      className={`absolute -end-0.5 -top-0.5 h-2.5 w-2.5 rounded-full ${anomalies.tone === "fail" ? "bg-statusFailSolid" : "bg-statusWarnSolid"}`}
                    />
                  )}
                </span>
              ),
            }
          : { backHref: withinBase(above), onBack: () => navigate(above) })}
        {...own}
      >
        <IconButton tip={t("quick.title")} glyph={<IconSearch />} aria-haspopup="dialog" onClick={openQuickSearch} />
      </PageHead>
    </div>
  );
}
