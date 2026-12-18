// Mirrors GlimStone's EMPTY_ART until the package carries it: the house
// pictures of empty states, as the markup of the files in art/.

const SOURCES = import.meta.glob<string>("./art/*.svg", { query: "?raw", import: "default", eager: true });

/** The house pictures of empty states, as SVG markup for `.glim-empty-art`. */
export const EMPTY_ART = Object.fromEntries(
  Object.entries(SOURCES).map(([path, markup]) => [path.slice("./art/".length, -".svg".length), markup]),
) as Record<EmptyArtName, string>;

export type EmptyArtName =
  | "empty-fortress"
  | "empty-permissions";
