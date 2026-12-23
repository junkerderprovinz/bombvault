// The restores an assistant asked for over MCP. Nothing is restored until a
// person approves one here, so they are listed where they are noticed and
// opened in a window that shows the same check as any other restore.

import { useCallback, useEffect, useState } from "react";
import {
  approveRestoreRequest,
  declineRestoreRequest,
  listRestoreRequests,
  type RestoreCheckRequest,
  type RestoreRequestView,
} from "../../lib/api";
import type { useT } from "../../lib/i18n";
import { formatTs } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { restoreBlockReason, useRestoreCheck } from "../../lib/useRestoreCheck";
import { InstanceWindow } from "../../pages/instances/InstanceWindow";
import { Card } from "../../pages/overview/Card";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { IconCheck, IconClose, IconRestore } from "../navGlyphs";
import { Rows, SettingRow } from "../storage/rows";
import { RestoreCheckPanel } from "./RestoreCheckPanel";

type T = ReturnType<typeof useT>["t"];

const POLL_MS = 30000;

/** The restore check the web interface runs for the same restore. */
export function checkRequestOf(r: RestoreRequestView): RestoreCheckRequest {
  const kind = r.domain === "containers" ? "container" : r.domain === "vms" ? "vm" : "fileSet";
  const name = r.domain === "files" ? r.itemId : r.item;
  const beside = r.target === "beside";
  return {
    kind,
    name,
    snapshotId: r.restorePoint,
    source: "local",
    ...(beside ? { target: "beside" as const } : { backupFirst: r.backupFirst }),
  };
}

function targetText(r: RestoreRequestView, t: T): string {
  if (r.target === "beside") return t("restoreRequest.targetBeside");
  return t(r.backupFirst ? "restoreRequest.targetReplace" : "restoreRequest.targetReplaceNow");
}

/** RestoreRequests lists the requests that wait for an answer and renders
 *  nothing while there are none. openId opens that request's window. */
export function RestoreRequests({ t, openId }: { t: T; openId?: string | null }) {
  const [requests, setRequests] = useState<RestoreRequestView[]>([]);
  const [openRequest, setOpenRequest] = useState<string | null>(openId ?? null);

  const load = useCallback(() => {
    listRestoreRequests()
      .then((res) => {
        if (res.ok) setRequests(res.requests);
      })
      .catch(() => undefined);
  }, []);
  useEffect(() => {
    load();
    const timer = setInterval(load, POLL_MS);
    return () => clearInterval(timer);
  }, [load]);

  const shown = requests.find((r) => r.id === openRequest);
  if (requests.length === 0) return null;
  return (
    <>
      <Card title={t("restoreRequest.cardTitle")} hint={t("restoreRequest.cardHint")}>
        <Rows as="ul">
          {requests.map((r) => (
            <SettingRow
              key={r.id}
              as="li"
              label={t("restoreRequest.row").replace("{key}", () => r.keyLabel).replace("{item}", () => r.item)}
              note={formatTs(r.createdAt)}
            >
              <Button
                label={t("restoreRequest.review")}
                labelKey="restoreRequest.review"
                glyph={<IconRestore />}
                onClick={() => setOpenRequest(r.id)}
              />
            </SettingRow>
          ))}
        </Rows>
      </Card>
      {shown && (
        <RestoreRequestWindow
          request={shown}
          t={t}
          onClose={() => setOpenRequest(null)}
          onAnswered={() => {
            setOpenRequest(null);
            load();
          }}
        />
      )}
    </>
  );
}

function RestoreRequestWindow({
  request,
  t,
  onClose,
  onAnswered,
}: {
  request: RestoreRequestView;
  t: T;
  onClose: () => void;
  onAnswered: () => void;
}) {
  const { push } = useToast();
  const check = useRestoreCheck(checkRequestOf(request), 0);
  const [busy, setBusy] = useState(false);

  async function answer(approve: boolean) {
    setBusy(true);
    try {
      const res = await (approve ? approveRestoreRequest : declineRestoreRequest)(request.id);
      if (res.ok) {
        push(t(approve ? "restoreRequest.approved" : "restoreRequest.declined"), "success");
      } else {
        const gone = res.code === "restore-request-settled" || res.code === "restore-request-expired";
        push(gone ? t("restoreRequest.settled") : (res.error ?? t("common.saveFailed")), "fail");
      }
      onAnswered();
    } catch (err) {
      push((err instanceof Error && err.message) || t("common.saveFailed"), "fail");
    } finally {
      setBusy(false);
    }
  }

  return (
    <InstanceWindow
      title={t("restoreRequest.windowTitle")}
      facts={t("restoreRequest.row").replace("{key}", () => request.keyLabel).replace("{item}", () => request.item)}
      onClose={onClose}
      footer={
        <>
          <Button label={t("common.close")} labelKey="common.close" tone="subtle" onClick={onClose} disabled={busy} />
          <Button
            label={t("restoreRequest.decline")}
            labelKey="restoreRequest.decline"
            glyph={<IconClose />}
            onClick={() => void answer(false)}
            disabled={busy}
          />
          <ConfirmButton
            label={t("pairing.approve")}
            labelKey="pairing.approve"
            tone="accent"
            question={t("restoreRequest.approveQuestion")}
            glyph={<IconCheck />}
            onConfirm={() => void answer(true)}
            disabled={busy || !check.ready}
            busy={busy}
            hint={restoreBlockReason(check, t)}
          />
        </>
      }
    >
      <Rows>
        <SettingRow label={t("restoreRequest.entry")}>
          <span className="text-sm text-stone-text">{request.item}</span>
        </SettingRow>
        <SettingRow label={t("restoreRequest.point")}>
          <span className="glim-num text-sm text-stone-text">{request.restorePoint.slice(0, 8)}</span>
        </SettingRow>
        <SettingRow label={t("restoreRequest.target")}>
          <span className="text-sm text-stone-text">{targetText(request, t)}</span>
        </SettingRow>
        <SettingRow label={t("restoreRequest.askedBy")}>
          <span className="text-sm text-stone-text">{request.keyLabel}</span>
        </SettingRow>
        <SettingRow label={t("restoreRequest.askedAt")}>
          <span className="glim-num text-sm text-stone-text">{formatTs(request.createdAt)}</span>
        </SettingRow>
      </Rows>
      <RestoreCheckPanel check={check} t={t} />
    </InstanceWindow>
  );
}
