import { useEffect, useState } from "react";
import { nodeCompose, type NodeCompose, type NodeView } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { composeFile } from "../../lib/nodeCompose";
import { secretsSentence } from "../../lib/secretsRefusal";
import { useOwnLogin } from "../../lib/useOwnLogin";
import { Button } from "../../components/Button";
import { CopyBlock } from "../../components/CopyBlock";
import { IconDownload } from "../../components/navGlyphs";
import { isComputer } from "../../lib/useNodes";
import { InstanceWindow } from "./InstanceWindow";

const RELEASES = "https://github.com/junkerderprovinz/bombvault/releases/latest/download";

/** Where the computer's program comes from: the installer for Windows and the
 *  archive with the user service for Linux, from the newest release. */
export const NODE_DOWNLOADS = [
  { os: "windows", label: "nodes.downloadWindows", url: `${RELEASES}/bombvault-windows-amd64-installer.exe` },
  { os: "linux", label: "nodes.downloadLinux", url: `${RELEASES}/bombvault-linux-amd64.AppImage` },
] as const;

/** ComposeView is the node's compose file, ready to copy, and how to start it. */
export function ComposeView({ values, lead }: { values: NodeCompose; lead?: string }) {
  const { t } = useT();
  return (
    <div className="flex flex-col gap-3">
      <p className="text-sm text-stone-textSub">{lead ?? t("nodes.composeIntro")}</p>
      <div data-testid="node-compose">
        <CopyBlock text={composeFile(values)} />
      </div>
      <p className="text-xs text-statusWarn">{t("nodes.composeKeep")}</p>
    </div>
  );
}

/** PairingView is a computer's pairing code, ready to copy, and where its
 *  program comes from. */
export function PairingView({ code, name, lead }: { code: string; name: string; lead?: string }) {
  const { t } = useT();
  return (
    <div className="flex flex-col gap-3">
      <p className="text-sm text-stone-textSub">{lead ?? t("nodes.pairIntro").replace("{name}", () => name)}</p>
      <div data-testid="node-pairing">
        <CopyBlock text={code} wrap />
      </div>
      <p className="text-xs text-statusWarn">{t("nodes.pairKeep").replace("{name}", () => name)}</p>
      <div className="flex flex-col gap-2">
        <span className="text-sm text-stone-text">{t("nodes.download")}</span>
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
      </div>
    </div>
  );
}

/** ReplaceWindow hands out a node's compose file again, to start the node on
 *  another server or rebuild it, or a computer's pairing code anew. Only a
 *  person signed in with a password gets either. */
export function ReplaceWindow({ node, onClose }: { node: NodeView; onClose: () => void }) {
  const { t } = useT();
  const ownLogin = useOwnLogin();
  const [values, setValues] = useState<NodeCompose | null>(null);
  const [pairing, setPairing] = useState<string | null>(null);
  const computer = isComputer(node);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    nodeCompose(node.id)
      .then((res) => {
        if (!alive) return;
        if (computer && res.pairing) {
          setPairing(res.pairing);
          return;
        }
        if (res.compose) {
          setValues(res.compose);
          return;
        }
        if (ownLogin.handled(res, onClose)) return;
        setError(secretsSentence(t, res.code) ?? res.error ?? t("settings.error"));
      })
      .catch((err: unknown) => alive && setError(err instanceof Error ? err.message : t("settings.error")));
    return () => {
      alive = false;
    };
    // The values are asked for once per window; the login offer is no reason to ask again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [node.id]);

  return (
    <InstanceWindow
      title={t(computer ? "nodes.pairAgain" : "nodes.replaceTitle")}
      facts={node.name}
      onClose={onClose}
      footer={<Button label={t("common.done")} labelKey="common.done" tone="accent" onClick={onClose} />}
    >
      {values && <ComposeView values={values} lead={t("nodes.replaceIntro").replace("{name}", () => node.name)} />}
      {pairing && <PairingView code={pairing} name={node.name} lead={t("nodes.pairAgainIntro").replace("{name}", () => node.name)} />}
      {!values && !pairing && !error && <p className="text-sm text-stone-textMuted">{t("dashboard.checking")}</p>}
      {error && (
        <p role="alert" className="text-sm text-statusFail wrap-break-word">
          {error}
        </p>
      )}
      {ownLogin.dialog}
    </InstanceWindow>
  );
}
