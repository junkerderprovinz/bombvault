import { useState } from "react";
import type { Compression, OffsiteDomain } from "../../lib/api";
import { useT, type TranslationKey } from "../../lib/i18n";
import { STORAGE_CLASSES } from "../../lib/storageClasses";
import { DOMAIN_LABEL, shownWhere } from "../../lib/storageLocations";
import { MAX_CONNECTIONS, storageClassOf } from "../../lib/storageWrites";
import { Card } from "../../pages/settings/shared";
import { Button } from "../Button";
import { COMPRESSION_MODES } from "../CompressionSelector";
import { ConfirmToggle } from "../ConfirmToggle";
import { IconMove } from "../glyphs";
import { IconPencil } from "../navGlyphs";
import { SelectField } from "../SelectField";
import { Selector } from "../Selector";
import { Toggle } from "../Toggle";
import { useNamedRepos } from "../../lib/useNamedRepos";
import { useDesktopApp } from "../../lib/usePlatform";
import { CountSetting, TextSetting } from "./fields";
import { Deviations, DomainGlyph, Rows, SettingRow } from "./rows";
import { OwnFolderWindow } from "./OwnFolderWindow";
import type { LocationEdit } from "./useLocationEdit";

// How restic reaches a backend, for the ones the wizard explains as well.
const ROUTE_HINT: Record<string, TranslationKey> = {
  s3: "dest.route.s3",
  rest: "dest.route.rest",
  rclone: "dest.route.rclone",
};

function compressionLabel(mode: Compression): TranslationKey {
  return `settings.compression.${mode}`;
}

/**
 * ConnectionCard says what a storage location is and where it lies, and holds
 * the settings that belong to the place as a whole. The address is changed
 * in a window of its own, which `onChange` opens where the location has one.
 * `onMoved` hears of sections whose own folder went somewhere else.
 */
