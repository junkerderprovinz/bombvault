// BombVault Rescue as it shows on the stick: the computer started from it,
// with no system of its own to lean on. It joins the network, finds the
// backups and writes an image back, or copies single files off an image. When
// the stick's own screen does not start, its console names an address and a
// PIN for another device.
import { useCallback, useEffect, useState, type CSSProperties, type ReactNode } from "react";
import { useNavigate, useParams } from "react-router-dom";

import { Badge } from "../components/Badge";
import { Button } from "../components/Button";
import { FIELD } from "../components/disks/DiskRow";
import { CloneWizard } from "../components/disks/CloneWizard";
import { ImageBrowser } from "../components/disks/ImageBrowser";
import { RestoreWizard } from "../components/disks/RestoreWizard";
import { Choice, Choices } from "../components/entry/Choice";
import { Note } from "../components/entry/Note";
import { IconBack, IconForward, IconKey, IconKeyboard, IconSearch } from "../components/glyphs";
import { IconBackupNow, IconCloud, IconFlash, IconLocal, IconPower } from "../components/navGlyphs";
import { SelectField } from "../components/SelectField";
import { BackupArt, CloneArt, FilesArt, RestoreArt } from "../components/rescue/RescueArt";
import { CableGlyph, WifiSignal } from "../components/rescue/WifiGlyphs";
import { Rows, SettingRow } from "../components/storage/rows";
import { hueVars } from "../lib/appearance";
import { withinBase } from "../lib/base";
import {
  findBackups,
  joinWifi,
  openDeposit,
  rescueDisks,
  rescueKeyboard,
  rescueLan,
  rescueNetwork,
  rescuePin,
  rescuePower,
  rescueStatus,
  restoreJob,
  setRescueKeyboard,
  startRescueBackup,
  type Disk,
  type FindWay,
  type FoundComputer,
  type RescueNetwork,
  type RestoreJob,
} from "../lib/disks";
import { humanBytes } from "../lib/forecast";
import { useT, type TranslationKey } from "../lib/i18n";
import { KEYBOARDS } from "../lib/keyboards";
import { PHRASE_WORDS, checkPhrase } from "../lib/phraseWords";
import { Card, hueCounter } from "./settings/shared";
import { WordSlots } from "./settings/pairing/WordSlots";

const FOUND = "bv-rescue-found";

// How often the stick asks whether the member that keeps the key allowed it.
const RELEASE_POLL_MS = 3000;

type Task = "restore" | "files" | "backup" | "clone";

const WAYS: { id: FindWay; title: TranslationKey; text: TranslationKey }[] = [
  { id: "phrase", title: "rescue.way.phrase", text: "rescue.way.phraseText" },
  { id: "kit", title: "rescue.way.kit", text: "rescue.way.kitText" },
  { id: "local", title: "rescue.way.local", text: "rescue.way.localText" },
  { id: "smb", title: "rescue.way.smb", text: "rescue.way.smbText" },
  { id: "rest", title: "rescue.way.rest", text: "rescue.way.restText" },
  { id: "s3", title: "rescue.way.s3", text: "rescue.way.s3Text" },
];

// The fields each way asks for, beside the phrase, which has its own field.
const WAY_FIELDS: Record<FindWay, { id: string; label: TranslationKey; secret?: boolean; placeholder?: string }[]> = {
  phrase: [{ id: "code", label: "rescue.field.code", placeholder: "XXXXX-XXXXX-XXXXX-XXXXX" }],
  kit: [
    { id: "file", label: "rescue.field.kitFile", placeholder: "F:/BombVault-Notfallkit.pdf" },
    { id: "password", label: "rescue.field.kitPassword", secret: true },
  ],
  local: [{ id: "password", label: "rescue.field.repoPassword", secret: true }],
  smb: [
    { id: "share", label: "rescue.field.share", placeholder: "//nas/backup" },
    { id: "user", label: "rescue.field.user" },
    { id: "secret", label: "rescue.field.sharePassword", secret: true },
    { id: "password", label: "rescue.field.repoPassword", secret: true },
  ],
  rest: [
    { id: "url", label: "rescue.field.url", placeholder: "rest:https://backup.example.org:8000/" },
    { id: "password", label: "rescue.field.repoPassword", secret: true },
  ],
  s3: [
    { id: "url", label: "rescue.field.url", placeholder: "s3:https://s3.example.org/bucket" },
    { id: "key", label: "rescue.field.accessKey" },
    { id: "secret", label: "rescue.field.secretKey", secret: true },
    { id: "password", label: "rescue.field.repoPassword", secret: true },
  ],
};

