import { useEffect, useState, type ReactNode } from "react";
import { useNavigate } from "react-router-dom";
import { ActionColumn, type ActionColumnProps, type ColumnEntry } from "@glimstone/react/ActionColumn";
import { PickerWindow } from "@glimstone/react/PickerWindow";
import {
  browse,
  getFileSetPreset,
  listFileSets,
  type FileSetPresetResponse,
  type FileSetView,
  type ProgramFolder,
} from "../../lib/api";
import type { EntryKind } from "../../lib/backupEntry";
import { DISK_ADD_PATH, DISK_IMAGES, diskFree, type AddedKind } from "../../lib/backupList";
import { useT } from "../../lib/i18n";
import { useBackCloses } from "../../lib/useBackCloses";
import { useAndroid, useDesktopApp } from "../../lib/usePlatform";
import { InstanceWindow } from "../../pages/instances/InstanceWindow";
import { Badge } from "../Badge";
import { Button } from "../Button";
import { IconBack } from "../glyphs";
import { ZFSAddForm } from "../zfs/ZFSAddDialog";
import { FolderAddForm, type FoundFolder } from "./FolderAddForm";
import { IconLocal, IconTabApps } from "../navGlyphs";
import { useIconTiles } from "./iconTiles";
import { KindGlyph, ProgramIcon } from "./kinds";
import { programMark } from "./programMarks";

// Unraid keeps its user shares in this folder of the host mount. Elsewhere it
// does not exist and nothing is offered.
const SHARES = "user";

// With more programs than fit three rows of tiles a search stands over them.
const SEARCH_FROM = 13;

/**
 * AddWindow adds what BombVault cannot find by itself: a folder, a ZFS dataset
 * or, in the desktop app, a program. Opened from the tile of a folder or a
 * dataset it starts in that form, otherwise with the choice over the button.
 */
