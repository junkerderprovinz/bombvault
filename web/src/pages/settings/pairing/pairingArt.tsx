// The pictures of the pairing page: one per step card and one per relay
// route. Each is drawn as the frame it rests on and set in motion by the
// stylesheet, so it stands still wherever motion is off. They draw with the
// theme's own tokens and take the hue of the card they sit in.
import { useId, type CSSProperties, type ReactNode } from "react";
import { InfoBubble } from "../../../components/InfoBubble";
import { IconCheck } from "../../../components/navGlyphs";
import type { RelayMode } from "../../../lib/api";
import type { useT } from "../../../lib/i18n";
import { LogoImage } from "../../instances/InstanceCard";
import type { RelayForm } from "./relayForm";
import { withinBase } from "../../../lib/base";
import { ART, Kit, Part } from "../../../components/art";

type T = ReturnType<typeof useT>["t"];

function At({ x, y, className, children }: { x: number; y: number; className?: string; children: ReactNode }) {
  return (
    <g transform={`translate(${x} ${y})`} className={className}>
      {children}
    </g>
  );
}

/** A message between two instances. Each carries a small lock, since what
 *  passes between them is sealed end to end. */
function Letter() {
  return (
    <>
      <rect className="glim-scene-seal" x="-9" y="-6.5" width="18" height="13" rx="2.5" />
      <path className="glim-scene-cut-line" d="M-6.8 -4.2 0 .8 6.8 -4.2" strokeLinejoin="round" strokeLinecap="round" />
      <g transform="translate(7.5 5)">
        <circle className="glim-route-ground" r="4.6" />
        <rect className="glim-scene-seal" x="-2.1" y="-.7" width="4.2" height="3.4" rx=".8" />
        <path className="glim-route-shackle" d="M-1.3 -.7v-1a1.3 1.3 0 0 1 2.6 0v1" />
      </g>
    </>
  );
}

/** A letter on its way along a path, in sight only while the picture moves. */
function Travel({ path, leg, back = false }: { path: string; leg: "direct" | "arc" | "in" | "out"; back?: boolean }) {
  return (
    <g
      className={`glim-letter glim-letter-${leg}${back ? " glim-letter-back" : ""}`}
      style={{ offsetPath: `path("${path}")` } as CSSProperties}
    >
      <g className="glim-letter-size">
        <Letter />
      </g>
    </g>
  );
}

/** Where a letter rests while the picture stands still. */
function Parked({ x, y }: { x: number; y: number }) {
  return (
    <At x={x} y={y} className="glim-letter-parked">
      <Letter />
    </At>
  );
}

function Area({ x, width, label }: { x: number; width: number; label: string }) {
  return (
    <>
      <rect className="glim-scene-box glim-route-area" x={x} y="20" width={width} height="98" rx="18" />
      <text className="glim-route-caption" x={x + width / 2} y="138" textAnchor="middle">
        {label}
      </text>
    </>
  );
}

function Pill({ x, y, width, label }: { x: number; y: number; width: number; label: string }) {
  return (
    <At x={x} y={y}>
      <rect className="glim-route-pill" x={-width / 2} y="-9" width={width} height="18" rx="6" />
      <text className="glim-route-pill-text" y="3.5" textAnchor="middle">
        {label}
      </text>
    </At>
  );
}

/** An instance in a route picture, by its middle. */
function Vault({ x, faded = false }: { x: number; faded?: boolean }) {
  return (
    <g opacity={faded ? 0.45 : undefined}>
      <LogoImage x={x - 28} y={42} size={56} />
    </g>
  );
}

const ROUTE_ALT = {
  project: "relay.pic.relay",
  own: "relay.pic.relay",
  instance: "relay.pic.instance",
  off: "relay.pic.direct",
} as const;

// Where the bubble about the relay starts, right after the relay's name, in
// the picture's own units: x is the end of the name, y its middle.
const RELAY_NAME_AT: Partial<Record<RelayForm, { x: number; y: number }>> = {
  project: { x: 211, y: 133 },
  own: { x: 211, y: 133 },
  instance: { x: 83, y: 114 },
};

/** RouteDiagram shows how a message travels on one relay route. A letter
 *  moves at one speed whatever the length of its way, and there and back play
 *  one after the other. `tip` says what the relay sees, in a bubble beside its
 *  name. */
