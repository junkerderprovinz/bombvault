// The page of one storage location: what it is, how it is reached, and every
// setting that belongs to the place as a whole. A location is read from one of
// four kinds of object, and a card shows only where its object has something
// to say.
import { useEffect, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";

import type { MenuAction } from "../components/backups/ActionMenu";
import { MoreMenu } from "../components/backups/MoreMenu";
import { BackButton } from "../components/BackButton";
import { Badge } from "../components/Badge";
import { Button } from "../components/Button";
import { ConfirmButton } from "../components/ConfirmButton";
import { IconForward } from "../components/glyphs";
import { InfoBubble } from "../components/InfoBubble";
import { IconPencil, IconTrash } from "../components/navGlyphs";
import { PageTitle } from "../components/PageTitle";
import { providerName } from "../components/destinations/providers";
import { ConnectionCard } from "../components/storage/ConnectionCard";
import { ConnectionWindow } from "../components/storage/ConnectionWindow";
import { CopyCard } from "../components/storage/CopyCard";
import { CopyDecision } from "../components/storage/CopyDecision";
import { CredentialsCard } from "../components/storage/CredentialsCard";
import { DirectCard } from "../components/storage/DirectCard";
import { KeepCard } from "../components/storage/KeepCard";
import { MoveWindow } from "../components/storage/MoveWindow";
import { OwnFoldersCard } from "../components/storage/OwnFoldersCard";
import { LocationMark } from "../components/storage/LocationMark";
import { ProtectionCard } from "../components/storage/ProtectionCard";
import { RcloneConfCard } from "../components/storage/RcloneConfCard";
import { RemovalWindow } from "../components/storage/RemovalWindow";
import { AdoptCard, RulesCard } from "../components/storage/RulesCard";
import { useLocationEdit } from "../components/storage/useLocationEdit";
import { TestButton, VerdictLine } from "../components/TestButton";
import {
  listStorageLocations,
  startOverAtLocation,
  testOffsiteTarget,
  testPrimaryRemote,
  type OffsiteDomain,
  type OkEnvelope,
  type StorageLocation,
} from "../lib/api";
import { waitingDomains } from "../lib/copyDecision";
import { useT } from "../lib/i18n";
import { REFUSAL_KEYS, REPO_GONE, offsiteVerdict } from "../lib/offsiteVerdict";
import { PAGE_SHELL_RESPONSIVE } from "../lib/pageShell";
import { useProgress } from "../lib/progress";
import { objectId } from "../lib/storageFlow";
import { DOMAIN_LABEL, amountText, credentialKind, locationRoute, ownFolderSection, rcloneRemote, usedByText } from "../lib/storageLocations";
import { eraseKey, liveRun, moveKey, moveText } from "../lib/storageRuns";
import { settingsOwned, type LocationRecords } from "../lib/storageWrites";
import { useProviderForm } from "../lib/useProviders";
import { storageLocationsChanged, useStorageLocation } from "../lib/useStorageLocations";
import { useTestVerdict, type Verdict } from "../lib/useTestVerdict";
import { CardFoot, hueCounter } from "./settings/shared";

type Probe = () => Promise<OkEnvelope & { reachable?: boolean; initialized?: boolean }>;

/**
 * connectionProbe is the test that reaches this location, or null where the
 * server has none: a folder on this host needs no test, and a named repository
 * has no route for one. A destination is reached through the repository of one
 * of its sections.
 */
function connectionProbe(location: StorageLocation): Probe | null {
  const copy = location.sections.find((section) => section.use === "copy" && section.targetId);
  if (copy?.targetId) {
    const id = copy.targetId;
    return () => testOffsiteTarget(id);
  }
  if (location.object === "path" && location.backend !== "local" && location.sections.length > 0) {
    const { domain } = location.sections[0];
    return () => testPrimaryRemote(domain);
  }
  return null;
}

function Back() {
  const { t } = useT();
  return <BackButton to="/storage" label={t("storage.title")} />;
}

function Location({
  location,
  records,
  onMoved,
}: {
  location: StorageLocation;
  records: LocationRecords;
  onMoved: (domains: OffsiteDomain[]) => void;
}) {
  const { t, lang } = useT();
  const navigate = useNavigate();
  const edit = useLocationEdit(location, records);
  const form = useProviderForm(location.provider);
  const provider = form?.provider;
  const probe = connectionProbe(location);
  const [changing, setChanging] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [moving, setMoving] = useState(false);
  const progress = useProgress();

  const test = useTestVerdict(location.id, t("offsite.testFailed"));
  const [testedGone, setTestedGone] = useState(false);
  // Holds back what the server said until the location is read again after a
  // start over.
  const [startedOver, setStartedOver] = useState(false);
  if (startedOver && !location.gone) setStartedOver(false);
  const gone = testedGone || (!!location.gone && !startedOver);
  const refusal = location.refused ? REFUSAL_KEYS[location.refused] : undefined;
  const nextHue = hueCounter();

  async function check(p: Probe): Promise<Verdict> {
    const r = await p();
    setTestedGone(r.code === REPO_GONE);
    return offsiteVerdict(r, t);
  }

  function startOver() {
    void test.run(async () => {
      const r = await startOverAtLocation(location.id);
      if (!r.ok) return { ok: false, reason: r.error ?? t("offsite.testFailed") };
      setTestedGone(false);
      setStartedOver(true);
      storageLocationsChanged();
      return probe ? check(probe) : { ok: true, note: t("storage.startedOver") };
    });
  }

  const local = location.backend === "local";
  const what = provider ? providerName(provider, t) : t(local ? "storage.localFolder" : "source.offsite");
  const kind = location.object === "path" ? null : credentialKind(location.backend);
  const remote = location.backend === "rclone" ? rcloneRemote(location.where) : null;
  const takesCopies = location.object === "destination" || location.object === "target";
  const direct = takesCopies && location.sections.some((section) => section.use === "home" && section.targetId && section.repoId);
  const primary = settingsOwned(location) ? location.sections.find((section) => section.primary) : undefined;
  const changeable = location.object === "destination" && form !== undefined;
  const amount = amountText(t, location.capacity);
  const actions: MenuAction[] = [];
  if (changeable) {
    actions.push({ id: "connection", label: t("storage.conn.change"), glyph: <IconPencil />, onSelect: () => setChanging(true) });
  }
  // A target set up for one section has no row per section, so its copy
  // moves from the menu.
  const own = location.object === "target" ? location.sections.find((section) => section.use === "copy" && section.targetId) : undefined;
  const moveRun = own?.targetId ? liveRun(progress, moveKey(own.targetId)) : null;
  const erasing = liveRun(progress, eraseKey(objectId(location))) !== null;
  if (own && !moveRun) {
    actions.push({ id: "move", label: t("storage.move.action"), glyph: <IconForward />, onSelect: () => setMoving(true) });
  }
  if (!erasing) {
    actions.push({ id: "remove", label: t("storage.remove.action"), glyph: <IconTrash />, onSelect: () => setRemoving(true) });
  }

  return (
    <>
      <PageTitle back="/storage">{location.name}</PageTitle>
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-3">
          <span className="flex flex-none items-center gap-2">
            <Back />
            <LocationMark location={location} size="head" />
          </span>
          {/* On a phone the name takes a line of its own, so the actions under
              it start where it starts. */}
          <div className="flex min-w-0 flex-1 basis-64 flex-col gap-0.5 max-md:basis-full">
            <span className="min-w-0 text-status font-semibold text-stone-text text-start wrap-anywhere max-md:hidden">{location.name}</span>
            <span className="flex flex-wrap items-center gap-x-1.5 text-sm text-stone-textMuted">
              <span>
                {what} · {usedByText(t, lang, location)}
              </span>
              {primary && (
                <InfoBubble tip={t("storage.primaryNote").replace("{domain}", () => t(DOMAIN_LABEL[primary.domain]))} />
              )}
            </span>
          </div>
          <div className="flex min-w-0 max-w-full flex-wrap items-center justify-end gap-3 max-md:justify-start">
            {/* An empty amount would still take a gap and push the row in. */}
            {!location.enabled ? (
              <Badge tone="neutral">{t("storage.off")}</Badge>
            ) : (
              amount && <span className="text-sm tabular-nums text-stone-textSub">{amount}</span>
            )}
            {actions.length > 0 && (
              <span data-new="location-remove" className="flex">
                <MoreMenu label={location.name} actions={actions} newId="location-single-action" />
              </span>
            )}
            {probe && (
              <TestButton
                label={t("offsite.test")}
                labelKey="offsite.test"
                test={test}
                onClick={() => void test.run(() => check(probe))}
              />
            )}
            {gone && !test.running && (
              <ConfirmButton
                label={t("storage.startOver")}
                labelKey="storage.startOver"
                question={t("storage.startOverAsk")}
                warning={t("storage.startOverWarn")}
                tone="neutral"
                onConfirm={startOver}
              />
            )}
          </div>
        </div>
        <VerdictLine verdict={test.verdict ?? (gone ? { ok: false, reason: t("placementCode.repoGone") } : refusal ? { ok: false, reason: t(refusal) } : null)} />
        {waitingDomains([location]).map((domain) => (
          <CopyDecision key={domain} domain={domain} />
        ))}
        {(erasing || moveRun) && (
          <p className="text-sm text-accentText" role="status">
            {moveRun ? moveText(t, moveRun) : t("storage.remove.erasingNow")}
          </p>
        )}
      </div>

      {changing && form && <ConnectionWindow edit={edit} form={form} onClose={() => setChanging(false)} />}
      {moving && own?.targetId && (
        <MoveWindow location={location} domain={own.domain} targetId={own.targetId} onClose={() => setMoving(false)} />
      )}
      {removing && <RemovalWindow location={location} onClose={() => setRemoving(false)} onRemoved={() => navigate("/storage", { replace: true })} />}

      {location.object === "destination" && <OwnFoldersCard location={location} hueIndex={nextHue()} />}
      {direct && <DirectCard location={location} hueIndex={nextHue()} />}
      <ConnectionCard edit={edit} onChange={changeable ? () => setChanging(true) : undefined} onMoved={onMoved} hueIndex={nextHue()} />
      {kind && <CredentialsCard edit={edit} kind={kind} hueIndex={nextHue()} />}
      {remote && <RcloneConfCard remote={remote} hueIndex={nextHue()} />}
      {/* A folder on this host can only have an earlier protection switched
          off, and copies kept there can be accepted without one. */}
      {(local ? location.protection.immutable || takesCopies : location.object !== "path") && (
        <ProtectionCard edit={edit} provider={provider} hueIndex={nextHue()} />
      )}
      {takesCopies && <CopyCard edit={edit} hueIndex={nextHue()} />}
      {location.retention && <KeepCard edit={edit} retention={location.retention} hueIndex={nextHue()} />}
      {(records.destination?.adoptable?.length ?? 0) > 0 && <AdoptCard edit={edit} hueIndex={nextHue()} />}
      {location.object !== "target" && <RulesCard edit={edit} hueIndex={nextHue()} />}
    </>
  );
}

function LocationView({ id }: { id: string }) {
  const { t } = useT();
  const navigate = useNavigate();
  const { location, records, status, retry } = useStorageLocation(id);
  const moved = useRef<OffsiteDomain[]>([]);

  // A folder on this host is a location by its place, so once its last
  // section has moved, at once or after its backups were checked there, the
  // page has no location left. It follows the sections to where they went,
  // or to the overview when they split up.
  useEffect(() => {
    if (status !== "missing" || moved.current.length === 0) return;
    const domains = moved.current;
    moved.current = [];
    void (async () => {
      const res = await listStorageLocations().catch(() => null);
      const locations = res?.ok ? (res.locations ?? []) : [];
      const homes = new Set(domains.map((domain) => locations.find((l) => ownFolderSection(l, domain))?.id));
      const [only] = homes;
      navigate(homes.size === 1 && only ? locationRoute(only) : "/storage", { replace: true });
    })();
  }, [status, navigate]);

  if (location) return <Location location={location} records={records} onMoved={(domains) => (moved.current = domains)} />;
  return (
    <>
      <PageTitle back="/storage">{t("storage.title")}</PageTitle>
      <Back />
      {status === "missing" ? (
        <p className="text-sm text-stone-textSub">{t("storage.gone")}</p>
      ) : status === "failed" ? (
        <div className="flex flex-col gap-2">
          <p className="text-sm text-statusWarn">{t("storage.loadFailed")}</p>
          <CardFoot>
            <Button label={t("anomaly.retry")} labelKey="anomaly.retry" onClick={retry} />
          </CardFoot>
        </div>
      ) : (
        <p className="text-sm text-stone-textSub">{t("dashboard.checking")}</p>
      )}
    </>
  );
}

export function StorageLocationPage() {
  const { id = "" } = useParams();
  return (
    <div className={PAGE_SHELL_RESPONSIVE}>
      {/* Keyed on the id, so one location's drafts and verdicts never show on another. */}
      <LocationView key={id} id={id} />
    </div>
  );
}