const REFUSAL: Record<string, TranslationKey> = {
  phrase: "rescue.refuse.phrase",
  code: "rescue.refuse.code",
  declined: "rescue.refuse.declined",
  limit: "rescue.refuse.limit",
  group: "rescue.refuse.group",
  kit: "rescue.refuse.kit",
};

function storedFound(): FoundComputer | null {
  try {
    return JSON.parse(sessionStorage.getItem(FOUND) ?? "null") as FoundComputer | null;
  } catch {
    return null;
  }
}

function Frame({ children, network, version }: { children: ReactNode; network: RescueNetwork | null; version: string }) {
  const { t } = useT();
  return (
    <div className="min-h-dvh bg-stone-bg text-stone-text">
      <div className="mx-auto flex max-w-5xl flex-col gap-6 px-4 py-5 md:gap-10 md:px-8 md:py-8">
        <header className="flex flex-wrap items-center gap-3">
          <img src={withinBase("/logo.svg")} alt="" className="h-10 w-10" draggable={false} />
          <span className="flex min-w-0 flex-1 flex-col">
            <span className="text-title font-semibold sm:text-status">BombVault Rescue</span>
            <span className="text-xs text-stone-textMuted">{t("rescue.version").replace("{version}", version)}</span>
          </span>
          {network && (
            <Badge tone={network.connected ? "neutral" : "warn"} size="large" className="max-sm:hidden" title={network.connected ? network.address : undefined}>
              {network.connected && <ConnectionGlyph network={network} size={16} />}
              {network.connected
                ? t(network.via === "cable" ? "rescue.net.cable" : "rescue.net.wifi").replace("{name}", network.via)
                : t("rescue.net.none")}
            </Badge>
          )}
          <Button label={t("rescue.powerOff")} labelKey="rescue.powerOff" glyph={<IconPower />} tone="subtle" onClick={() => void rescuePower(false).catch(() => undefined)} />
        </header>
        {children}
      </div>
    </div>
  );
}

function ConnectionGlyph({ network, size }: { network: RescueNetwork; size: number }) {
  const { t } = useT();
  if (network.via === "cable") return <CableGlyph label={t("rescue.net.cable").replace("{name}", network.via)} size={size} />;
  const strength = network.wifi.find((w) => w.ssid === network.via)?.strength ?? 1;
  return <WifiSignal strength={strength} size={size} label={t("rescue.net.strength").replace("{n}", String(Math.round(strength * 100)))} />;
}

function NetworkCard({ network, onChange, hueIndex }: { network: RescueNetwork; onChange: (n: RescueNetwork) => void; hueIndex: number }) {
  const { t } = useT();
  const [ssid, setSsid] = useState("");
  const [password, setPassword] = useState("");
  const [open, setOpen] = useState(!network.connected);
  async function join() {
    const res = await joinWifi(ssid, password).catch(() => null);
    if (res?.ok) {
      onChange(res.network);
      setOpen(false);
    }
  }
  return (
    <Card title={t("rescue.net.title")} hint={t("rescue.net.hint")} hueIndex={hueIndex}>
      <Rows>
        <SettingRow
          label={network.connected ? t(network.via === "cable" ? "rescue.net.cable" : "rescue.net.wifi").replace("{name}", network.via) : t("rescue.net.none")}
          note={network.connected ? t("rescue.net.address").replace("{address}", network.address) : t("rescue.net.noneText")}
          glyph={network.connected ? <ConnectionGlyph network={network} size={22} /> : undefined}
        >
          <Button label={t("rescue.net.pickWifi")} labelKey="rescue.net.pickWifi" glyph={<IconCloud />} tone="neutral" onClick={() => setOpen(!open)} />
        </SettingRow>
      </Rows>
      {open && (
        <div className="flex flex-col gap-3" data-wifi>
          <Choices label={t("rescue.net.pickWifi")}>
            {network.wifi.map((w) => (
              <Choice
                key={w.ssid}
                on={ssid === w.ssid}
                title={w.ssid}
                text={t("rescue.net.strength").replace("{n}", String(Math.round(w.strength * 100)))}
                picture={<WifiSignal strength={w.strength} label={t("rescue.net.strength").replace("{n}", String(Math.round(w.strength * 100)))} />}
                onPick={() => setSsid(w.ssid)}
              />
            ))}
          </Choices>
          {ssid && (
            <Rows>
              <SettingRow label={t("rescue.net.password")} htmlFor="wifi-password">
                <div className="flex flex-wrap items-center justify-end gap-2">
                  <input id="wifi-password" type="password" value={password} onChange={(e) => setPassword(e.target.value)} className={`w-56 max-w-full ${FIELD}`} />
                  <Button label={t("rescue.net.join")} labelKey="rescue.net.join" glyph={<IconForward />} tone="accent" onClick={() => void join()} disabled={password === ""} />
                </div>
              </SettingRow>
            </Rows>
          )}
        </div>
      )}
    </Card>
  );
}