export function RouteDiagram({ form, t, tip }: { form: RelayForm; t: T; tip?: string }) {
  const here = t("relay.diagramYourNetwork");
  const there = t("relay.diagramOtherNetwork");
  let body: ReactNode;
  if (form === "off") {
    body = (
      <>
        <Part name="networks">
          <Area x={8} width={232} label={here} />
          <Area x={268} width={84} label={there} />
        </Part>
        <Part name="way" layer={1}>
          <path className="glim-scene-flow" d="M98 70 L158 70" />
          <path className="glim-route-blocked" d="M218 70 H280" />
          <path className="glim-route-cross" d="M249 64l10 12M259 64l-10 12" />
        </Part>
        <Part name="here" layer={2}>
          <Vault x={68} />
          <Vault x={188} />
        </Part>
        <Part name="there" layer={2}>
          <Vault x={310} faded />
        </Part>
        <Part name="letters" layer={4}>
          <Travel path="M98 70 L158 70" leg="direct" />
          <Travel path="M158 70 L98 70" leg="direct" back />
          <At x={232} y={70}>
            <g className="glim-letter-refused">
              <Letter />
            </g>
          </At>
          <At x={254} y={70}>
            <circle className="glim-route-refusal" r="6" />
          </At>
          <Parked x={128} y={70} />
        </Part>
      </>
    );
  } else if (form === "instance") {
    body = (
      <>
        <Part name="networks">
          <Area x={8} width={104} label={here} />
          <Area x={248} width={104} label={there} />
        </Part>
        <Part name="way" layer={1}>
          <path className="glim-scene-flow" d="M90 70 Q180 46 270 70" />
          <At x={60} y={70}>
            <circle className="glim-scene-ring glim-relay-ring glim-relay-home" r="34" />
          </At>
        </Part>
        <Part name="here" layer={3}>
          <g className="glim-relay-hop glim-relay-home">
            <Vault x={60} />
          </g>
          <Pill x={60} y={114} width={44} label={t("relay.diagramRelay")} />
        </Part>
        <Part name="there" layer={2}>
          <Vault x={300} />
        </Part>
        <Part name="letters" layer={4}>
          <Travel path="M90 70 Q180 46 270 70" leg="arc" />
          <Travel path="M270 70 Q180 46 90 70" leg="arc" back />
          <Parked x={180} y={58} />
        </Part>
      </>
    );
  } else {
    body = (
      <>
        <Part name="networks">
          <Area x={8} width={104} label={here} />
          <Area x={248} width={104} label={there} />
        </Part>
        <Part name="way" layer={1}>
          <path className="glim-scene-flow" d="M90 70 Q120 58 148 70 M212 70 Q240 82 270 70" />
          <At x={180} y={70}>
            <circle className="glim-scene-ring glim-relay-ring" r="30" />
          </At>
        </Part>
        <Part name="here" layer={2}>
          <Vault x={60} />
        </Part>
        <Part name="there" layer={2}>
          <Vault x={300} />
        </Part>
        <Part name="relay" layer={3}>
          <g className="glim-relay-hop">
            <image href={withinBase("/parleyport.svg")} x="148" y="38" width="64" height="62" className="glim-route-relay-mark" />
          </g>
          <text className="glim-route-name" x="180" y="138" textAnchor="middle">
            {t("relay.containerName")}
          </text>
          {form === "own" && <Pill x={180} y={155} width={84} label={t("relay.pic.selfHosted")} />}
        </Part>
        <Part name="letters" layer={4}>
          <Travel path="M90 70 Q120 58 150 70 L180 70" leg="in" />
          <Travel path="M180 70 L210 70 Q240 82 270 70" leg="out" />
          <Travel path="M270 70 Q240 82 210 70 L180 70" leg="in" back />
          <Travel path="M180 70 L150 70 Q120 58 90 70" leg="out" back />
          <Parked x={120} y={64} />
          <Parked x={240} y={76} />
        </Part>
      </>
    );
  }
  const at = RELAY_NAME_AT[form];
  return (
    <div className="glim-pic glim-scene glim-route relative" data-form={form}>
      <svg viewBox="0 0 360 166" role="img" aria-label={t(ROUTE_ALT[form])} className={ART}>
        {body}
      </svg>
      {tip && at && (
        <span
          className="absolute flex -translate-y-1/2"
          style={{ left: `${(at.x / 360) * 100}%`, top: `${(at.y / 166) * 100}%` }}
        >
          <InfoBubble tip={tip} />
        </span>
      )}
    </div>
  );
}

/** PhrasePicture is the picture on a phrase choice: a computer showing the
 *  twelve words it made, with the key they are, or a field taking the words
 *  of the first instance, with the lock they open. */
