import { useState } from "react";
import { removeRcloneRemote } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { formatList } from "../../lib/placement";
import { useToast } from "../../lib/toast";
import type { RcloneRemote } from "../../lib/useRcloneRemotes";
import { ConfirmButton } from "../ConfirmButton";
import { IconTrash } from "../navGlyphs";
import { Rows, SettingRow } from "./rows";

/** RcloneRemotes lists the remotes of the rclone config, each with the button
 *  that deletes it once nothing uses it. */
export function RcloneRemotes({ remotes, onChanged }: { remotes: RcloneRemote[]; onChanged: () => void }) {
  const { t, lang } = useT();
  const { push } = useToast();
  const [deleting, setDeleting] = useState("");
  const [refused, setRefused] = useState({ name: "", count: 0 });

  async function remove(name: string) {
    const refuse = (message: string) => {
      push(message, "fail");
      setRefused((was) => ({ name, count: was.count + 1 }));
    };
    setDeleting(name);
    try {
      const r = await removeRcloneRemote(name);
      if (r.ok) {
        push(t("rclone.deleted").replace("{name}", () => name), "success");
      } else {
        refuse(r.error ?? t("common.deleteFailed"));
      }
      onChanged();
    } catch (err) {
      refuse(err instanceof Error ? err.message : t("common.deleteFailed"));
    } finally {
      setDeleting("");
    }
  }

  return (
    <Rows as="ul" label={t("rclone.configured")}>
      {remotes.map(({ name, usedBy }) => (
        <SettingRow
          key={name}
          as="li"
          narrow
          label={name}
          name={
            <span dir="ltr" className="min-w-0 break-all text-start font-mono">
              {name}
            </span>
          }
          note={usedBy.length > 0 ? t("rclone.usedBy").replace("{list}", () => formatList(lang, usedBy)) : undefined}
        >
          <ConfirmButton
            key={refused.name === name ? refused.count : 0}
            label={t("common.delete")}
            labelKey="common.delete"
            glyph={<IconTrash />}
            tone="neutral"
            disabled={usedBy.length > 0 || deleting !== ""}
            busy={deleting === name}
            onConfirm={() => void remove(name)}
            className={refused.name === name ? "glim-shake" : ""}
          />
        </SettingRow>
      ))}
    </Rows>
  );
}