/** KeyboardCard picks the layout of the keyboard at the computer. The stick
 *  starts its screen again with it, so the page goes away for a moment. */
/** BackupCard backs up a disk of this computer into the backups found, before
 *  anything changes it. The stick only reads the disk. */
function BackupCard({ image, disks, hueIndex }: { image: string; disks: Disk[]; hueIndex: number }) {
  const { t } = useT();
  const [disk, setDisk] = useState("");
  const [job, setJob] = useState<RestoreJob | null>(null);
  const [refused, setRefused] = useState("");
  const running = job?.phase === "backup";

  useEffect(() => {
    if (!running || !job) return;
    const timer = window.setInterval(() => {
      restoreJob(job.id)
        .then((res) => res.ok && setJob(res.job))
        .catch(() => undefined);
    }, 2000);
    return () => window.clearInterval(timer);
  }, [running, job]);

  async function start() {
    setRefused("");
    const res = await startRescueBackup(image, disk).catch(() => null);
    if (res?.ok && res.job) setJob(res.job);
    else setRefused(res?.reason === "in-use" ? t("rescue.backup.inUse") : t("rescue.backup.failed").replace("{error}", res?.error ?? ""));
  }

  return (
    <Card title={t("rescue.task.backup")} hint={t("rescue.backup.hint")} hueIndex={hueIndex}>
      <Choices label={t("rescue.backup.pick")}>
        {disks.map((d) => (
          <Choice key={d.id} on={disk === d.id} title={d.model} text={humanBytes(d.bytes)} disabled={running} onPick={() => setDisk(d.id)} />
        ))}
      </Choices>
      <p className="text-xs text-stone-textMuted">{t("rescue.backup.kinds")}</p>
      <Button label={t("rescue.backup.go")} labelKey="rescue.backup.go" glyph={<IconBackupNow />} tone="accent" onClick={() => void start()} disabled={!disk || !image || running} busy={running} />
      {running && <Note tone="neutral">{t("rescue.backup.running")}</Note>}
      {job?.phase === "done" && <Note tone="neutral">{t("rescue.backup.done").replace("{size}", humanBytes(job.writtenBytes))}</Note>}
      {job?.phase === "failed" && <Note tone="fail">{t("rescue.backup.failed").replace("{error}", job.error ?? "")}</Note>}
      {refused && <Note tone="fail">{refused}</Note>}
    </Card>
  );
}

function KeyboardCard({ hueIndex }: { hueIndex: number }) {
  const { t } = useT();
  const [layout, setLayout] = useState("");
  const [layouts, setLayouts] = useState<string[]>([]);
  const [restarting, setRestarting] = useState(false);
  useEffect(() => {
    rescueKeyboard()
      .then((res) => {
        if (!res.ok) return;
        setLayout(res.layout);
        setLayouts(res.layouts);
      })
      .catch(() => undefined);
  }, []);
  async function pick(next: string) {
    setLayout(next);
    setRestarting(true);
    // The screen goes away before the answer may arrive.
    await setRescueKeyboard(next).catch(() => undefined);
  }
  if (!layout) return null;
  return (
    <Card title={t("rescue.keyboard.title")} hint={t("rescue.keyboard.hint")} hueIndex={hueIndex}>
      <Rows>
        <SettingRow label={t("rescue.keyboard.label")} note={restarting ? t("rescue.keyboard.restarting") : undefined} glyph={<IconKeyboard />}>
          <SelectField
            value={layout}
            onChange={(next) => void pick(next)}
            options={KEYBOARDS.filter((k) => layouts.includes(k.id)).map((k) => ({ value: k.id, label: k.label }))}
            label={t("rescue.keyboard.label")}
            disabled={restarting}
            className="h-[var(--btn-h)] w-56 rounded-control bg-stone-surface2 px-3 text-sm text-stone-text transition-colors hover:bg-hover"
          />
        </SettingRow>
      </Rows>
    </Card>
  );
}

