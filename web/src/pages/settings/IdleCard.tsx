import { useEffect, useRef, useState } from "react";
import { componentText } from "@glimstone/core";
import { RateField } from "@glimstone/react/RateField";
import { UnitField } from "../../components/glim-local/UnitField";
import { Rows, SettingRow } from "../../components/storage/rows";
import { MAX_TRAFFIC_KIB, MIN_TRAFFIC_KIB, getIdle, setIdle } from "../../lib/api";
import type { IdleSettings } from "../../lib/api";
import { useT, type TranslationKey } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { Card } from "./shared";

const DEBOUNCE_MS = 800;

const FIELDS: { key: keyof IdleSettings; label: TranslationKey; hint?: TranslationKey; min: number; max: number }[] = [
  { key: "cpuPct", label: "unitFields.idleCpu", hint: "idle.cpuHint", min: 1, max: 3200 },
  { key: "netKiB", label: "unitFields.idleNet", min: MIN_TRAFFIC_KIB, max: MAX_TRAFFIC_KIB },
  { key: "quietMin", label: "unitFields.idleQuiet", hint: "idle.quietHint", min: 1, max: 60 },
];

// IdleCard says when an app counts as idle for a container whose scheduled
// backup waits for that.
export function IdleCard({ t, hueIndex }: { t: ReturnType<typeof useT>["t"]; hueIndex?: number }) {
  const { push } = useToast();
  const { lang } = useT();
  const [cfg, setCfg] = useState<IdleSettings | null>(null);
  const [failed, setFailed] = useState(false);
  const cfgRef = useRef<IdleSettings | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    getIdle()
      .then((res) => {
        if (!res.ok || !res.settings) {
          setFailed(true);
          return;
        }
        cfgRef.current = res.settings;
        setCfg(res.settings);
      })
      .catch(() => setFailed(true));
  }, []);

  async function save() {
    if (!cfgRef.current) return;
    try {
      const res = await setIdle(cfgRef.current);
      push(res.ok ? t("settings.saved") : (res.error ?? t("settings.error")), res.ok ? "success" : "fail");
    } catch (err) {
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
    }
  }

  // A value typed just before leaving the tab is saved, not dropped.
  useEffect(
    () => () => {
      if (timer.current && cfgRef.current) {
        clearTimeout(timer.current);
        void setIdle(cfgRef.current).catch(() => undefined);
      }
    },
    []
  );

  function change(key: keyof IdleSettings, value: number) {
    if (!cfgRef.current) return;
    const next = { ...cfgRef.current, [key]: value };
    cfgRef.current = next;
    setCfg(next);
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      timer.current = null;
      void save();
    }, DEBOUNCE_MS);
  }

  if (failed) return null;
  // Drawn before its numbers arrive, so a search result that opens this page
  // finds the card to mark.
  if (!cfg) return <Card title={t("idle.title")} hint={t("idle.hint")} hueIndex={hueIndex}>{null}</Card>;

  return (
    <Card title={t("idle.title")} hint={t("idle.hint")} hueIndex={hueIndex}>
      <Rows>
        {FIELDS.map(({ key, label, hint, min, max }) => {
          const field = { value: cfg[key], onChange: (n: number) => change(key, Math.min(max, Math.max(min, n))) };
          return (
            <SettingRow key={key} label={t(label)} hint={hint ? t(hint) : undefined}>
              {key === "netKiB" ? (
                <RateField {...field} aria-label={t(label)} text={componentText(lang).rateField} />
              ) : (
                <UnitField {...field} min={min} max={max} label={t(label)} unit={key === "cpuPct" ? "%" : t("unitFields.unitMin")} />
              )}
            </SettingRow>
          );
        })}
      </Rows>
    </Card>
  );
}
