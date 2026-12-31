// @vitest-environment jsdom
// Every explainer picture is a GlimStone picture in layers: it comes together
// from its depths while it tilts flat, then plays one small payoff. These
// tests read the markup the motion engine animates, so a part that would
// fight the engine is caught here rather than on screen.
import type { ReactNode } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

import { I18nProvider, useT } from "../lib/i18n";
import { AreasPicture, BackupPicture, DeskWelcomePicture, PlacePicture } from "./welcomeArt";
import { DedupScene } from "./entry/DedupScene";
import { DumpScene } from "./entry/DumpScene";
import { EmergencyScene } from "./restore/EmergencyScene";
import { TargetScene } from "./restore/TargetScene";
import { CopyScene, LockScene } from "./storage/scenes";
import { NetPicture } from "../pages/instances/NetPicture";
import { PlacementPicture } from "../pages/instances/placementArt";
import { PhrasePicture, RouteDiagram, StepPicture } from "../pages/settings/pairing/pairingArt";
import { CryptScene, CheckSteps } from "../pages/settings/pictures";
import { Kit, Lit, TOP_LAYER } from "./art";
import { AskArt } from "./askArt";
import { EmptyArt } from "./emptyArt";

afterEach(cleanup);

const PAYOFF = ["glim-art-pop", "glim-art-turn", "glim-art-draw", "glim-art-burst"];
const BOX = { provider: "", kind: "offsite" as const, name: "Storage Box" };

function Steps({ step }: { step: 1 | 2 | 3 }) {
  const { t } = useT();
  return <StepPicture step={step} t={t} />;
}

function Route({ form }: { form: "project" | "own" | "instance" | "off" }) {
  const { t } = useT();
  return <RouteDiagram form={form} t={t} />;
}

const PICTURES: [string, ReactNode][] = [
  ["the areas of the welcome", <AreasPicture />],
  ["the place of the welcome", <PlacePicture />],
  ["the first backup of the welcome", <BackupPicture done="Backed up" />],
  ["the desktop welcome", <DeskWelcomePicture done="Backed up" />],
  ["the dedup scene", <DedupScene id="art-test" read={100} added={10} />],
  ["the dump scene", <DumpScene on stops file="database.sql" />],
  ["the dump scene without a dump", <DumpScene on={false} stops={false} file="database.sql" />],
  ["the emergency scene", <EmergencyScene />],
  ["a restore beside the original", <TargetScene where="beside" playing />],
  ["a restore over the original", <TargetScene where="replace" playing kept />],
  ["a restore into a folder", <TargetScene where="folder" playing />],
  ["a restore as a ZIP", <TargetScene where="zip" playing />],
  ["the copy scene", <CopyScene target={BOX} />],
  ["the lock scene", <LockScene place={BOX} locked />],
  ["the lock scene without a lock", <LockScene place={BOX} locked={false} />],
  ["a node sending to the receiver", <PlacementPicture kind="receiver" on />],
  ["a node at a storage location", <PlacementPicture kind="location" on />],
  ["a node fetched as a copy", <PlacementPicture kind="node" on />],
  ["the first pairing step", <Steps step={1} />],
  ["the second pairing step", <Steps step={2} />],
  ["the third pairing step", <Steps step={3} />],
  ["the picture of making a phrase", <PhrasePicture kind="create" />],
  ["the picture of entering a phrase", <PhrasePicture kind="enter" />],
  ["the steps of a check", <CheckSteps percent={30} startTest offsite />],
  ["the encryption scene", <CryptScene sealed />],
  ...(["calendar", "yard", "screens", "runs", "clear", "dumps", "plugins", "snapshots", "keys", "log", "signin", "switch", "unreadable"] as const).map((name): [string, ReactNode] => [`the empty picture ${name}`, <EmptyArt name={name} />]),
  ...(["delete", "everywhere", "offsite", "move", "upload", "restore"] as const).map((name): [string, ReactNode] => [`the question picture ${name}`, <AskArt name={name} />]),
  [
    "the net of instances",
    <NetPicture
      selfName="cellar"
      nodes={[
        { key: "m1", kind: "peer", name: "attic", sub: "Direct", dim: false, flows: [{ dir: "out", role: "receiver", waiting: false }] },
        { key: "m3", kind: "phone", name: "Pixel", sub: "App", dim: false, flows: [] },
      ]}
      hot={null}
    />,
  ],
];

// The relay route is GlimStone's picture and plays no payoff of its own: its
// letters travel instead.
const ROUTES: [string, ReactNode][] = [
  ["the route over ParleyPort", <Route form="project" />],
  ["the route over an own relay", <Route form="own" />],
  ["the route over an instance", <Route form="instance" />],
];

function scenes(picture: ReactNode): SVGSVGElement[] {
  const { container } = render(
    <I18nProvider>
      <MemoryRouter>{picture}</MemoryRouter>
    </I18nProvider>,
  );
  return [...container.querySelectorAll<SVGSVGElement>("svg.glim-art.glim-art-scene")];
}