function FindCard({ onFound, hueIndex }: { onFound: (c: FoundComputer) => void; hueIndex: number }) {
  const { t } = useT();
  const [way, setWay] = useState<FindWay>("phrase");
  const [phrase, setPhrase] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<string | null>(null);
  const [computers, setComputers] = useState<FoundComputer[] | null>(null);
  const [pick, setPick] = useState("");
  // waiting names the member asked for the key while nobody there allowed it
  // yet, and polls counts the questions so each answer asks again.
  const [waiting, setWaiting] = useState<string | null>(null);
  const [polls, setPolls] = useState(0);
  const words = checkPhrase(phrase);
  const chosen = computers?.find((c) => c.id === pick);

  const refuse = useCallback(
    (reason: string | undefined) => {
      setWaiting(null);
      setRefusal(t(REFUSAL[reason ?? ""] ?? "rescue.refuse.other"));
      // A wrong code is typed again in the form, beside the words.
      if (reason === "code") setComputers(null);
    },
    [t],
  );

  const open = useCallback(
    async (c: FoundComputer, ask: boolean) => {
      const res = await openDeposit(c.id, fields.code ?? "", ask).catch(() => null);
      if (!res?.ok) {
        refuse(res?.reason);
        return;
      }
      if (res.computer) {
        setWaiting(null);
        onFound(res.computer);
        return;
      }
      setWaiting(c.member ?? "");
      setPolls((n) => n + 1);
    },
    [fields.code, onFound, refuse],
  );

  useEffect(() => {
    if (waiting === null || !chosen) return;
    const timer = setTimeout(() => void open(chosen, false), RELEASE_POLL_MS);
    return () => clearTimeout(timer);
  }, [waiting, polls, chosen, open]);

  function next() {
    if (!chosen) return;
    setRefusal(null);
    if (chosen.locked) void open(chosen, true);
    else onFound(chosen);
  }

  async function find() {
    setBusy(true);
    setRefusal(null);
    const res = await findBackups(way, way === "phrase" ? { ...fields, phrase: words.words.join(" ") } : fields).catch(() => null);
    setBusy(false);
    if (!res?.ok) {
      setRefusal(t(REFUSAL[res?.reason ?? ""] ?? "rescue.refuse.other"));
      return;
    }
    setComputers(res.computers);
    setPick(res.computers[0]?.id ?? "");
  }

  const filled = WAY_FIELDS[way].every((f) => (fields[f.id] ?? "").trim() !== "") && (way !== "phrase" || words.complete);

  if (computers) {
    return (
      <Card
        title={t("rescue.found.title")}
        hint={t("rescue.found.hint")}
        hueIndex={hueIndex}
        foot={
          <>
            <Button
              label={t("common.back")}
              labelKey="common.back"
              glyph={<IconBack />}
              tone="subtle"
              onClick={() => {
                setWaiting(null);
                setComputers(null);
              }}
            />
            <Button label={t("disks.next")} labelKey="disks.next" glyph={<IconForward />} tone="accent" onClick={next} disabled={!chosen || waiting !== null} busy={waiting !== null} />
          </>
        }
      >
        <Choices label={t("rescue.found.title")}>
          {computers.map((c) => (
            <Choice
              key={c.id}
              on={c.id === pick}
              title={c.name}
              text={
                c.locked
                  ? t("rescue.found.locked").replace("{member}", c.member ?? "")
                  : [c.os, c.sets.length > 0 ? t("rescue.found.sets").replace("{names}", c.sets.map((s) => s.name).join(", ")) : t("rescue.found.noImages")].join(" · ")
              }
              onPick={() => {
                setPick(c.id);
                setWaiting(null);
                setRefusal(null);
              }}
            />
          ))}
        </Choices>
        {waiting !== null && <Note>{t("rescue.open.waiting").replace("{member}", waiting)}</Note>}
        {refusal && (
          <p role="alert" className="text-sm text-statusFail">
            {refusal}
          </p>
        )}
      </Card>
    );
  }

  return (
    <Card
      title={t("rescue.find.title")}
      hint={t("rescue.find.hint")}
      hueIndex={hueIndex}
      foot={<Button label={t("rescue.find.go")} labelKey="rescue.find.go" glyph={<IconSearch />} tone="accent" onClick={() => void find()} disabled={!filled || busy} busy={busy} />}
    >
      <div className="grid gap-6 lg:grid-cols-[minmax(0,20rem)_minmax(0,1fr)]">
        <div data-spot="rescue-ways">
          <Choices label={t("rescue.find.title")}>
            {WAYS.map((w) => (
              <Choice
                key={w.id}
                on={way === w.id}
                title={t(w.title)}
                text={t(w.text)}
                onPick={() => {
                  setWay(w.id);
                  setRefusal(null);
                }}
              />
            ))}
          </Choices>
        </div>
        <div className="flex flex-col gap-4" data-way={way}>
          {way === "phrase" && (
            <div className="flex flex-col gap-2">
              <label htmlFor="rescue-phrase" className="flex flex-wrap items-center justify-between gap-2 text-sm font-medium">
                {t("desk.joinLabel")}
                <span className={`text-xs tabular-nums ${words.complete ? "text-statusOk" : "text-stone-textMuted"}`}>
                  {t("pairing.wordCount").replace("{n}", String(words.words.length))}
                </span>
              </label>
              <textarea
                id="rescue-phrase"
                value={phrase}
                onChange={(e) => setPhrase(e.target.value)}
                rows={2}
                spellCheck={false}
                autoComplete="off"
                autoCapitalize="none"
                dir="ltr"
                placeholder={t("pairing.enterPlaceholder")}
                className="min-h-16 resize-y rounded-control bg-stone-surface2 px-3 py-2.5 font-mono text-subline leading-normal text-stone-text placeholder:font-sans placeholder:text-fieldPlaceholder glim-field-focus"
              />
              <WordSlots words={words.words.slice(0, PHRASE_WORDS)} unknown={words.unknown} />
            </div>
          )}
          {way === "local" && <Note>{t("rescue.find.localScan")}</Note>}
          {WAY_FIELDS[way].length > 0 && (
            <Rows>
              {WAY_FIELDS[way].map((f) => (
                <SettingRow key={`${way}-${f.id}`} label={t(f.label)} htmlFor={`find-${f.id}`}>
                  <input
                    id={`find-${f.id}`}
                    type={f.secret ? "password" : "text"}
                    value={fields[f.id] ?? ""}
                    onChange={(e) => setFields({ ...fields, [f.id]: e.target.value })}
                    placeholder={f.placeholder}
                    spellCheck={false}
                    autoComplete="off"
                    dir="ltr"
                    className={`w-72 max-w-full ${FIELD} ${f.id === "code" ? "font-mono uppercase" : ""}`}
                  />
                </SettingRow>
              ))}
            </Rows>
          )}
          {way === "phrase" && <p className="text-xs text-stone-textMuted">{t("rescue.find.phraseWhy")}</p>}
          {refusal && (
            <p role="alert" className="text-sm text-statusFail">
              {refusal}
            </p>
          )}
        </div>
      </div>
    </Card>
  );
}

