// Apps is the page of a phone's app backups: the apps with their last backup,
// and the templates that say which apps go where and when.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Navigate } from "react-router-dom";
import { PageTitle } from "../components/PageTitle";
import { Selector } from "../components/Selector";
import { useAndroid, usePlatform } from "../lib/usePlatform";
import { getAndroidStatus, type AndroidStatus } from "../lib/api";
import { useT } from "../lib/i18n";
import { PAGE_SHELL } from "../lib/pageShell";
import { AppList } from "./apps/AppList";
import { Access } from "./apps/Access";
import { RunLine } from "./apps/RunLine";
import { Templates } from "./apps/Templates";
import { WifiCard } from "./apps/WifiCard";

type Tab = "apps" | "templates";

const POLL_MS = 1500;

export function AppsPage() {
  const { t } = useT();
  const android = useAndroid();
  const platform = usePlatform();
  const [tab, setTab] = useState<Tab>("apps");
  const [status, setStatus] = useState<AndroidStatus | null>(null);
  const timer = useRef<number | undefined>(undefined);

  const load = useCallback(() => {
    getAndroidStatus()
      .then((s) => setStatus(s.ok ? s : null))
      .catch(() => setStatus(null));
  }, []);

  useEffect(() => {
    if (!android) return;
    load();
    return () => window.clearTimeout(timer.current);
  }, [android, load]);

  const running = status?.run.running ?? false;
  useEffect(() => {
    if (!running) return;
    timer.current = window.setTimeout(load, POLL_MS);
    return () => window.clearTimeout(timer.current);
  }, [running, status, load]);

  const tabs = useMemo(
    () => [
      { id: "apps", label: t("android.apps.title") },
      { id: "templates", label: t("android.templates.title") },
    ],
    [t],
  );

  if (platform !== "" && !android) return <Navigate to="/backups" replace />;

  return (
    <div className={PAGE_SHELL}>
      <PageTitle>{t("android.apps.title")}</PageTitle>
      {status && <Access status={status} />}
      {status && status.run.total > 0 && <RunLine run={status.run} />}
      <Selector items={tabs} label={t("android.apps.title")} select="one" active={tab} onChange={(id) => setTab(id as Tab)} equalWidth />
      {tab === "apps" ? (
        <>
          <AppList root={status?.root ?? false} shizuku={status?.shizuku ?? false} running={running} onStarted={load} />
          <WifiCard root={status?.root ?? false} running={running} onStarted={load} />
        </>
      ) : (
        <Templates root={status?.root ?? false} running={running} onStarted={load} />
      )}
    </div>
  );
}

