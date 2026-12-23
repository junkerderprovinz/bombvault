import { useEffect, useState } from "react";
import { getSettingsCopies, type SettingsCopies } from "./api";

/** How often the server looks whether a copy is due. */
const LOOK_MS = 60_000;

/** The automatic copies of the settings, null until the server has listed them. */
export function useSettingsCopies(): SettingsCopies | null {
  const [copies, setCopies] = useState<SettingsCopies | null>(null);
  useEffect(() => {
    let alive = true;
    const load = () => {
      getSettingsCopies()
        .then((res) => {
          if (alive && res.ok) setCopies(res);
        })
        .catch(() => undefined);
    };
    load();
    const timer = setInterval(load, LOOK_MS);
    window.addEventListener("bv:settings-changed", load);
    return () => {
      alive = false;
      clearInterval(timer);
      window.removeEventListener("bv:settings-changed", load);
    };
  }, []);
  return copies;
}
