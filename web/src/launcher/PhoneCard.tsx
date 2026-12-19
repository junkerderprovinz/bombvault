import type { CSSProperties, ReactNode } from "react";
import { Badge } from "../components/Badge";
import { Button } from "../components/Button";
import { InfoBubble } from "../components/InfoBubble";
import { Toggle } from "../components/Toggle";
import { hueVars } from "../lib/appearance";
import type { TranslationKey, useT } from "../lib/i18n";
import type { PhoneEngine, Request } from "./bridge";

type T = ReturnType<typeof useT>["t"];

const SHIZUKU: Record<NonNullable<PhoneEngine["shizuku"]>, { tone: "ok" | "neutral"; key: TranslationKey }> = {
  missing: { tone: "neutral", key: "launcher.shizukuMissing" },
  stopped: { tone: "neutral", key: "launcher.shizukuStopped" },
  needspermission: { tone: "neutral", key: "launcher.shizukuNeeds" },
  ready: { tone: "ok", key: "launcher.shizukuReady" },
};

const STATE: Record<PhoneEngine["state"], { tone: "ok" | "fail" | "neutral"; key: TranslationKey }> = {
  running: { tone: "ok", key: "launcher.phoneRunning" },
  starting: { tone: "neutral", key: "launcher.phoneStarting" },
  failed: { tone: "fail", key: "launcher.phoneFailed" },
  off: { tone: "neutral", key: "launcher.phoneOff" },
};

/** The BombVault that runs on this phone: a tap opens it while it runs, and the
 *  switches below set what Android has to allow for it. */
export function PhoneCard({ t, phone, trouble, send }: { t: T; phone: PhoneEngine; trouble: boolean; send: (r: Request) => void }) {
  const running = phone.state === "running";
  const badge = STATE[phone.state];
  return (
    <section style={hueVars(0) as CSSProperties} className="glim-card glim-hue flex flex-col">
      <button
        type="button"
        disabled={!running}
        onClick={() => send({ op: "open", id: "phone" })}
        className="flex min-h-[3.75rem] w-full min-w-0 items-center gap-3 rounded-card p-4 text-start"
      >
        <span className="flex min-w-0 flex-1 flex-col gap-1">
          <span className="truncate text-sm font-semibold text-stone-text">{t("launcher.phone")}</span>
          <span className="text-xs text-stone-textMuted">{t(running ? "launcher.phoneOpen" : "launcher.phoneSub")}</span>
        </span>
        <Badge tone={badge.tone}>{t(badge.key)}</Badge>
      </button>
      {(trouble || (phone.state === "failed" && phone.detail)) && (
        <p role="alert" className="flex items-center gap-2 px-4 pb-3 text-xs text-statusFail">
          <span className="min-w-0">{t("launcher.unreachable")}</span>
          {phone.detail && <InfoBubble tip={t("launcher.errorDetail").replace("{detail}", phone.detail)} />}
        </p>
      )}
      <div className="flex flex-col px-4 pb-3">
        <Line label={t("launcher.phoneRun")} hue={1}>
          <Toggle hideLabel label={t("launcher.phoneRun")} checked={phone.wanted} onChange={(on) => send({ op: "phone", on })} />
        </Line>
        {phone.root.offered && (
          <Line label={t("launcher.phoneRoot")} hint={t("launcher.phoneRootHint")} hue={2}>
            <Toggle
              hideLabel
              label={t("launcher.phoneRoot")}
              checked={phone.root.on}
              onChange={(on) => send({ op: "phoneRoot", on })}
              refused={phone.root.denied && !phone.root.on ? t("launcher.phoneRootDenied") : undefined}
            />
          </Line>
        )}
        {phone.shizuku && (
          <Line label={t("launcher.phoneShizuku")} hint={t("launcher.phoneShizukuHint")} hue={2}>
            <Badge tone={SHIZUKU[phone.shizuku].tone}>{t(SHIZUKU[phone.shizuku].key)}</Badge>
            {phone.shizuku === "needspermission" && (
              <Button label={t("launcher.shizukuAllow")} labelKey="launcher.shizukuAllow" tone="neutral" onClick={() => send({ op: "phoneShizuku" })} />
            )}
          </Line>
        )}
        <Line label={t("launcher.phoneFiles")} hint={t("launcher.phoneFilesHint")} hue={3}>
          <Toggle hideLabel label={t("launcher.phoneFiles")} checked={phone.files} onChange={() => send({ op: "phoneFiles" })} />
        </Line>
        <Line label={t("launcher.phoneBattery")} hint={t("launcher.phoneBatteryHint")} hue={4}>
          <Toggle hideLabel label={t("launcher.phoneBattery")} checked={phone.battery} onChange={() => send({ op: "phoneBattery" })} />
        </Line>
      </div>
    </section>
  );
}

function Line({ label, hint, hue, children }: { label: string; hint?: string; hue: number; children: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center gap-3 py-2">
      <div className="flex min-w-0 flex-1 items-center gap-1.5">
        <span className="text-sm text-stone-text">{label}</span>
        {hint && <InfoBubble tip={hint} />}
      </div>
      <span className="glim-hue contents" style={hueVars(hue) as CSSProperties}>
        {children}
      </span>
    </div>
  );
}
