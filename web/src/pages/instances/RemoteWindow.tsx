import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

import { Button } from "../../components/Button";
import { IconClose } from "../../components/navGlyphs";
import { ApiError, openMemberWindow } from "../../lib/api";
import { lookName } from "../../lib/handedLook";
import { useT } from "../../lib/i18n";
import { getOled, getResolvedTheme } from "../../lib/theme";

/** RemoteWindow shows the whole interface of a paired instance in a sandboxed
 *  frame as large as the page. The frame has no access to this page's data. */
export function RemoteWindow({ memberId, name, onClose }: { memberId: string; name: string; onClose: () => void }) {
  const { t, lang } = useT();
  const title = t("instances.remoteTitle").replace("{name}", () => name);
  const [address, setAddress] = useState<string>();
  const [failure, setFailure] = useState<string>();
  const [look] = useState(() => lookName({ theme: getResolvedTheme(), lang, oled: getOled() }));
  const closeRef = useRef(onClose);
  closeRef.current = onClose;

  useEffect(() => {
    let live = true;
    openMemberWindow(memberId).then(
      (path) => live && setAddress(path),
      (err: unknown) => {
        if (!live) return;
        const code = err instanceof ApiError ? err.code : undefined;
        if (code === "instance-too-old") setFailure(t("instances.remoteTooOld"));
        else if (code === "instance-needs-signin") setFailure(t("instances.remoteNeedsSignin"));
        else setFailure(t("instances.remoteFailed").replace("{reason}", () => (err instanceof Error ? err.message : "")));
      },
    );
    return () => {
      live = false;
    };
    // The key is minted once per opening.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [memberId]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") closeRef.current();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);

  return createPortal(
    <div className="glim-modal-backdrop fixed inset-0 z-50 p-3">
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className="flex h-full flex-col gap-2 rounded-card bg-overlay p-2 ring-4 ring-accent"
      >
        <div className="flex items-center justify-between gap-3 px-2">
          <h2 className="min-w-0 truncate text-title font-semibold text-stone-text">{title}</h2>
          <Button label={t("common.close")} labelKey="common.close" glyph={<IconClose />} tone="neutral" onClick={onClose} />
        </div>
        {address ? (
          <iframe
            title={name}
            name={look}
            src={address}
            sandbox="allow-scripts allow-forms allow-downloads allow-popups"
            referrerPolicy="no-referrer"
            className="min-h-0 w-full flex-1 rounded-control border-0 bg-stone-surface"
          />
        ) : (
          <p role={failure ? "alert" : "status"} className="px-2 text-sm text-stone-textSub">
            {failure ?? t("instances.remoteOpening")}
          </p>
        )}
      </div>
    </div>,
    document.body,
  );
}
