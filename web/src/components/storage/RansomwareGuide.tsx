import { useEffect, useState } from "react";
import { createDestination, getSettings, listDestinations, moveOwnFolders, primaryRemoteTamperTest } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { storageLocationsChanged } from "../../lib/useStorageLocations";
import { useTestVerdict, type Verdict } from "../../lib/useTestVerdict";
import { humanBytes } from "../../lib/forecast";
import { freeVault, getVault, installVault, testVault, type VaultInfo } from "../../lib/vault";
import { Card } from "../../pages/settings/shared";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { IconPrune, IconShieldOn } from "../glyphs";
import { TestButton, VerdictLine } from "../TestButton";
import { Rows, SettingRow } from "./rows";

/**
 * RansomwareGuide leads the desktop app's user to a backup folder that
 * programs running as them cannot delete from, and proves it: the test tries
 * to delete a file of the folder and to forget a snapshot, and both have to be
 * refused. The folder belongs to a service the user sets up once with
 * administrator rights, and their folder backups go there through it.
 */
export function RansomwareGuide({ hueIndex }: { hueIndex: number }) {
  const { t } = useT();
  const { push } = useToast();
  const [vault, setVault] = useState<VaultInfo | null>(null);
  const [inside, setInside] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [freeing, setFreeing] = useState(false);
  const [freedNote, setFreedNote] = useState("");
  const tamper = useTestVerdict(inside, t("offsite.tamperError"));

  async function load() {
    const [v, s] = await Promise.all([getVault().catch(() => null), getSettings().catch(() => null)]);
    setVault(v);
    const address = v?.address;
    setInside(!!address && s?.ok === true && s.settings.filesPath.startsWith(`rest:${address}`));
  }

  useEffect(() => {
    void load();
  }, []);

  if (!vault?.ok || vault.state === "unsupported" || !vault.address) return null;
  const address = vault.address;

  function fail(reason: string | undefined) {
    setProblem(t("ransom.failed").replace("{reason}", () => reason ?? ""));
  }

  async function turnOn() {
    setBusy(true);
    setProblem("");
    try {
      if (vault?.state !== "ready") {
        const res = await installVault();
        if (!res.ok) {
          if (res.reason === "refused") setProblem(t("ransom.refused"));
          else if (res.reason === "occupied") setProblem(t("ransom.occupied"));
          else fail(res.error);
          return;
        }
      }
      const known = await listDestinations();
      let place = known.destinations?.find((d) => d.repo === `rest:${address}`);
      if (!place) {
        const made = await createDestination({ provider: "rest", name: t("ransom.locationName"), settings: { url: address }, immutable: true });
        if (!made.ok || !made.destination) {
          fail(made.error);
          return;
        }
        place = made.destination;
      }
      const moved = await moveOwnFolders({ domains: ["files"], location: `destination:${place.id}`, copyOver: true });
      if (!moved.ok) {
        fail(moved.error);
        return;
      }
      push(t("ransom.done"), "success");
      storageLocationsChanged();
    } catch (e) {
      fail(e instanceof Error ? e.message : undefined);
    } finally {
      setBusy(false);
      await load();
    }
  }

  async function freeUp() {
    setFreeing(true);
    setProblem("");
    setFreedNote("");
    try {
      const res = await freeVault();
      if (!res.ok) {
        if (res.reason === "refused") setProblem(t("ransom.refused"));
        else setProblem(t("ransom.freeFailed").replace("{reason}", () => res.error ?? ""));
        return;
      }
      const freed = res.freed ?? 0;
      setFreedNote(freed > 0 ? t("ransom.freed").replace("{size}", () => humanBytes(freed)) : t("ransom.freedNone"));
    } catch (e) {
      setProblem(t("ransom.freeFailed").replace("{reason}", () => (e instanceof Error ? e.message : "")));
    } finally {
      setFreeing(false);
    }
  }

  async function test(): Promise<Verdict> {
    const folder = await testVault();
    if (!folder.ok) return { ok: false, reason: folder.error ?? t("offsite.tamperError") };
    if (!folder.protected) return { ok: false, reason: t("ransom.folderOpen") };
    const server = await primaryRemoteTamperTest("files");
    if (!server.ok) return { ok: false, reason: server.error ?? t("offsite.tamperError") };
    if (!server.testable) return { ok: false, reason: t("offsite.tamperUnverifiable") };
    if (!server.protected) return { ok: false, reason: server.detail || t("offsite.tamperFail") };
    return { ok: true, note: t("ransom.testPassed") };
  }

  const occupied = vault.state === "occupied";
  const stopped = inside && vault.state === "missing";
  const turnOnButton = (
    <Button label={t("ransom.turnOn")} labelKey="ransom.turnOn" glyph={<IconShieldOn />} tone="accent" busy={busy} disabled={busy} onClick={() => void turnOn()} hueIndex={hueIndex} />
  );

  return (
    <Card title={t("ransom.title")} hueIndex={hueIndex}>
      <p className="text-sm leading-relaxed text-stone-textSub">{t("ransom.lead")}</p>
      <Rows>
        {!inside && !occupied && (
          <SettingRow label={t("ransom.turnOn")} hint={t("ransom.admin")}>
            {turnOnButton}
          </SettingRow>
        )}
        {stopped && (
          <SettingRow label={t("ransom.stopped")} note={vault.reason ? t("ransom.stoppedWhy").replace("{reason}", () => vault.reason ?? "") : undefined}>
            {turnOnButton}
          </SettingRow>
        )}
        {inside && !stopped && !occupied && (
          <SettingRow label={t("ransom.on")} note={t("ransom.onHint")}>
            <div className="flex flex-col items-end gap-1.5">
              <VerdictLine verdict={tamper.verdict} />
              <TestButton
                label={t("ransom.test")}
                labelKey="ransom.test"
                words="check"
                test={tamper}
                hint={t("ransom.testHint")}
                onClick={() => void tamper.run(test)}
              />
            </div>
          </SettingRow>
        )}
        {inside && !stopped && !occupied && (
          <SettingRow label={t("ransom.free")} hint={t("ransom.freeHint")}>
            <div className="flex flex-col items-end gap-1.5">
              {freedNote && <p className="text-xs text-statusOk">{freedNote}</p>}
              <ConfirmButton
                label={t("ransom.free")}
                labelKey="ransom.free"
                question={t("ransom.freeAsk")}
                glyph={<IconPrune />}
                tone="neutral"
                busy={freeing}
                disabled={freeing}
                onConfirm={() => void freeUp()}
              />
            </div>
          </SettingRow>
        )}
        {occupied && <SettingRow label={t("ransom.occupied")}>{turnOnButton}</SettingRow>}
      </Rows>
      {problem && (
        <p role="alert" className="text-xs wrap-break-word text-statusFail">
          {problem}
        </p>
      )}
      <p className="text-xs leading-relaxed text-stone-textMuted">{t("ransom.other")}</p>
    </Card>
  );
}