function layerOf(el: Element): number {
  const hit = [...el.classList].find((c) => /^glim-art-l\d+$/.test(c));
  return hit ? Number(hit.slice("glim-art-l".length)) : 0;
}

function expectLayered(svg: SVGSVGElement, payoff: boolean) {
  const parts = [...svg.querySelectorAll("[data-part]")];
  expect(parts.length).toBeGreaterThanOrEqual(3);
  expect(new Set(parts.map(layerOf)).size).toBeGreaterThanOrEqual(3);
  for (const part of parts) {
    expect(part.parentElement?.closest("[data-part]")).toBeNull();
    expect([...part.classList].filter((c) => !/^glim-art-l\d+$/.test(c))).toEqual([]);
    expect(layerOf(part)).toBeLessThanOrEqual(TOP_LAYER);
  }
  for (const layered of svg.querySelectorAll("[class*='glim-art-l']")) {
    expect(layered.hasAttribute("data-part")).toBe(true);
  }
  const payoffs = [...svg.querySelectorAll(PAYOFF.map((c) => `.${c}`).join(","))];
  if (payoff) expect(payoffs.length).toBeGreaterThan(0);
  for (const el of payoffs) {
    expect(el.closest("[data-part]")).not.toBeNull();
    expect(el.hasAttribute("transform")).toBe(false);
    if (el.classList.contains("glim-art-draw")) expect(el.getAttribute("pathLength")).toBe("1");
    else expect([...el.classList].filter((c) => c !== "glim-art-idle" && c !== "glim-art-twinkle")).toHaveLength(1);
  }
}

describe("a picture in layers", () => {
  it.each(PICTURES)("%s comes together from its depths and ends on a payoff", (_, picture) => {
    const found = scenes(picture);
    expect(found.length).toBeGreaterThan(0);
    for (const svg of found) expectLayered(svg, true);
  });

  it.each(ROUTES)("%s comes together from its depths", (_, picture) => {
    const found = scenes(picture);
    expect(found).toHaveLength(1);
    expectLayered(found[0], false);
  });

  it("draws a kit piece in the picture's own units, so a payoff around it keeps its middle", () => {
    const { container } = render(
      <svg viewBox="0 0 100 100">
        <g className="glim-art-pop">
          <Kit name="vault" x={50} y={50} width={40} />
        </g>
      </svg>,
    );
    const pop = container.querySelector(".glim-art-pop")!;
    expect(pop.querySelector("svg")).toBeNull();
    expect(pop.querySelector("[data-kit='vault-door']")).not.toBeNull();
  });

  it("stands the vault on its feet, with no plinth under it", () => {
    const { container } = render(
      <svg viewBox="0 0 100 100">
        <Kit name="vault" x={50} y={50} width={40} />
      </svg>,
    );
    expect(container.querySelectorAll("[data-kit='vault-body'] rect")).not.toHaveLength(0);
    expect(container.querySelector(".glim-art-plinth, [data-kit$='-plinth']")).toBeNull();
  });

  it.each(PICTURES)("%s is drawn in flat fills, with no gradient, bright edge or blurred shadow", (_, picture) => {
    for (const svg of scenes(picture)) {
      expect(svg.querySelector("linearGradient, radialGradient, [filter], .glim-art-rim")).toBeNull();
    }
  });

  it("lights the upper left half of a body and leaves the rest in its shade", () => {
    const { container } = render(
      <svg>
        <Lit tone="accent" shape={{ x: 0, y: 0, width: 40, height: 40 }} />
      </svg>,
    );
    expect(container.querySelector("rect.glim-art-fill-accent-shade")).not.toBeNull();
    expect(container.querySelector("path.glim-art-fill-accent")?.getAttribute("d")).toBe("M0 0H40L0 40Z");
  });

  it("starts the lit half of a rounded body where its diagonal crosses the corner", () => {
    const { container } = render(
      <svg>
        <Lit tone="stone" shape={{ x: 0, y: 0, width: 40, height: 40, rx: 10 }} />
      </svg>,
    );
    const d = container.querySelector("path.glim-art-fill-stone")!.getAttribute("d")!;
    const [x, y] = d.slice(1).split(/[ A]/).map(Number);
    expect(x + y).toBeCloseTo(40, 1);
    expect(Math.hypot(x - 30, y - 10)).toBeCloseTo(10, 1);
  });

  it("brings the relay route's parts in the order GlimStone draws them", () => {
    const [svg] = scenes(<Route form="project" />);
    const order = [...svg.querySelectorAll("[data-part]")].map((p) => `${p.getAttribute("data-part")}:${layerOf(p)}`);
    expect(order).toEqual(["networks:0", "way:1", "here:2", "there:2", "relay:3", "letters:4"]);
  });
});
