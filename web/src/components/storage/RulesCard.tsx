import { useState } from "react";
import { watchButtonRowFit } from "@glimstone/core";
import { Link } from "react-router-dom";
import type { Compression, FollowedSetting, OffsiteDomain, StorageLocationSection } from "../../lib/api";
import { useT, type TranslationKey } from "../../lib/i18n";
import { presetOf, type KeepCounts } from "../../lib/keepPlan";
import { formatList } from "../../lib/placement";
import { useProgress } from "../../lib/progress";
import { DOMAIN_LABEL, canFollow, keepCounts, retentionKeep } from "../../lib/storageLocations";
import { moveText, sectionMoveRun } from "../../lib/storageRuns";
import { sectionSettings } from "../../lib/storageWrites";
import { useToast } from "../../lib/toast";
import { adoptTarget } from "../../lib/useDestinations";
import { storageLocationsChanged } from "../../lib/useStorageLocations";
import { InstanceWindow } from "../../pages/instances/InstanceWindow";
import { Card } from "../../pages/settings/shared";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { COMPRESSION_MODES } from "../CompressionSelector";
import { IconConfirm, IconForward, IconLink, IconRefresh } from "../glyphs";
import { InfoBubble } from "../InfoBubble";
import { IconPencil } from "../navGlyphs";
import { Selector } from "../Selector";
import { keepSummary } from "./KeepCard";
import { KeepCountFields, useKeepLessQuestion } from "./keepFields";
import { MoveWindow } from "./MoveWindow";
import { DomainGlyph, Rows, SettingRow } from "./rows";
import { SectionPathWindow } from "./SectionPathWindow";
import type { LocationEdit } from "./useLocationEdit";

const OWN_LABEL: Record<FollowedSetting, TranslationKey> = {
  retention: "storage.keep.title",
  compression: "settings.compression",
  limits: "storage.copy.title",
  enabled: "storage.available",
};

const LIKE = "like";

/** The sections that keep backups at a location, each once: its copy, or the
 *  home where it has no copy here. */
function ruledSections(sections: StorageLocationSection[]): StorageLocationSection[] {
  const byDomain = new Map<OffsiteDomain, StorageLocationSection>();
  for (const section of sections) {
    if (section.use === "copy" || !byDomain.has(section.domain)) byDomain.set(section.domain, section);
  }
  return [...byDomain.values()];
}