export function PhrasePicture({ kind }: { kind: "create" | "enter" }) {
  return (
    <svg viewBox="0 0 120 100" aria-hidden="true" className={ART}>
      <Part name="computer" layer={1}>
        <Kit name="computer" x={58} y={50} width={92} />
      </Part>
      {kind === "create" ? (
        <Part name="words" layer={2}>
          {[0, 1, 2].flatMap((row) =>
            [0, 1, 2].map((col) => (
              <rect key={`${row}${col}`} className="glim-art-fill-accent" x={24 + col * 24} y={19 + row * 13} width="20" height="8" rx="4" />
            )),
          )}
        </Part>
      ) : (
        <Part name="field" layer={2}>
          <rect className="glim-art-fill-stone-shade" x="24" y="18" width="68" height="38" rx="5" />
          {[0, 1].flatMap((row) =>
            [0, 1, 2].map((col) =>
              row === 1 && col === 2 ? null : (
                <rect key={`${row}${col}`} className="glim-art-fill-accent" x={29 + col * 20} y={25 + row * 13} width="17" height="8" rx="4" />
              ),
            ),
          )}
          <rect className="glim-art-fill-cut" x="70" y="37" width="2.5" height="11" rx="1.25" />
        </Part>
      )}
      <Part name={kind === "create" ? "key" : "lock"} layer={kind === "create" ? 3 : 4}>
        <g className="glim-art-pop glim-art-idle">
          {kind === "create" ? <Kit name="key" x={92} y={80} width={34} /> : <Kit name="padlock" x={94} y={74} width={24} />}
        </g>
      </Part>
    </svg>
  );
}

/** When something on a step card happens, as a share of the scene's loop. */
function at(share: number): CSSProperties {
  return { "--step-at": share } as CSSProperties;
}

/** The phrase as twelve word bars, three to a row, each showing at its own
 *  moment. */
function WordBars({
  x0,
  y0,
  width,
  from,
  step,
  span,
}: {
  x0: number;
  y0: number;
  width: number;
  /** When the first word shows, and how long after it each next one does. */
  from: number;
  step: number;
  span: "early" | "mid";
}) {
  const gap = width * 0.1;
  const bar = (width - 2 * gap) / 3;
  return (
    <>
      {Array.from({ length: 12 }, (_, k) => (
        <rect
          key={k}
          className={`glim-art-fill-accent glim-step-show-${span}`}
          style={at(from + k * step)}
          x={x0 + (k % 3) * (bar + gap)}
          y={y0 + Math.floor(k / 3) * 15}
          width={bar}
          height={8}
          rx={4}
        />
      ))}
    </>
  );
}

const CONFETTI = Array.from({ length: 28 }, (_, k) => {
  const dx = ((k * 37) % 220) - 110;
  return {
    "--peak-x": `${dx / 2}px`,
    "--peak-y": `${-26 - (k % 4) * 6}px`,
    "--fall-x": `${dx}px`,
    "--fall-y": `${30 + ((k * 53) % 75)}px`,
    "--spin": `${k % 2 ? 360 : -360}deg`,
  } as CSSProperties;
});

/** StepPicture is the drawing on step card 1, 2 or 3. The three play one
 *  scene: the first instance writes out the twelve words with the key they
 *  are, the next takes them in with the lock they open, and the two are
 *  paired. */
