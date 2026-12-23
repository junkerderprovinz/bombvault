import { useEffect, useMemo, useState } from "react";
import { takeSignInCode, type SignInTileCard, type ToastSeverity } from "@glimstone/core";
import { IDENTITY_PROVIDERS } from "@glimstone/core/identityProviders";
import { SignInTile } from "@glimstone/react/SignInTile";
import { explainedError, getPublicAddress, setPublicAddress } from "../../../lib/api";
import { useT } from "../../../lib/i18n";
import { formatTs } from "../../../lib/reltime";
import { signIn } from "../../../lib/signInKit";
import { tileText } from "../../../lib/signInWords";
import { useToast } from "../../../lib/toast";
import { useDesktopApp } from "../../../lib/usePlatform";
import { Rows, SettingRow } from "../../../components/storage/rows";
import { BackupKeyCard } from "../BackupKeyCard";
import { EncryptionCard } from "../EncryptionCard";
import { OwnFilesCard } from "../OwnFilesCard";
import { Card, hueCounter } from "../shared";

// API tokens are BombVault's own and live under Integrations beside the MCP keys, so the tile leaves the kit's out.
const CARDS: SignInTileCard[] = ["password", "askPassword", "signIn", "twoFactor", "passkeys", "sessions"];

export function SecurityPage() {
  const { t, lang } = useT();
  const { push } = useToast();
  const text = useMemo(() => tileText(t, lang), [t, lang]);
  const [arrived] = useState(takeSignInCode);
  const notify = (message: string, severity: ToastSeverity) => push(message, severity === "fail" ? "fail" : severity === "warn" ? "warn" : "success");
  const desktopApp = useDesktopApp();
  const hasServices = useHasSignInServices();
  // The desktop app has no address of its own for a sign-in service to send people back to. Elsewhere the services
  // show once one is set up, because nowhere else can it be turned off or removed.
  const cards: SignInTileCard[] = desktopApp ? CARDS : hasServices ? [...CARDS, "services", "accounts"] : [...CARDS, "accounts"];
  const nextHue = hueCounter();
  const addressHue = nextHue();
  const tileHue = nextHue();

  return (
    <>
      {!desktopApp && <AddressCard hueIndex={addressHue} />}
      <SignInTile
        api={signIn}
        text={text}
        lang={lang}
        app="BombVault"
        providers={IDENTITY_PROVIDERS}
        cards={cards}
        notify={notify}
        arrived={arrived}
        time={(iso) => formatTs(Math.floor(Date.parse(iso) / 1000))}
        hueStart={tileHue}
      />
      {/* The tile takes at most one hue for each of its cards. */}
      <OwnFilesCard hueIndex={tileHue + cards.length} notify={notify} />
      <EncryptionCard hueIndex={tileHue + cards.length + 1} />
      <BackupKeyCard hueIndex={tileHue + cards.length + 2} />
    </>
  );
}

/** useHasSignInServices is whether a sign-in service is set up, read again after every change on the tile. */
function useHasSignInServices(): boolean {
  const [has, setHas] = useState(false);
  useEffect(() => {
    let live = true;
    const read = () => void signIn.services().then((r) => live && setHas(r.ok && r.value.length > 0));
    read();
    const stop = signIn.subscribe(read);
    return () => {
      live = false;
      stop();
    };
  }, []);
  return has;
}

/** AddressCard keeps where people reach this instance, which passkeys and sign-in services need. It saves as soon
 *  as the field is left. */
function AddressCard({ hueIndex }: { hueIndex: number }) {
  const { t } = useT();
  const { push } = useToast();
  const [saved, setSaved] = useState<string | null>(null);
  const [value, setValue] = useState("");

  useEffect(() => {
    let live = true;
    void getPublicAddress()
      .then((r) => {
        if (live && r.ok) {
          setSaved(r.address ?? "");
          setValue(r.address ?? "");
        }
      })
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, []);

  async function save() {
    if (saved === null || value.trim() === saved) return;
    try {
      const r = await setPublicAddress(value.trim());
      if (!r.ok) {
        push(r.code === "address-invalid" ? t("signin.address.invalid") : (r.error ?? t("auth.saveError")), "fail");
        return;
      }
      setSaved(r.address ?? "");
      setValue(r.address ?? "");
      push(r.address ? t("signin.address.saved") : t("signin.address.cleared"), "success");
    } catch (err) {
      push(explainedError(err) ?? t("auth.saveError"), "fail");
    }
  }

  if (saved === null) return null;
  return (
    <Card title={t("signin.address.title")} hint={t("signin.address.hint")} hueIndex={hueIndex} newId="instance-address">
      <Rows>
        <SettingRow label={t("signin.address.label")} htmlFor="bv-public-address">
          <input
            id="bv-public-address"
            type="url"
            inputMode="url"
            dir="ltr"
            spellCheck={false}
            autoCapitalize="off"
            placeholder="https://backup.example"
            value={value}
            onChange={(e) => setValue(e.target.value)}
            onBlur={() => void save()}
            onKeyDown={(e) => {
              if (e.key === "Enter") void save();
            }}
            className="w-80 max-w-full rounded-control bg-stone-surface2 px-3 py-1.5 text-start text-sm text-stone-text glim-field-focus"
          />
        </SettingRow>
      </Rows>
    </Card>
  );
}