/** The console of the stick when its screen does not start: text only, as
 *  the firmware shows it, with what to open on another device. */
function LanConsole({ version }: { version: string }) {
  const { t } = useT();
  const [lan, setLan] = useState<{ address: string; pin: string } | null>(null);
  useEffect(() => {
    rescueLan()
      .then((res) => res.ok && setLan(res))
      .catch(() => undefined);
  }, []);
  return (
    <div className="min-h-dvh bg-black p-6 font-mono text-title leading-relaxed text-[#d8d8d8] md:p-12" data-rescue-console>
      <p>BombVault Rescue {version}</p>
      <p className="mt-4">{t("rescue.lan.noScreen")}</p>
      <p>{t("rescue.lan.open")}</p>
      <p className="mt-4 ps-6 text-white">{lan?.address}</p>
      <p className="mt-4">
        {t("rescue.lan.pin")} <span className="text-status font-bold tracking-[.2em] text-white">{lan ? `${lan.pin.slice(0, 3)} ${lan.pin.slice(3)}` : ""}</span>
      </p>
      <p className="mt-4 text-[#9a9a9a]">{t("rescue.lan.after")}</p>
      <p className="mt-8 animate-pulse">_</p>
    </div>
  );
}

/** The page another device opens to reach the stick, asking for the PIN its
 *  console shows. */
