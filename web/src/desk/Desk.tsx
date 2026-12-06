// The tray window of a computer that runs the node service. Until the computer
// is paired it shows nothing but the pairing card; after that, how its backups
// stand and a way to bring files back.
import { useCallback, useEffect, useState } from "react";

import { Badge } from "../components/Badge";
import { Selector } from "../components/Selector";
import { withinBase } from "../lib/base";
import { useT } from "../lib/i18n";
import { deskState, type DeskState } from "./api";
import { Loading, PairPage, Paired } from "./PairPage";
import { RestorePage } from "./RestorePage";
import { StatusPage } from "./StatusPage";

/** How often the window reads the service again while it is open. */
export const DESK_POLL_MS = 5000;

/** The product's name, which stands until the service names the computer. */
const PRODUCT = "BombVault";

type Page = "status" | "restore";

export function Desk() {
  const { t } = useT();
  const [state, setState] = useState<DeskState | null>(null);
  const [justPaired, setJustPaired] = useState(false);
  const [page, setPage] = useState<Page>("status");

  const read = useCallback(() => {
    deskState()
      .then(setState)
      .catch(() => undefined);
  }, []);

  useEffect(() => {
    read();
    const timer = window.setInterval(read, DESK_POLL_MS);
    return () => window.clearInterval(timer);
  }, [read]);

  const home = state?.home;

  // Until it is paired, and the moment after, the window is the sign-in card alone.
  if (state && !home) {
    return (
      <PairPage
        onPaired={(next) => {
          setState(next);
          setJustPaired(true);
        }}
      />
    );
  }
  if (home && justPaired) return <Paired home={home.name} onDone={() => setJustPaired(false)} />;

  return (
    <div className="mx-auto flex min-h-dvh w-full max-w-md flex-col gap-4 px-4 pb-6 pt-4">
      <header className="flex items-center gap-3">
        <img src={withinBase("/logo.svg")} alt="" aria-hidden="true" draggable={false} className="h-9 w-9 flex-none object-contain" />
        <div className="flex min-w-0 flex-1 flex-col">
          <span className="truncate text-sm font-semibold text-stone-text">{state?.computer.name ?? PRODUCT}</span>
          {state && <span className="truncate text-dense uppercase tracking-[.14em] text-stone-textMuted">{state.computer.os}</span>}
        </div>
        {home && (
          <Badge tone={home.online ? "ok" : "warn"}>
            <bdi className="truncate">{home.online ? home.name : t("desk.homeAway")}</bdi>
          </Badge>
        )}
      </header>

      {!state && <Loading />}
      {state && home && (
        <>
          <Selector
            items={[
              { id: "status", label: t("desk.tab.status") },
              { id: "restore", label: t("desk.tab.restore") },
            ]}
            label={t("desk.views")}
            select="one"
            active={page}
            onChange={(id) => setPage(id as Page)}
            equalWidth
          />
          <main className="glim-content-fade" key={page}>
            {page === "status" ? <StatusPage state={state} onState={setState} /> : <RestorePage folders={state.folders} />}
          </main>
        </>
      )}
    </div>
  );
}
