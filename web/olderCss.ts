import postcss, { type AtRule, type Container, type Declaration, type Rule } from "postcss";

const SINGLE = ["translate", "rotate", "scale"] as const;
type Single = (typeof SINGLE)[number];

const TRANSFORM = [...SINGLE, "transform"].map((name) => `var(--older-${name}, )`).join(" ");

const OKLCH = /oklch\(([\d.]+)% ([\d.]+) ([\d.]+)(?:\/([\d.]+))?\)/g;
const PLAIN = /#[\da-f]{3,6}\b|rgba\([^)]*\)/gi;

/** Selectors that make a browser without them drop the whole list they stand in. */
const YOUNG_SELECTOR = /:has\(|:dir\(|:user-(?:in)?valid|:popover-open|:open|::details-content/;

/**
 * Rewrites the built stylesheet for browsers without color-mix(), Chromium
 * before 111 among them, which Android's web view often is. Some of them also
 * lack cascade layers, container queries, width ranges or single transforms.
 * Colours and widths come out close to the original, not equal to it.
 */
export function olderCss(css: string): string {
  const root = postcss.parse(css);
  root.walkAtRules("supports", (rule) => {
    if (rule.params.includes("color-mix(")) rule.replaceWith(rule.nodes ?? []);
  });
  root.walkAtRules("media", (rule) => {
    rule.params = widths(rule.params);
  });
  root.walkAtRules("container", containerToMedia);
  root.walkRules(splitSelectors);
  const tones = new Map<string, string>();
  root.walkDecls((decl) => {
    decl.value = decl.value.replace(OKLCH, (_, l, c, h, alpha) =>
      rgba(oklchToRgb(l / 100, +c, +h), alpha ?? 1),
    );
    if (/^--(status|stone)-/.test(decl.prop) && isPlain(decl.value)) tones.set(decl.prop, decl.value);
  });
  root.walkDecls((decl) => {
    if (decl.value === "revert-layer") {
      decl.remove();
      return;
    }
    decl.value = plainColours(decl.prop, decl.value, tones)
      .replace(/(\d)dvh\b/g, "$1vh")
      .replace(/,\)/g, ", )");
    if (/^--tw-scale-[xyz]$/.test(decl.prop)) decl.value = scaleNumber(decl.value);
    if (/^(transition|transition-property|will-change)$/.test(decl.prop)) {
      decl.value = decl.value.replace(/(^|,\s*)(?:translate|rotate|scale)\b/g, "$1transform");
    }
  });
  joinTransforms(root);
  flattenLayers(root);
  return root.toString();
}

function widths(params: string): string {
  return params.replace(
    /\((width|height)\s*(<=|>=)\s*([^)]+)\)/g,
    (_, side, sign, size) => `(${sign === "<=" ? "max" : "min"}-${side}:${size})`,
  );
}

function containerToMedia(rule: AtRule) {
  const [, not, size] =
    /^(?:(?!not\b)[\w-]+\s+)?(not\s+)?(\((?:width|height)[^)]*\))$/.exec(rule.params) ?? [];
  if (!size) {
    rule.remove();
    return;
  }
  rule.name = "media";
  rule.params = `${not ? "not all and " : ""}${widths(size)}`;
}

function splitSelectors(rule: Rule) {
  if (rule.selectors.length < 2 || !YOUNG_SELECTOR.test(rule.selector)) return;
  for (const selector of rule.selectors) rule.before(rule.clone({ selector }));
  rule.remove();
}

/** Splits at the commas or spaces outside any brackets. */
function split(value: string, at: RegExp): string[] {
  const parts = [""];
  let depth = 0;
  for (const c of value) {
    if (c === "(") depth++;
    if (c === ")") depth--;
    if (depth === 0 && at.test(c)) parts.push("");
    else parts[parts.length - 1] += c;
  }
  return parts.map((p) => p.trim()).filter(Boolean);
}

function plainColours(prop: string, value: string, tones: Map<string, string>): string {
  let from = value.lastIndexOf("color-mix(");
  while (from >= 0) {
    const open = from + "color-mix(".length;
    let end = open;
    for (let depth = 1; depth > 0; end++) {
      if (value[end] === "(") depth++;
      if (value[end] === ")") depth--;
    }
    const [, a, b] = split(value.slice(open, end - 1), /,/);
    value = value.slice(0, from) + strongerColour(prop, a, b, tones) + value.slice(end);
    from = value.lastIndexOf("color-mix(");
  }
  return value;
}

function strongerColour(prop: string, a: string, b: string, tones: Map<string, string>): string {
  const [colourA, shareA] = colourAndShare(a);
  const [colourB, shareB] = colourAndShare(b);
  const share = shareA ?? 100 - (shareB ?? 50);
  const tone = tones.get(/^var\((--[\w-]+)\)$/.exec(colourA)?.[1] ?? "");
  if (colourB === "transparent" && tone)
    return tone.replace(PLAIN, (literal) => rgba(channels(literal), share / 100));
  // The accent is the user's choice, so its wash cannot be worked out here. A
  // faint wash can go, faint words cannot.
  if (colourB === "transparent" && /^(color|fill|stroke)$/.test(prop)) return colourA;
  return share >= 50 ? colourA : colourB;
}

function colourAndShare(part: string): [string, number | undefined] {
  const [colour, share] = split(part, /\s/);
  if (share === undefined) return [colour, undefined];
  return [colour, share.endsWith("%") ? parseFloat(share) : 0];
}