function LanPin({ onIn }: { onIn: () => void }) {
  const { t } = useT();
  const [pin, setPin] = useState("");
  const [wrong, setWrong] = useState(false);
  async function signIn() {
    const res = await rescuePin(pin).catch(() => null);
    if (res?.ok) onIn();
    else setWrong(true);
  }
  return (
    <div className="glim-signin">
      <div className="glim-card glim-signin-card">
        <div className="glim-signin-head">
          <span className="glim-signin-logo" aria-hidden="true">
            <img src={withinBase("/logo.svg")} alt="" draggable={false} />
          </span>
          <h1 className="glim-signin-name">BombVault Rescue</h1>
        </div>
        <p className="text-sm text-stone-textSub">{t("rescue.pin.text")}</p>
        {/* bv-convention-exception: setting-row-beside-label: the PIN card copies the sign-in card, whose one field sits under its name */}
        <label className="flex flex-col gap-1.5 text-sm font-medium" htmlFor="rescue-pin">
          {t("rescue.pin.label")}
          <input
            id="rescue-pin"
            value={pin}
            onChange={(e) => {
              setPin(e.target.value.replace(/\D/g, "").slice(0, 6));
              setWrong(false);
            }}
            inputMode="numeric"
            autoComplete="one-time-code"
            className={`w-full ${FIELD} text-center font-mono text-status tracking-[.4em]`}
          />
        </label>
        {wrong && (
          <p role="alert" className="text-sm text-statusFail">
            {t("rescue.pin.wrong")}
          </p>
        )}
        <Button label={t("rescue.pin.go")} labelKey="rescue.pin.go" glyph={<IconKey />} tone="accent" onClick={() => void signIn()} disabled={pin.length !== 6} className="w-full justify-center" />
      </div>
    </div>
  );
}

const TASKS: { id: Task; title: TranslationKey; text: TranslationKey; art: (p: { label: string }) => React.JSX.Element }[] = [
  { id: "restore", title: "rescue.task.restore", text: "rescue.task.restoreText", art: RestoreArt },
  { id: "files", title: "rescue.task.files", text: "rescue.task.filesText", art: FilesArt },
  { id: "backup", title: "rescue.task.backup", text: "rescue.task.backupText", art: BackupArt },
  { id: "clone", title: "rescue.task.clone", text: "rescue.task.cloneText", art: CloneArt },
];