/** The window in which one section gets rules of its own at a location. */
function RulesWindow({ edit, section, onClose }: { edit: LocationEdit; section: StorageLocationSection; onClose: () => void }) {
  const { t } = useT();
  const { location, records, busy } = edit;
  const less = useKeepLessQuestion();
  const settings = sectionSettings(location, records, section);
  const ownKeep = section.own.includes("retention");
  const [custom, setCustom] = useState(ownKeep);
  const [typing, setTyping] = useState(false);
  const domain = t(DOMAIN_LABEL[section.domain]);
  const counts = keepCounts(section.retention);
  const asks = location.kind !== "local";

  async function keep(next: KeepCounts) {
    if (asks && !(await less.agreed(counts, next, location.name))) return;
    await edit.saveSection(section, { retention: retentionKeep(next) });
  }

  async function keepLike() {
    setCustom(false);
    if (!ownKeep) return;
    const shared = location.retention ? keepCounts(location.retention) : counts;
    if (asks && !(await less.agreed(counts, shared, location.name))) {
      setCustom(true);
      return;
    }
    edit.follow(section, "retention");
  }

  return (
    <InstanceWindow
      title={t("storage.rules.windowTitle").replace("{domain}", () => domain)}
      facts={t("storage.rules.windowHint").replace("{domain}", () => domain).replace("{name}", () => location.name)}
      onClose={onClose}
      footer={
        <>
          {section.own.length > 0 && canFollow(location, section) && (
            <Button
              label={t("storage.own.reset")}
              labelKey="storage.own.reset"
              glyph={<IconRefresh />}
              tone="neutral"
              disabled={busy}
              onClick={() => {
                setCustom(false);
                edit.followAll(section);
              }}
            />
          )}
          <Button label={t("common.done")} labelKey="common.done" glyph={<IconConfirm />} tone="accent" onClick={onClose} />
        </>
      }
    >
      {less.dialog}
      {typing && <SectionPathWindow domain={section.domain} onClose={() => setTyping(false)} />}
      <Rows>
        <SettingRow label={t("storage.rules.repository")} note={t("storage.rules.follows")}>
          <code dir="ltr" className="min-w-0 break-all text-start font-mono text-xs text-stone-textSub">
            {section.where}
          </code>
          {location.object === "path" && (
            <Button label={t("storage.rules.type")} labelKey="storage.rules.type" glyph={<IconPencil />} tone="neutral" onClick={() => setTyping(true)} />
          )}
        </SettingRow>
        {settings.includes("retention") && (
          <SettingRow
            label={t("storage.keep.title")}
            hint={t("storage.rules.keepHint")}
            note={custom ? undefined : presetOf(counts) === "custom" ? keepSummary(t, section.retention) : t(`storage.keep.${presetOf(counts)}`)}
          >
            <Selector
              items={[
                { id: LIKE, label: t("storage.rules.likeLocation") },
                { id: "custom", label: t("storage.keep.custom") },
              ]}
              label={t("storage.keep.title")}
              select="one"
              activation="manual"
              inline
              active={custom ? "custom" : LIKE}
              onChange={(id) => (id === LIKE ? void keepLike() : setCustom(true))}
              disabled={busy}
            />
          </SettingRow>
        )}
        {settings.includes("retention") && custom && (
          <div className="py-3">
            <KeepCountFields
              counts={counts}
              disabled={busy}
              onCommit={(i, n) => void keep(counts.map((count, at) => (at === i ? n : count)) as KeepCounts)}
            />
          </div>
        )}
        {settings.includes("compression") && (
          <SettingRow label={t("settings.compression")} hint={t("storage.rules.compressionHint")}>
            <Selector
              items={[
                { id: LIKE, label: t("storage.rules.likeLocation") },
                ...COMPRESSION_MODES.map(({ id, labelKey, Glyph }) => ({ id, label: t(labelKey), icon: <Glyph /> })),
              ]}
              label={t("settings.compression")}
              size="sm"
              inline
              select="one"
              activation="manual"
              active={section.own.includes("compression") ? section.compression : LIKE}
              onChange={(id) =>
                id === LIKE ? edit.follow(section, "compression") : void edit.saveSection(section, { compression: id as Compression })
              }
              disabled={busy}
            />
          </SettingRow>
        )}
      </Rows>
    </InstanceWindow>
  );
}

/**
 * RulesCard lists the sections that keep backups at a location, each with
 * whether it follows the location or holds rules of its own, and opens the
 * window that changes them. A copy at a destination can move to another one
 * from its row, and the row says so while it does.
 */