export function StepPicture({ step, t }: { step: 1 | 2 | 3; t: T }) {
  let body: ReactNode;
  if (step === 1) {
    body = (
      <>
        <Part name="sheet" layer={1}>
          <Kit name="sheet" x={98} y={78} width={100} only={["sheet-body"]} />
        </Part>
        <Part name="words" layer={2}>
          <WordBars x0={62} y0={50} width={72} from={0.11} step={0.006} span="early" />
        </Part>
        <Part name="key" layer={3}>
          <g className="glim-art-pop glim-art-idle">
            <Kit name="key" x={184} y={118} width={62} />
          </g>
        </Part>
      </>
    );
  } else if (step === 2) {
    body = (
      <>
        <Part name="computer" layer={1}>
          <Kit name="computer" x={104} y={78} width={150} />
        </Part>
        <Part name="words" layer={2}>
          <WordBars x0={54} y0={34} width={100} from={0.525} step={0.005} span="mid" />
        </Part>
        <Part name="lock" layer={3}>
          <g className="glim-art-pop glim-art-idle">
            <Kit name="padlock" x={204} y={110} width={40} />
          </g>
        </Part>
      </>
    );
  } else {
    body = (
      <>
        <Part name="way" layer={1}>
          <path className="glim-route-blocked" d="M86 94 H154" />
          <path className="glim-step-link" d="M86 94 H154" />
        </Part>
        <Part name="instances" layer={2}>
          <Kit name="vault" x={52} y={96} width={48} />
          <Kit name="vault" x={188} y={96} width={48} />
        </Part>
        <Part name="lock" layer={3}>
          <At x={120} y={94}>
            <g className="glim-art-pop">
              <g className="glim-step-lock">
                <Kit name="padlock" x={0} y={0} width={24} />
              </g>
            </g>
          </At>
        </Part>
        <Part name="letter" layer={4}>
          <At x={92} y={94}>
            <g className="glim-step-mail">
              <Kit name="letter" x={0} y={0} width={26} />
            </g>
          </At>
        </Part>
        <Part name="paired" layer={5}>
          <At x={120} y={28}>
            <circle className="glim-step-ring" r="14" />
            <g className="glim-step-badge">
              <g className="glim-step-badge-pop">
                <rect className="glim-step-badge-ground" x="-50" y="-13" width="100" height="26" rx="13" />
                <g transform="translate(-38 -6) scale(.75)" className="glim-step-badge-ink">
                  <IconCheck />
                </g>
                <text className="glim-step-badge-text" x="7" y="4.5" textAnchor="middle">
                  {t("pairing.paired")}
                </text>
              </g>
            </g>
            {CONFETTI.map((flight, k) => (
              <g key={k} className="glim-step-confetti" style={flight}>
                <rect className={`glim-step-confetti-${k % 4}`} x="-2" y="-3.5" width="4" height="7" rx="1" />
              </g>
            ))}
          </At>
        </Part>
      </>
    );
  }
  return (
    <svg viewBox="0 0 240 150" aria-hidden="true" data-step={step} className={`glim-step-pic ${ART}`}>
      {body}
    </svg>
  );
}

const CLOUD = "M5.4 16.5h9.2a3.9 3.9 0 0 0 .6-7.8A5.4 5.4 0 0 0 4.9 7.3a4.6 4.6 0 0 0 .5 9.2z";

/** RouteGlyph draws a relay route as a filled glyph, the way the selector's
 *  other glyphs are drawn; the two relay sources keep line glyphs. */
export function RouteGlyph({ kind }: { kind: RelayMode | "relay" | "server" }) {
  // useId has colons, which a url(#...) reference does not take in every browser.
  const cut = `route-cut${useId().replace(/[^\w-]/g, "")}`;
  const box = { viewBox: "0 0 20 20", width: 20, height: 20, "aria-hidden": true as const };
  const line = {
    ...box,
    fill: "none",
    stroke: "currentColor",
    strokeWidth: 1.7,
    strokeLinecap: "round" as const,
    strokeLinejoin: "round" as const,
  };
  switch (kind) {
    case "project":
      return (
        <svg {...box} fill="currentColor">
          <path d={CLOUD} />
        </svg>
      );
    case "own":
      return (
        <svg {...box} fill="currentColor">
          <path d="M10 2.4 2.3 9.2c-.5.4-.2 1.2.5 1.2h1.6V17a1 1 0 0 0 1 1h3.1v-4.6h3V18h3.1a1 1 0 0 0 1-1v-6.6h1.6c.7 0 1-.8.5-1.2z" />
        </svg>
      );
    case "off":
      // The slash is cut out of the cloud so it reads on any ground.
      return (
        <svg {...box} fill="currentColor">
          <mask id={cut}>
            <rect width="20" height="20" fill="white" />
            <path d="M3 3l14 14" stroke="black" strokeWidth="3.6" strokeLinecap="round" />
          </mask>
          <path d={CLOUD} mask={`url(#${cut})`} />
          <path d="M3.2 3.2l13.6 13.6" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
        </svg>
      );
    case "relay":
      return (
        <svg {...line}>
          <path d="M3.5 7h12M12.5 4l3 3-3 3M16.5 13h-12M7.5 10l-3 3 3 3" />
        </svg>
      );
    case "server":
      return (
        <svg {...line}>
          <rect x="3.5" y="9" width="13" height="8" rx="1.8" />
          <path d="M6.5 13h.01" />
          <path d="M7 5.8a4.4 4.4 0 0 1 6 0M4.8 3.6a7.6 7.6 0 0 1 10.4 0" />
        </svg>
      );
  }
}

