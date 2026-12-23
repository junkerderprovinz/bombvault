import { useState } from "react";
import { openedWithoutSignIn, setContainerHooks, type Container } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { useDebouncedSave } from "../../lib/useDebouncedSave";

type T = ReturnType<typeof useT>["t"];

// HooksEditor edits the per-container pre/post-backup commands. The caller's
// Selector strip decides whether the pane is open. Both fields save through
// useDebouncedSave, 800ms after the last keystroke, as one
// setContainerHooks(pre, post) call. A failed save does not revert the field:
// a shell command is free text the user may still be typing, so the toast
// reports the failure and the value stays for the next edit. One-click toggles
// such as FoldersEditor's mount switches do revert on failure.
// The server hides the commands from somebody who has not signed in. Fields
// that started blank for that stay closed, since saving them would delete what
// is stored.
export function HooksEditor({
  container,
  open,
  t,
}: {
  container: Container;
  open: boolean;
  t: T;
}) {
  const [pre, setPre] = useState(container.preHook);
  const [post, setPost] = useState(container.postHook);
  const [preHidden] = useState(!!container.preHookSet && !container.preHook);
  const [postHidden] = useState(!!container.postHookSet && !container.postHook);
  const hidden = preHidden || postHidden;
  const { push } = useToast();
  const { debouncedSave } = useDebouncedSave();

  async function saveHooks(nextPre: string, nextPost: string) {
    try {
      const r = await setContainerHooks(container.name, nextPre, nextPost);
      if (r.ok) push(t("settings.saved"), "success");
      else push(r.error ?? t("settings.error"), "fail");
    } catch (err) {
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
    }
  }

  const inputCls =
    "rounded-control bg-stone-surface2 text-stone-text text-xs font-mono px-2 py-1 glim-field-focus disabled:text-off";

  if (!open) return null;

  return (
    <div className="rounded-card bg-stone-ground p-3 flex flex-col gap-2">
      {/* bv-convention-exception: setting-row-beside-label: a shell command is long text that needs the panel width under its name. */}
      <label className="flex flex-col gap-1">
        <span className="text-xs text-stone-textSub">{t("hooks.pre")}</span>
        <input value={pre} onChange={(e) => {
          const nextPre = e.target.value;
          setPre(nextPre);
          debouncedSave(() => void saveHooks(nextPre, post));
        }} spellCheck={false} disabled={hidden}
          placeholder={preHidden ? t("cloud.secretSet") : "redis-cli SAVE"} className={inputCls} />
      </label>
      {/* bv-convention-exception: setting-row-beside-label: a shell command is long text that needs the panel width under its name. */}
      <label className="flex flex-col gap-1">
        <span className="text-xs text-stone-textSub">{t("hooks.post")}</span>
        <input value={post} onChange={(e) => {
          const nextPost = e.target.value;
          setPost(nextPost);
          debouncedSave(() => void saveHooks(pre, nextPost));
        }} spellCheck={false} disabled={hidden}
          placeholder={postHidden ? t("cloud.secretSet") : "curl -fsS https://hooks.example/done"} className={inputCls} />
      </label>
      {hidden && openedWithoutSignIn() && <p className="text-xs text-stone-textMuted">{t("auth.signInOff")}</p>}
    </div>
  );
}