export function Rescue() {
  const { t } = useT();
  const { screen = "" } = useParams();
  const navigate = useNavigate();
  const [network, setNetwork] = useState<RescueNetwork | null>(null);
  const [found, setFound] = useState<FoundComputer | null>(storedFound);
  const [disks, setDisks] = useState<Disk[]>([]);
  const [version, setVersion] = useState("");
  const [onLAN, setOnLAN] = useState(true);
  const nextHue = hueCounter();
  const task = (["restore", "files", "backup", "clone"] as Task[]).find((x) => screen === x);

  useEffect(() => {
    rescueStatus()
      .then((res) => {
        if (res.reason === "pin" && screen !== "pin") navigate("/rescue/pin");
        else {
          setVersion(res.version ?? "");
          setOnLAN(res.lan === true);
        }
      })
      .catch(() => undefined);
  }, [screen, navigate]);

  useEffect(() => {
    rescueNetwork()
      .then((res) => res.ok && setNetwork(res.network))
      .catch(() => undefined);
    rescueDisks()
      .then((res) => setDisks(res.disks ?? []))
      .catch(() => undefined);
  }, []);

  const loadImages = useCallback(async (set: { id: string }) => (found?.images ?? []).filter((i) => i.setId === set.id), [found]);

  function keep(c: FoundComputer) {
    setFound(c);
    sessionStorage.setItem(FOUND, JSON.stringify(c));
  }

  if (screen === "lan") return <LanConsole version={version} />;
  if (screen === "pin") return <LanPin onIn={() => navigate("/rescue")} />;

  const heading = (title: TranslationKey, line: TranslationKey) => (
    <div className="flex flex-wrap items-center gap-3">
      <Button label={t("common.back")} labelKey="common.back" glyph={<IconBack />} tone="subtle" onClick={() => navigate("/rescue")} />
      <span className="flex min-w-0 flex-1 flex-col">
        <h1 className="text-title font-semibold sm:text-status">{t(title)}</h1>
        <span className="text-sm text-stone-textMuted">{t(line).replace("{computer}", found?.name ?? "")}</span>
      </span>
    </div>
  );

  return (
    <Frame network={network} version={version}>
      {!task && (
        <>
          <div className="flex flex-col gap-1">
            <h1 className="text-status font-semibold leading-tight">{t("rescue.welcome")}</h1>
            <p className="text-sm text-stone-textSub">{t("rescue.welcomeText")}</p>
          </div>
          {network && <NetworkCard network={network} onChange={setNetwork} hueIndex={nextHue()} />}
          {!onLAN && <KeyboardCard hueIndex={nextHue()} />}
          <div className="grid gap-4 md:grid-cols-2" data-spot="rescue-tasks">
            {TASKS.map(({ id, title, text, art: Art }, i) => (
              <button
                key={id}
                type="button"
                data-task={id}
                onClick={() => navigate(`/rescue/${id}`)}
                disabled={!network?.connected && id !== "files" && id !== "clone"}
                className="glim-card glim-hue flex flex-col items-start gap-3 p-5 text-start transition-colors hover:bg-hover disabled:opacity-60"
                style={hueVars(i) as CSSProperties}
              >
                <Art label={t(title)} />
                <span className="flex flex-col gap-0.5">
                  <span className="text-base font-semibold">{t(title)}</span>
                  <span className="text-sm text-stone-textSub">{t(text)}</span>
                </span>
              </button>
            ))}
          </div>
          <p className="flex items-center gap-2 text-xs text-stone-textMuted">
            <span className="flex [&_svg]:h-3.5 [&_svg]:w-3.5">
              <IconLocal />
            </span>
            {t("rescue.noWrite")}
          </p>
        </>
      )}

      {task && heading(TASKS.find((x) => x.id === task)!.title, task === "clone" ? "rescue.clone.line" : found ? "rescue.forComputer" : "rescue.findFirst")}

      {task && task !== "clone" && !found && <FindCard onFound={keep} hueIndex={nextHue()} />}

      {task === "clone" && <CloneWizard place="stick" disks={disks} nextHue={nextHue} onFinish={() => void rescuePower(true).catch(() => undefined)} />}

      {task === "restore" && found && (
        <RestoreWizard place="stick" sets={found.sets.filter((s) => s.lastImage > 0)} loadImages={loadImages} disks={disks} nextHue={nextHue} onFinish={() => void rescuePower(true).catch(() => undefined)} />
      )}

      {task === "files" && found && (
        <Card title={t("rescue.task.files")} hint={t("rescue.files.hint")} hueIndex={nextHue()}>
          <ImageBrowser images={found.images} hostMountRoot="" startFolder="media" />
          <p className="text-xs text-stone-textMuted">{t("rescue.files.kinds")}</p>
          <p className="flex items-center gap-2 text-xs text-stone-textMuted">
            <span className="flex [&_svg]:h-3.5 [&_svg]:w-3.5">
              <IconFlash />
            </span>
            {t("rescue.files.where")}
          </p>
        </Card>
      )}

      {task === "backup" && found && <BackupCard image={found.images[0]?.id ?? ""} disks={disks.filter((d) => !d.system)} hueIndex={nextHue()} />}

      {task && task !== "clone" && found && (
        <Button
          label={t("rescue.otherBackups")}
          labelKey="rescue.otherBackups"
          glyph={<IconSearch />}
          tone="subtle"
          onClick={() => {
            sessionStorage.removeItem(FOUND);
            setFound(null);
          }}
        />
      )}
    </Frame>
  );
}
