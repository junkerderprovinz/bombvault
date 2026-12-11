import { useMemo, useState } from "react";
import type { FileEntry } from "../lib/api";
import type { useT } from "../lib/i18n";
import { SelectDot, SelectMark } from "./backups/SelectMark";
import { fileKindGlyph } from "./fileKindGlyph";

type T = ReturnType<typeof useT>["t"];

// A snapshot can hold thousands of files and rendering them all stalls the
// page, so the list stops at this many and the user narrows it with the filter.
export const FILE_DISPLAY_CAP = 500;

export interface TreeNode {
  name: string;
  path: string; // full absolute path (matches FileEntry.path)
  type: "dir" | "file";
  children: Map<string, TreeNode>;
}

// buildTree turns restic's flat file list into a folder tree keyed by path segment.
export function buildTree(files: FileEntry[]): TreeNode {
  const root: TreeNode = { name: "", path: "", type: "dir", children: new Map() };
  for (const f of files) {
    const segs = f.path.split("/").filter(Boolean);
    let node = root;
    let acc = "";
    segs.forEach((seg, i) => {
      acc += "/" + seg;
      let child = node.children.get(seg);
      if (!child) {
        const isLast = i === segs.length - 1;
        const type: "dir" | "file" = isLast && f.type === "file" ? "file" : "dir";
        child = { name: seg, path: acc, type, children: new Map() };
        node.children.set(seg, child);
      }
      node = child;
    });
  }
  return root;
}

// pickableIn reports whether p is root or lies below it, the only paths the
// server restores from a snapshot that records root. An empty root allows any.
export function pickableIn(root: string, p: string): boolean {
  return root === "" || p === root || p.startsWith(root + "/");
}

// sortNodes puts directories first, then sorts by name.
export function sortNodes(a: TreeNode, b: TreeNode): number {
  if (a.type !== b.type) return a.type === "dir" ? -1 : 1;
  return a.name.localeCompare(b.name, undefined, { sensitivity: "base" });
}

// FileRow is one entry of the flat list shown while filtering.
function FileRow({
  file,
  selected,
  onToggle,
}: {
  file: FileEntry;
  selected: boolean;
  onToggle: () => void;
}) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={selected}
      aria-label={file.path}
      onClick={onToggle}
      className="flex w-full items-center gap-2 py-1 text-xs border-b border-stone-border last:border-0 cursor-pointer glim-field-focus"
    >
      <SelectDot checked={selected} />
      <span className="flex shrink-0 text-stone-textMuted [&>svg]:size-3.5" aria-hidden="true">{fileKindGlyph(file.path, file.type === "dir")}</span>
      <span dir="ltr" className="font-mono text-stone-textSub flex-1 min-w-0 truncate text-start" title={file.path}>
        {file.path}
      </span>
    </button>
  );
}

// TreeRow renders one node of the folder tree. Ticking a folder selects its
// whole subtree. The folders above root cannot be ticked and start open, so
// the tree shows root at once.
function TreeRow({
  node,
  depth,
  root,
  selected,
  onToggle,
  lazy,
}: {
  node: TreeNode;
  depth: number;
  root: string;
  selected: Set<string>;
  onToggle: (p: string) => void;
  lazy?: LazyFolders;
}) {
  const above = !pickableIn(root, node.path);
  const [expanded, setExpanded] = useState(!lazy && (depth === 0 || (above && root.startsWith(node.path + "/"))));
  const isDir = node.type === "dir";
  const kids = isDir ? Array.from(node.children.values()).sort(sortNodes) : [];

  return (
    <div>
      <div
        className="flex items-center gap-1 py-0.5 text-xs rounded-control hover:bg-hover"
        // The logical property indents from the reading edge, so the hierarchy
        // stays visible in RTL.
        style={{ paddingInlineStart: depth * 14 }}
      >
        {isDir ? (
          <button
            onClick={() => {
              if (!expanded) lazy?.onOpen(node.path);
              setExpanded(!expanded);
            }}
            className="w-4 shrink-0 text-stone-textMuted hover:text-stone-text"
            aria-label={expanded ? "collapse" : "expand"}
          >
            <svg width="10" height="10" viewBox="0 0 12 12" fill="none" className={`transition-transform ${expanded ? "rotate-90" : "rtl:rotate-180"}`}>
              <path fill="currentColor" d="M4 1.3 8.5 6 4 10.7Z" />
            </svg>
          </button>
        ) : (
          <span className="w-4 shrink-0" />
        )}
        {above ? (
          <span className="w-[18px] flex-none" />
        ) : (
          <SelectMark checked={selected.has(node.path)} label={node.path} onChange={() => onToggle(node.path)} bare />
        )}
        <span className="flex shrink-0 text-stone-textMuted [&>svg]:size-3.5" aria-hidden="true">{fileKindGlyph(node.name, isDir)}</span>
        <span dir="ltr" className="font-mono text-stone-textSub flex-1 truncate text-start" title={node.path}>
          {node.name}
        </span>
      </div>
      {isDir && expanded && kids.map((c) => (
        <TreeRow key={c.path} node={c} depth={depth + 1} root={root} selected={selected} onToggle={onToggle} lazy={lazy} />
      ))}
      {isDir && expanded && lazy?.loading.has(node.path) && (
        <p className="py-0.5 text-xs text-stone-textMuted" style={{ paddingInlineStart: (depth + 1) * 14 + 16 }}>…</p>
      )}
      {isDir && expanded && lazy?.more.has(node.path) && !lazy.loading.has(node.path) && (
        <button
          type="button"
          onClick={() => lazy.onMore(node.path)}
          className="py-0.5 text-xs text-stone-textSub hover:text-stone-text underline glim-field-focus"
          style={{ marginInlineStart: (depth + 1) * 14 + 16 }}
        >
          {lazy.moreLabel}
        </button>
      )}
    </div>
  );
}

