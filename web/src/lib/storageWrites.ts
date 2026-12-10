// Saving a storage location's settings. A location is read from one of four
// kinds of object, and each kind is written through its own route, so what a
// location can change depends on what it is.

import {
  acceptDeleteRisk,
  getSettings,
  listDestinations,
  listOffsiteTargets,
  putSettings,
  renameStorageLocation,
  saveFolderCard,
  updateDestination,
  updateDestinationConnection,
  updateOffsiteTarget,
  updateRepo,
  type Compression,
  type Destination,
  type DestinationConnectionEdit,
  type FollowedSetting,
  type OffsiteTarget,
  type OkEnvelope,
  type RetentionKeep,
  type SaveWarning,
  type StorageLocation,
  type StorageLocationSection,
} from "./api";
import { credentialKind, isOwnFolder } from "./storageLocations";

/** The records behind a location that its routes want sent back whole. */
export interface LocationRecords {
  destination?: Destination;
  targets: OffsiteTarget[];
}

export interface LocationPatch {
  name?: string;
  enabled?: boolean;
  compression?: Compression;
  offPremises?: boolean;
  storageClass?: string;
  immutable?: boolean;
  retention?: RetentionKeep;
  limitUpload?: number;
  limitDownload?: number;
  connections?: number;
  credsRef?: string;
  /** Accepts that the location cannot refuse a delete. */
  riskAccepted?: boolean;
}

export type LocationSetting = keyof LocationPatch;

/** The most connections a location takes, restic.MaxConnections on the server. */
export const MAX_CONNECTIONS = 32;

export type SaveAnswer = OkEnvelope & { warnings?: SaveWarning[] };

const DESTINATION: LocationSetting[] = [
  "name", "enabled", "compression", "offPremises", "immutable", "retention", "limitUpload", "limitDownload", "connections", "riskAccepted",
];
const TARGET: LocationSetting[] = ["name", "enabled", "compression", "immutable", "retention", "limitUpload", "limitDownload", "connections", "riskAccepted"];
const REPO: LocationSetting[] = ["name", "enabled", "compression", "offPremises", "immutable", "connections"];

function idOf(location: StorageLocation): string {
  return location.id.slice(location.id.indexOf(":") + 1);
}

function ownTarget(location: StorageLocation, records: LocationRecords): OffsiteTarget | undefined {
  return records.targets.find((target) => target.id === idOf(location));
}

/** The S3 storage class a location writes with, "" for the provider's own.
 *  Undefined where the location's object carries none. */
export function storageClassOf(location: StorageLocation, records: LocationRecords): string | undefined {
  if (location.object === "destination") return records.destination?.storageClass;
  return ownTarget(location, records)?.storageClass;
}

/** settingsOwned reports whether the location is the copy a domain's off-site
 *  settings describe. Those settings rewrite its target on every save, except
 *  for its keep-policy, its name and an accepted risk. */
export function settingsOwned(location: StorageLocation): boolean {
  return location.object === "target" && location.sections.some((section) => section.primary);
}

/** writable lists the settings the server lets this location change. */
export function writable(location: StorageLocation, records: LocationRecords): Set<LocationSetting> {
  const s3 = location.backend === "s3";
  const withCredentials = credentialKind(location.backend) !== null;
  switch (location.object) {
    case "destination":
      if (!records.destination) return new Set();
      return new Set(s3 ? [...DESTINATION, "storageClass"] : DESTINATION);
    case "target":
      if (!ownTarget(location, records)) return new Set();
      if (settingsOwned(location)) return new Set(["name", "retention", "riskAccepted"]);
      return new Set([...TARGET, ...(s3 ? (["storageClass"] as const) : []), ...(withCredentials ? (["credsRef"] as const) : [])]);
    case "repo":
      return new Set(withCredentials ? [...REPO, "credsRef"] : REPO);
    case "path":
      return new Set(["name", "retention"]);
  }
}

function keepColumns(keep: RetentionKeep) {
  return {
    retentionKeepLast: keep.keepLast,
    retentionKeepDaily: keep.keepDaily,
    retentionKeepWeekly: keep.keepWeekly,
    retentionKeepMonthly: keep.keepMonthly,
    retentionKeepYearly: keep.keepYearly,
  };
}

