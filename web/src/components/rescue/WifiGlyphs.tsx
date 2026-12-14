// Signal strength drawn as a wireless fan, a dot and three arcs lit up to the
// strength, for a network of the wireless list and for the connection the
// stick is on.

const CX = 12;
const CY = 19;
const SPREAD = Math.PI / 4;

function ring(inner: number, outer: number) {
  const at = (r: number, a: number) => `${(CX + r * Math.sin(a)).toFixed(2)} ${(CY - r * Math.cos(a)).toFixed(2)}`;
  return `M${at(outer, -SPREAD)}A${outer} ${outer} 0 0 1 ${at(outer, SPREAD)}L${at(inner, SPREAD)}A${inner} ${inner} 0 0 0 ${at(inner, -SPREAD)}Z`;
}

const ARCS = [ring(4.6, 7), ring(8.6, 11), ring(12.6, 15)];

/** WifiSignal shows how strong a wireless network is, from 0 to 1, as a dot
 *  and three arcs. The arcs the strength does not reach stay faint. */
export function WifiSignal({ strength, label, size = 24 }: { strength: number; label: string; size?: number }) {
  const lit = Math.max(1, Math.min(3, Math.ceil(strength * 3)));
  return (
    <svg viewBox="0 0 24 24" width={size} height={size} role="img" aria-label={label} fill="currentColor">
      <circle cx={CX} cy={CY} r="2" />
      {ARCS.map((d, i) => (
        <path key={i} d={d} opacity={i < lit ? 1 : 0.28} />
      ))}
    </svg>
  );
}

/** CableGlyph is the plug of a network cable, for a connection by cable. */
export function CableGlyph({ label, size = 24 }: { label: string; size?: number }) {
  return (
    <svg viewBox="0 0 24 24" width={size} height={size} role="img" aria-label={label} fill="currentColor">
      <path fillRule="evenodd" d="M5 4h14a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-2v3h-2v-3h-2v3h-2v-3H9v3H7v-3H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2ZM6.5 6.5v4.5h2V6.5ZM11 6.5v4.5h2V6.5ZM15.5 6.5v4.5h2V6.5Z" />
    </svg>
  );
}
