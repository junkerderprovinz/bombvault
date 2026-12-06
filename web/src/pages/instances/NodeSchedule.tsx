import { useEffect, useState } from "react";

import { PlanButton } from "../../components/PlanButton";
import { SettingRow } from "../../components/storage/rows";
import { setNodeSchedule, type NodeSection, type NodeView } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { isComputer } from "../../lib/useNodes";

const NODE_SECTIONS: NodeSection[] = ["containers", "files"];

/** The sections a node has: a computer backs up folders only. */
export function sectionsOf(node: NodeView): NodeSection[] {
  return isComputer(node) ? ["files"] : NODE_SECTIONS;
}

function scheduleOf(node: NodeView): Record<NodeSection, string> {
  return { containers: node.containersCadence, files: node.filesCadence };
}

/** NodeSchedule is when this instance starts the backups of each section of a
 *  node, one row per section with its schedule button at the end. */
function NodeSchedule({
  sections,
  value,
  onChange,
}: {
  sections: NodeSection[];
  value: Record<NodeSection, string>;
  onChange: (section: NodeSection, cadence: string) => void;
}) {
  const { t } = useT();
  return (
    // Below another row it starts after the line between them.
    <div data-testid="node-schedule" className="flex flex-col divide-y divide-stone-border/60 not-first:pt-3">
      {sections.map((section, i) => (
        <SettingRow key={section} label={t(`nav.${section}`)} hint={i === 0 ? t("nodes.whenTip") : undefined} narrow>
          <PlanButton label={t(`nav.${section}`)} value={value[section]} onChange={(next) => onChange(section, next)} />
        </SettingRow>
      ))}
    </div>
  );
}

/** NodeCardSchedule saves a change on a node's card as soon as it is made,
 *  and goes back to what was stored when the save fails. */
export function NodeCardSchedule({ node, onSaved }: { node: NodeView; onSaved: () => void }) {
  const { t } = useT();
  const { push } = useToast();
  const [value, setValue] = useState(() => scheduleOf(node));
  const stored = `${node.containersCadence}\n${node.filesCadence}`;
  useEffect(() => {
    setValue(scheduleOf(node));
    // The stored schedule is what the effect follows, not the node object a
    // list read hands out anew each time.
  }, [stored]); // eslint-disable-line react-hooks/exhaustive-deps

  async function change(section: NodeSection, cadence: string) {
    const before = value;
    setValue({ ...value, [section]: cadence });
    try {
      const res = await setNodeSchedule(node.id, { [section]: cadence });
      if (!res.ok) throw new Error(res.error ?? t("settings.error"));
      onSaved();
    } catch (err) {
      setValue(before);
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
    }
  }

  return <NodeSchedule sections={sectionsOf(node)} value={value} onChange={(section, cadence) => void change(section, cadence)} />;
}
