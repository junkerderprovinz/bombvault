import { StatusSummary, type StatusNeed } from "@glimstone/react/StatusSummary";
import { useNavigate } from "react-router-dom";

import { IconEye } from "../../components/glyphs";
import { IconFleet } from "../../components/navGlyphs";
import type { NodeView } from "../../lib/api";
import type { useT } from "../../lib/i18n";
import { isAdopted, isComputer, isPlanned } from "../../lib/useNodes";
import { Card } from "./Card";

type T = ReturnType<typeof useT>["t"];

/** NodesCard sums up the nodes in one sentence and names those that need a
 *  look. Their cards stand on the Instances page, where each count leads. */
export function NodesCard({ t, hueIndex, nodes }: { t: T; hueIndex?: number; nodes: NodeView[] }) {
  const navigate = useNavigate();
  const failing = nodes.filter((n) => n.failures > 0);
  const unusual = nodes.filter((n) => n.anomalies > 0);
  // A computer that is switched off is no fault.
  const away = nodes.filter((n) => isAdopted(n) && !n.online && !isComputer(n));
  // Of a node that plans itself nobody here knows whether a backup is due.
  const waiting = nodes.some((n) => isPlanned(n) && !n.lastBackup);

  const open = () => navigate("/instances");
  const need = (tone: StatusNeed["tone"], count: number, what: string, on: NodeView[]): StatusNeed => ({
    tone,
    count,
    label: `${what}: ${on.map((n) => n.name).join(", ")}`,
    action: { label: t("runsBand.show"), labelKey: "runsBand.show", glyph: <IconEye />, onClick: open },
  });
  const total = (of: (n: NodeView) => number, on: NodeView[]) => on.reduce((sum, n) => sum + of(n), 0);
  const needs = [
    need("fail", total((n) => n.failures, failing), t("dashboard.statErrors"), failing),
    need("warn", total((n) => n.anomalies, unusual), t("nav.anomalies"), unusual),
    need("warn", away.length, t("instances.inactive"), away),
  ];
  const wants = needs.some((n) => n.count > 0);
  const title = wants ? "overview.needs.title" : waiting ? "backups.status.waiting" : "overview.head.allGood";

  return (
    <Card title={t("overview.nodes.title")} hint={t("overview.nodes.hint")} hueIndex={hueIndex}>
      <div data-testid="overview-nodes" data-new="overview-nodes">
        <StatusSummary
          tone={failing.length > 0 ? "fail" : wants || waiting ? "warn" : "ok"}
          title={t(title)}
          detail={`${t("instances.connected")}: ${nodes.filter((n) => n.online).length} / ${nodes.length}`}
          action={{ label: t("instances.title"), labelKey: "instances.title", glyph: <IconFleet />, onClick: open }}
          needs={needs}
          // The card around it is the surface, so the list draws none of its own.
          className="[&_.glim-status-summary-needs]:border-0! [&_.glim-status-summary-needs]:bg-transparent! [&_.glim-status-summary-needs]:p-0! [&_.glim-status-summary-needs]:shadow-none!"
        />
      </div>
    </Card>
  );
}