/** Whether the value holds literal colours alone, one for each scheme or one for both. */
function isPlain(value: string): boolean {
  return (
    value
      .replace(PLAIN, "")
      .replace(/var\(--[\w-]+,|\)/g, "")
      .trim() === ""
  );
}

function channels(literal: string): number[] {
  if (!literal.startsWith("#")) return literal.slice("rgba(".length).split(",").slice(0, 3).map(Number);
  const hex = literal.length < 7 ? literal.replace(/[\da-f]/gi, "$&$&") : literal;
  return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
}

function rgba(rgb: number[], alpha: number | string): string {
  return `rgba(${rgb.join(",")},${Number(alpha)})`;
}

function oklchToRgb(l: number, c: number, h: number): number[] {
  const a = c * Math.cos((h * Math.PI) / 180);
  const b = c * Math.sin((h * Math.PI) / 180);
  const L = (l + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const M = (l - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const S = (l - 0.0894841775 * a - 1.291485548 * b) ** 3;
  return [
    4.0767416621 * L - 3.3077115913 * M + 0.2309699292 * S,
    -1.2684380046 * L + 2.6097574011 * M - 0.3413193965 * S,
    -0.0041960863 * L - 0.7034186147 * M + 1.707614701 * S,
  ].map((x) => {
    const clipped = Math.min(1, Math.max(0, x));
    return Math.round(255 * (clipped <= 0.0031308 ? 12.92 * clipped : 1.055 * clipped ** (1 / 2.4) - 0.055));
  });
}

function scaleNumber(value: string): string {
  return value.replace(/^(-?[\d.]+)%$/, (_, n) => String(Number(n) / 100));
}

function transformOf(name: Single, value: string): string {
  if (value === "none") return "";
  const parts = split(value, /\s/);
  return `${name}(${(name === "scale" ? parts.map(scaleNumber) : parts).join(", ")})`;
}

/** The single transforms and transform itself each keep a variable, so that rules for one element still add up. */
function joinTransforms(root: Container) {
  const used = new Set<string>();
  root.walkRules((rule) => {
    const decls = rule.nodes.filter(
      (n): n is Declaration => n.type === "decl" && [...SINGLE, "transform"].includes(n.prop),
    );
    if (decls.length === 0) return;
    const last = decls[decls.length - 1];
    if (inKeyframes(rule)) {
      if (decls.every((d) => d.prop === "transform")) return;
      const value = decls
        .map((d) => (d.prop === "transform" ? d.value : transformOf(d.prop as Single, d.value)))
        .filter(Boolean);
      last.after(last.clone({ prop: "transform", value: value.join(" ") || "none" }));
      for (const d of decls) d.remove();
      return;
    }
    last.after(last.clone({ prop: "transform", value: TRANSFORM }));
    for (const d of decls) {
      const value =
        d.prop === "transform" ? d.value.replace(/^none$/, "") : transformOf(d.prop as Single, d.value);
      d.prop = `--older-${d.prop}`;
      d.value = value || " ";
      used.add(d.prop);
    }
  });
  for (const name of used) {
    root.prepend(postcss.parse(`@property ${name}{syntax:"*";inherits:false}`).nodes);
  }
}

function inKeyframes(rule: Rule): boolean {
  return rule.parent?.type === "atrule" && (rule.parent as AtRule).name.endsWith("keyframes");
}

/**
 * Takes the rules out of their layers. An added :not(#\#) weighs as much as an
 * id and matches everything, so one per layer keeps the later layer on top.
 */
function flattenLayers(root: Container) {
  const order: string[] = [];
  root.walkAtRules("layer", (layer) => {
    const names = split(layer.params, /,/);
    if (names.length === 0 || (layer.nodes && names.length > 1) || layer.params.includes(".")) {
      throw new Error(`olderCss cannot place the layer "${layer.params}"`);
    }
    for (const name of names) if (!order.includes(name)) order.push(name);
    if (!layer.nodes) layer.remove();
  });
  const rules: Rule[] = [];
  root.walkRules((rule) => {
    if (!inKeyframes(rule)) rules.push(rule);
  });
  for (const rule of rules) {
    const level = levelOf(rule, order);
    const important = rule.nodes.filter((n) => n.type === "decl" && n.important);
    if (important.length > 0) {
      // Between important declarations the earlier layer wins.
      const own = rule.clone({ nodes: [] });
      own.append(important);
      own.selectors = weigh(own.selectors, order.length - level);
      rule.after(own);
    }
    if (rule.nodes.length === 0) rule.remove();
    else rule.selectors = weigh(rule.selectors, level);
  }
  root.walkAtRules("layer", (layer) => {
    layer.replaceWith(layer.nodes ?? []);
  });
}

function levelOf(rule: Rule, order: string[]): number {
  for (let p: Container | undefined = rule.parent as Container; p; p = p.parent as Container | undefined) {
    if (p.type === "atrule" && (p as AtRule).name === "layer") return order.indexOf((p as AtRule).params);
  }
  return order.length;
}

function weigh(selectors: string[], times: number): string[] {
  return selectors.map((s) =>
    s.replace(/^(?:\*|[a-zA-Z][\w-]*)?/, (type) => type + ":not(#\\#)".repeat(times)),
  );
}