export function ConnectionCard({
  edit,
  onChange,
  onMoved,
  hueIndex,
}: {
  edit: LocationEdit;
  onChange?: () => void;
  onMoved?: (domains: OffsiteDomain[]) => void;
  hueIndex: number;
}) {
  const { t } = useT();
  const { location, records, can, save, follow, busy } = edit;
  const desktop = useDesktopApp();
  const local = location.backend === "local";
  // A folder that holds one repository per section, as opposed to a named
  // repository, which is one.
  const perSection = location.object === "path" || location.object === "destination";
  const storageClass = storageClassOf(location, records);
  // A destination offers the classes its provider takes, plus the one it
  // holds, so that one can still be set back to the default.
  const offered: readonly string[] = records.destination?.storageClasses ?? STORAGE_CLASSES;
  const classes = storageClass && !offered.includes(storageClass) ? [...offered, storageClass] : offered;
  const routeHint = ROUTE_HINT[location.backend];
  const whereHint = local ? (perSection ? t("storage.folderHint") : undefined) : routeHint && t(routeHint);
  const [moving, setMoving] = useState<OffsiteDomain[] | null>(null);
  const repos = useNamedRepos();

  // Switching a repository off while entries back up to it is allowed, it is
  // how a share that went away is parked, but it stops those backups, and
  // nothing else on the page says so, so the switch asks and says it.
  const repo = location.object === "repo" ? repos.find((r) => `repo:${r.id}` === location.id) : undefined;
  const stopsBackups = repo && repo.inUse !== 0;

  return (
    <Card title={t("storage.connection")} hueIndex={hueIndex}>
      <Rows>
        <SettingRow label={t("dest.name")} hint={can("name") ? t("dest.nameHint") : undefined}>
          {can("name") ? (
            <span data-new="location-rename" className="flex max-w-full">
              <TextSetting label={t("dest.name")} value={location.name} disabled={busy} onCommit={(name) => void save({ name })} />
            </span>
          ) : (
            <span className="text-sm text-stone-textSub wrap-anywhere">{location.name}</span>
          )}
        </SettingRow>

        {can("enabled") && (
          <SettingRow label={t("storage.available")} hint={t("storage.availableHint")}>
            {stopsBackups ? (
              <ConfirmToggle
                label={t("storage.available")}
                checked={location.enabled}
                disabled={busy}
                question={t("storage.offAsk")}
                warning={repo.inUse < 0 ? t("repos.disableWarnUnknown") : t("repos.disableWarn").replace("{n}", String(repo.inUse))}
                onChange={(enabled) => void save({ enabled })}
              />
            ) : (
              <Toggle
                hideLabel
                label={t("storage.available")}
                checked={location.enabled}
                disabled={busy}
                onChange={(enabled) => void save({ enabled })}
              />
            )}
          </SettingRow>
        )}
        <Deviations
          location={location}
          setting="enabled"
          describe={(section) => t(section.enabled ? "storage.on" : "storage.off")}
          onFollow={follow}
          busy={busy}
        />

        <SettingRow label={t(local ? "storage.folder" : "dest.location")} hint={whereHint}>
          <code dir="ltr" className="min-w-0 break-all text-start font-mono text-xs text-stone-textSub">
            {shownWhere(location.where, location.backend, desktop)}
          </code>
          {onChange && (
            <Button label={t("storage.add.change")} labelKey="storage.add.change" glyph={<IconPencil />} tone="neutral" onClick={onChange} />
          )}
        </SettingRow>
        {location.object === "path" && (
          <div className="py-3 first:pt-0 last:pb-0">
            <Rows as="ul">
              {location.sections.map((section) => (
                <SettingRow
                  key={section.domain}
                  as="li"
                  label={t(DOMAIN_LABEL[section.domain])}
                  glyph={<DomainGlyph domain={section.domain} />}
                  note={
                    <code dir="ltr" className="break-all text-start font-mono">
                      {shownWhere(section.where, location.backend, desktop)}
                    </code>
                  }
                >
                  <Button
                    label={t("storage.add.change")}
                    labelKey="storage.add.change"
                    glyph={<IconPencil />}
                    tone="neutral"
                    onClick={() => setMoving([section.domain])}
                  />
                </SettingRow>
              ))}
            </Rows>
          </div>
        )}
        {location.object === "path" && location.sections.length > 0 && (
          <SettingRow label={t("own.here")} hint={t("own.hint")}>
            <span data-new="own-folder-move" className="flex">
              <Button
                label={t("own.titleMany")}
                labelKey="own.titleMany"
                glyph={<IconMove />}
                tone="neutral"
                onClick={() => setMoving(location.sections.map((section) => section.domain))}
              />
            </span>
          </SettingRow>
        )}

        {location.compression !== undefined && (
          <SettingRow label={t("settings.compression")} hint={t("storage.compressionHint")}>
            {can("compression") ? (
              <Selector
                items={COMPRESSION_MODES.map(({ id, labelKey, Glyph }) => ({ id, label: t(labelKey), icon: <Glyph /> }))}
                label={t("settings.compression")}
                size="sm"
                inline
                select="one"
                activation="manual"
                active={location.compression}
                onChange={(id) => void save({ compression: id as Compression })}
                disabled={busy}
              />
            ) : (
              <span className="text-sm text-stone-textSub">{t(compressionLabel(location.compression))}</span>
            )}
          </SettingRow>
        )}
        <Deviations
          location={location}
          setting="compression"
          describe={(section) => t(compressionLabel(section.compression))}
          onFollow={follow}
          busy={busy}
        />

        {can("storageClass") && storageClass !== undefined && classes.length > 0 && (
          <SettingRow label={t("storage.storageClass")} hint={t("storage.storageClassHint")}>
            <SelectField
              value={storageClass}
              onChange={(next) => void save({ storageClass: next })}
              label={t("storage.storageClass")}
              disabled={busy}
              options={[
                { value: "", label: t("cloud.storageClass.default") },
                ...classes.map((name) => ({ value: name, label: name })),
              ]}
              className="rounded-control bg-stone-surface2 text-stone-text text-sm px-3 py-1.5 glim-field-focus"
            />
          </SettingRow>
        )}

        {location.connections !== undefined && can("connections") && (
          <SettingRow label={t("storage.connections")} hint={t("storage.connectionsHint").replace("{max}", String(MAX_CONNECTIONS))}>
            <span data-new="location-connections" className="flex">
              <CountSetting
                label={t("storage.connections")}
                value={location.connections}
                max={MAX_CONNECTIONS}
                placeholder="5"
                disabled={busy}
                onCommit={(connections) => void save({ connections })}
              />
            </span>
          </SettingRow>
        )}

        {can("offPremises") && (
          <SettingRow label={t("storage.offPremises")} hint={t("storage.offPremisesHint")}>
            <Toggle
              hideLabel
              label={t("storage.offPremises")}
              checked={location.offPremises}
              disabled={busy}
              onChange={(offPremises) => void save({ offPremises })}
            />
          </SettingRow>
        )}
      </Rows>
      {moving && <OwnFolderWindow domains={moving} onClose={() => setMoving(null)} onMoved={onMoved} />}
    </Card>
  );
}
