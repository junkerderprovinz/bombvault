// The rescue stick: BombVault Rescue starts a computer whose disk is empty or
// broken and writes an image back. The app downloads the medium for its own
// version, checks it, and writes it onto a stick or saves the ISO.
import { useEffect, useState, type CSSProperties } from "react";
import { EmptyState } from "@glimstone/react/EmptyState";

import { BackButton } from "../components/BackButton";
import { Badge } from "../components/Badge";
import { Button } from "../components/Button";
import { ConfirmButton } from "../components/ConfirmButton";
import { Choice, Choices } from "../components/entry/Choice";
import { Note } from "../components/entry/Note";
import { IconKeyboard } from "../components/glyphs";
import { IconDownload, IconDisc, IconFlash } from "../components/navGlyphs";
import { PageTitle } from "../components/PageTitle";
import { ProgressBar } from "../components/ProgressBar";
import { SelectField } from "../components/SelectField";
import { Rows, SettingRow } from "../components/storage/rows";
import { hueVars } from "../lib/appearance";
import { downloadRescue, rescueJob, rescueMedia, saveRescueIso, writeRescue, type RescueJob, type RescueMedia } from "../lib/disks";
import { humanBytes } from "../lib/forecast";
import { useT, type TranslationKey } from "../lib/i18n";
import { KEYBOARDS, keyboardFor } from "../lib/keyboards";
import { PAGE_SHELL_RESPONSIVE } from "../lib/pageShell";
import { useToast } from "../lib/toast";
import { Card, hueCounter } from "./settings/shared";

const PHASE_LABEL: Record<RescueJob["phase"], TranslationKey> = {
  download: "rescue.media.downloading",
  check: "rescue.media.checking",
  write: "rescue.media.writing",
  verify: "rescue.media.verifying",
  done: "rescue.media.doneShort",
  failed: "rescue.media.doneShort",
};

const POLL_MS = 700;