export function FactGlyph({ kind }: { kind: "need" | "sees" | "search" | "shield" | "lock" | "hidden" }) {
  const common = {
    viewBox: "0 0 16 16",
    width: 16,
    height: 16,
    fill: "none",
    stroke: "currentColor",
    strokeWidth: 1.5,
    strokeLinecap: "round" as const,
    strokeLinejoin: "round" as const,
    "aria-hidden": true,
    className: "mt-0.5 shrink-0",
  };
  switch (kind) {
    case "need":
      return (
        <svg {...common}>
          <path d="M5 2.5h6M5 2.5a1 1 0 0 0-1 1V14h8V3.5a1 1 0 0 0-1-1" />
          <path d="M6.2 7.3l1.3 1.3 2.4-2.6M6.2 11h3.6" />
        </svg>
      );
    case "sees":
      return (
        <svg {...common}>
          <path d="M1.5 8S4 3.5 8 3.5 14.5 8 14.5 8 12 12.5 8 12.5 1.5 8 1.5 8z" />
          <circle cx="8" cy="8" r="2.1" />
        </svg>
      );
    case "search":
      return (
        <svg {...common}>
          <circle cx="7" cy="7" r="4.4" />
          <path d="M10.3 10.3 14 14" />
        </svg>
      );
    case "shield":
      return (
        <svg {...common}>
          <path d="M8 1.6 13.2 3.7v4c0 3.1-2.2 5.4-5.2 6.7-3-1.3-5.2-3.6-5.2-6.7v-4z" />
          <path d="M5.8 8.1 7.4 9.7 10.4 6.4" />
        </svg>
      );
    case "lock":
      return (
        <svg {...common}>
          <rect x="3" y="7" width="10" height="7" rx="1.6" fill="currentColor" stroke="none" />
          <path d="M5.2 7V5.1a2.8 2.8 0 0 1 5.6 0V7" />
        </svg>
      );
    case "hidden":
      return (
        <svg {...common}>
          <path d="M1.5 8S4 3.5 8 3.5 14.5 8 14.5 8 12 12.5 8 12.5 1.5 8 1.5 8z" />
          <circle cx="8" cy="8" r="2.1" />
          <path d="M2.6 2.6l10.8 10.8" />
        </svg>
      );
  }
}

/** The glyphs of the phrase card: the two answers to its question, the next
 *  step, the path to it, and the warning and done marks of the hints. */
export function PhraseGlyph({ kind, size = 16 }: { kind: "create" | "enter" | "arrow" | "chevron" | "warn" | "check"; size?: number }) {
  const common = {
    viewBox: "0 0 20 20",
    width: size,
    height: size,
    fill: "none",
    stroke: "currentColor",
    strokeLinecap: "round" as const,
    strokeLinejoin: "round" as const,
    "aria-hidden": true,
    className: "shrink-0",
  };
  switch (kind) {
    case "create":
      return (
        <svg {...common} strokeWidth={1.8}>
          <rect x="3" y="3" width="14" height="14" rx="3.5" />
          <path d="M10 6.8v6.4M6.8 10h6.4" />
        </svg>
      );
    case "enter":
      return (
        <svg {...common} strokeWidth={1.6}>
          <rect x="2.5" y="5" width="15" height="10" rx="2.2" />
          <path d="M5.5 8.2h.01M8.5 8.2h.01M11.5 8.2h.01M14.5 8.2h.01M6.5 11.8h7" />
        </svg>
      );
    case "arrow":
      return (
        <svg {...common} strokeWidth={2.4} className="shrink-0 rtl:-scale-x-100">
          <path d="M3.8 10h11.9M11.3 5.6 15.7 10l-4.4 4.4" />
        </svg>
      );
    case "chevron":
      return (
        <svg {...common} strokeWidth={2.4} className="shrink-0 rtl:-scale-x-100">
          <path d="M7.5 4.2 13.3 10l-5.8 5.8" />
        </svg>
      );
    case "warn":
      return (
        <svg {...common} strokeWidth={1.7}>
          <path d="M10 3 18 16.5H2z" />
          <path d="M10 8.2v3.6" />
          <circle cx="10" cy="14.1" r=".9" fill="currentColor" stroke="none" />
        </svg>
      );
    case "check":
      return (
        <svg {...common} strokeWidth={2.6}>
          <path d="M4.4 10.5 8.2 14.1 15.6 6.1" />
        </svg>
      );
  }
}
