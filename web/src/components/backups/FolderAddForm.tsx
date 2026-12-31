import { useState, type ReactNode } from "react";
import type { FileSetPresetResponse, ProgramFolder } from "../../lib/api";
import { folderSetError } from "../../lib/folderSetError";
import { folderExample, programFolders } from "../../lib/hostPath";
import { useT, type TranslationKey } from "../../lib/i18n";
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
import { Note } from "../entry/Note";
import { ExcludesEverythingNote } from "../ExcludesEverythingNote";
import { entryNames, knownEntries } from "../ExcludePresetPanel";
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
}

/** What FolderAddForm hands to the window it stands in. */
export interface FolderAddParts {
  body: ReactNode;
  cancel: ReactNode;
  forward: ReactNode;
}

/** The patterns in the field, one per line. */
function linesOf(text: string): string[] {
  return text
    .split("\n")
    .map((line) => line.trim())
    .filter((line) => line !== "");
}

/** The lines with the junk lines they lack behind them. */
export function withJunk(lines: string[], junk: string[]): string[] {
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
  program,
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
  /** The program the form is filled in for, in place of what was found. */
  program?: ProgramFolder;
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
  const [name, setName] = useState(program ? setNameFor(program.name) : "");
  const [path, setPath] = useState(program?.path ?? "");
  // The patterns that come with the program or the found folder. They stand in
  // the field, with the junk behind them, until somebody types in it.
  const [suggested, setSuggested] = useState<string[]>(program?.excludes ?? []);
  const [typed, setTyped] = useState<string | null>(null);
  const [sizeLimit, setSizeLimit] = useState(() => sizeLimitParts(0));
  const [enabled, setEnabled] = useState(true);
  const [placement, setPlacement] = useState<PlacementDraftValue>({});
  const [saving, setSaving] = useState(false);
  const [shake, setShake] = useState(0);
  const [wantsJunkOut, setWantsJunkOut] = useState(true);
  const junkEntries = preset?.junk ? knownEntries(preset.junk, desktopApp) : [];
  const junk = junkEntries.map((e) => e.line);
  const excludes = typed ?? withJunk(suggested, wantsJunkOut ? junk : []).join("\n");
  const lines = linesOf(excludes);

  function leaveJunkOut(on: boolean) {
    setWantsJunkOut(on);
    if (typed !== null) setTyped((on ? withJunk(lines, junk) : lines.filter((line) => !junk.includes(line))).join("\n"));
  }

  const offered: FoundFolder[] = program
    ? []
    : [
        ...found,
        ...(preset?.offered ? [{ name: t("backups.add.systemConfig"), path: preset.path, excludes: preset.excludes, hint: t("files.addPresetHint") }] : []),
      ];

  function choose(folder: FoundFolder) {
    const fromPreset = preset?.offered && folder.path === preset.path;
    setName(fromPreset ? preset.name : setNameFor(folder.name));
    setPath(folder.path);
    const own = folder.excludes ?? [];
    if (own.length > 0 || typed === null) {
      setSuggested(own);
      setTyped(null);
    }
  }

  async function create() {
    setSaving(true);
    const maxFileSize = sizeLimitBytes(sizeLimit);
    try {
      const res = await createPlacedFileSet(
        {
          name: name.trim(),
          path: path.trim(),
          excludes: lines,
          ...(maxFileSize > 0 ? { maxFileSize } : {}),
          enabled,
          ...(program && !program.tried ? { program: program.id } : {}),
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

  const named = (key: TranslationKey) =>
    t(key)
      .replaceAll("{name}", program?.name ?? "")
      .replace("{browse}", t("folder.browseTitle"))
      .replace("{folder}", t("backups.add.folder"));

  const [firstFolder, secondFolder] = programFolders(hostOs).map(isolateLtr);

  const body = (
    <>
      {program && (
        <div className="flex flex-col gap-2">
          {program.tried ? (
            <Note hint={program.closeFirst ? named("backups.add.programHint") : `${named("backups.add.programHint")} ${named("backups.add.programOpen")}`}>
              {named("backups.add.programSet")}
            </Note>
          ) : program.path ? (
            <Note hint={named("backups.add.programUntriedHint")}>{named("backups.add.programUntried")}</Note>
          ) : (
            <Note hint={named("backups.add.programNoFolderHint").replace("{first}", firstFolder).replace("{second}", secondFolder)}>{named("backups.add.programNoFolder")}</Note>
          )}
          {program.closeFirst && <Note tone="warn">{named("backups.add.programCloseFirst")}</Note>}
          {program.bound && <Note tone="warn">{named(program.group === "mail" ? "backups.add.programBoundMail" : "backups.add.programBound")}</Note>}
          {program.elsewhere.length > 0 && (
            <Note tone="warn">{named(program.tried ? "backups.add.programElsewhere" : "backups.add.programAlso").replace("{folders}", program.elsewhere.map(isolateLtr).join(", "))}</Note>
          )}
        </div>
      )}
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
                  {folder.hint && <InfoBubble tip={folder.hint} />}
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
            onChange={(e) => setTyped(e.target.value)}
            spellCheck={false}
            rows={Math.min(Math.max(lines.length, 3), 10)}
            placeholder={"*.tmp\ncache/"}
            dir="ltr"
            className={`font-mono text-start ${FIELD}`}
          />
        </label>
        <ExcludesEverythingNote text={excludes} />

        {junkEntries.length > 0 && (
          <div data-new="files-junk">
            <ToggleRow
              checked={junk.every((line) => lines.includes(line))}
              onChange={leaveJunkOut}
              disabled={saving}
              label={t("excludes.junk.load")}
              hint={t(desktopApp ? "desk.junkHint" : phone ? "excludes.junk.hintPhone" : "excludes.junk.hint").replace("{names}", () => entryNames(junkEntries, t, lang))}
            />
          </div>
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