export function RulesCard({ edit, hueIndex }: { edit: LocationEdit; hueIndex: number }) {
  const { t, lang } = useT();
  const { location, records } = edit;
  const [open, setOpen] = useState<OffsiteDomain | null>(null);
  const [moving, setMoving] = useState<OffsiteDomain | null>(null);
  const progress = useProgress();
  const sections = ruledSections(location.sections);
  const shown = sections.find((section) => section.domain === open);
  const moved = sections.find((section) => section.domain === moving);

  return (
    <Card title={t("storage.rules.title")} hint={t("storage.rules.hint")} hueIndex={hueIndex} newId="location-rules">
      {sections.length > 0 && (
        <Rows>
          {sections.map((section) => {
            const own = section.own.map((setting) => t(OWN_LABEL[setting]));
            const movable = location.object === "destination" && section.use === "copy" && !!section.targetId;
            const run = sectionMoveRun(progress, section);
            return (
              <div key={section.domain} className="flex flex-wrap items-center gap-x-3 gap-y-2 py-3 first:pt-0 last:pb-0">
                <DomainGlyph domain={section.domain} />
                <div className="flex min-w-0 flex-1 basis-56 flex-col gap-0.5">
                  <span className="flex items-center gap-1.5 text-sm text-stone-text">
                    {t(DOMAIN_LABEL[section.domain])}
                    {section.primary && <InfoBubble tip={t("storage.own.primary")} />}
                  </span>
                  <span className="text-xs text-stone-textMuted wrap-break-word">
                    {own.length > 0 ? t("storage.rules.own").replace("{list}", () => formatList(lang, own)) : t("storage.rules.follows")}
                  </span>
                  {run && (
                    <span className="text-xs text-accentText" role="status">
                      {moveText(t, run)}
                    </span>
                  )}
                </div>
                <span ref={watchButtonRowFit} className="glim-button-row ms-auto gap-2">
                  {movable && !run && (
                    <span data-new="location-move" className="flex">
                      <Button
                        label={t("storage.move.action")}
                        labelKey="storage.move.action"
                        glyph={<IconForward />}
                        tone="neutral"
                        onClick={() => setMoving(section.domain)}
                      />
                    </span>
                  )}
                  {sectionSettings(location, records, section).length > 0 && (
                    <Button
                      label={t("storage.rules.change")}
                      labelKey="storage.rules.change"
                      glyph={<IconPencil />}
                      tone="neutral"
                      onClick={() => setOpen(section.domain)}
                    />
                  )}
                </span>
              </div>
            );
          })}
        </Rows>
      )}
      <p className="flex flex-wrap gap-x-1.5 text-xs text-stone-textMuted">
        {t(sections.length > 0 ? "storage.rules.where" : "storage.rules.none")}
        <Link to="/storage" className="underline decoration-stone-border underline-offset-[3px] hover:text-accentText">
          {t("storage.rules.open")}
        </Link>
      </p>
      {shown && <RulesWindow key={shown.domain} edit={edit} section={shown} onClose={() => setOpen(null)} />}
      {moved?.targetId && (
        <MoveWindow key={moved.domain} location={location} domain={moved.domain} targetId={moved.targetId} onClose={() => setMoving(null)} />
      )}
    </Card>
  );
}

/**
 * AdoptCard offers the off-site targets typed in by hand whose repository
 * lies under this destination. Taking one over leaves the repository where it
 * is and lets the target follow the destination. Without such a target the
 * card is not shown.
 */
export function AdoptCard({ edit, hueIndex }: { edit: LocationEdit; hueIndex: number }) {
  const { t } = useT();
  const { push } = useToast();
  const [busy, setBusy] = useState(false);
  const destination = edit.records.destination;
  const adoptable = destination?.adoptable ?? [];
  if (!destination || adoptable.length === 0) return null;

  async function adopt(targetId: string, domain: string) {
    if (!destination) return;
    const fill = (text: string) => text.replaceAll("{domain}", () => domain).replaceAll("{name}", () => destination.name);
    setBusy(true);
    const res = await adoptTarget(destination.id, targetId);
    setBusy(false);
    if (!res.ok) {
      push(res.error ?? t("settings.error"), "fail");
      return;
    }
    push(fill(t("storage.adopt.done")), "success");
    storageLocationsChanged();
  }

  return (
    <Card title={t("storage.adopt.title")} hint={t("storage.adopt.hint")} hueIndex={hueIndex}>
      <Rows>
        {adoptable.map((target) => {
          const domain = target.domain in DOMAIN_LABEL ? t(DOMAIN_LABEL[target.domain as OffsiteDomain]) : target.domain;
          return (
            <div key={target.id} className="flex flex-wrap items-center justify-end gap-x-3 gap-y-2 py-3 first:pt-0 last:pb-0">
              {target.domain in DOMAIN_LABEL && <DomainGlyph domain={target.domain as OffsiteDomain} />}
              <div className="flex min-w-0 flex-1 basis-56 flex-col gap-0.5">
                <span className="text-sm text-stone-text">{domain}</span>
                <span dir="ltr" className="break-all text-start font-mono text-xs text-stone-textMuted">
                  {target.repo}
                </span>
              </div>
              <ConfirmButton
                label={t("dest.adopt.take")}
                labelKey="dest.adopt.take"
                question={t("storage.adopt.takeAsk")}
                glyph={<IconLink />}
                tone="neutral"
                disabled={busy}
                onConfirm={() => void adopt(target.id, domain)}
              />
            </div>
          );
        })}
      </Rows>
    </Card>
  );
}
