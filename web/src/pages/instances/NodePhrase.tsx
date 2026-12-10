// A new instance joins this server with its twelve words, the phrase the
// Pairing page shows. The words appear only when someone asks for them, after
// a fresh sign-in as there.
import { useEffect, useRef, useState } from "react";
import {
  createPhrase,
  getGroup,
  hidePhrase,
  listNodeCandidates,
  replaceNode,
  type GroupState,
  type NodeCandidate,
  type NodeKind,
  type NodeView,
} from "../../lib/api";
import { copyText } from "../../lib/clipboard";
import { useT } from "../../lib/i18n";
import { useOwnLogin } from "../../lib/useOwnLogin";
import { useToast } from "../../lib/toast";
import { isComputer } from "../../lib/useNodes";
import { Button } from "../../components/Button";
import { IconEye } from "../../components/glyphs";
import { IconCheck, IconCopy } from "../../components/navGlyphs";
import { revealPhrase } from "../settings/pairing/FortressSection";
import { WordSlots } from "../settings/pairing/WordSlots";
import { InstanceWindow } from "./InstanceWindow";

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

  const shown = words !== null;
  useEffect(() => {
    if (!shown) return;
    return () => void hidePhrase().catch(() => undefined);
  }, [shown]);

  async function show() {
    if (!group) return;
    setBusy(true);
    setError(null);
    try {
      const res = group.active ? await revealPhrase(group.fortress === true, forKind) : await createPhrase(forKind);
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
 *  the words it takes. */
export function JoinPhrase({ kind, lead }: { kind: NodeKind; lead?: string }) {
  const { t } = useT();
  return (
    <div className="flex flex-col gap-3">
      <p className="text-sm text-stone-textSub">{lead ?? t(kind === "computer" ? "nodes.joinComputer" : "nodes.joinServer")}</p>
      <PhraseReveal forKind={kind} />
    </div>
  );
}

/** How often Connect again asks whether the instance set up anew has joined. */
export const REJOIN_POLL_MS = 3000;

/** replacing is the instance of the group that takes the node's place: one of
 *  its kind, open to this server, that joined after the window opened. One
 *  that was there before could be any instance, and it would get the node's
 *  key. */
function replacing(candidates: NodeCandidate[], before: Set<string>, kind: NodeKind): NodeCandidate | undefined {
  return candidates.find((c) => c.state === "open" && (c.deployment === "desktop") === (kind === "computer") && !before.has(c.memberId));
}

/** RejoinWindow is the way back in for a node set up anew: the same words
 *  again, and once it has joined, this server hands it the node's key over
 *  the group's link. */
export function RejoinWindow({ node, onClose, onChanged }: { node: NodeView; onClose: () => void; onChanged: () => void }) {
  const { t } = useT();
  const { push } = useToast();
  const kind = isComputer(node) ? "computer" : "server";
  const [before, setBefore] = useState<Set<string> | null>(null);
  const [error, setError] = useState<string | null>(null);
  // A member is asked once, so a refusal is not repeated on every poll.
  const asked = useRef(new Set<string>());
  // The page hands new callbacks on every render, which would restart the
  // polling before it ever asks.
  const done = useRef({ onClose, onChanged });
  done.current = { onClose, onChanged };

  useEffect(() => {
    listNodeCandidates()
      .then((res) => setBefore(new Set((res.candidates ?? []).map((c) => c.memberId))))
      .catch(() => setBefore(new Set()));
  }, []);

  useEffect(() => {
    if (!before) return;
    const timer = window.setInterval(() => {
      listNodeCandidates()
        .then(async (res) => {
          const member = replacing(res.candidates ?? [], before, kind);
          if (!member || asked.current.has(member.memberId)) return;
          asked.current.add(member.memberId);
          const replaced = await replaceNode(node.id, member.memberId);
          if (!replaced.ok) {
            setError(replaced.error ?? t("settings.error"));
            return;
          }
          push(t("nodes.joined").replace("{name}", () => node.name), "success");
          done.current.onChanged();
          done.current.onClose();
        })
        .catch(() => undefined);
    }, REJOIN_POLL_MS);
    return () => window.clearInterval(timer);
  }, [before, kind, node.id, node.name, push, t]);

  return (
    <InstanceWindow
      title={t("nodes.rejoin")}
      facts={node.name}
      onClose={onClose}
      footer={<Button label={t("common.done")} labelKey="common.done" tone="accent" onClick={onClose} />}
    >
      <JoinPhrase kind={kind} lead={t("nodes.rejoinIntro").replace("{name}", () => node.name)} />
      {error && (
        <p role="alert" className="text-sm text-statusFail wrap-break-word">
          {error}
        </p>
      )}
    </InstanceWindow>
  );
}
