// Vitest setup; how long waitFor and the findBy queries look before giving up.
//
// The library's one second runs out on a machine that runs several suites at
// once, while the page under test is still on its way. Wired via
// test.setupFiles in vitest.config.ts, for the suites that have a DOM.
if (typeof window !== "undefined") {
  const { configure } = await import("@testing-library/react");
  configure({ asyncUtilTimeout: 5000 });
}
