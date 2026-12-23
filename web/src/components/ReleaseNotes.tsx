import { useEffect, useRef, useState, type ReactNode } from "react";
import { withinBase } from "../lib/base";
import { useT } from "../lib/i18n";
import { Button } from "./Button";

const RELEASES_PAGE = "https://github.com/junkerderprovinz/bombvault/releases";

/** The page of a release on GitHub, or the list of releases without a tag. */
export function releasePage(version: string | null): string {
  return version ? `${RELEASES_PAGE}/tag/${encodeURIComponent(version)}` : RELEASES_PAGE;
}

// Only http(s)/mailto links are rendered as anchors; anything else (e.g. a
// javascript: URI slipped into a release body) falls back to plain text.
function safeHref(url: string): string | null {
  const u = url.trim();
  return /^(https?:|mailto:)/i.test(u) ? u : null;
}

// renderInline turns `code`, **bold** and [text](url) into React nodes;
// everything else stays plain text, which React escapes.
function renderInline(text: string, keyBase: string): ReactNode[] {
  const nodes: ReactNode[] = [];
  const re = /`([^`]+)`|\[([^\]]+)\]\(([^)]+)\)|\*\*((?:`[^`]+`|[^*`])+)\*\*/g;
  let last = 0;
  let i = 0;
  let m: RegExpExecArray | null;
  while ((m = re.exec(text)) !== null) {
    if (m.index > last) nodes.push(text.slice(last, m.index));
    if (m[1]) {
      nodes.push(
        <code key={`${keyBase}-c${i}`} className="font-mono text-stone-text">
          {m[1]}
        </code>
      );
    } else if (m[2]) {
      const href = safeHref(m[3]);
      if (href) {
        // A plain link rather than a Badge, since it sits mid-sentence.
        nodes.push(
          <a
            key={`${keyBase}-a${i}`}
            href={href}
            target="_blank"
            rel="noopener noreferrer"
            // Flat accent gold is 1.61:1 on the light background, too faint for
            // body text; text-accentText meets 4.5:1.
            className="text-accentText underline hover:no-underline"
          >
            {m[2]}
          </a>
        );
      } else {
        nodes.push(m[2]);
      }
    } else {
      nodes.push(
        <strong key={`${keyBase}-b${i}`} className="font-semibold text-stone-text">
          {renderInline(m[4], `${keyBase}-b${i}`)}
        </strong>
      );
    }
    last = re.lastIndex;
    i++;
  }
  if (last < text.length) nodes.push(text.slice(last));
  return nodes;
}

// renderMarkdown handles the subset release notes use: headings, bullet lists,
// horizontal rules and paragraphs.
function renderMarkdown(md: string): ReactNode[] {
  const lines = md.replace(/\r\n/g, "\n").split("\n");
  const blocks: ReactNode[] = [];
  let list: string[] = [];
  let key = 0;

  const flushList = () => {
    if (list.length === 0) return;
    const items = list;
    const k = key++;
    blocks.push(
      <ul key={`ul${k}`} className="my-2 ms-5 list-disc space-y-1 text-sm leading-relaxed text-stone-textSub">
        {items.map((it, idx) => (
          <li key={idx}>{renderInline(it, `ul${k}-${idx}`)}</li>
        ))}
      </ul>
    );
    list = [];
  };

  for (const raw of lines) {
    const line = raw.trim();
    if (line === "") {
      flushList();
      continue;
    }
    // Horizontal rule: --- *** ___
    if (/^([-*_])\1{2,}$/.test(line)) {
      flushList();
      blocks.push(<hr key={`hr${key++}`} className="my-4 border-stone-border" />);
      continue;
    }
    // # and ## render large, deeper headings small.
    const h = line.match(/^(#{1,6})\s+(.*)$/);
    if (h) {
      flushList();
      const k = key++;
      if (h[1].length <= 2) {
        blocks.push(
          <h3 key={`h${k}`} className="mb-2 mt-4 text-base font-semibold text-stone-text first:mt-0">
            {renderInline(h[2], `h${k}`)}
          </h3>
        );
      } else {
        blocks.push(
          <h4 key={`h${k}`} className="mb-1 mt-3 text-sm font-semibold text-stone-textSub">
            {renderInline(h[2], `h${k}`)}
          </h4>
        );
      }
      continue;
    }
    const bullet = line.match(/^[-*]\s+(.*)$/);
    if (bullet) {
      list.push(bullet[1]);
      continue;
    }
    flushList();
    const k = key++;
    blocks.push(
      <p key={`p${k}`} className="my-2 text-sm leading-relaxed text-stone-textSub">
        {renderInline(line, `p${k}`)}
      </p>
    );
  }
  flushList();
  return blocks;
}

// ReleaseNotes shows the notes of a release, which come from our own backend
// because the CSP (connect-src 'self') blocks api.github.com. Without a
// version, as in a build without a tag, there are none to show.
export function ReleaseNotes({ version }: { version: string | null }) {
  const { t } = useT();
  const [state, setState] = useState<"loading" | "ok" | "error">(version ? "loading" : "error");
  const [body, setBody] = useState("");
  const [reloadKey, setReloadKey] = useState(0);
  const autoTriesRef = useRef(0);

  useEffect(() => {
    autoTriesRef.current = 0;
  }, [version]);

  useEffect(() => {
    if (!version) {
      setState("error");
      return;
    }
    let active = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    setState("loading");

    // The first request can land while the container restarts after an update,
    // so a few retries with backoff come before the error and the Retry button.
    function fail() {
      if (!active) return;
      const MAX_AUTO = 3;
      if (autoTriesRef.current < MAX_AUTO) {
        const delay = 600 * 2 ** autoTriesRef.current; // 0.6s → 1.2s → 2.4s
        autoTriesRef.current += 1;
        timer = setTimeout(() => {
          if (active) setReloadKey((k) => k + 1);
        }, delay);
      } else {
        setState("error");
      }
    }

    fetch(withinBase(`/api/release-notes?version=${encodeURIComponent(version)}`), {
      headers: { Accept: "application/json" },
    })
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(`HTTP ${r.status}`))))
      .then((data: { ok?: boolean; body?: string }) => {
        if (!active) return;
        if (!data.ok || !data.body?.trim()) {
          fail();
          return;
        }
        setBody(data.body.trim());
        setState("ok");
      })
      .catch(() => {
        fail();
      });
    return () => {
      active = false;
      if (timer) clearTimeout(timer);
    };
  }, [version, reloadKey]);

  if (state === "loading") {
    return (
      <div className="flex items-center gap-3 py-2 text-sm text-stone-textSub">
        <span className="h-4 w-4 shrink-0 animate-spin rounded-full border-2 border-stone-surface3 border-t-transparent" />
        {t("whatsnew.loading")}
      </div>
    );
  }
  if (state === "error") {
    return (
      <div className="flex flex-col items-start gap-3">
        <p className="text-sm text-stone-textSub">{t("whatsnew.loadFailed")}</p>
        {version && (
          <Button
            label={t("whatsnew.retry")}
            labelKey="whatsnew.retry"
            tone="neutral"
            onClick={() => {
              autoTriesRef.current = 0;
              setReloadKey((k) => k + 1);
            }}
          />
        )}
      </div>
    );
  }
  return <ReleaseNotesText body={body} />;
}

/** ReleaseNotesText draws notes already at hand, such as those the app
 *  carries in its APK. */
export function ReleaseNotesText({ body }: { body: string }) {
  // The notes are published in English only, so a screen reader has to read
  // them as English whatever language the app is in.
  return (
    <div data-testid="release-notes" lang="en" dir="ltr">
      {renderMarkdown(body)}
    </div>
  );
}