export function RescueMediaPage() {
  const { t, lang } = useT();
  const { push } = useToast();
  const [keyboard, setKeyboard] = useState(() => keyboardFor(lang));
  const [media, setMedia] = useState<RescueMedia | null>(null);
  const [job, setJob] = useState<RescueJob | null>(null);
  const [stick, setStick] = useState("");
  const hue = hueCounter();

  const load = () =>
    rescueMedia()
      .then((res) => {
        if (!res.ok) return;
        setMedia(res.media);
        setStick((s) => s || res.media.sticks[0]?.id || "");
      })
      .catch(() => undefined);

  useEffect(() => {
    void load();
  }, []);

  useEffect(() => {
    if (!job || job.phase === "done" || job.phase === "failed") return;
    const timer = setTimeout(() => {
      rescueJob()
        .then((res) => {
          setJob(res.job);
          if (res.job?.phase === "done") void load();
        })
        .catch(() => undefined);
    }, POLL_MS);
    return () => clearTimeout(timer);
  }, [job]);

  async function download() {
    const res = await downloadRescue().catch(() => null);
    if (res?.ok) setJob(res.job);
  }

  const chosen = media?.sticks.find((s) => s.id === stick);

  async function write() {
    if (!chosen) return;
    const res = await writeRescue(chosen.id, keyboard).catch(() => null);
    if (res?.ok) setJob(res.job);
  }

  async function save() {
    const res = await saveRescueIso().catch(() => null);
    push(res?.ok ? t("rescue.media.saved").replace("{path}", res.path) : t("rescue.media.saveFailed"), res?.ok ? "success" : "fail");
  }

  const busy = job !== null && job.phase !== "done" && job.phase !== "failed";
  const writingStick = busy && (job.phase === "write" || job.phase === "verify");
  const fetching = busy && !writingStick;

  return (
    <div className={PAGE_SHELL_RESPONSIVE}>
      <PageTitle back="/backups">{t("rescue.media.title")}</PageTitle>
      <div style={hueVars(0) as CSSProperties} className="glim-hue flex flex-wrap items-center gap-x-4 gap-y-3">
        <span className="flex flex-none items-center gap-2">
          <BackButton to="/backups" label={t("desktop.navBackup")} />
          <span className="glim-row-glyph flex h-10 w-10 flex-none items-center justify-center rounded-control bg-stone-surface2 [&_svg]:h-5 [&_svg]:w-5">
            <IconFlash />
          </span>
        </span>
        <div className="flex min-w-0 flex-1 basis-64 flex-col gap-0.5">
          <span className="text-status font-semibold text-stone-text max-md:hidden">{t("rescue.media.title")}</span>
          <span className="text-sm text-stone-textMuted">{t("rescue.media.line")}</span>
        </div>
      </div>

      {!media ? (
        <p className="text-sm text-stone-textSub">{t("dashboard.checking")}</p>
      ) : (
        <>
          {media.sticks
            .filter((s) => s.version && s.version !== media.version)
            .map((s) => (
              <Note key={s.id} tone="warn" hint={t("rescue.media.oldHint")}>
                <span data-spot="rescue-old-stick">
                  {t("rescue.media.old").replace("{stick}", `${s.model} (${s.where})`).replace("{old}", s.version!).replace("{version}", media.version)}
                </span>
              </Note>
            ))}

          <Card title={t("rescue.media.step1")} hint={t("rescue.media.step1Hint")} hueIndex={hue()}>
            <Rows>
              <SettingRow
                label={t("rescue.media.iso").replace("{version}", media.version)}
                glyph={<IconDisc />}
                note={
                  media.downloaded
                    ? t("rescue.media.checked").replace("{size}", humanBytes(media.isoBytes))
                    : t("rescue.media.notYet").replace("{size}", humanBytes(media.isoBytes))
                }
              >
                {media.downloaded ? (
                  <Badge tone="ok" title={`SHA-256 ${media.sha256}`}>
                    {t("rescue.media.verified")}
                  </Badge>
                ) : (
                  <Button label={t("rescue.media.download")} labelKey="rescue.media.download" glyph={<IconDownload />} tone="accent" onClick={() => void download()} disabled={busy} busy={fetching} />
                )}
              </SettingRow>
            </Rows>
            {fetching && (
              <div className="flex flex-col gap-1.5" data-rescue-job={job.phase}>
                <ProgressBar percent={job.done * 100} active inline accessibleName={t(PHASE_LABEL[job.phase])} />
                <span className="text-xs text-stone-textSub">{t(PHASE_LABEL[job.phase])}</span>
              </div>
            )}
          </Card>

          <Card
            title={t("rescue.media.step2")}
            hint={t("rescue.media.step2Hint")}
            hueIndex={hue()}
            foot={
              <>
                <Button label={t("rescue.media.saveIso")} labelKey="rescue.media.saveIso" glyph={<IconDisc />} tone="neutral" onClick={() => void save()} disabled={!media.downloaded || busy} />
                <ConfirmButton
                  label={t("rescue.media.write")}
                  labelKey="rescue.media.write"
                  tone="accent"
                  question={t("rescue.media.overwriteAsk")}
                  warning={chosen && t("rescue.media.writeWarn").replace("{stick}", `${chosen.model} (${chosen.where})`)}
                  glyph={<IconFlash />}
                  onConfirm={() => void write()}
                  disabled={!media.downloaded || !chosen || busy}
                  busy={writingStick}
                />
              </>
            }
          >
            {media.sticks.length === 0 ? (
              <EmptyState nested art="empty-drives" title={t("rescue.media.noStick")} />
            ) : (
              <Choices label={t("rescue.media.step2")}>
                {media.sticks.map((s) => (
                  <Choice
                    key={s.id}
                    on={stick === s.id}
                    title={`${s.model} (${s.where})`}
                    text={[humanBytes(s.bytes), s.version ? t("rescue.media.hasVersion").replace("{version}", s.version) : t("rescue.media.erased")].join(" · ")}
                    onPick={() => setStick(s.id)}
                  />
                ))}
              </Choices>
            )}
            <Rows>
              <SettingRow label={t("rescue.media.keyboard")} note={t("rescue.media.keyboardNote")} glyph={<IconKeyboard />}>
                <SelectField
                  value={keyboard}
                  onChange={setKeyboard}
                  options={KEYBOARDS.map((k) => ({ value: k.id, label: k.label }))}
                  label={t("rescue.media.keyboard")}
                  disabled={busy}
                  className="h-[var(--btn-h)] w-56 rounded-control bg-stone-surface2 px-3 text-sm text-stone-text transition-colors hover:bg-hover"
                />
              </SettingRow>
            </Rows>
            {writingStick && (
              <div className="flex flex-col gap-1.5" data-rescue-job={job.phase}>
                <ProgressBar percent={job.done * 100} active inline accessibleName={t(PHASE_LABEL[job.phase])} />
                <span className="text-xs text-stone-textSub">{t(PHASE_LABEL[job.phase])}</span>
              </div>
            )}
            {job?.phase === "done" && <Note>{t("rescue.media.done")}</Note>}
            {job?.phase === "failed" && <Note tone="fail">{job.code === "needsRoot" ? t("rescue.media.needsRoot") : t("rescue.media.failed").replace("{error}", job.error ?? "")}</Note>}
            {!media.downloaded && <p className="text-xs text-stone-textMuted">{t("rescue.media.downloadFirst")}</p>}
          </Card>

          <Card title={t("rescue.media.howTitle")} hueIndex={hue()}>
            <ol className="flex list-decimal flex-col gap-1.5 ps-5 text-sm text-stone-textSub marker:text-stone-textMuted">
              {t("rescue.media.how")
                .split("\n")
                .map((line) => (
                  <li key={line}>{line}</li>
                ))}
            </ol>
            <p className="text-xs text-stone-textMuted">{t("rescue.media.secureBoot")}</p>
          </Card>
        </>
      )}
    </div>
  );
}
