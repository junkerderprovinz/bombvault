import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { EmptyState } from "@glimstone/react/EmptyState";
import { Badge, type BadgeTone } from "../../components/Badge";
import { InfoBubble } from "../../components/InfoBubble";
import { getMcpKeyActivity, type McpKeyActivity, type McpKeyEvent, type Run } from "../../lib/api";
import type { TranslationKey, useT } from "../../lib/i18n";
import { formatTs } from "../../lib/reltime";
import { EmptyArt } from "../../components/emptyArt";

type T = ReturnType<typeof useT>["t"];

/** A sentence for every outcome the server logs. A code it adds later that is
 *  missing here is shown as it came. */
const OUTCOME: Record<string, TranslationKey> = {
  ok: "mcp.outcomeOk",
  retention_guard: "mcp.outcomeRetentionGuard",
  busy: "mcp.outcomeBusy",
  cooldown: "mcp.outcomeCooldown",
  batch_refused: "mcp.outcomeBatch",
  invalid_argument: "mcp.outcomeInvalidArgument",
  not_found: "mcp.outcomeNotFound",
  ambiguous: "mcp.outcomeAmbiguous",
  domain_off: "mcp.outcomeDomainOff",
  nothing_to_back_up: "mcp.outcomeNothingToBackUp",
  not_running: "mcp.outcomeNotRunning",
  too_late: "mcp.outcomeTooLate",
  not_restorable: "mcp.outcomeNotRestorable",
  too_many: "mcp.outcomeTooManyRequests",
  unavailable: "mcp.outcomeUnavailable",
  timeout: "mcp.outcomeTimeout",
  failed: "mcp.outcomeFailed",
};

const RUN_STATUS: Record<string, { key: TranslationKey; tone: BadgeTone }> = {
  success: { key: "run.statusSuccess", tone: "ok" },
  failed: { key: "run.statusFailed", tone: "fail" },
  running: { key: "run.statusRunning", tone: "active" },
  cancelled: { key: "run.statusCancelled", tone: "neutral" },
  skipped: { key: "run.statusSkipped", tone: "neutral" },
};

/** The sentences and names a log of something other than an MCP key tells
 *  differently, such as an API token's. */
export interface KeyLogWording {
  load: (id: string) => Promise<McpKeyActivity>;
  failed: TranslationKey;
  empty: TranslationKey;
  keptHint: TranslationKey;
  notPermitted: TranslationKey;
  startLimit: TranslationKey;
  /** The name of what a call reached, in place of the MCP tool's. */
  callName: (tool: string) => string;
}

const MCP_WORDING: KeyLogWording = {
  load: getMcpKeyActivity,
  failed: "mcp.logFailed",
  empty: "mcp.logEmpty",
  keptHint: "mcp.logKeptHint",
  notPermitted: "mcp.outcomeNotPermitted",
  startLimit: "mcp.outcomeStartLimit",
  callName: (tool) => tool,
};

function outcomeText(t: T, e: McpKeyEvent, wording: KeyLogWording): string {
  // The gate's per-minute budget and a start tool's hourly one refuse under the
  // same code, and only the tool tells them apart.
  if (e.outcome === "rate_limited") return t(e.tool === "" ? "mcp.outcomeRateLimited" : wording.startLimit);
  if (e.outcome === "not_permitted") return t(wording.notPermitted);
  const key = OUTCOME[e.outcome];
  return key ? t(key) : t("mcp.outcomeOther").replace("{code}", e.outcome);
}

function RunLink({ id, t }: { id: string; t: T }) {
  return (
    <Link
      to={`/dashboard?run=${encodeURIComponent(id)}`}
      className="text-xs text-accentText hover:underline pointer-coarse:inline-flex pointer-coarse:min-h-(--btn-h) pointer-coarse:items-center"
    >
      {t("mcp.logShowRun")}
    </Link>
  );
}

function runName(t: T, run: Run): string {
  return run.domain === "everything" ? t("activityLog.domainEverything") : run.target;
}

/**
 * McpKeyLog is what one key did, for its tile on the MCP card: the backups it
 * started, each linked to its line in the activity log, and its calls and
 * refusals, newest first. It loads when the tile opens it. `used` says whether
 * the key ever connected: a used key can still have an empty log, because its
 * calls age out after a month and connecting alone records none.
 */
export function McpKeyLog({
  keyId,
  used,
  t,
  wording = MCP_WORDING,
}: {
  keyId: string;
  used: boolean;
  t: T;
  wording?: KeyLogWording;
}) {
  const [data, setData] = useState<McpKeyActivity | null>(null);
  const [failed, setFailed] = useState(false);
  const { load } = wording;

  useEffect(() => {
    let alive = true;
    load(keyId)
      .then((res) => {
        if (!alive) return;
        if (res.ok) setData(res);
        else setFailed(true);
      })
      .catch(() => {
        if (alive) setFailed(true);
      });
    return () => {
      alive = false;
    };
  }, [keyId, load]);

  return (
    <div className="glim-tile-well flex flex-col gap-3 rounded-card bg-stone-ground px-3 py-2">
      {failed && <p className="text-xs text-statusWarn">{t(wording.failed)}</p>}
      {!failed && data === null && <p className="text-xs text-stone-textMuted">{t("folder.loading")}</p>}

      {data !== null && data.runs.length > 0 && (
        <div className="flex flex-col gap-1.5">
          <p className="text-xs font-medium text-stone-textSub">{t("mcp.logRuns")}</p>
          <ul className="flex flex-col gap-1.5">
            {data.runs.map((run) => {
              const status = RUN_STATUS[run.status];
              return (
                <li key={run.id} className="flex flex-wrap items-center gap-2 text-xs text-stone-text">
                  <Badge tone={status?.tone ?? "neutral"} size="small">
                    {status ? t(status.key) : run.status}
                  </Badge>
                  <span className="min-w-0 truncate">{runName(t, run)}</span>
                  <span className="text-stone-textMuted tabular-nums">{formatTs(run.startedAt)}</span>
                  <RunLink id={run.id} t={t} />
                </li>
              );
            })}
          </ul>
        </div>
      )}

      {data !== null && (
        <div className="flex flex-col gap-1.5">
          <p className="flex items-center gap-1.5 text-xs font-medium text-stone-textSub">
            {t("mcp.logCalls")}
            <InfoBubble tip={t(wording.keptHint)} />
          </p>
          {data.events.length === 0 ? (
            <EmptyState nested glyph={<EmptyArt name="log" />} title={t(used ? "mcp.logEmptyUsed" : wording.empty)} />
          ) : (
            <ul className="flex flex-col gap-1">
              {data.events.map((e, i) => (
                <li key={`${e.at}:${i}`} className="flex flex-wrap items-center gap-x-2 text-xs">
                  <span className="text-stone-textMuted tabular-nums">{formatTs(e.at)}</span>
                  {e.tool ? (
                    <span dir="ltr" className="min-w-0 font-mono text-stone-text wrap-anywhere">
                      {wording.callName(e.tool)}
                    </span>
                  ) : (
                    <span className="text-stone-text">{t("mcp.logRequest")}</span>
                  )}
                  <span className={e.outcome === "ok" ? "text-stone-textSub" : "text-statusWarn"}>
                    {outcomeText(t, e, wording)}
                  </span>
                  {e.runId !== "" && <RunLink id={e.runId} t={t} />}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  );
}
