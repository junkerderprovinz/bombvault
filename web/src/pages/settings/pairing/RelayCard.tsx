import { relayFormOf, relayModeOf, type RelayForm } from "@glimstone/core";
import { relayCardText } from "@glimstone/core/relayCardTexts";
import { RelayCard as GlimRelayCard } from "@glimstone/react/RelayCard";
import { useEffect, useMemo, useRef, useState } from "react";
import { setRelay, type GroupState } from "../../../lib/api";
import { useT } from "../../../lib/i18n";
import { useToast } from "../../../lib/toast";
import { useDebouncedSave } from "../../../lib/useDebouncedSave";
import logo from "../../../../public/logo.svg?raw";
import { memberRoutes } from "../../instances/route";

/** The logo the route picture draws for both instances. */
const MARK = `data:image/svg+xml,${encodeURIComponent(logo)}`;

/**
 * Which relay carries the group: the project's, one of the owner's own, or
 * this instance serving it. GlimStone's card draws it, and this keeps the
 * setting and saves every control on its own.
 */
export function RelayCard({
  group,
  onGroup,
  onRefresh,
  hueIndex,
}: {
  group: GroupState;
  onGroup: (g: GroupState) => void;
  onRefresh: () => void;
  hueIndex?: number;
}) {
  const { lang } = useT();
  const { push } = useToast();
  const relay = group.relay;
  // The route just picked, until the server has stored it.
  const [picked, setPicked] = useState<RelayForm | null>(null);
  const form: RelayForm = picked ?? relayFormOf({ mode: relay.mode === "own" ? "own" : "project", serve: relay.serve });
  const [address, setAddress] = useState(relay.url);
  const [addressError, setAddressError] = useState<string | undefined>();
  const [checking, setChecking] = useState(false);
  const typing = useRef(false);
  const { debouncedSave } = useDebouncedSave();
  // Without a count the card's line says the relay is the owner's own and has no limit, which is wrong for the project's.
  const uncounted = form === "project" && !relay.usage;
  const text = useMemo(() => ({ ...relayCardText(lang), ...(uncounted && { noLimitOwn: "" }) }), [lang, uncounted]);
  const routes = useMemo(() => memberRoutes(group.members), [group.members]);

  // The page reads the group again every few seconds, which must not undo what is being typed.
  useEffect(() => {
    if (!typing.current) setAddress(relay.url);
  }, [relay.url]);

  async function save(patch: { mode?: "project" | "own"; url?: string; serve?: boolean }): Promise<boolean> {
    try {
      const res = await setRelay(patch);
      if (res.ok) {
        onGroup(res);
        return true;
      }
      if (patch.url !== undefined) setAddressError(res.error);
      else push(res.error ?? "", "fail");
    } catch (err) {
      push(err instanceof Error ? err.message : "", "fail");
    }
    return false;
  }

  // Picking the instance way is what makes this instance serve, and leaving
  // it stops serving, so no relay runs here that the card does not show.
  function pick(next: RelayForm) {
    const patch: { mode?: "project" | "own"; serve?: boolean } = {};
    if (relayModeOf(next) !== relay.mode) patch.mode = relayModeOf(next);
    if (next === "instance") patch.serve = true;
    else if (relay.serve) patch.serve = false;
    setPicked(next);
    if (Object.keys(patch).length === 0) return;
    void save(patch).finally(() => setPicked(null));
  }

  function type(next: string) {
    typing.current = true;
    setAddress(next);
    setAddressError(undefined);
    debouncedSave(() => {
      void save({ url: next }).then(() => {
        typing.current = false;
      });
    });
  }

  function check() {
    setChecking(true);
    onRefresh();
    window.setTimeout(() => setChecking(false), 1500);
  }

  return (
    <GlimRelayCard
      text={text}
      app="BombVault"
      mark={MARK}
      lang={lang}
      form={form}
      address={address}
      addressError={addressError}
      connected={relay.connected}
      routes={routes}
      grouped={group.active || relay.fortress}
      checking={checking}
      usage={relay.usage}
      canServe
      onPick={pick}
      onAddress={type}
      onRefresh={check}
      hueIndex={hueIndex}
    />
  );
}
