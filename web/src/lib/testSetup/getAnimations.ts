// Vitest setup; guarded Element.prototype.getAnimations stub.
//
// GlimStone's windows keep a copy of themselves on screen while they close and
// ask it for its leave animation, which jsdom does not run. Wired via
// test.setupFiles in vitest.config.ts.
//
// An empty list is what a browser answers under reduced motion, so the copy
// goes at once. The guard covers the node-env suites, where Element is
// undefined.
if (typeof Element !== "undefined" && typeof Element.prototype.getAnimations !== "function") {
  Element.prototype.getAnimations = () => [];
}
