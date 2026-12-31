// Vitest setup; stand-ins for the 2d context and Path2D.
//
// jsdom has neither, and GlimStone's sign-in screens draw without asking, so
// every suite that shows the Look page or the sign-in page would end in
// unhandled TypeErrors. Every call and property answers with the stand-in
// itself, so a gradient is there to use and nothing is drawn. The guard covers
// the node-env suites, where HTMLCanvasElement is undefined.
const blank: object = new Proxy(function () {}, {
  get: (_, key) => (key === "data" ? [0, 0, 0, 0] : blank),
  set: () => true,
  apply: () => blank,
  construct: () => blank,
});

if (typeof HTMLCanvasElement !== "undefined") {
  HTMLCanvasElement.prototype.getContext = (() => blank) as unknown as HTMLCanvasElement["getContext"];
  globalThis.Path2D ??= blank as typeof Path2D;
}
