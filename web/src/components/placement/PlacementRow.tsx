import { Badge } from "../Badge";
import { useState } from "react";
import { Link } from "react-router-dom";
import { Button } from "../Button";
import { IconRefresh } from "../glyphs";
import { InfoBubble } from "../InfoBubble";
import {
  previewItemPlacement,
  type DroppedTarget,
  type ItemRef,
  type OkEnvelope,
  type PlacementChange,
  type PlacementView,
  type SendToOption,
  type UploadEstimate,
} from "../../lib/api";
import { useT, type TranslationKey } from "../../lib/i18n";
import { placeNames } from "../../lib/ownChoice";
import {
  addsTargets,
  defaultView,
  followLine,
  formatList,
  newTargetRefused,
  noCopyNow,
  stepForHome,
  stepForLocal,
  stepForNewTarget,
  stepForReset,
  stepForTarget,
  viewHomeLabel,
  type FollowLine,
  type PlacementStep,
} from "../../lib/placement";
import { blockedText, tickDestination, useNewDestinations } from "../../lib/placementButtons";
import { placementErrorText } from "../../lib/placementCodes";
import { placementChanged } from "../../lib/placementEvents";
import { useToast } from "../../lib/toast";
import { useConfirm } from "../../lib/useConfirm";
import { useLocalName } from "../../lib/useLocalName";
import { usePlacementOptions } from "../../lib/usePlacementOptions";
import { droppedText, usePlacementSave } from "../../lib/usePlacementSave";
import { AskArt } from "../askArt";
import { DirectRepoDialog } from "./DirectRepoDialog";
import { PlacementBar } from "./PlacementBar";
import { PlacementStatus } from "./PlacementStatus";

const FOLLOW_KEYS: Record<Exclude<FollowLine, "home-set">, TranslationKey> = {
  follows: "placement.followsDefault",
  "own-copies": "placement.ownCopies",
  "copies-follow": "placement.copiesFollow",
};

/** UploadLines is what a question about new copies names per target. */
export function UploadLines({ added }: { added: UploadEstimate[] }) {
  const { t, lang } = useT();
  const uncheckable = [...new Set(added.flatMap((a) => a.uncheckable))];
  return (
    <div className="flex flex-col gap-1 text-sm text-stone-textSub">
      {added.map((a) => (
        <p key={a.targetId}>
          {t("placement.uploadLine").replace("{target}", () => a.name).replace("{n}", String(a.snapshots))}
        </p>
      ))}
      {uncheckable.length > 0 && (
        <p>{t("placement.uncheckable").replace("{list}", () => formatList(lang, uncheckable))}</p>
      )}
      <p>{t("placement.uploadCost")}</p>
    </div>
  );
}

