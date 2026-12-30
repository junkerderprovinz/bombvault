import { useState, type ReactNode } from "react";
import type { FileSetPresetResponse } from "../../lib/api";
import { folderSetError } from "../../lib/folderSetError";
import { folderExample } from "../../lib/hostPath";
import { useT } from "../../lib/i18n";
import { isolateLtr } from "../../lib/ltrFragments";
import { placementErrorText } from "../../lib/placementCodes";
import { sizeLimitBytes, sizeLimitParts } from "../../lib/sizeLimit";
import { browseRelToHost } from "../../lib/selectionTree";
import { setNameFor } from "../../lib/setName";
import { useToast } from "../../lib/toast";
import { useAndroid, useDesktopApp, useHostOs } from "../../lib/usePlatform";
import { ToggleRow } from "../../pages/settings/shared";
import { Badge } from "../Badge";
import { Button } from "../Button";
import { ExcludesEverythingNote } from "../ExcludesEverythingNote";
import { knownEntries, PresetRows, presetPicks } from "../ExcludePresetPanel";
import { createPlacedFileSet } from "../files/createPlacedFileSet";
import { SizeLimitRow } from "../files/SizeLimitRow";
import { FolderBrowser } from "../FolderBrowser";
import { InfoBubble } from "../InfoBubble";
import { IconCheck, IconFolder, IconFolderAdd } from "../navGlyphs";
import { PlacementDraft, type PlacementDraftValue } from "../placement/PlacementDraft";

/** A folder the server offers for a new set. `path` is relative to the host
 *  mount root, as a set stores it. */
export interface FoundFolder {
  name: string;
  path: string;
  /** Why the folder is offered, where its name does not say it. */
  hint?: string;
  excludes?: string[];
  /** Set for a program such as Firefox: its profiles outside the folder. */
  elsewhere?: string[];
}

/** What FolderAddForm hands to the window it stands in. */
export interface FolderAddParts {
  body: ReactNode;
  cancel: ReactNode;
  forward: ReactNode;
}

/** The typed exclude lines with the picked junk lines behind them, each once. */
export function withJunk(typed: string, junk: string[]): string[] {
  const lines = typed
    .split("\n")
    .map((line) => line.trim())
    .filter((line) => line !== "");
  return [...lines, ...junk.filter((line) => !lines.includes(line))];
}

const FIELD = "rounded-control bg-stone-surface2 px-3 py-1.5 text-sm text-stone-text glim-field-focus";

/**
 * FolderAddForm creates a folder set: what the server found to choose from,
 * and the name, folder, schedule, storage location, exclude patterns and
 * size limit of the new set. The window around it is the caller's.
 */
