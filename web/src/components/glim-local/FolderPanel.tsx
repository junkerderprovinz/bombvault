import { useEffect, useState } from "react";
import { useT } from "../../lib/i18n";
import { Button } from "../Button";
import { IconBack, IconSearch } from "../glyphs";
import { IconAdd, IconClose, IconFolder } from "../navGlyphs";

// Stands in for the GlimStone folder picker's body: the chosen band with its
// path segments, the search and the calm list that ends in "New folder".

export interface FolderCrumb {
  label: string;
  path: string;
}

export interface FolderEntry {
  name: string;
  path: string;
}

const rowClass =
  "flex w-full items-center gap-3 text-start transition hover:bg-[color-mix(in_oklab,var(--accent)_12%,transparent)]";
const rowStyle = { padding: "10px 12px", borderRadius: "var(--radius-control)" };
const nested = { borderRadius: "var(--radius-nested)" };

export function FolderPanel({
  crumbs,
  fullPath,
  entries,
  loading,
  error,
  canUp,
  tall = false,
  showList = true,
  onCrumb,
  onOpen,
  onUp,
  onCreate,
  creating = false,
}: {
  /** The folders that lead to the open one, the open folder last. */
  crumbs: FolderCrumb[];
  /** The whole path, as the band's tooltip. */
  fullPath: string;
  entries: FolderEntry[];
  loading: boolean;
  error?: string | null;
  canUp: boolean;
  /** A shorter list, for a panel that stands inside another window. */
  tall?: boolean;
  /** False when listing failed and only the typed path is left. */
  showList?: boolean;
  onCrumb: (path: string) => void;
  onOpen: (entry: FolderEntry) => void;
  onUp: () => void;
  /** Makes a folder in the open one and resolves true once it exists. Without it the list only browses. */
  onCreate?: (name: string) => Promise<boolean>;
  creating?: boolean;
}) {
  const { t } = useT();
  const [query, setQuery] = useState("");
  // null while the new-folder name box is closed.
  const [naming, setNaming] = useState<string | null>(null);
  const here = crumbs[crumbs.length - 1]?.path;

  // A filter typed for one folder rarely fits the next.
  useEffect(() => setQuery(""), [here]);

  const needle = query.trim().toLowerCase();
  const listed = needle ? entries.filter((e) => e.name.toLowerCase().includes(needle)) : entries;

  async function create() {
    const name = (naming ?? "").trim();
    if (!name || creating || !onCreate) return;
    if (await onCreate(name)) setNaming(null);
  }

  return (
    <>
      <div
        className="flex items-center gap-3"
        style={{ ...nested, padding: "10px 14px", background: "color-mix(in oklab, var(--accent) 12%, var(--stone-surface2))" }}
      >
        <span className="shrink-0" style={{ color: "var(--accent)" }}>
          <IconFolder />
        </span>
        <span className="shrink-0 text-subline text-stone-textSub">{t("design374Pickers.chosen")}</span>
        <span dir="ltr" className="flex min-w-0 flex-wrap items-baseline font-mono text-sm" title={fullPath}>
          {crumbs.map((c, i) => {
            const last = i === crumbs.length - 1;
            const glue = i > 1 || (i === 1 && !/[\\/]$/.test(crumbs[0]!.label)) ? "/" : "";
            return (
              <span key={c.path} className="whitespace-pre">
                <span className="text-stone-textSub">{glue}</span>
                {last ? (
                  <span className="font-semibold text-stone-text">{c.label}</span>
                ) : (
                  <button
                    type="button"
                    disabled={loading}
                    onClick={() => onCrumb(c.path)}
                    className="underline decoration-dotted underline-offset-4 transition hover:decoration-solid"
                    style={{ color: "var(--accent-ink)" }}
                  >
                    {c.label}
                  </button>
                )}
              </span>
            );
          })}
        </span>
      </div>

      {error && <p className="text-xs text-statusFail wrap-break-word">{error}</p>}

      {showList && (
        <>
          <label className="flex items-center gap-2.5 text-stone-textSub" style={{ ...nested, padding: "9px 12px", background: "var(--field-rest)" }}>
            <IconSearch />
            <input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t("design374Pickers.search")}
              aria-label={t("design374Pickers.search")}
              spellCheck={false}
              autoComplete="off"
              dir="ltr"
              className="min-w-0 flex-1 bg-transparent text-sm text-stone-text outline-none placeholder:text-stone-textSub"
            />
          </label>

          {/* A fixed height, so the window keeps one size from folder to
              folder, and the window around a panel in place keeps its scroll
              while a folder loads. */}
          <ul
            className={`flex flex-col overflow-y-auto ${tall ? "h-[clamp(10rem,40dvh,22rem)]" : "h-[clamp(8rem,30dvh,20rem)]"}`}
            style={{ ...nested, padding: 6, background: "var(--stone-surface2)" }}
          >
            {loading ? (
              <li className="flex items-center gap-2 text-xs text-stone-textMuted" style={rowStyle}>
                <span className="h-3 w-3 rounded-full border-2 border-accentText border-t-transparent animate-spin" />
                {t("folder.loading")}
              </li>
            ) : (
              <>
                {canUp && (
                  <li>
                    <button type="button" onClick={onUp} className={`${rowClass} text-sm text-stone-textSub hover:text-stone-text`} style={rowStyle}>
                      <IconBack />
                      {/* The file-manager convention, not a phrase to translate. */}
                      ..
                    </button>
                  </li>
                )}
                {listed.length === 0 && !error && (
                  <li className="text-xs text-stone-textMuted" style={rowStyle}>
                    {needle && entries.length > 0 ? t("design374Pickers.noMatch") : t("folder.none")}
                  </li>
                )}
                {listed.map((e) => (
                  <li key={e.path}>
                    <button type="button" onClick={() => onOpen(e)} className={`${rowClass} text-sm text-stone-text`} style={rowStyle}>
                      <span className="shrink-0" style={{ color: "var(--accent)" }}>
                        <IconFolder />
                      </span>
                      <span className="min-w-0 flex-1 truncate font-medium">{e.name}</span>
                      <span aria-hidden className="text-stone-textSub">
                        ›
                      </span>
                    </button>
                  </li>
                ))}
                {onCreate && naming === null && (
                  <li>
                    <button type="button" onClick={() => setNaming("")} className={`${rowClass} text-sm text-stone-textSub hover:text-stone-text`} style={rowStyle}>
                      <IconAdd />
                      {t("folder.newFolder")}
                    </button>
                  </li>
                )}
                {onCreate && naming !== null && (
                  <li className="flex flex-wrap items-center gap-2" style={{ padding: "6px" }}>
                    <input
                      type="text"
                      autoFocus
                      value={naming}
                      onChange={(e) => setNaming(e.target.value)}
                      onKeyDown={(e) => {
                        if (e.key === "Enter") {
                          e.preventDefault();
                          void create();
                        } else if (e.key === "Escape") {
                          e.stopPropagation();
                          setNaming(null);
                        }
                      }}
                      spellCheck={false}
                      placeholder={t("folder.newFolderPlaceholder")}
                      aria-label={t("folder.newFolderPlaceholder")}
                      dir="ltr"
                      className="min-w-0 flex-1 rounded-control bg-stone-surface2 text-stone-text text-sm font-mono px-3 py-1.5 glim-field-focus text-start"
                    />
                    <Button
                      label={t("folder.newFolder")}
                      labelKey="folder.newFolder"
                      glyph={<IconAdd />}
                      tone="accent"
                      onClick={() => void create()}
                      disabled={creating || naming.trim() === ""}
                      busy={creating}
                      title={creating ? t("folder.creating") : undefined}
                      className="shrink-0"
                    />
                    <Button label={t("common.cancel")} labelKey="common.cancel" glyph={<IconClose />} tone="neutral" onClick={() => setNaming(null)} className="shrink-0" />
                  </li>
                )}
              </>
            )}
          </ul>
        </>
      )}
    </>
  );
}
