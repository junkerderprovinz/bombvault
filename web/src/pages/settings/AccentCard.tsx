import { useCallback, useMemo, useState, useSyncExternalStore } from "react";
import { componentText } from "@glimstone/core";
import { AccentChoice, ToneChoice } from "../../components/AccentChoice";
import { InfoBubble } from "../../components/InfoBubble";
import { Selector } from "../../components/Selector";
import { IconToneNeutral, IconToneSoft, IconToneStrong } from "../../components/glyphs";
import { SettingRow } from "../../components/storage/rows";
import {
  getAccent,
  setAccent,
  chooseSystemAccent,
  subscribeSystemAccent,
  systemAccent,
  systemAccentChosen,
  SYSTEM_ACCENT,
} from "../../lib/accent";
import { getTone, getToneStrength, setTone, setToneStrength, TONE_STRENGTHS, type ToneStrength } from "../../lib/look";
import { watchDarkShowing } from "../../lib/theme";
import { useT } from "../../lib/i18n";

// The device's colour has a tone per theme, so a theme switch changes it too.
function subscribeSystemColour(onChange: () => void): () => void {
  const stopSource = subscribeSystemAccent(onChange);
  const stopTheme = watchDarkShowing(onChange);
  return () => {
    stopSource();
    stopTheme();
  };
}

/** useSystemAccent is the device's colour for the theme on screen, or
 *  undefined where it has none and the wand swatch stays away. */
export function useSystemAccent(): string | undefined {
  return useSyncExternalStore(subscribeSystemColour, systemAccent);
}

/** The accent row as the settings store it: the word system while the
 *  device's colour is chosen and shown, otherwise the stored hex. It hands
 *  back the value, the way to choose, and a way to read the stored choice
 *  again after something else wrote it. */
export function useAccentChoice(): [string, (next: string) => void, () => void] {
  const [accent, setAccentLocal] = useState(getAccent);
  const [systemChosen, setSystemChosen] = useState(systemAccentChosen);
  const system = useSystemAccent();
  const value = systemChosen && system !== undefined ? SYSTEM_ACCENT : accent;
  function choose(next: string) {
    if (next === SYSTEM_ACCENT) {
      chooseSystemAccent();
      setSystemChosen(true);
      return;
    }
    setAccent(next);
    setAccentLocal(next);
    setSystemChosen(false);
  }
  const reread = useCallback(() => {
    setAccentLocal(getAccent());
    setSystemChosen(systemAccentChosen());
  }, []);
  return [value, choose, reread];
}

const TONE_GLYPHS: Record<ToneStrength, React.ReactNode> = {
  neutral: <IconToneNeutral />,
  soft: <IconToneSoft />,
  strong: <IconToneStrong />,
};

export function AccentCard({
  t,
  rainbowOn = false,
}: {
  t: ReturnType<typeof useT>["t"];
  /** While rainbow mode owns the colours the row is dimmed and inert rather
   *  than hidden, so it still shows that an accent exists. The rainbow only
   *  overrides --accent on elements with `.glim-hue`, so the hint says how to
   *  choose an accent again rather than claiming it has no effect. */
  rainbowOn?: boolean;
}) {
  const { lang } = useT();
  const words = useMemo(() => componentText(lang), [lang]);
  const [accent, chooseAccent] = useAccentChoice();
  const system = useSystemAccent();

  return (
    // The dimming sits on the label and the discs rather than on the row:
    // opacity applies to a whole subtree, and the info bubble in the row has
    // to stay readable.
    <div className="flex items-center gap-3 flex-wrap">
      <span className={`text-sm text-stone-text ${rainbowOn ? "opacity-45" : ""}`}>{t("settings.accentColor")}</span>
      {/* Only while the rainbow owns the colours: an (i) that is always there
          would suggest the control itself needs explaining. */}
      {rainbowOn && <InfoBubble tip={t("settings.accentRainbowHint")} />}
      <div className={`ms-auto ${rainbowOn ? "opacity-45" : ""}`}>
        <AccentChoice
          label={t("settings.accentColor")}
          text={words.accentChoice}
          value={accent}
          system={system}
          disabled={rainbowOn}
          onChange={chooseAccent}
        />
      </div>
    </div>
  );
}

/** ToneRow is the ground tone under the accent: the stone follows the accent
 *  until a colour of its own is picked. */
export function ToneRow() {
  const { lang } = useT();
  const words = useMemo(() => componentText(lang), [lang]);
  const [tone, setToneLocal] = useState(getTone);
  return (
    <div className="flex items-center gap-3 flex-wrap">
      <span className="text-sm text-stone-text">{words.tone.label}</span>
      <div className="ms-auto">
        <ToneChoice
          label={words.tone.label}
          text={words.toneChoice}
          value={tone}
          onChange={(next) => {
            setTone(next);
            setToneLocal(next);
          }}
        />
      </div>
    </div>
  );
}

/** ToneStrengthRow sets how much of the ground tone the stone takes. It stands
 *  beside the design in the first card, since it tints every surface. */
export function ToneStrengthRow() {
  const { lang } = useT();
  const words = useMemo(() => componentText(lang), [lang]);
  const [strength, setStrengthLocal] = useState(getToneStrength);
  return (
    <SettingRow label={words.tone.label} hint={words.tone.hint}>
      <Selector
        items={TONE_STRENGTHS.map((s) => ({ id: s, label: words.tone[s], icon: TONE_GLYPHS[s] }))}
        label={words.tone.strength}
        select="one"
        active={strength}
        onChange={(id) => {
          const next = id as ToneStrength;
          setToneStrength(next);
          setStrengthLocal(next);
        }}
        inline
      />
    </SettingRow>
  );
}

// IconResetArrow is the glyph of the rainbow-palette reset badge. It is bolder
// than IconRecovery and IconRestore because at 16px, beside a row of saturated
// swatches, a thinner ring reads as a "C".
export function IconResetArrow() {
  return (
    <svg viewBox="0 0 16 16" width="16" height="16" fill="currentColor" aria-hidden="true">
      <path d="M14 8A6 6 0 1 1 8 2L8 4.7A3.3 3.3 0 1 0 11.3 8Z" />
      <path d="M8 1 3.5 3 8 5Z" />
    </svg>
  );
}