// The routes below take a record back whole, so a save starts from the stored
// one: the page reads its records again only after the save before it lands.
async function storedTarget(id: string | undefined): Promise<OffsiteTarget | undefined> {
  return (await listOffsiteTargets()).targets?.find((target) => target.id === id);
}

async function storedDestination(id: string): Promise<Destination | undefined> {
  return (await listDestinations()).destinations?.find((destination) => destination.id === id);
}

/** saveLocation writes the patch through the route of the object the location
 *  is read from. */
export async function saveLocation(location: StorageLocation, patch: LocationPatch): Promise<SaveAnswer> {
  // The acceptance has a route of its own, so no save of the record behind
  // the location can take it back.
  if (patch.riskAccepted !== undefined) return acceptDeleteRisk(location.id, patch.riskAccepted);
  const id = idOf(location);
  switch (location.object) {
    case "destination": {
      const destination = await storedDestination(id);
      if (!destination) return { ok: false };
      const { name, storageClass, immutable } = destination;
      return updateDestination(id, { name, storageClass, immutable, ...patch });
    }
    case "target": {
      const target = await storedTarget(id);
      if (!target) return { ok: false };
      const { retention, ...rest } = patch;
      return updateOffsiteTarget(id, { ...target, ...rest, ...(retention ? keepColumns(retention) : {}) });
    }
    case "repo":
      return updateRepo(id, patch);
    case "path": {
      if (patch.name !== undefined) return renameStorageLocation(location.id, patch.name);
      if (!patch.retention) return { ok: false };
      return saveFolderCard(location.id, patch.retention);
    }
  }
}

/** saveConnection changes how a destination is reached. The server tries the
 *  changed connection first and answers with a code when it refuses. */
export function saveConnection(location: StorageLocation, change: DestinationConnectionEdit): Promise<SaveAnswer> {
  return updateDestinationConnection(idOf(location), change);
}

/** What a section can hold for itself instead of taking the location's value. */
export interface SectionPatch {
  retention?: RetentionKeep;
  compression?: Compression;
}

export type SectionSetting = keyof SectionPatch;

/**
 * sectionSettings lists what the server lets a section hold for itself. A
 * target made from a destination has its own keep-policy and compression; the
 * copy a domain's off-site settings describe takes its compression from those.
 * A section's own folder, wherever it lies, and a named repository it writes
 * to can have a local keep-policy of its own.
 */
export function sectionSettings(
  location: StorageLocation,
  records: LocationRecords,
  section: StorageLocationSection
): SectionSetting[] {
  if (location.object === "destination") {
    if (isOwnFolder(section)) return ["retention"];
    const derived = section.use === "copy" && records.targets.some((t) => t.id === section.targetId);
    if (!derived) return [];
    return section.primary ? ["retention"] : ["retention", "compression"];
  }
  const home = (location.object === "path" || location.object === "repo") && section.use === "home";
  return home ? ["retention"] : [];
}

export async function saveSection(location: StorageLocation, section: StorageLocationSection, patch: SectionPatch): Promise<SaveAnswer> {
  if (location.object === "destination" && !isOwnFolder(section)) {
    const target = await storedTarget(section.targetId);
    if (!target) return { ok: false };
    const { retention, ...rest } = patch;
    return updateOffsiteTarget(target.id, { ...target, ...rest, ...(retention ? keepColumns(retention) : {}) });
  }
  if (!patch.retention) return { ok: false };
  const read = await getSettings();
  if (!read.ok) return read;
  return putSettings({ ...read.settings, ownRetention: { ...read.settings.ownRetention, [section.domain]: patch.retention } });
}

/** followLocation gives a section the location's value for each of `settings` back. */
export async function followLocation(
  location: StorageLocation,
  section: StorageLocationSection,
  settings: FollowedSetting[]
): Promise<SaveAnswer> {
  if (location.object === "destination" && !isOwnFolder(section)) {
    const target = await storedTarget(section.targetId);
    if (!target) return { ok: false };
    return updateOffsiteTarget(target.id, target, undefined, settings);
  }
  const read = await getSettings();
  if (!read.ok) return read;
  const ownRetention = { ...read.settings.ownRetention };
  delete ownRetention[section.domain];
  return putSettings({ ...read.settings, ownRetention });
}
