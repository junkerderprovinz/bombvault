import { Selector, type SelectorItem } from "../Selector";
import { LocationButtons } from "../storage/LocationButtons";
import type { SelectOption } from "../SelectField";
import type { Destination, PlacementDomain, PlacementOptions, PlacementView } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { useDesktopApp } from "../../lib/usePlatform";
import { useStorageLocations } from "../../lib/useStorageLocations";
import { homeOptionLabel, lockHint, placementButtons, viewHomeLabel } from "../../lib/placement";
import { HomeSelect } from "./HomeSelect";

export interface PlacementBarProps {
  domain: PlacementDomain;
  context: "item" | "default" | "draft";
  view: PlacementView;
  options: PlacementOptions;
  local: string;
  /** Destinations with no target in this domain yet. */
  destinations: Destination[];
  disabled?: boolean;
  onLocal: (on: boolean) => void;
  onTarget: (targetId: string, on: boolean) => void;
  onDestination: (destinationId: string) => void;
  /** Picks among several local repositories. */
  onHome: (repoId: string) => void;
}

const LOCAL = "local";
const DESTINATION = "destination:";
const REMOTE_HOME = "home:";

// withStored keeps a stored value that is switched off or unknown in the list,
// marked and not selectable, so the field never pretends the item is elsewhere.
function withStored(list: SelectOption<string>[], value: string, label: string): SelectOption<string>[] {
  return list.some((o) => o.value === value) ? list : [...list, { value, label, disabled: true }];
}

/**
 * PlacementBar is one row of buttons: Local and every target. A lit button
 * gets the backups, Local or the first lit target as the place they are
 * written to and every other lit one as a copy.
 */
export function PlacementBar({
  view,
  options,
  local,
  destinations,
  disabled,
  onLocal,
  onTarget,
  onDestination,
  onHome,
}: PlacementBarProps) {
  const { t } = useT();
  const desktopApp = useDesktopApp();
  const b = placementButtons(view, options);
  const home = viewHomeLabel(t, local, view, options);
  const fixed = view.locked ? lockHint(t, "home-fixed", home) : undefined;
  const items: SelectorItem[] = [
    { id: LOCAL, label: local, title: b.local ? fixed : undefined },
    ...options.targets.map((x) => ({
      id: x.id,
      label: x.enabled ? x.name : t("placement.off").replace("{name}", () => x.name),
      disabled: !x.enabled && !b.ticked.includes(x.id),
      title: x.id === b.home ? fixed : x.hint === "creds-differ" ? t("placement.credsDiffer") : undefined,
    })),
    ...destinations.map((d) => ({ id: DESTINATION + d.id, label: d.name })),
  ];
  if (view.repoKind === "remote") {
    items.push({ id: REMOTE_HOME + view.repo, label: home, disabled: true, title: lockHint(t, "own-credentials", home) });
  }
  const active = new Set<string>(b.ticked);
  if (b.local) active.add(LOCAL);
  if (view.repoKind === "remote") active.add(REMOTE_HOME + view.repo);
  const localHomes = options.homes.map((h) => ({ value: h.id, label: homeOptionLabel(t, local, h) }));
  const press = (id: string) => {
    if (id === LOCAL) onLocal(!b.local);
    else if (id.startsWith(DESTINATION)) onDestination(id.slice(DESTINATION.length));
    else if (!id.startsWith(REMOTE_HOME)) onTarget(id, !active.has(id));
  };
  return (
    <div className="flex min-w-0 flex-col gap-2">
      {desktopApp ? (
        <MarkedButtons items={items} destinations={destinations} active={active} disabled={disabled} onPress={press} />
      ) : (
        <Selector items={items} label={t("placement.title")} select="many" inline active={active} disabled={disabled} onChange={press} />
      )}
      {b.local && localHomes.length > 1 && (
        <HomeSelect
          label={t("placement.storedOn")}
          value={view.repo}
          options={withStored(localHomes, view.repo, home)}
          locked={view.locked}
          disabled={disabled}
          onCommit={onHome}
        />
      )}
    </div>
  );
}

/** MarkedButtons are the desktop app's form of the bar: plain buttons side by
 *  side, each with the logo or glyph of the storage location behind it. */
function MarkedButtons({
  items,
  destinations,
  active,
  disabled,
  onPress,
}: {
  items: SelectorItem[];
  destinations: Destination[];
  active: ReadonlySet<string>;
  disabled?: boolean;
  onPress: (id: string) => void;
}) {
  const { t } = useT();
  const { locations } = useStorageLocations();
  const mark = (id: string) => {
    if (id === LOCAL) return { provider: "", kind: "local" as const };
    if (id.startsWith(DESTINATION)) return { provider: destinations.find((d) => DESTINATION + d.id === id)?.provider ?? "", kind: "offsite" as const };
    const location = locations.find((l) => l.sections.some((section) => section.targetId === id));
    return { provider: location?.provider ?? "", kind: "offsite" as const };
  };
  return (
    <LocationButtons
      label={t("placement.title")}
      items={items.map((item) => ({ id: item.id, label: item.label, mark: mark(item.id), disabled: item.disabled, title: item.title }))}
      active={active}
      disabled={disabled}
      onPress={onPress}
    />
  );
}