export function AddWindow({
  start,
  enabled,
  hostMountRoot,
  hostRoot,
  anchor,
  onClose,
  onAdded,
}: {
  start: AddedKind | "choose";
  enabled: Partial<Record<EntryKind, boolean>>;
  hostMountRoot: string;
  /** What the host calls the folder mounted at hostMountRoot. */
  hostRoot: string;
  /** The button that opened it, over which the choice stands. */
  anchor: HTMLElement | null;
  onClose: () => void;
  onAdded: () => void;
}) {
  const { t } = useT();
  const navigate = useNavigate();
  const desktopApp = useDesktopApp();
  const phone = useAndroid();
  const [kind, setKind] = useState<AddedKind | "program" | null>(start === "choose" ? null : start);
  const [program, setProgram] = useState<ProgramFolder | null>(null);
  const [shares, setShares] = useState<FoundFolder[]>([]);
  const [sets, setSets] = useState<FileSetView[]>([]);
  const [preset, setPreset] = useState<FileSetPresetResponse | null>(null);

  // None of these holds the window up: a failed read leaves its list out.
  useEffect(() => {
    if (!phone && !desktopApp) {
      browse(SHARES)
        .then((res) => setShares(res.ok ? (res.dirs ?? []) : []))
        .catch(() => undefined);
    }
    listFileSets()
      .then((res) => setSets(res.fileSets ?? []))
      .catch(() => undefined);
    getFileSetPreset()
      .then((res) => setPreset(res.ok ? res : null))
      .catch(() => undefined);
  }, [phone, desktopApp]);

  const programs = preset?.programs ?? [];
  const iconTiles = useIconTiles(kind === "program" ? programs.filter((p) => p.icon && !programMark(p.id, "")).map((p) => p.id) : []);
  const taken = new Set(sets.map((set) => set.path));
  // One without a folder is known by the set that was made for it.
  const has = (p: ProgramFolder) => (p.path ? taken.has(p.path) : sets.some((set) => set.program === p.id));
  // Two installs of a browser share their id.
  const tileId = (p: ProgramFolder) => `${p.id} ${p.path}`;

  const found: FoundFolder[] =
    shares.length > 0 ? [...shares, { name: t("backups.add.allShares"), path: SHARES }] : [];

  const sectionOff = (name: string) =>
    t("backups.add.sectionOff")
      .replace("{kind}", name)
      .replace("{where}", `${t("nav.settings")} › ${t("settings.tab.general")}`);

  const choices: ColumnEntry[] = [];
  if (desktopApp) {
    if (DISK_IMAGES) choices.push({ id: "disk", label: t("backups.add.disk"), glyph: <IconLocal />, onSelect: () => navigate(DISK_ADD_PATH, { replace: true }) });
    choices.push({
      id: "program",
      label: t("backups.add.program"),
      // The entry itself carries another change, so this dot stands on the icon.
      glyph: (
        <span data-new="nearly-all-programs" className="flex">
          <IconTabApps />
        </span>
      ),
      reason: programs.length > 0 ? undefined : t(preset ? "backups.add.programNone" : "folder.loading"),
      attrs: { "data-new": "browser-mail" },
      onSelect: () => setKind("program"),
    });
  } else {
    choices.push({
      id: "zfs",
      label: t("backups.add.dataset"),
      glyph: <KindGlyph kind="zfs" />,
      reason: enabled.zfs ? undefined : sectionOff(t("nav.zfs")),
      onSelect: () => setKind("zfs"),
    });
  }
  const files = desktopApp || !!enabled.files;
  choices.push({
    id: "files",
    label: t("backups.add.folder"),
    glyph: <KindGlyph kind="files" />,
    reason: files ? undefined : sectionOff(t("nav.files")),
    attrs: files ? { "data-new-way": "add-folder" } : undefined,
    onSelect: () => setKind("files"),
  });

  const chosen = (label: string) => (
    <div className="flex justify-end">
      <Badge tone="neutral">{label}</Badge>
    </div>
  );
  const back = <Button label={t("backups.add.other")} labelKey={null} glyph={<IconBack />} tone="subtle" onClick={() => setKind(null)} />;
  const toPrograms = <Button label={t("common.back")} labelKey="common.back" glyph={<IconBack />} tone="subtle" onClick={() => setProgram(null)} />;
  const frame = (title: string, hint: string, body: ReactNode, footer: ReactNode, closable = true) => (
    <InstanceWindow title={title} hint={hint} footer={footer} onClose={closable ? onClose : () => false}>
      {body}
    </InstanceWindow>
  );

  if (kind === "program" && !program)
    return (
      <PickerWindow
        title={t("backups.add.programTitle")}
        hint={t("backups.add.programTitleHint")}
        items={programs.map((p, i) => ({
          id: tileId(p),
          label: p.name,
          mark: programMark(p.id, `pick${i}`) ?? iconTiles.get(p.id) ?? (p.icon ? <ProgramIcon id={p.id} /> : <IconTabApps />),
          status: has(p) ? t("backups.add.taken") : undefined,
        }))}
        search={programs.length >= SEARCH_FROM}
        text={{
          search: t("backups.add.programSearch"),
          none: t("backups.add.programNoMatch"),
          clear: t("settings.search.clear"),
          close: t("common.cancel"),
          cancel: t("common.cancel"),
          back: t("common.back"),
        }}
        start={back}
        onPick={(id) => setProgram(programs.find((p) => tileId(p) === id) ?? null)}
        onClose={onClose}
      />
    );

  // A phone backs up folders only.
  if (kind === "files" || program || phone) {
    return (
      <FolderAddForm
        found={found}
        foundUnder={SHARES}
        taken={taken}
        preset={preset}
        program={program ?? undefined}
        hostMountRoot={hostMountRoot}
        hostRoot={hostRoot}
        onClose={onClose}
        onAdded={onAdded}
      >
        {({ body, cancel: formCancel, forward }) =>
          frame(
            t("backups.add.title"),
            t(desktopApp ? diskFree("backups.add.hintDesktop") : phone ? "backups.add.hintPhone" : "backups.add.hint"),
            <>
              {/* The desktop app adds nothing but folders here, so naming the
                  choice would only repeat the title. */}
              {!desktopApp && !phone && chosen(t("storage.folder"))}
              {body}
            </>,
            <>
              {formCancel}
              {!phone && (program ? toPrograms : back)}
              {forward}
            </>
          )
        }
      </FolderAddForm>
    );
  }

  if (kind === "zfs") {
    return (
      <ZFSAddForm onClose={onClose} onAdded={onAdded}>
        {({ body, cancel: formCancel, forward, closable }) =>
          frame(
            t("zfs.add.title"),
            t("zfs.add.hint"),
            <>
              {closable && chosen(t("backups.add.zfsDataset"))}
              {body}
            </>,
            <>
              {formCancel}
              {closable && back}
              {forward}
            </>,
            closable
          )
        }
      </ZFSAddForm>
    );
  }

  return <Choices label={t("backups.add.title")} entries={choices} anchor={anchor} text={{ cancel: t("common.cancel") }} onClose={onClose} />;
}

function Choices(props: ActionColumnProps) {
  useBackCloses(true, props.onClose);
  return <ActionColumn {...props} />;
}
