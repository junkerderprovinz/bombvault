// GlimStone's assortment has an HDD (IconLocal) but no M.2 drive, so this one
// is drawn here in its manner: the filled drawing on Streamline's 14-unit grid
// moved onto the line set's 24-unit grid, and the line drawing in Lucide's
// stroke, both following the root's data-glyphs like the generated glyphs.

/** An NVMe drive, an M.2 stick with its key notch and its screw notch. */
export function IconNvme() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" className="shrink-0" aria-hidden="true">
      <g className="glim-glyph-filled" transform="matrix(1.71429 0 0 1.71429 0 0)">
        <path
          fillRule="evenodd"
          d="M1.25 4h11.5A1.25 1.25 0 0 1 14 5.25v1.1a0.65 0.65 0 0 0 0 1.3v1.1A1.25 1.25 0 0 1 12.75 10H1.25A1.25 1.25 0 0 1 0 8.75v-1h0.75v-1.5H0v-1A1.25 1.25 0 0 1 1.25 4ZM2 5.75h4v2.5H2ZM7.25 5.75h3.25v2.5H7.25Z"
        />
      </g>
      <g className="glim-glyph-line" fill="none" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round">
        <path d="M4 8h16a2 2 0 0 1 2 2v.8a1.2 1.2 0 0 0 0 2.4v.8a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2v-1.2h1.2v-1.6H2V10a2 2 0 0 1 2-2Z" />
        <rect x="6" y="10.5" width="6" height="3" rx=".5" />
        <rect x="14" y="10.5" width="4" height="3" rx=".5" />
      </g>
    </svg>
  );
}
