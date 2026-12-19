// Instances shows the pairing group: a picture of who does what for whom,
// then a grid of cards with this server first, every paired instance and
// every ZFS server reached over SSH. The picture and the cards stand on the
// page itself, since a card around them would frame each of them twice. A
// card's tiles switch what the instance does for this server, and its Details
// window holds everything else.
import { useEffect, useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { EmptyState } from "@glimstone/react/EmptyState";

import { Badge } from "../components/Badge";
import { Button } from "../components/Button";
import { InfoBubble } from "../components/InfoBubble";
import { PageAction, PageActions } from "../components/PageActions";
import { PageTitle } from "../components/PageTitle";
import { IconEye, IconInfo, IconKey, IconLink } from "../components/glyphs";
import { IconAdd, IconReceiver } from "../components/navGlyphs";
import { AddReplicaServerDialog } from "../components/zfs/replica/AddReplicaServerDialog";
import { useReplicaServers } from "../components/zfs/replica/replicaStore";
import { getSettings, memberAbout } from "../lib/api";
import { inRemoteWindow } from "../lib/base";
import type { RoleSection, SelfRoles, Settings } from "../lib/api";
import { useT, type TranslationKey } from "../lib/i18n";
import { RemoteWindow } from "./instances/RemoteWindow";
import { PAGE_SHELL_RESPONSIVE } from "../lib/pageShell";
import { relativeTime } from "../lib/reltime";
import { useLoudAnomalies } from "../lib/useAnomalies";
import { ForgetKeyButton } from "./instances/ForgetKeyButton";
import { FortressAppsSection } from "./settings/pairing/FortressApps";
import { Facts, InstanceCard, InstanceMark, ProtectionFigures, ThisInstanceBadge } from "./instances/InstanceCard";
import { NetPicture, useNetHover } from "./instances/NetPicture";
import { AddNodeWindow } from "./instances/AddNodeWindow";
import { KeyDepositWindow } from "./instances/KeyDepositWindow";
import { NodeCards } from "./instances/NodeCards";
import { ComputerInstances } from "./instances/ComputerInstances";
import { useDesktopApp } from "../lib/usePlatform";
import { PeerDetails } from "./instances/PeerDetails";
import { ReceiverServerWindow } from "./instances/ReceiverServerWindow";
import { RemoveInstanceButton } from "./instances/RemoveInstanceButton";
import { useRoleSwitch } from "./instances/RoleDialogs";
import { depositStateLabel, RoleTiles } from "./instances/RoleTile";
import { SharedMembershipsCard } from "./instances/SharedMembershipsCard";
import { SharedRepoCard } from "./instances/SharedRepoCard";
import { UnplacedCard } from "./instances/UnplacedCard";
import { ZFSServerCards } from "./instances/ZFSServerCards";
import { buildInstances, ROLE_KINDS, unreachableToKeep, type Instance, type Presence, type RoleKind, type RoleState } from "./instances/instancesModel";
import { groupNodes } from "./instances/netModel";
import { useInstances, type InstancesState, type Modules, type Self } from "./instances/useInstances";
import { useNodes } from "../lib/useNodes";
import { useSharedRepo } from "./instances/useSharedRepo";
import { EmptyArt } from "../components/emptyArt";

/** The figures under an instance's name. Only this server knows its open
 *  anomalies; a scorecard from another instance does not carry them. */
/** The state of a paired instance. Away is grey rather than red, since a
 *  server that was shut down or a phone with the app closed is no fault, and
 *  so is an instance not heard from yet since this server started. */
/** How an instance says it runs, by the words the cards use for each. */
const ABOUT_KINDS: Record<string, TranslationKey> = {
  container: "entry.settings.container",
  desktop: "mcp.kindDesktop",
  server: "nodes.kindServer",
};

interface About {
  kind: string;
  system: string;
  version: string;
}

/** useAbout asks a connected member what it runs on, once. A member on an
 *  older release answers nothing, and its card keeps what it showed. */
function useAbout(memberId: string, ask: boolean): About | null {
  const [about, setAbout] = useState<About | null>(null);
  useEffect(() => {
    if (!ask) return;
    let live = true;
    memberAbout(memberId)
      .then((res) => live && res.ok && setAbout({ kind: res.kind ?? "", system: res.system ?? "", version: res.version ?? "" }))
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [memberId, ask]);
  return ask ? about : null;
}

function PresenceBadge({ presence }: { presence: Presence }) {
  const { t } = useT();
  if (presence === "connected") {
    return (
      <Badge tone="ok" size="large">
        {t("instances.connected")}
      </Badge>
    );
  }
  if (presence === "checking") {
    return (
      <span data-new="instances-checking" className="flex">
        <Badge tone="neutral" size="large">
          {t("instances.checking")}
        </Badge>
      </span>
    );
  }
  return (
    <span data-new="instances-inactive" className="flex">
      <Badge tone="neutral" size="large">
        {t("instances.inactive")}
      </Badge>
    </span>
  );
}

function SelfCard({
  self,
  served,
  grouped,
  hot,
  onOpenServer,
  onOpenDeposits,
}: {
  self: Self;
  served: SelfRoles;
  /** Without a group the card has no roles to show. */
  grouped: boolean;
  hot: boolean;
  onOpenServer: () => void;
  /** Opens this server's key deposits. Missing while there are none. */
  onOpenDeposits?: () => void;
}) {
  const { t } = useT();
  const navigate = useNavigate();
  const anomalies = useLoudAnomalies().count;
  const holders = (k: RoleKind) => served[k] ?? [];
  const states = Object.fromEntries(ROLE_KINDS.map((k) => [k, holders(k).length > 0 ? "on" : "off"])) as Record<RoleKind, RoleState>;
  const details = Object.fromEntries(
    ROLE_KINDS.map((k) => [
      k,
      holders(k).length > 0
        ? t("instances.forNames").replace("{names}", () => holders(k).map((holder) => holder.name || holder.memberId).join(", "))
        : t("instances.forNoOne"),
    ]),
  ) as Record<RoleKind, string>;

  return (
    <InstanceCard
      cardKey="self"
      name={self.name}
      kind="self"
      os={self.os}
      badges={<ThisInstanceBadge />}
      facts={<Facts items={[self.version]} />}
      figures={<ProtectionFigures domains={self.domains} anomalies={anomalies} />}
      actions={
        <>
          <span data-new-way="receiver-server" className="flex">
            <Button
              label={t("receiver.server.title")}
              labelKey="receiver.server.title"
              glyph={<IconReceiver />}
              tone="neutral"
              onClick={onOpenServer}
            />
          </span>
          {onOpenDeposits && (
            <Button
              label={t("keeper.window.title")}
              labelKey="keeper.window.title"
              glyph={<IconKey />}
              tone="neutral"
              onClick={onOpenDeposits}
            />
          )}
          <Button
            label={t("instances.open")}
            labelKey="instances.open"
            glyph={<IconEye />}
            tone="neutral"
            onClick={() => navigate("/dashboard")}
          />
        </>
      }
      index={0}
      hot={hot}
    >
      {grouped && <RoleTiles heading={t("instances.serverDoesForOthers")} states={states} details={details} />}
    </InstanceCard>
  );
}

function PeerCard({
  instance,
  peers,
  index,
  modules,
  sections,
  state,
  hot,
  onDetails,
}: {
  instance: Instance;
  peers: Instance[];
  index: number;
  modules: Modules;
  sections: RoleSection[];
  state: InstancesState;
  hot: boolean;
  onDetails: () => void;
}) {
  const { t } = useT();
  const { peer, name, address } = instance;
  const paired = !instance.needsPairing;
  const polled = peer?.enabled ?? true;
  const roles = useRoleSwitch({ instance, peers, sections, state });
  const [remoteOpen, setRemoteOpen] = useState(false);
  // An instance that answers opens in a window of its own interface. The
  // window never opens inside another window.
  const remote = paired && !instance.app && !!instance.memberId && instance.presence === "connected" && !inRemoteWindow();
  const connected = paired && !instance.app && !!instance.memberId && instance.presence === "connected";
  const about = useAbout(instance.memberId, connected);
  const aboutLine =
    about && [about.system, ABOUT_KINDS[about.kind] && t(ABOUT_KINDS[about.kind]), about.version].filter(Boolean).join(" · ");
  const tiles: Partial<Record<RoleKind, RoleState>> = { ...roles.states };
  if (!modules.zfs && !instance.roles?.byMember.zfs) delete tiles.zfs;
  // A deposit that is not current says so in place of the tile's own word,
  // and so does an instance that cannot take one.
  const deposit = instance.roles?.byMember.keeper?.state;
  const cannotKeep = unreachableToKeep(instance) ? t("keeper.tile.unreachable") : undefined;
  const keeperDetail = deposit ? (deposit !== "held" ? depositStateLabel(t, deposit) : undefined) : cannotKeep;
  // An allowed Receiver copies nothing until a destination that is on points
  // at it.
  const receiverDetail = instance.noDestination
    ? t("instances.role.noDestination")
    : instance.destinationOff
      ? t("instances.role.locationOff").replace("{name}", () => instance.destination!.name)
      : instance.shareReceiver
      ? t("instances.role.shareLocation").replaceAll("{peer}", () => instance.name)
      : undefined;
  const details = { keeper: keeperDetail, receiver: receiverDetail };

  const badges = (
    <>
      {instance.asks > 0 && (
        <Badge tone="warn" size="large">
          {t("instances.requests", instance.asks)}
        </Badge>
      )}
      {!paired ? (
        <Badge tone="warn" size="large">
          {t("pairing.pairAgain")}
          <InfoBubble tip={t("fleet.pairAgainTip")} onAccent />
        </Badge>
      ) : !polled ? (
        <Badge tone="neutral" size="large">
          {t("fleet.monitoringOff")}
        </Badge>
      ) : (
        <>
          {connected && (
            <span data-new-way="instance-route" className="inline-flex">
              <Badge tone="neutral" size="large">
                {instance.direct ? t("pairing.direct") : instance.linked ? t("pairing.viaYggdrasil") : t("pairing.viaRelay")}
              </Badge>
            </span>
          )}
          <PresenceBadge presence={instance.presence} />
        </>
      )}
    </>
  );
  const away = paired && instance.presence === "inactive";

  return (
    <InstanceCard
      cardKey={instance.key}
      name={name}
      kind={instance.app ? "phone" : "member"}
      os={peer?.lastPollOs}
      line={aboutLine || undefined}
      mark={
        instance.app ? (
          <span data-new="instances-phones" className="flex">
            <InstanceMark />
          </span>
        ) : undefined
      }
      badges={badges}
      facts={
        <Facts
          items={[
            // api.Version already starts with "v".
            !aboutLine && peer?.lastPollVersion,
            away && instance.lastSeen > 0 && t("instances.lastSeen").replace("{time}", () => relativeTime(t, instance.lastSeen)),
            peer && peer.lastPollAt > 0 && t("fleet.lastPolled").replace("{time}", relativeTime(t, peer.lastPollAt)),
            peer?.lastPollOk === false && peer.lastPollError && (
              <span className="text-statusFail">{peer.lastPollError}</span>
            ),
          ]}
        />
      }
      // A phone backs nothing up, so its card has no figures.
      figures={peer && !instance.app && <ProtectionFigures domains={peer.lastPollDomains} />}
      actions={
        <>
          {paired && !instance.app && (
            <Button label={t("fleet.details")} labelKey="fleet.details" glyph={<IconInfo />} tone="neutral" onClick={onDetails} />
          )}
          {/* A phone has no details window, so its card carries the button the window has for an instance. */}
          {paired && instance.app && <ForgetKeyButton memberId={instance.memberId} />}
          {/* A card that is away stays until it is removed, so it carries
              Remove whichever modules are on. */}
          {((modules.fleet && peer) || (instance.memberId && instance.presence !== "connected")) && (
            <RemoveInstanceButton
              instance={instance}
              onRemoved={() => {
                void state.reloadPeers();
                void state.reloadGroup();
                void state.reloadRoles();
              }}
            />
          )}
          {(remote || (address && paired && !instance.app)) && (
            <Button
              label={t("instances.open")}
              labelKey="instances.open"
              glyph={<IconEye />}
              tone="neutral"
              onClick={() => (remote ? setRemoteOpen(true) : window.open(address, "_blank", "noopener"))}
            />
          )}
        </>
      }
      index={index}
      hot={hot}
    >
      {paired && !instance.app && (
        <RoleTiles
          heading={t("instances.doesForServer").replaceAll("{peer}", () => name)}
          states={tiles}
          details={details}
          onToggle={roles.toggle}
        />
      )}
      {roles.dialogs}
      {remoteOpen && instance.memberId && (
        <RemoteWindow memberId={instance.memberId} name={name} onClose={() => setRemoteOpen(false)} />
      )}
    </InstanceCard>
  );
}

/** The sections this server backs up, in the order the app lists them. */
function backedUpSections(settings: Settings): RoleSection[] {
  const on: [RoleSection, boolean][] = [
    ["containers", settings.containersEnabled],
    ["vms", settings.vmsEnabled],
    ["files", settings.filesEnabled],
    ["flash", settings.flashEnabled],
    ["zfs", settings.zfsEnabled],
    ["config", settings.configEnabled],
  ];
  return on.filter(([, enabled]) => enabled).map(([section]) => section);
}

export function Instances() {
  const { t } = useT();
  const navigate = useNavigate();
  const [settings, setSettings] = useState<Settings | null>(null);
  const [detailsOf, setDetailsOf] = useState<string | null>(null);
  const [serverOpen, setServerOpen] = useState(false);
  const [depositsOpen, setDepositsOpen] = useState(false);
  const [addingNode, setAddingNode] = useState(false);
  const [addingZfs, setAddingZfs] = useState(false);
  const { hot, handlers } = useNetHover();
  const { nodes: ownNodes, reload: reloadNodes } = useNodes();
  const desktop = useDesktopApp();

  useEffect(() => {
    getSettings()
      .then((res) => {
        if (res.ok && res.settings) setSettings(res.settings);
      })
      .catch(() => undefined);
  }, []);

  const modules = useMemo<Modules | null>(
    () =>
      settings && {
        fleet: settings.fleetEnabled,
        receiver: settings.receiverEnabled,
        pull: settings.pullEnabled,
        zfs: settings.zfsEnabled,
      },
    [settings],
  );
  const sections = useMemo(() => (settings ? backedUpSections(settings) : []), [settings]);
  const state = useInstances(modules);
  const { servers: zfsServers, reload: reloadZfsServers } = useReplicaServers();
  const { instances, unplaced } = useMemo(() => buildInstances(state.data), [state.data]);
  // With all three modules off the page is the way into pairing and the home
  // of the nodes and ZFS servers. This instance's card stays while it has
  // nodes, since their receiving server is opened from it.
  const grouped = modules !== null && (modules.fleet || modules.receiver || modules.pull);
  const shared = useSharedRepo(grouped && !state.loading);
  const shown = grouped ? instances : [];
  const servers = shown.filter((i) => !i.app);
  const phones = shown.filter((i) => i.app);
  const zfs = modules?.zfs ?? false;
  const zfsCards = zfs ? zfsServers.length : 0;
  const nodes = useMemo(
    () => (grouped ? groupNodes(instances, zfs ? zfsServers : [], t) : []),
    [grouped, instances, zfsServers, zfs, t],
  );

  // Bookmarks and support answers carry these hashes. Pairing lives in
  // Settings, #receiver means the receiving server, and the other two mean
  // the grid.
  useEffect(() => {
    const hash = window.location.hash;
    if (hash === "#pairing") {
      navigate("/settings/pairing", { replace: true });
      return;
    }
    if (hash !== "#receiver" && hash !== "#pull" && hash !== "#fleet") return;
    if (hash === "#receiver") setServerOpen(true);
    window.history.replaceState(null, "", window.location.pathname);
  }, [navigate]);

  const opened = shown.find((i) => i.key === detailsOf);
  const { deposits } = state;
  const hasDeposits = deposits.codeSince !== "" || deposits.sent.length + deposits.kept.length + deposits.releases.length > 0;
  const hasUnplaced = unplaced.received.length + unplaced.pulls.length + unplaced.offers.length > 0;
  const below = grouped && !state.loading;
  const ownsShared = below && state.receiverServer && (shared.loaded || shared.error !== null);
  const inShared = below && shared.memberships.length > 0;
  // The hue goes on from the last card of the grid.
  const nodeIndex = 1 + servers.length + zfsCards;
  const hueAfterGrid = nodeIndex + ownNodes.length + phones.length;
  const memberHue = hueAfterGrid + (ownsShared ? 1 : 0);
  const unplacedHue = memberHue + (inShared ? 1 : 0);

  const peerCard = (inst: Instance, index: number) =>
    modules && (
      <PeerCard
        key={inst.key}
        instance={inst}
        peers={shown}
        index={index}
        modules={modules}
        sections={sections}
        state={state}
        hot={hot === inst.key}
        onDetails={() => setDetailsOf(inst.key)}
      />
    );

  // Nothing is connected, so the picture stands alone, centred in what the page leaves free.
  const empty = shown.length === 0 && ownNodes.length === 0;

  if (desktop) {
    return (
      <div className={PAGE_SHELL_RESPONSIVE}>
        <PageTitle>{t("instances.title")}</PageTitle>
        <ComputerInstances name={settings?.instanceName ?? ""} />
      </div>
    );
  }

  return (
    <div className={`${PAGE_SHELL_RESPONSIVE}${empty ? " flex-1" : ""}`}>
      <PageTitle>{t("instances.title")}</PageTitle>

      {state.loading && modules && <p className="text-sm text-stone-textMuted">{t("dashboard.checking")}</p>}
      {state.errors.map((error) => (
        <p key={error} className="text-sm text-statusFail wrap-break-word">
          {error}
        </p>
      ))}

      {modules && !state.loading && (
        <div className={`@container flex flex-col gap-4 glim-content-fade${empty ? " flex-1" : ""}`} {...handlers}>
          {grouped && state.self && nodes.length > 0 && (
            <div className="glim-card px-3 py-3 md:px-5 md:py-4 [--net-ground:var(--stone-surface)]">
              <NetPicture selfName={state.self.name} nodes={nodes} hot={hot} />
            </div>
          )}
          {/* Cards side by side are as tall as the tallest of the grid, so
              their actions line up. A second column fits from two minimum
              widths and the gap on, 73rem; in one column each card is as tall
              as what it holds. */}
          <div
            data-new="instances-card-size"
            className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,36rem),1fr))] gap-4 @min-[73rem]:auto-rows-fr"
          >
            {(grouped || ownNodes.length > 0) && state.self && (
              <SelfCard
                self={state.self}
                served={state.selfRoles}
                grouped={grouped}
                hot={hot === "self"}
                onOpenServer={() => setServerOpen(true)}
                onOpenDeposits={hasDeposits ? () => setDepositsOpen(true) : undefined}
              />
            )}
            {servers.map((inst, i) => peerCard(inst, i + 1))}
            {modules.zfs && <ZFSServerCards replicas={state.data.replicas} firstIndex={servers.length + 1} hot={hot} />}
            <NodeCards nodes={ownNodes} firstIndex={nodeIndex} onChanged={() => void reloadNodes()} />
            {phones.map((inst, i) => peerCard(inst, nodeIndex + ownNodes.length + i))}
          </div>
          <FortressAppsSection hueStart={hueAfterGrid} />
          {empty && (
            <div className="flex flex-1 items-center justify-center">
              <EmptyState nested glyph={<EmptyArt name="connections" />} title={t("instances.emptyTitle")} />
            </div>
          )}
        </div>
      )}

      {ownsShared && <SharedRepoCard shared={shared} hueIndex={hueAfterGrid} />}
      {inShared && <SharedMembershipsCard shared={shared} hueIndex={memberHue} />}
      {below && hasUnplaced && <UnplacedCard unplaced={unplaced} state={state} hueIndex={unplacedHue} />}

      {opened && modules && (
        <PeerDetails
          instance={opened}
          peers={shown}
          modules={modules}
          sections={sections}
          state={state}
          onClose={() => setDetailsOf(null)}
        />
      )}
      {serverOpen && (
        <ReceiverServerWindow
          t={t}
          onClose={() => {
            setServerOpen(false);
            void state.reloadServer();
          }}
        />
      )}
      {depositsOpen && <KeyDepositWindow state={state} onClose={() => setDepositsOpen(false)} />}
      {addingNode && (
        <AddNodeWindow
          onClose={() => setAddingNode(false)}
          onChanged={() => void reloadNodes()}
          onZfs={
            modules?.zfs
              ? () => {
                  setAddingNode(false);
                  setAddingZfs(true);
                }
              : undefined
          }
        />
      )}
      {addingZfs && (
        <AddReplicaServerDialog
          onClose={() => setAddingZfs(false)}
          onSaved={() => {
            setAddingZfs(false);
            reloadZfsServers();
          }}
        />
      )}
      {modules && !state.loading && (
        <PageActions>
          <span data-new="instances-add-node" data-new-way="add-node" className="flex">
            <PageAction label={t("instances.add")} glyph={<IconAdd />} onClick={() => setAddingNode(true)} />
          </span>
          <span data-new="instances-pair" className="flex">
            <PageAction primary label={t("pairing.title")} glyph={<IconLink />} onClick={() => navigate("/settings/pairing")} />
          </span>
        </PageActions>
      )}
    </div>
  );
}