/** LazyFolders lets a tree load each folder as it opens and the rest of a big
 *  folder on request. */
export interface LazyFolders {
  onOpen: (path: string) => void;
  onMore: (path: string) => void;
  /** The folders that hold more than they list so far. */
  more: ReadonlySet<string>;
  loading: ReadonlySet<string>;
  moreLabel: string;
}

// SnapshotFileTree is the file picker shared by the container file restore and
// the file-set selective restore: a filter box over a folder tree, or a flat list
// of matches while a filter is set. The parent owns the files, filter and selection.
export function SnapshotFileTree({
  files,
  loading,
  error,
  filter,
  onFilterChange,
  selected,
  onToggle,
  root = "",
  lazy,
  t,
}: {
  files: FileEntry[];
  loading: boolean;
  error: string | null;
  filter: string;
  onFilterChange: (v: string) => void;
  selected: Set<string>;
  onToggle: (p: string) => void;
  /** The folder every pick has to lie in, as the listing names it. */
  root?: string;
  lazy?: LazyFolders;
  t: T;
}) {
  const q = filter.trim().toLowerCase();
  const matched = q ? files.filter((f) => pickableIn(root, f.path) && f.path.toLowerCase().includes(q)) : files;
  const shown = matched.slice(0, FILE_DISPLAY_CAP);
  const tree = useMemo(() => buildTree(files), [files]);
  const topLevel = Array.from(tree.children.values()).sort(sortNodes);

  return (
    <>
      <input
        type="text"
        value={filter}
        onChange={(e) => onFilterChange(e.target.value)}
        placeholder={t("files.filterPlaceholder")}
        spellCheck={false}
        className="rounded-control bg-stone-surface2 text-stone-text text-xs px-2 py-1 glim-field-focus"
      />
      {loading && <p className="text-xs text-stone-textMuted">…</p>}
      {error && <p className="text-xs text-statusFail">{error}</p>}
      {!loading && !error && (q ? matched.length === 0 : topLevel.length === 0) && (
        <p className="text-xs text-stone-textMuted">{t("files.none")}</p>
      )}
      {!loading && q && shown.length > 0 && (
        <div className="max-h-64 overflow-y-auto">
          {shown.map((f) => (
            <FileRow key={f.path} file={f} selected={selected.has(f.path)} onToggle={() => onToggle(f.path)} />
          ))}
        </div>
      )}
      {!loading && q && matched.length > shown.length && (
        <p className="text-xs text-stone-textMuted">{t("files.more")}</p>
      )}
      {!loading && !q && topLevel.length > 0 && (
        <div className="max-h-64 overflow-y-auto">
          {topLevel.map((n) => (
            <TreeRow key={n.path} node={n} depth={0} root={root} selected={selected} onToggle={onToggle} lazy={lazy} />
          ))}
        </div>
      )}
    </>
  );
}
