import { relayFormOf, relayModeOf, relayPlaintext, relayPlaintextNoticeKey, type RelayForm } from "@glimstone/core";
import { relayCardText } from "@glimstone/core/relayCardTexts";
import { RelayCard as GlimRelayCard } from "@glimstone/react/RelayCard";
import { TextField } from "@glimstone/react/TextField";
import { useEffect, useMemo, useRef, useState } from "react";
import { Notice } from "../../../components/Notice";
import { setRelay, type GroupState, type RelayChange } from "../../../lib/api";
import { useT } from "../../../lib/i18n";
import { privateAddress } from "../../../lib/nodeAddress";
import { useToast } from "../../../lib/toast";
import { useDebouncedSave } from "../../../lib/useDebouncedSave";
import logo from "../../../../public/logo.svg?raw";
import { memberRoutes } from "../../instances/route";
import { Card } from "../shared";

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
  const { t, lang } = useT();
  const { push } = useToast();
  const relay = group.relay;
  // The route just picked, until the server has stored it.
  const [picked, setPicked] = useState<RelayForm | null>(null);
  const form: RelayForm = picked ?? relayFormOf({ mode: relay.mode === "own" ? "own" : "project", serve: relay.serve });
  const address = useTyped(relay.url, (url) => setRelay({ url }), onGroup);
  const serveAddress = useTyped(relay.serveUrl, (serveUrl) => setRelay({ serveUrl }), onGroup);
  const [checking, setChecking] = useState(false);
  // Without a count the card's line says the relay is the owner's own and has no limit, which is wrong for the project's.
  const uncounted = form === "project" && !relay.usage;
  // Without an address the others hear of no relay here and stay on theirs.
  const unannounced = !relay.serveUrl;
  const text = useMemo(() => {
    const words = { ...relayCardText(lang) };
    if (uncounted) words.noLimitOwn = "";
    if (unannounced) {
      words.instanceSentence = words.setupInstanceDone = t("relay.serveNoAddress");
      words.okInstance = relay.mode === "own" ? words.okOwn : words.okProject;
    }
    return words;
  }, [lang, t, uncounted, unannounced, relay.mode]);
  const routes = useMemo(() => memberRoutes(group.members), [group.members]);

  async function save(patch: RelayChange) {
    try {
      const res = await setRelay(patch);
      if (res.ok) onGroup(res);
      else push(res.error ?? "", "fail");
    } catch (err) {
      push(err instanceof Error ? err.message : "", "fail");
    }
  }

  // Picking the instance way is what makes this instance serve, at the address
  // the browser reached it at unless it served before, and leaving it stops
  // serving, so no relay runs here that the card does not show.
  function pick(next: RelayForm) {
    const patch: RelayChange = {};
    if (relayModeOf(next) !== relay.mode) patch.mode = relayModeOf(next);
    if (next === "instance") {
      patch.serve = true;
      if (!relay.serveUrl && reachedFromOutside(window.location.origin)) patch.serveUrl = window.location.origin;
    } else if (relay.serve) patch.serve = false;
    setPicked(next);
    if (Object.keys(patch).length === 0) return;
    void save(patch).finally(() => setPicked(null));
  }

  function check() {
    setChecking(true);
    onRefresh();
    window.setTimeout(() => setChecking(false), 1500);
  }

  return (
    <>
      <GlimRelayCard
        text={text}
        app="BombVault"
        mark={MARK}
        lang={lang}
        form={form}
        address={address.value}
        addressError={address.error}
        connected={relay.connected}
        routes={routes}
        grouped={group.active || relay.fortress}
        checking={checking}
        usage={relay.usage}
        canServe={relay.canServe}
        onPick={pick}
        onAddress={address.type}
        onRefresh={check}
        hueIndex={hueIndex}
      />
      {form === "instance" && (
        <Card title={t("relay.serveAddress")} hueIndex={hueIndex}>
          <div className="flex flex-col gap-3">
            <TextField
              mono
              dir="ltr"
              spellCheck={false}
              autoComplete="off"
              label={t("relay.serveAddress")}
              placeholder="https://bombvault.example.org"
              value={serveAddress.value}
              error={serveAddress.error}
              onChange={(e) => serveAddress.type(e.target.value)}
            />
            {!serveAddress.error && relayPlaintext(serveAddress.value) && (
              <Notice key={serveAddress.value} dismissKey={relayPlaintextNoticeKey(serveAddress.value)}>
                {text.plaintextWarning}
              </Notice>
            )}
          </div>
        </Card>
      )}
    </>
  );
}

/** The browser's own address is only worth telling the others when it has TLS
 *  and works beyond this network. */
function reachedFromOutside(origin: string): boolean {
  return origin.startsWith("https://") && !privateAddress(origin);
}

/** An address that saves itself once typing pauses. The page reads the group
 *  again every few seconds, which must not undo what is being typed. */
function useTyped(saved: string, store: (value: string) => Promise<GroupState>, onGroup: (g: GroupState) => void) {
  const [value, setValue] = useState(saved);
  const [error, setError] = useState<string | undefined>();
  const typing = useRef(false);
  const { debouncedSave } = useDebouncedSave();

  useEffect(() => {
    if (!typing.current) setValue(saved);
  }, [saved]);

  async function save(next: string) {
    try {
      const res = await store(next);
      if (res.ok) onGroup(res);
      else setError(res.error);
    } catch (err) {
      setError(err instanceof Error ? err.message : "");
    }
    typing.current = false;
  }

  function type(next: string) {
    typing.current = true;
    setValue(next);
    setError(undefined);
    debouncedSave(() => void save(next));
  }

  return { value, error, type };
}
