// The Instances page of the desktop app: this computer, and the server it
// joined. Joining and leaving live on the Pairing page of Settings.
import { useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";

import { Badge } from "../../components/Badge";
import { Button } from "../../components/Button";
import { PageAction, PageActions } from "../../components/PageActions";
import { IconLink, IconUnlink } from "../../components/glyphs";
import { Rows, SettingRow } from "../../components/storage/rows";
import { getGroup, getHealth, getStatus, type DomainStatus, type GroupMember, type GroupState } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { joinedServer, useLeaveServer } from "../settings/pairing/DesktopServer";
import { kindWord } from "./about";
import { Facts, InstanceCard, ProtectionFigures, ThisInstanceBadge } from "./InstanceCard";
import { RouteBadge } from "./route";

/** ServerCard is the server this computer joined, and who plans its backups. */
function ServerCard({ server, plans, onLeft, index }: { server: GroupMember; plans: boolean; onLeft: () => void; index: number }) {
  const { t } = useT();
  const { leave, confirmDialog } = useLeaveServer(onLeft);
  const kind = kindWord(server.deployment);

  return (
    <InstanceCard
      cardKey={`member:${server.id}`}
      name={server.name}
      kind="member"
      caption={kind && t(kind)}
      os={server.os}
      badges={
        <>
          <RouteBadge member={server} size="large" />
          <Badge tone="ok" size="large">
            {t("instances.connected")}
          </Badge>
        </>
      }
      facts={<Facts items={[server.version]} />}
      actions={<Button label={t("desktop.leave")} labelKey="desktop.leave" glyph={<IconUnlink />} tone="neutral" onClick={() => void leave(server)} />}
      index={index}
    >
      <Rows>
        <SettingRow
          label={t("desk.plannedBy")}
          note={t(plans ? "desktop.plannedByServer" : "desktop.plansItself").replaceAll("{server}", server.name)}
        >
          <span data-planned-by={plans ? "server" : "here"} className="text-sm font-semibold text-stone-text">
            {plans ? server.name : t("desk.plannedHere")}
          </span>
        </SettingRow>
      </Rows>
      {confirmDialog}
    </InstanceCard>
  );
}

/** ComputerInstances is what the Instances page holds in the desktop app. */
export function ComputerInstances({ name }: { name: string }) {
  const { t } = useT();
  const navigate = useNavigate();
  const [group, setGroup] = useState<GroupState | null>(null);
  const [health, setHealth] = useState<{ version?: string; os?: string }>({});
  const [domains, setDomains] = useState<DomainStatus[]>([]);

  const read = useCallback(() => {
    getGroup()
      .then(setGroup)
      .catch(() => undefined);
  }, []);

  useEffect(() => {
    read();
    getHealth()
      .then(setHealth)
      .catch(() => undefined);
    getStatus()
      .then((status) => setDomains(status.domains ?? []))
      .catch(() => undefined);
  }, [read]);

  const server = joinedServer(group);

  // The actions stand beside the cards rather than inside their block, so the
  // page shell carries them down to the foot of the window.
  return (
    <>
      <div className="@container glim-content-fade">
        <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,36rem),1fr))] gap-4 @min-[73rem]:auto-rows-fr">
          <InstanceCard
            cardKey="self"
            name={name || t("instances.thisInstance")}
            kind="self"
            caption={t("mcp.kindDesktop")}
            os={health.os}
            badges={<ThisInstanceBadge />}
            facts={<Facts items={[health.version]} />}
            figures={<ProtectionFigures domains={domains} />}
            index={0}
          />
          {group && server && <ServerCard server={server} plans={!!group.plannedBy} onLeft={read} index={1} />}
        </div>
      </div>
      <PageActions>
        <span data-new="instances-pair" className="flex">
          <PageAction primary label={t("pairing.title")} glyph={<IconLink />} onClick={() => navigate("/settings/pairing")} />
        </span>
      </PageActions>
    </>
  );
}
