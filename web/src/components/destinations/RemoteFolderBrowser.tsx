import { useState } from "react";
import { draftFolders, draftMakeFolder } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { Window } from "@glimstone/react/Window";
import { Button } from "../Button";
import { FolderPanel } from "../glim-local/FolderPanel";
import { IconApply } from "../glyphs";
import { InfoBubble } from "../InfoBubble";
import { IconFolder } from "../navGlyphs";
import { FIELD } from "./steps";

function split(path: string): string[] {
  return path.split("/").filter(Boolean);
}

/**
 * RemoteFolderBrowser is the folder field of a bucket or an rclone remote: the
 * path can be typed, or picked in a window that walks the remote's folders and
 * makes a new one. The remote is reached with the connection as it stands in
 * the form. For a saved rclone remote the server fills in what the form does
 * not show; a bucket's saved secret has to be typed again before the walk
 * works.
 */
export function RemoteFolderBrowser({
  label,
  hint,
  value,
  onChange,
  provider,
  settings,
  destination,
  needsSecret,
}: {
  label: string;
  hint: string;
  value: string;
  onChange: (next: string) => void;
  provider: string;
  settings: Record<string, string>;
  /** The saved destination whose remote the server fills the form in from. */
  destination?: string;
  /** A saved secret is not in the form, so a failed walk says to type it. */
  needsSecret: boolean;
}) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const [dir, setDir] = useState<string[]>([]);
  const [folders, setFolders] = useState<string[] | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);

  async function list(path: string[]) {
    setProblem(null);
    setFolders(null);
    const res = await draftFolders({ provider, settings, dir: path.join("/"), ...(destination ? { destination } : {}) }).catch((e: unknown) => ({
      ok: false as const,
      error: e instanceof Error ? e.message : undefined,
      folders: undefined,
    }));
    if (!res.ok) {
      const reason = res.error ?? t("folder.couldNotRead");
      setProblem(needsSecret ? `${reason} ${t("storage.conn.browseNeedsSecret")}` : reason);
      setFolders([]);
      return;
    }
    setDir(path);
    setFolders(res.folders ?? []);
  }

  function browse() {
    setOpen(true);
    void list(split(value));
  }

  async function create(name: string): Promise<boolean> {
    if (creating) return false;
    setCreating(true);
    const res = await draftMakeFolder({ provider, settings, dir: dir.join("/"), folder: name, ...(destination ? { destination } : {}) }).catch((e: unknown) => ({
      ok: false as const,
      error: e instanceof Error ? e.message : undefined,
    }));
    setCreating(false);
    if (!res.ok) {
      setProblem(res.error ?? t("folder.createFailed"));
      return false;
    }
    void list([...dir, name]);
    return true;
  }

  return (
    // bv-convention-exception: setting-row-beside-label: a folder browser keeps its name above it, like FolderBrowser.
    <div className="flex items-end gap-2 max-md:flex-wrap">
      <label className="flex min-w-0 flex-1 flex-col gap-1 max-md:basis-full">
        <span className="flex items-center gap-1.5 text-xs text-stone-textSub">
          {label}
          <InfoBubble tip={hint} />
        </span>
        <input
          value={value}
          onChange={(e) => onChange(e.target.value)}
          autoComplete="off"
          spellCheck={false}
          dir="ltr"
          className={`${FIELD} font-mono text-start`}
        />
      </label>
      <Button
        label={t("folder.browseTitle")}
        labelKey="folder.browseTitle"
        glyph={<IconFolder />}
        tone="subtle"
        onClick={browse}
        className="glim-btn-wrap shrink-0"
      />
      {open && (
        <Window
          title={label}
          className="glim-pick-window glim-pick-window--form"
          text={{ cancel: t("common.cancel"), close: t("common.close") }}
          actions={[
            {
              label: t("folder.use"),
              labelKey: "folder.use",
              glyph: <IconApply />,
              primary: true,
              disabled: folders === null,
              onClick: () => onChange(dir.join("/")),
            },
          ]}
          onClose={() => setOpen(false)}
        >
          <div className="flex flex-col gap-3">
            <FolderPanel
              crumbs={[{ label: `${provider}:/`, path: "" }, ...dir.map((name, i) => ({ label: name, path: dir.slice(0, i + 1).join("/") }))]}
              fullPath={`${provider}:/${dir.join("/")}`}
              entries={(folders ?? []).map((f) => ({ name: f, path: [...dir, f].join("/") }))}
              loading={folders === null}
              error={problem}
              canUp={dir.length > 0}
              tall
              onCrumb={(path) => void list(split(path))}
              onOpen={(f) => void list([...dir, f.name])}
              onUp={() => void list(dir.slice(0, -1))}
              onCreate={create}
              creating={creating}
            />
          </div>
        </Window>
      )}
    </div>
  );
}
