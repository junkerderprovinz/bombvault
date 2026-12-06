// A new instance joins this server with its twelve words, the phrase the
// Pairing page shows. The words appear only when someone asks for them, after
// a fresh sign-in as there.
import { useEffect, useState } from "react";
import { createPhrase, getGroup, type GroupState, type NodeKind, type NodeView } from "../../lib/api";
import { copyText } from "../../lib/clipboard";
import { useT } from "../../lib/i18n";
import { useOwnLogin } from "../../lib/useOwnLogin";
import { useToast } from "../../lib/toast";
import { isComputer } from "../../lib/useNodes";
import { Button } from "../../components/Button";
import { IconEye } from "../../components/glyphs";
import { IconCheck, IconCopy, IconDownload } from "../../components/navGlyphs";
import { revealPhrase } from "../settings/pairing/FortressSection";
import { WordSlots } from "../settings/pairing/WordSlots";
import { InstanceWindow } from "./InstanceWindow";

const RELEASES = "https://github.com/junkerderprovinz/bombvault/releases/latest/download";

/** Where the desktop app comes from: the installer for Windows and the
 *  AppImage for Linux, from the newest release. */
export const NODE_DOWNLOADS = [
  { os: "windows", label: "nodes.downloadWindows", url: `${RELEASES}/bombvault-windows-amd64-installer.exe` },
  { os: "linux", label: "nodes.downloadLinux", url: `${RELEASES}/bombvault-linux-amd64.AppImage` },
] as const;

/** PhraseReveal is this server's phrase behind a button. A server outside a
 *  group makes its phrase here instead. */
export function PhraseReveal({ forKind }: { forKind: NodeKind }) {
  const { t } = useT();
  const { push } = useToast();
  const ownLogin = useOwnLogin();
  const [group, setGroup] = useState<GroupState | null>(null);
  const [words, setWords] = useState<string[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    let alive = true;
    getGroup()
      .then((g) => alive && setGroup(g))
      .catch((err: unknown) => alive && setError(err instanceof Error ? err.message : t("settings.error")));
    return () => {
      alive = false;
    };
  }, [t]);

  async function show() {
    if (!group) return;
    setBusy(true);
    setError(null);
    try {
      const res = group.active ? await revealPhrase(group.fortress === true, forKind) : await createPhrase();
      if (res.ok && res.phrase) {
        setWords(res.phrase.split(/\s+/));
        return;
      }
      if (ownLogin.handled(res)) return;
      setError(res.error ?? t("pairing.actionError"));
    } catch (err) {
      setError(err instanceof Error ? err.message : t("pairing.actionError"));
    } finally {
      setBusy(false);
    }
  }

  async function copy() {
    if (words && (await copyText(words.join(" ")))) setCopied(true);
    else push(t("vm.ssh.copyFailed"), "fail");
  }

  if (!group && !error) return <p className="text-sm text-stone-textMuted">{t("dashboard.checking")}</p>;
  if (group && !group.passwordSet) return <p className="text-sm text-statusWarn">{t("nodes.phraseNeedsPassword")}</p>;

  return (
    <div data-testid="node-phrase" className="flex flex-col gap-3">
      {words ? (
        <>
          <WordSlots words={words} label={t("pairing.wordsLabel")} />
          <div className="flex justify-end">
            <Button
              label={copied ? t("common.copied") : t("common.copy")}
              labelKey={copied ? "common.copied" : "common.copy"}
              glyph={copied ? <IconCheck /> : <IconCopy />}
              tone="neutral"
              onClick={() => void copy()}
            />
          </div>
        </>
      ) : (
        group && (
          <div className="flex flex-wrap items-center gap-3 rounded-control bg-stone-surface2 px-3 py-2.5">
            <span className="min-w-0 flex-[1_1_14rem] text-sm text-stone-textSub">{t(group.active ? "nodes.phraseHidden" : "nodes.phraseNone")}</span>
            <Button
              label={t(group.active ? "pairing.show" : "pairing.create")}
              labelKey={group.active ? "pairing.show" : "pairing.create"}
              glyph={<IconEye />}
              tone="accent"
              busy={busy}
              disabled={busy}
              onClick={() => void show()}
            />
          </div>
        )
      )}
      {error && (
        <p role="alert" className="text-sm text-statusFail wrap-break-word">
          {error}
        </p>
      )}
      {ownLogin.dialog}
    </div>
  );
}

/** JoinPhrase says how an instance of the kind joins this server, then shows
 *  the words it takes. A computer gets the desktop app first. */
export function JoinPhrase({ kind, lead }: { kind: NodeKind; lead?: string }) {
  const { t } = useT();
  const computer = kind === "computer";
  return (
    <div className="flex flex-col gap-3">
      <p className="text-sm text-stone-textSub">{lead ?? t(computer ? "nodes.joinComputer" : "nodes.joinServer")}</p>
      {computer && (
        <div className="flex flex-wrap gap-2">
          {NODE_DOWNLOADS.map((d) => (
            <Button
              key={d.os}
              label={t(d.label)}
              labelKey={d.label}
              glyph={<IconDownload />}
              tone="neutral"
              onClick={() => window.open(d.url, "_blank", "noopener")}
            />
          ))}
        </div>
      )}
      <PhraseReveal forKind={kind} />
    </div>
  );
}

/** RejoinWindow is the way back in for a node set up anew: the same words
 *  again, and it finds its key over the group's link. */
export function RejoinWindow({ node, onClose }: { node: NodeView; onClose: () => void }) {
  const { t } = useT();
  const kind = isComputer(node) ? "computer" : "server";
  return (
    <InstanceWindow
      title={t("nodes.rejoin")}
      facts={node.name}
      onClose={onClose}
      footer={<Button label={t("common.done")} labelKey="common.done" tone="accent" onClick={onClose} />}
    >
      <JoinPhrase kind={kind} lead={t("nodes.rejoinIntro").replace("{name}", () => node.name)} />
    </InstanceWindow>
  );
}
