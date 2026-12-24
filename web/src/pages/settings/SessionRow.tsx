import { settingsNavRow, settingsNavTile } from "@glimstone/core";
import { useLayout } from "@glimstone/react/engines";
import { useContext, type CSSProperties } from "react";
import { InfoBubble } from "../../components/InfoBubble";
import { IconSignOut } from "../../components/glyphs";
import { IconFleet } from "../../components/navGlyphs";
import { useT } from "../../lib/i18n";
import { SessionContext, signOut } from "../../lib/session";

/**
 * SessionRow is the last row of Settings on a phone, which has no sidebar to
 * sign out from. A page that came through the relay cannot sign out, and there
 * the row says how the phone is signed in. The row wears the look of the list
 * above it and continues its colours from rank.
 */
export function SessionRow({ rank }: { rank: number }) {
  const { t } = useT();
  const { endable, relayed } = useContext(SessionContext);
  const [layout] = useLayout();
  if (!endable && !relayed) return null;
  const cards = layout !== "flat";
  const { className, style } = cards ? settingsNavTile(rank, false) : settingsNavRow(rank, false);
  const label = cards ? "glim-sel-tile-label" : "glim-nav-label";
  return (
    <div className="glim-settings" data-root="">
      <div className={cards ? "glim-settings-nav glim-settings-tiles" : "glim-settings-nav"}>
        {relayed ? (
          <div data-testid="session-relayed" className={`${className} cursor-default`} style={style as CSSProperties}>
            <IconFleet />
            <span className={label}>{t("auth.relaySignedIn")}</span>
            <InfoBubble tip={t("auth.relaySignedInHint")} />
          </div>
        ) : (
          <button type="button" className={`${className} text-start`} style={style as CSSProperties} onClick={() => void signOut()}>
            <IconSignOut />
            <span className={label}>{t("auth.logout")}</span>
          </button>
        )}
      </div>
    </div>
  );
}
