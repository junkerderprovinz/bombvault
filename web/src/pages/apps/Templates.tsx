import { useCallback, useEffect, useState } from "react";
import { Card } from "@glimstone/react/Card";
import { Badge } from "../../components/Badge";
import { Button } from "../../components/Button";
import { ConfirmButton } from "../../components/ConfirmButton";
import { IconAdd, IconBackupNow, IconCopy, IconPencil } from "../../components/navGlyphs";
import {
  deleteAndroidTemplate,
  getAndroidTemplates,
  runAndroidTemplate,
  saveAndroidTemplate,
  type AppTemplate,
} from "../../lib/api";
import { READY_TEMPLATE_KEY, describeRule } from "../../lib/androidApps";
import { useT } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { TemplateEditor } from "./TemplateEditor";
import { CardFoot } from "../settings/shared";

interface Props {
  root: boolean;
  running: boolean;
  onStarted: () => void;
}

const BLANK: AppTemplate = { id: "", name: "", select: { user: true, system: false }, parts: ["apk", "data", "devdata"], cadence: "off" };

export function Templates({ root, running, onStarted }: Props) {
  const { t, lang } = useT();
  const { push } = useToast();
  const [list, setList] = useState<AppTemplate[]>([]);
  const [editing, setEditing] = useState<AppTemplate | null>(null);

  const load = useCallback(() => {
    getAndroidTemplates()
      .then((r) => setList(r.ok ? (r.templates ?? []) : []))
      .catch(() => setList([]));
  }, []);

  useEffect(load, [load, running]);

  async function run(id: string) {
    const r = await runAndroidTemplate(id).catch(() => null);
    if (!r?.ok) push(r?.error ?? t("settings.error"), "fail");
    onStarted();
  }

  async function remove(id: string) {
    await deleteAndroidTemplate(id).catch(() => null);
    load();
  }

  async function save(next: AppTemplate): Promise<boolean> {
    const r = await saveAndroidTemplate(next).catch(() => null);
    if (!r?.ok) {
      push(r?.error ?? t("settings.error"), "fail");
      return false;
    }
    setEditing(null);
    load();
    return true;
  }

  function nameOf(tpl: AppTemplate): string {
    const key = tpl.builtin ? READY_TEMPLATE_KEY[tpl.id] : undefined;
    return key ? t(key.name) : tpl.name;
  }

  if (editing) return <TemplateEditor template={editing} onSave={save} onCancel={() => setEditing(null)} />;

  return (
    <>
      <p className="text-sm text-stone-textMuted">{t("android.templates.sub")}</p>
      {list.map((tpl, i) => (
        <Card key={tpl.id} title={nameOf(tpl)} hueIndex={i + 2} action={tpl.builtin ? <Badge tone="neutral">{t("android.templates.ready")}</Badge> : undefined}>
          <div className="flex flex-col gap-3">
            {tpl.builtin && READY_TEMPLATE_KEY[tpl.id] && <p className="text-sm text-stone-text">{t(READY_TEMPLATE_KEY[tpl.id].hint)}</p>}
            <p className="text-sm text-stone-textMuted">{describeRule(tpl.select, tpl.parts, t, lang, tpl.conditions)}</p>
            {!root && tpl.parts.some((p) => p !== "apk") && <p className="text-sm text-stone-textMuted">{t("android.templates.needsRoot")}</p>}
            <p className="text-sm text-stone-textMuted">
              {t("android.templates.matches").replace("{n}", String(tpl.matches ?? 0))}
              {(tpl.new ?? 0) > 0 && `, ${t("android.templates.newApps").replace("{n}", String(tpl.new))}`}
            </p>
            <CardFoot>
              <Button label={t("android.templates.run")} labelKey="android.templates.run" glyph={<IconBackupNow />} disabled={running || (!root && !tpl.parts.includes("apk")) || (tpl.matches ?? 0) === 0} onClick={() => void run(tpl.id)} />
              <Button
                label={t("android.templates.copy")}
                labelKey="android.templates.copy"
                glyph={<IconCopy />}
                tone="neutral"
                onClick={() => setEditing({ ...tpl, id: "", builtin: false, name: `${nameOf(tpl)} 2`, lastRunAt: undefined })}
              />
              {!tpl.builtin && (
                <>
                  <Button label={t("android.templates.edit")} labelKey="android.templates.edit" glyph={<IconPencil />} tone="neutral" onClick={() => setEditing(tpl)} />
                  <ConfirmButton label={t("android.templates.delete")} labelKey="android.templates.delete" onConfirm={() => void remove(tpl.id)} />
                </>
              )}
            </CardFoot>
          </div>
        </Card>
      ))}
      <CardFoot>
        <Button label={t("android.templates.new")} labelKey="android.templates.new" glyph={<IconAdd />} tone="neutral" onClick={() => setEditing(BLANK)} />
      </CardFoot>
    </>
  );
}
