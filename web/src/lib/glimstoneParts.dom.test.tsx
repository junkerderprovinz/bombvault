// @vitest-environment jsdom
// GlimStone's components draw class names whose look lives in its tokens.css,
// and index.css carries this app's copy of those rules, so a part missing there
// renders bare. Each component here is drawn as a screen of this app reaches it,
// and every class it draws that tokens.css styles needs a rule in index.css too.
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";
import { componentText } from "@glimstone/core";
import { BackupCard } from "@glimstone/react/BackupCard";
import { BusyRing } from "@glimstone/react/BusyRing";
import { ConfirmDialog } from "@glimstone/react/ConfirmDialog";
import { PasswordField } from "@glimstone/react/PasswordField";
import { ProgressBar } from "@glimstone/react/ProgressBar";
import { Select } from "@glimstone/react/Select";
import { Notice } from "@glimstone/react/Notice";
import { Selector } from "@glimstone/react/Selector";
import { UnavailableNotice } from "@glimstone/react/UnavailableNotice";

const RAW = readFileSync(join(dirname(fileURLToPath(import.meta.url)), "..", "index.css"), "utf8");
const CSS = RAW.replace(/\/\*[\s\S]*?\*\//g, "").replace(/\s+/g, " ");

const classesIn = (css: string) => new Set([...css.replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/\.(glim-[\w-]+)/g)].map((m) => m[1]));
const GLIMSTONE = classesIn(readFileSync(createRequire(import.meta.url).resolve("@glimstone/core/tokens.css"), "utf8"));
const OURS = classesIn(RAW);

// tokens.css styles a group only beside a second one, and the list a strip
// turns into always has one.
const STYLED_IN_PAIRS = new Set(["glim-select-group"]);

function unstyled(): string[] {
  const drawn = new Set<string>();
  for (const el of document.body.querySelectorAll("[class]")) {
    for (const c of Array.from(el.classList)) if (c.startsWith("glim-")) drawn.add(c);
  }
  return [...drawn].filter((c) => GLIMSTONE.has(c) && !OURS.has(c) && !STYLED_IN_PAIRS.has(c)).sort();
}

const noop = () => {};
const options = ["One hour", "One day", "One week"].map((label, i) => ({ value: String(i), label }));

const PARTS: [string, ReactElement][] = [
  // The fortress status window while it loads, and a window's busy action.
  ["the busy ring", <BusyRing size="small" delay={0} />],
  // Removing a passkey, session, token or service from the sign-in tile.
  [
    "the confirmation",
    <ConfirmDialog title="Remove" message="Remove this passkey? It stops working at once." confirmLabel="Remove" cancelLabel="Cancel" onConfirm={noop} onCancel={noop} />,
  ],
  // A password shorter than the sign-in's minimum, with the eye that shows it.
  ["the password field", <PasswordField aria-label="Password" value="short" onChange={noop} note="At least 12 characters" />],
  // The fortress's permission filter and the sign-in tile's choices.
  ["the sliding strip", <Selector inline activation="manual" value="a" onChange={noop} items={[{ id: "a", label: "All" }, { id: "b", label: "Asked" }]} />],
  // A fortress job that reports no figure yet.
  ["the progress bar without a value", <ProgressBar value={undefined} label="Copying" />],
  // The list a strip turns into when its choices do not fit the width.
  ["the list a strip turns into", <Select label="Lifetime" hideLabel wrap width="fill" options={options} value="1" onChange={noop} />],
  // A warning in a card, such as the API tokens' missing password, with its button and cross.
  [
    "the notice",
    <Notice tone="warn" action={<button type="button">Set a password</button>} onDismiss={noop}>
      Anyone who reaches the page can create a token.
    </Notice>,
  ],
  // The sign-in tile's passkeys on a browser without them, dismissible.
  ["the notice in place of a control", <UnavailableNotice title="No passkeys here" reason="This browser cannot make one." onDismiss={noop} />],
  // The desktop app's settings backup.
  ["the settings backup", <BackupCard text={componentText("en").backupCard} app="BombVault" onExport={() => Promise.resolve()} onImport={() => Promise.resolve()} />],
];

afterEach(cleanup);

describe("GlimStone's parts", () => {
  it.each(PARTS)("are all drawn for %s", (_name, ui) => {
    render(ui);
    expect(unstyled()).toEqual([]);
  });
});

describe("the busy ring", () => {
  it("turns where motion is allowed and stands still at off and under reduced motion, except for the storm", () => {
    expect(CSS).toMatch(/@media \(prefers-reduced-motion: no-preference\) \{ :root:not\(\[data-motion="off"\]\) \.glim-busy-ring-arc \{ animation: glim-busy-cw /);
    expect(CSS).toMatch(/@media \(prefers-reduced-motion: reduce\) \{ :root\[data-motion="storm"\] \.glim-busy-ring-arc \{ animation: glim-busy-cw /);
    expect(CSS.match(/animation: glim-busy-cw /g)).toHaveLength(2);
  });

  it("draws in the text colour in a Windows contrast theme, which drops its gradients", () => {
    expect(CSS).toMatch(/@media \(forced-colors: active\) \{ \.glim-busy-ring \{ forced-color-adjust: none; color: CanvasText; \}/);
  });
});
