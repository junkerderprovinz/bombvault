export const readFileSync = (): never => {
  throw new Error("no files in the preview");
};
export const existsSync = () => false;
export const mkdirSync = () => undefined;