export function PlacementRow({
  item,
  name,
  view,
  onView,
}: {
  item: ItemRef;
  name: string;
  view: PlacementView;
  onView: (next: PlacementView) => void;
}) {
  const { t, lang } = useT();
  const local = useLocalName(item.domain);
  const { options, error } = usePlacementOptions(item.domain);
  const { shown, shake, save } = usePlacementSave(item, view, onView);
  const { confirm, confirmDialog } = useConfirm();
  const { push } = useToast();
  const destinations = useNewDestinations(item.domain, options);
  const [direct, setDirect] = useState<{ target: SendToOption; skip: string[] } | null>(null);
  const [asking, setAsking] = useState(false);

  async function uploadsAgreed(change: PlacementChange): Promise<boolean> {
    let res: OkEnvelope & { added?: UploadEstimate[] };
    try {
      res = await previewItemPlacement(item, change);
    } catch (err) {
      res = { ok: false, error: err instanceof Error ? err.message : undefined };
    }
    // Without an estimate the question is all that stands between the click and
    // a whole history going up, so it is asked with the reason instead.
    if (!res.ok) {
      const extra = (
        <div className="flex flex-col gap-1 text-sm text-stone-textSub">
          <p>{placementErrorText(t, lang, res, "settings.error")}</p>
          <p>{t("placement.uploadCost")}</p>
        </div>
      );
      return confirm(t("placement.uploadUnknown").replace("{name}", () => name), { picture: <AskArt name="upload" />, extra, cancelTone: "neutral" });
    }
    const added = (res.added ?? []).filter((a) => a.snapshots > 0);
    if (added.length === 0) return true;
    const intro = t("placement.uploadIntro").replace("{name}", () => name);
    return confirm(intro, { picture: <AskArt name="upload" />, extra: <UploadLines added={added} />, cancelTone: "neutral" });
  }

  /** Asks before an entry follows its section's default again, saying where
   *  its backups go then and what that drops or uploads. */
  async function follow() {
    const step = stepForReset(shown);
    if (!options || step.kind !== "save") return;
    setAsking(true);
    try {
      const preview: OkEnvelope & { added?: UploadEstimate[]; dropped?: DroppedTarget[] } = await previewItemPlacement(
        item,
        step.change
      ).catch((e: unknown) => ({ ok: false, error: e instanceof Error ? e.message : undefined }));
      const after = shown.locked ? { ...shown, skip: options.default.skip } : defaultView(options.default, options);
      const names = placeNames(t, after, options);
      const goes = names.length > 0 ? formatList(lang, names) : local;
      const added = (preview.added ?? []).filter((a) => a.snapshots > 0);
      const dropped = preview.dropped ?? [];
      const extra = (!preview.ok || dropped.length > 0 || added.length > 0) && (
        <div className="flex flex-col gap-1 text-sm text-stone-textSub">
          {!preview.ok && <p>{placementErrorText(t, lang, preview, "settings.error")}</p>}
          {dropped.map((d) => (
            <p key={d.targetId}>{droppedText(t, d)}</p>
          ))}
          {added.length > 0 && <UploadLines added={added} />}
        </div>
      );
      const question = t("placement.followAsk").replace("{name}", () => name).replace("{places}", () => goes);
      const yes = await confirm(question, {
        picture: <AskArt name="move" />,
        extra: extra || undefined,
        confirmLabel: t("placement.follow"),
        confirmLabelKey: "placement.follow",
        cancelTone: "neutral",
      });
      if (!yes) return;
    } finally {
      setAsking(false);
    }
    save(step.change, step.optimistic);
  }

  async function run(step: PlacementStep) {
    if (step.kind === "none") return;
    if (step.kind === "blocked") {
      push(blockedText(t, step, options ? viewHomeLabel(t, local, shown, options) : local), "warn");
      return;
    }
    if (step.kind === "direct") {
      setDirect({ target: step.target, skip: step.skip ?? ["*"] });
      return;
    }
    // The bar stays put until the question is answered: a second choice would
    // take the dialog over and leave the first one hanging.
    setAsking(true);
    try {
      const home = step.confirmHome;
      if (home !== null) {
        const question = t("placement.confirmHome").replace("{name}", () => name).replace("{home}", () => home);
        const yes = await confirm(question, {
          picture: <AskArt name="move" />,
          confirmLabel: t("placement.saveHome"),
          confirmLabelKey: "placement.saveHome",
          cancelTone: "neutral",
        });
        if (!yes) return;
      }
      if (addsTargets(shown, step.change) && !(await uploadsAgreed(step.change))) return;
    } finally {
      setAsking(false);
    }
    save(step.change, step.optimistic);
  }

  async function addDestination(id: string) {
    if (!options) return;
    const refused = newTargetRefused(shown);
    if (refused) return void run(refused);
    setAsking(true);
    const made = await tickDestination(id, item.domain);
    setAsking(false);
    if ("error" in made) {
      push(placementErrorText(t, lang, made.error, "settings.error"), "fail");
      return;
    }
    void run(stepForNewTarget(made.targetId, shown, options));
  }

  const unreadable = shown.unreadable || options?.unreadable === true || (options === null && error !== null);
  const line = followLine(shown);
  // An item fixed on a remote repository is never copied and cannot move, so
  // a line about its copies and a Reset would only mislead.
  const copiesLine = !(shown.locked && shown.repoKind === "remote");
  const warn = options ? noCopyNow(shown, options) : [];

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-start gap-2 flex-wrap">
        <span className="flex items-center gap-1 pt-1.5 text-xs text-stone-textSub shrink-0">
          {t("placement.title")}
          <InfoBubble tip={t("placement.titleHint")} />
        </span>
        {unreadable ? (
          <Badge tone="warn" size="small">{t("placement.unreadable")}</Badge>
        ) : (
          options && (
            // Beside the label a phone leaves the bar too narrow for its
            // buttons, so there it takes a line of its own.
            <div key={shake} className={`min-w-0 flex-1 max-md:basis-full ${shake ? "glim-shake" : ""}`}>
              <PlacementBar
                domain={item.domain}
                context="item"
                view={shown}
                options={options}
                local={local}
                destinations={destinations}
                disabled={asking}
                onLocal={(on) => void run(stepForLocal(on, shown, options, t, local))}
                onTarget={(id, on) => void run(stepForTarget(id, on, shown, options, t))}
                onDestination={(id) => void addDestination(id)}
                onHome={(id) => void run(stepForHome(id, shown, options, t, local))}
              />
            </div>
          )
        )}
      </div>
      {!unreadable && options && (
        <div className="flex flex-col gap-1">
          {copiesLine && (
            <p className="flex items-center gap-2 flex-wrap text-xs text-stone-textMuted">
              {line === "home-set" ? (
                <span>{t("placement.homeSet").replace("{home}", () => viewHomeLabel(t, local, shown, options))}</span>
              ) : line === "own-copies" ? (
                <span>{t(FOLLOW_KEYS[line])}</span>
              ) : (
                // The default is set for the whole section on its storage page,
                // the place an entry's own buttons do not show.
                <Link
                  to="/settings/storage"
                  state={{ jump: { card: t("storage.flow.title") } }}
                  className="text-accentText hover:underline"
                >
                  {t(FOLLOW_KEYS[line])}
                </Link>
              )}
              {(line === "own-copies" || line === "home-set") && (
                <Button
                  label={t("placement.follow")}
                  labelKey="placement.follow"
                  glyph={<IconRefresh />}
                  tone="neutral"
                  disabled={asking}
                  onClick={() => void follow()}
                />
              )}
            </p>
          )}
          {warn.length > 0 && (
            <p className="text-xs text-statusWarn">
              {t("placement.noCopyNow").replace("{targets}", () => formatList(lang, warn))}
            </p>
          )}
          <PlacementStatus item={item} name={name} view={shown} onChanged={placementChanged} />
        </div>
      )}
      {confirmDialog}
      {direct && (
        <DirectRepoDialog
          target={{ id: direct.target.targetId, name: direct.target.name }}
          mode="create"
          onClose={() => setDirect(null)}
          onDone={(result) => {
            const { target, skip } = direct;
            setDirect(null);
            if (result.kind !== "created") return;
            save(
              { home: { repo: result.repo.id }, copies: { skip } },
              {
                segment: "offsite-only",
                repo: result.repo.id,
                repoKind: "direct",
                repoTarget: target.targetId,
                repoLabel: result.repo.name,
                homeFollows: false,
                skip,
                copiesFollow: false,
              }
            );
          }}
        />
      )}
    </div>
  );
}
