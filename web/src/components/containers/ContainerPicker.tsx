import { useEffect, useRef, useState } from "react";
import type { Container, OkEnvelope } from "../../lib/api";
import { CheckList } from "../CheckList";
import { useT } from "../../lib/i18n";
import { Button } from "../Button";
import { SelectDot } from "../backups/SelectMark";
import { useToast } from "../../lib/toast";

type T = ReturnType<typeof useT>["t"];

// ContainerPicker picks other containers by name, each pick saved as it is
// ticked. The choices come from candidates, so a name cannot be typed in a way
// that never matches. A saved name outside them stays listed and removable,
// marked with missingText.
export function ContainerPicker({
  initial,
  candidates,
  title,
  emptyText,
  missingText,
  isMissing,
  save,
  t,
}: {
  initial: string[];
  candidates: Container[];
  /** The trigger's label and the listbox's name. */
  title: string;
  emptyText: string;
  missingText: string;
  /** Whether a chip carries missingText; by default a name outside candidates does. */
  isMissing?: (name: string) => boolean;
  save: (names: string[]) => Promise<OkEnvelope>;
  t: T;
}) {
  const [selected, setSelected] = useState<Set<string>>(() => new Set(initial));
  const [pickerOpen, setPickerOpen] = useState(false);
  // On the button, not its wrapper: CheckList sizes the portalled panel
  // to what this ref measures, and the wrapper is a flex item that stretches
  // to the card's full width.
  const pickerRef = useRef<HTMLButtonElement>(null);
  const { push } = useToast();
  const [rowBusy, setRowBusy] = useState<Record<string, boolean>>({});
  const [rowShake, setRowShake] = useState<Record<string, number>>({});

  // Re-seed when the saved value changes underneath this editor, after a
  // reload for instance. Keyed on the content, not the array's identity: a
  // call site passing `container.stopContainers ?? []` makes a new array on
  // every parent render, and re-seeding from it would drop the picks made
  // since the last reload. The next toggle would then store the shortened list.
  const initialKey = JSON.stringify(initial);
  useEffect(() => {
    setSelected(new Set(JSON.parse(initialKey) as string[]));
  }, [initialKey]);

  const sorted = [...candidates].sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: "base" }));
  const candidateNames = new Set(sorted.map((c) => c.name));
  const missing = isMissing ?? ((n: string) => !candidateNames.has(n));

  async function toggle(n: string) {
    const wasSelected = selected.has(n);
    const next = new Set(selected);
    if (wasSelected) next.delete(n);
    else next.add(n);
    setSelected(next);
    setRowBusy((b) => ({ ...b, [n]: true }));
    try {
      const r = await save([...next]);
      if (r.ok) {
        push(t("settings.saved"), "success");
      } else {
        push(r.error ?? t("settings.error"), "fail");
        setSelected((prev) => {
          const reverted = new Set(prev);
          if (wasSelected) reverted.add(n);
          else reverted.delete(n);
          return reverted;
        });
        setRowShake((s) => ({ ...s, [n]: (s[n] ?? 0) + 1 }));
      }
    } catch (err) {
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
      setSelected((prev) => {
        const reverted = new Set(prev);
        if (wasSelected) reverted.add(n);
        else reverted.delete(n);
        return reverted;
      });
      setRowShake((s) => ({ ...s, [n]: (s[n] ?? 0) + 1 }));
    } finally {
      setRowBusy((b) => ({ ...b, [n]: false }));
    }
  }

  const sortedSelected = [...selected].sort((a, b) => a.localeCompare(b, undefined, { sensitivity: "base" }));

  return (
    <div className="flex flex-col gap-2">
      {/* Neutral chrome: the hue marks controls that act, and this one holds
          a value. */}
      <div className="inline-block">
        <button
          ref={pickerRef}
          type="button"
          aria-haspopup="listbox"
          aria-expanded={pickerOpen}
          onClick={() => setPickerOpen((v) => !v)}
          className="flex items-center gap-2 w-64 max-w-full rounded-control bg-stone-surface2 px-3 py-1.5 text-xs text-stone-text hover:bg-hover transition-colors text-start"
        >
          <span className="min-w-0 flex-1 truncate">{title}</span>
          <svg width="10" height="10" viewBox="0 0 12 12" fill="none" className={`shrink-0 transition-transform ${pickerOpen ? "rotate-90" : "rtl:rotate-180"}`}>
            <path fill="currentColor" d="M4 1.3 8.5 6 4 10.7Z" />
          </svg>
        </button>
        {/* Portalled: the container card clips its overflow for the progress
            bar, which would cut a panel positioned inside it off at the
            card's bottom edge. */}
        <CheckList
          open={pickerOpen}
          onClose={() => setPickerOpen(false)}
          triggerRef={pickerRef}
          label={title}
          multiselectable
        >
          <>
            {sorted.length === 0 && sortedSelected.length === 0 && (
              <p className="px-3 py-2 text-xs text-stone-textMuted">{emptyText}</p>
            )}
            {sorted.map((c) => {
              const checked = selected.has(c.name);
              return (
                <button
                  // The shake count in the key remounts the row, which
                  // replays the animation.
                  key={`${c.name}-${rowShake[c.name] ?? 0}`}
                  type="button"
                  role="option"
                  aria-selected={checked}
                  onClick={() => void toggle(c.name)}
                  disabled={!!rowBusy[c.name]}
                  className={`flex items-center gap-2.5 w-full px-3 py-2 text-xs text-start transition-colors disabled:text-off ${
                    checked ? "bg-stone-surface3 text-stone-text" : "text-stone-textSub hover:bg-hover hover:text-stone-text"
                  }${rowShake[c.name] ? " glim-shake" : ""}`}
                >
                  <SelectDot checked={checked} />
                  <span className="min-w-0 flex-1 truncate">{c.name}</span>
                </button>
              );
            })}
            {/* Saved names that are not among the candidates, listed so they
                stay removable. */}
            {sortedSelected.filter((n) => !candidateNames.has(n)).map((n) => (
              <button
                key={`${n}-${rowShake[n] ?? 0}`}
                type="button"
                role="option"
                aria-selected
                onClick={() => void toggle(n)}
                disabled={!!rowBusy[n]}
                className={`flex items-center gap-2.5 w-full px-3 py-2 text-xs text-start text-stone-textSub hover:bg-hover hover:text-stone-text transition-colors disabled:text-off ${rowShake[n] ? "glim-shake" : ""}`}
              >
                <SelectDot checked />
                <span dir="ltr" className="min-w-0 flex-1 truncate font-mono text-start">{n}</span>
                <span className="shrink-0 text-caption text-statusFail">{missingText}</span>
              </button>
            ))}
          </>
        </CheckList>
      </div>
      {sortedSelected.length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {sortedSelected.map((n) => (
            <span
              key={`${n}-${rowShake[n] ?? 0}`}
              className={`inline-flex items-center gap-1.5 rounded-pill bg-stone-surface2 px-2 py-0.5 text-xs text-stone-textSub ${rowShake[n] ? "glim-shake" : ""}`}
            >
              {n}
              {/* The chip says so without opening the picker. */}
              {missing(n) && <span className="text-caption text-statusFail">{missingText}</span>}
              <Button
                label={t("stophook.remove").replace("{name}", n)}
                labelKey="stophook.remove"
                variant="chip"
                onClick={() => void toggle(n)}
                disabled={!!rowBusy[n]}
              />
            </span>
          ))}
        </div>
      )}
    </div>
  );
}