export function FolderAddForm({
  found,
  foundUnder,
  taken,
  preset,
  hostMountRoot,
  hostRoot,
  onClose,
  onAdded,
  children,
}: {
  found: FoundFolder[];
  /** The folder the found ones were read from, relative like their paths. */
  foundUnder: string;
  /** The folders a set backs up already. */
  taken: ReadonlySet<string>;
  /** The system configuration, where the platform has one to suggest. */
  preset: FileSetPresetResponse | null;
  hostMountRoot: string;
  /** What the host calls the folder mounted at hostMountRoot. */
  hostRoot: string;
  onClose: () => void;
  onAdded: () => void;
  children: (parts: FolderAddParts) => ReactNode;
}) {
  const { t, lang } = useT();
  const { push } = useToast();
  const desktopApp = useDesktopApp();
  const phone = useAndroid();
  const hostOs = useHostOs(desktopApp);
  const [name, setName] = useState("");
  const [path, setPath] = useState("");
  const [excludes, setExcludes] = useState("");
  // The lines the last choice put there, which go when another is made.
  const [filled, setFilled] = useState("");
  const [sizeLimit, setSizeLimit] = useState(() => sizeLimitParts(0));
  const [enabled, setEnabled] = useState(true);
  const [placement, setPlacement] = useState<PlacementDraftValue>({});
  const [saving, setSaving] = useState(false);
  const [shake, setShake] = useState(0);
  // Only the switches the user flipped are held, so the group arrives ticked
  // however late the preset comes in.
  const [junkFlipped, setJunkFlipped] = useState<Record<string, boolean>>({});
  const junk = preset?.junk;
  const junkEntries = junk ? knownEntries(junk, desktopApp) : [];
  const junkPicked = { ...(junk ? presetPicks(junk) : {}), ...junkFlipped };

  const offered: FoundFolder[] = [
    ...(preset?.programs ?? []).map((p) => ({ ...p, hint: t("backups.add.programHint").replaceAll("{name}", p.name) })),
    ...found,
    ...(preset?.offered ? [{ name: t("backups.add.systemConfig"), path: preset.path, excludes: preset.excludes, hint: t("files.addPresetHint") }] : []),
  ];

  function choose(folder: FoundFolder) {
    const fromPreset = preset?.offered && folder.path === preset.path;
    setName(fromPreset ? preset.name : setNameFor(folder.name));
    setPath(folder.path);
    const lines = (folder.excludes ?? []).join("\n");
    if (lines !== "" || excludes === filled) setExcludes(lines);
    setFilled(lines);
  }

  async function create() {
    setSaving(true);
    const maxFileSize = sizeLimitBytes(sizeLimit);
    try {
      const res = await createPlacedFileSet(
        {
          name: name.trim(),
          path: path.trim(),
          excludes: withJunk(excludes, junkEntries.filter((e) => junkPicked[e.line]).map((e) => e.line)),
          ...(maxFileSize > 0 ? { maxFileSize } : {}),
          enabled,
        },
        placement,
        (repo) => setPlacement((prev) => ({ ...prev, home: { repo } })),
        (refused) => placementErrorText(t, lang, refused, "settings.error")
      );
      if (res.ok) {
        push(t("backups.add.created").replace("{name}", name.trim()), "success");
        onAdded();
        onClose();
      } else {
        push(folderSetError(t, res, desktopApp, name.trim()), "fail");
        setShake((n) => n + 1);
      }
    } catch (err) {
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
      setShake((n) => n + 1);
    } finally {
      setSaving(false);
    }
  }

  const body = (
    <>
      {offered.length > 0 && (
        <section className="flex flex-col gap-2">
          <div className="flex items-center gap-1.5 text-sm font-semibold text-stone-text">
            <h3>{t(desktopApp ? "backups.add.foundDesktop" : "backups.add.found")}</h3>
            {found.length > 0 && <InfoBubble tip={t("backups.add.foundHint").replace("{path}", browseRelToHost(foundUnder, hostRoot))} />}
          </div>
          <ul data-testid="found-folders" className="max-h-44 overflow-y-auto">
            {offered.map((folder) => {
              const has = taken.has(folder.path);
              const on = path === folder.path;
              return (
                <li key={folder.path} className={`flex flex-wrap items-center gap-2 ${desktopApp ? "" : "border-t border-stone-border first:border-t-0"}`}>
                  <button
                    type="button"
                    disabled={has}
                    aria-pressed={on}
                    onClick={() => choose(folder)}
                    className={`flex min-h-11 min-w-0 flex-1 items-center gap-3 rounded-control px-1.5 py-1.5 text-start hover:bg-hover disabled:text-off disabled:hover:bg-transparent ${
                      on ? "bg-accentSoft" : ""
                    }`}
                  >
                    <span className="flex flex-none text-accentGlyph [&_svg]:h-[18px] [&_svg]:w-[18px]">
                      <IconFolder />
                    </span>
                    <span className="flex min-w-0 flex-1 flex-col">
                      <span className="text-sm font-semibold text-stone-text wrap-anywhere">{folder.name}</span>
                      <span dir="ltr" className="text-start text-xs text-stone-textMuted wrap-anywhere">
                        {browseRelToHost(folder.path, hostRoot)}
                      </span>
                    </span>
                    {has ? (
                      <Badge tone="neutral">{t("backups.add.taken")}</Badge>
                    ) : (
                      on && (
                        <span className="flex flex-none text-accentGlyph">
                          <IconCheck />
                        </span>
                      )
                    )}
                  </button>
                  {folder.hint &&
                    (folder.elsewhere ? (
                      <span data-new="browser-mail">
                        <InfoBubble tip={folder.hint} />
                      </span>
                    ) : (
                      <InfoBubble tip={folder.hint} />
                    ))}
                  {folder.elsewhere && folder.elsewhere.length > 0 && (
                    <p className="basis-full px-1.5 pb-1.5 text-xs text-statusWarn wrap-anywhere">
                      {t("backups.add.programElsewhere").replace("{folders}", folder.elsewhere.map(isolateLtr).join(", "))}
                    </p>
                  )}
                </li>
              );
            })}
          </ul>
        </section>
      )}

      <div
        className={
          desktopApp
            ? "flex flex-col gap-5"
            : "flex flex-col [&>*]:py-3 [&>*:first-child]:pt-0 [&>*:last-child]:pb-0"
        }
      >
        <label className="flex flex-wrap items-center justify-between gap-3">
          <span className="flex items-center gap-1.5 text-sm text-stone-text">
            {t("files.name")}
            <InfoBubble tip={t("backups.add.nameHint")} />
          </span>
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t("backups.add.namePlaceholder")}
            spellCheck={false}
            autoComplete="off"
            className={`w-56 max-w-full ${FIELD}`}
          />
        </label>

        <FolderBrowser
          inDialog
          label={t("files.path")}
          value={path}
          hostMountRoot={hostMountRoot}
          onChange={setPath}
          placeholder={desktopApp ? folderExample(hostOs) : undefined}
          hint={t(desktopApp ? "files.pathHintDesktop" : phone ? "files.pathHintPhone" : "files.pathHint")}
        />

        <ToggleRow
          checked={enabled}
          onChange={setEnabled}
          label={t("entry.settings.inSchedule")}
          hint={
            desktopApp
              ? t("schedule.pausedHintDesktop").replace("{backupNow}", t("containers.backupNow"))
              : t("schedule.pausedHint")
                  .replace("{everything}", t("settings.everythingName"))
                  .replace("{backupNow}", t("containers.backupNow"))
          }
        />

        <PlacementDraft value={placement} onChange={setPlacement} />

        <label className="flex flex-col gap-1.5">
          <span className="flex items-center gap-1.5 text-sm text-stone-text">
            {t("files.excludes")}
            <InfoBubble tip={t("files.excludesHint")} />
          </span>
          <textarea
            value={excludes}
            onChange={(e) => setExcludes(e.target.value)}
            spellCheck={false}
            rows={3}
            placeholder={"*.tmp\ncache/"}
            dir="ltr"
            className={`font-mono text-start ${FIELD}`}
          />
        </label>
        <ExcludesEverythingNote text={excludes} />

        {junkEntries.length > 0 && (
          <section data-new="files-junk" className="flex flex-col gap-2">
            <div className="flex items-center gap-1.5 text-sm text-stone-text">
              <h3>{t("excludes.junk.title")}</h3>
              <InfoBubble tip={t(desktopApp ? "desk.junkHint" : phone ? "excludes.junk.hintPhone" : "excludes.junk.hint")} />
            </div>
            <PresetRows
              entries={junkEntries}
              picked={junkPicked}
              onPick={(line, on) => setJunkFlipped((flipped) => ({ ...flipped, [line]: on }))}
              disabled={saving}
              plain={desktopApp}
              t={t}
            />
          </section>
        )}

        <SizeLimitRow value={sizeLimit} onChange={setSizeLimit} />
      </div>
    </>
  );

  const cancel = <Button label={t("common.cancel")} labelKey="common.cancel" tone="subtle" onClick={onClose} disabled={saving} />;
  const forward = (
    <Button
      key={shake}
      label={t("dest.folder.create")}
      labelKey={null}
      glyph={<IconFolderAdd />}
      tone="accent"
      onClick={() => void create()}
      disabled={saving || name.trim() === "" || path.trim() === ""}
      busy={saving}
      className={shake ? "glim-shake" : ""}
    />
  );

  return children({ body, cancel, forward });
}
