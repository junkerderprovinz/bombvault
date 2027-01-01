"""Generate the app's glyphs from GlimStone's glyph assortment.

Run from anywhere:  python scripts/gen_glyphs.py

scripts/glyphs.json is GlimStone's glyphs.json, copied unchanged. Each entry
is one meaning: its drawing, where the drawing comes from, the measured ink box
and a square viewBox cropped to that ink, so glyphs from different sets and
grids fill their box alike. scripts/glyphs-line.json is its line set, keyed by
the same names. Refresh both copies from GlimStone instead of editing them
here, or the apps that share the set drift apart.

Writes two files:
  web/src/components/glyphs.tsx      the action verbs buttons wear
  web/src/components/navGlyphs.tsx   navigation, domain and Settings tab symbols

Sidebar.tsx re-exports navGlyphs.
"""
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
ASSORTMENT = {e["name"]: e for e in json.loads((ROOT / "scripts" / "glyphs.json").read_text(encoding="utf-8"))}
LINES = {e["name"]: e for e in json.loads((ROOT / "scripts" / "glyphs-line.json").read_text(encoding="utf-8"))}

# The assortment covers every app that speaks GlimStone. A name in neither list
# is not generated: BombVault has no captcha.
ACTION = [
    "IconRefresh",
    "IconRetry",
    "IconUpload",
    "IconImport",
    "IconExport",
    "IconSearch",
    "IconUnlock",
    "IconPrune",
    "IconPlay",
    "IconPause",
    "IconStop",
    "IconBack",
    "IconForward",
    "IconMove",
    "IconGrip",
    "IconLatest",
    "IconSelectAll",
    "IconClearSelection",
    "IconKey",
    "IconPasskey",
    "IconKeyRevoke",
    "IconKeyboard",
    "IconForgotPassword",
    "IconLink",
    "IconUnlink",
    "IconInfo",
    "IconMail",
    "IconSignIn",
    "IconSignOut",
    "IconConfirm",
    "IconReject",
    "IconApply",
    "IconUndo",
    "IconSendTest",
    "IconInstall",
    "IconUpdate",
    "IconWhatsNew",
    "IconUpToDate",
    "IconUpdateAvailable",
    "IconLog",
    "IconShieldOn",
    "IconShieldOff",
    "IconCompare",
    "IconCompressOff",
    "IconCompressAuto",
    "IconCompressMax",
    # The Look page's theme, corner, motion and label choices. The leaf and the
    # storm are hidden levels, offered once found.
    "IconMoon",
    "IconSun",
    "IconThemeSystem",
    "IconAccentSystem",
    "IconToneNeutral",
    "IconToneSoft",
    "IconToneStrong",
    "IconCornerRound",
    "IconCornerSoft",
    "IconCornerSquare",
    "IconCornerLeaf",
    "IconMotionOff",
    "IconMotionSubtle",
    "IconMotionWild",
    "IconMotionStorm",
    "IconLabelText",
    "IconLabelTextGlyph",
    "IconLabelGlyph",
    "IconLabelReactive",
    # The light, glyph and layout choices. The stone is the light's hidden level.
    "IconLightOff",
    "IconLightEdge",
    "IconLightGlow",
    "IconLightStone",
    "IconGlyphsFilled",
    "IconGlyphsLine",
    "IconLayoutCards",
    "IconLayoutFlat",
    "IconSave",
    "IconEye",
    "IconEyeOff",
    "IconFilter",
    "IconSort",
    "IconArchive",
    "IconStar",
    # Brand marks. They are passed at the one call site that means them and
    # never wired into glyphFor, where a rule keyed on "coffee" or "repo" would
    # put a company's logo on settings that have nothing to do with it.
    "IconCoffee",
    "IconGithub",
    "IconDiscord",
    "IconLaptop",
    "IconDesktop",
    "IconServer",
    "IconPhone",
    "IconAccounts",
]

NAV = [
    "IconDashboard",
    "IconContainers",
    "IconVM",
    "IconFiles",
    "IconZFS",
    "IconFleet",
    "IconReceiver",
    "IconRecovery",
    "IconFlash",
    "IconConfig",
    "IconAnomalies",
    "IconGear",
    "IconMore",
    "IconFolder",
    "IconFolderAdd",
    "IconLocal",
    "IconNvme",
    "IconCloud",
    "IconDatabase",
    "IconDownload",
    "IconBackupNow",
    "IconRestore",
    "IconSync",
    "IconLive",
    "IconPower",
    "IconTrash",
    "IconPencil",
    "IconCopy",
    "IconCheck",
    "IconAdd",
    "IconClose",
    "IconTabGeneral",
    "IconTabRetention",
    "IconTabLook",
    "IconTabStorage",
    "IconSchedules",
    "IconTabOffsite",
    "IconNotifications",
    "IconTabIntegrity",
    "IconTabRecovery",
    "IconTabSecurity",
    "IconTabApps",
    "IconTabSystem",
    "IconTabAdvanced",
    "IconDiagnostics",
    # What a file in a snapshot holds, before its name is read.
    "IconFile",
    "IconFileVideo",
    "IconFileAudio",
    "IconFileImage",
    "IconFileRaw",
    "IconFileDesign",
    "IconFileSubtitles",
    "IconFileText",
    "IconFilePlaylist",
    "IconFilePdf",
    "IconFileDoc",
    "IconFileSheet",
    "IconFileSlides",
    "IconFileProgram",
    "IconBook",
    "IconDisc",
    "IconFont",
    "IconHash",
    "IconMagnet",
    "IconCube",
    "IconCalendar",
    "IconHourglass",
]

# Glyphs that point along the reading direction, so a right-to-left layout
# mirrors them.
MIRRORED = {"IconBack", "IconForward", "IconSignIn", "IconSignOut"}

# Where a drawing comes from decides what the file owes its author. A source
# matching neither these nor NO_LICENCE stops the run, so a glyph from a new set
# cannot ship without its licence line.
LICENCES = [
    ("Streamline", "Free icons from Streamline - https://streamlinehq.com (CC BY 4.0)"),
    ("Font Awesome Free", "Font Awesome Free - https://fontawesome.com (icons: CC BY 4.0)"),
    ("Tabler Icons", "Tabler Icons - https://tabler.io/icons (MIT)"),
    ("Material Design Icons", "Material Design Icons - https://pictogrammers.com/library/mdi/ (Apache 2.0)"),
    ("Simple Icons", "Simple Icons - https://simpleicons.org (CC0)"),
    ("Lucide", "Lucide - https://lucide.dev (ISC, scripts/LICENSE-lucide.txt)"),
]
# Drawings made for GlimStone or KnightLoader, and the reCAPTCHA mark, which is
# a trademark rather than licensed artwork.
NO_LICENCE = ("Drawn", "KnightLoader's drawing", "reCAPTCHA's mark")

TRADEMARKS = {
    "IconContainers": "Docker",
    "IconGithub": "GitHub",
    "IconDiscord": "Discord",
    "IconCoffee": "Buy Me a Coffee",
    "IconCaptcha": "reCAPTCHA",
}

HEADER = """// %(headline)s
//
// GENERATED by scripts/gen_glyphs.py from scripts/glyphs.json, GlimStone's glyph
// assortment. Do not hand-edit: regenerate instead, or the next run silently
// overwrites the change.
//
// Attribution, required by the licences below:
%(licences)s
//
// Only Streamline's free 1000-icon subset is used
// (github.com/webalys-hq/streamline-vectors, core/solid), which is CC BY 4.0
// and may be redistributed. The 5771-icon set sold on streamlinehq.com is a
// separate product whose licence forbids redistribution.
%(trademarks)s//
// Every glyph takes the ink of its control through `currentColor`, so it is
// right in every theme, and is `aria-hidden`, because the control's label is
// its accessible name. Each viewBox is a square cropped to the drawing's
// measured ink, which makes glyphs from different sets the same size in the
// same 16px box. A glyph with a line drawing carries both on the line set's
// 24-unit grid, the filled one moved onto it from its crop, and the stylesheet
// shows the one the root's data-glyphs asks for, so a switch needs no render.

import type { ReactNode } from "react";

function G({ box, mirror = false, children }: { box: string; mirror?: boolean; children: ReactNode }) {
  return (
    <svg
      width="16"
      height="16"
      viewBox={box}
      fill="currentColor"
      className={mirror ? "shrink-0 rtl:-scale-x-100" : "shrink-0"}
      aria-hidden="true"
    >
      {children}
    </svg>
  );
}
"""


def licence(name, source):
    for prefix, line in LICENCES:
        if source.removeprefix("The ").startswith(prefix):
            return line
    if source.startswith(NO_LICENCE):
        return None
    raise SystemExit("%s comes from %r, which has no licence line in LICENCES" % (name, source))


def jsx(svg, keep_fill=False):
    """An entry's markup as JSX, without what the wrapper already sets.

    Streamline exports wrap their paths in a bare <g> and repeat the fill and a
    stroke width on every path; the wrapper's fill reaches them anyway, and a
    path left without a fill of its own also takes one a stylesheet sets on the
    <svg>. A line drawing's group paints nothing, so a dot in it keeps its own
    fill.
    """
    s = svg.strip().replace("\r\n", "\n")
    bare = re.fullmatch(r"<g>\s*(.*?)\s*</g>", s, re.S)
    if bare:
        s = bare.group(1)
    s = re.sub(r'\s(?:stroke-width="1")' if keep_fill else r'\s(?:fill="currentColor"|stroke-width="1")', "", s)
    s = re.sub(r"<(\w+)([^<>]*?)\s*>\s*</\1>", r"<\1\2 />", s)
    s = re.sub(r"\b([a-z]+)-([a-z]+)=", lambda m: m.group(1) + m.group(2).capitalize() + "=", s)
    return re.sub(r"/>\s*<", "/>\n<", s).split("\n")


def fit(n):
    """A number in six figures, which a factor of a large grid needs where a viewBox keeps three decimals."""
    return format(float("%.6g" % n), "g")


def on_grid(view_box):
    """The transform that puts a drawing cropped to `view_box` on the line set's 24-unit grid."""
    x, y, side, _ = (float(v) for v in view_box.split())
    s = 24 / side
    return "matrix(%s 0 0 %s %s %s)" % (fit(s), fit(s), fit(-x * s), fit(-y * s))


def component(name):
    e = ASSORTMENT[name]
    mirror = " mirror" if name in MIRRORED else ""
    line = LINES.get(name)
    if line is None:
        body = "\n".join("      " + l for l in jsx(e["svg"]))
        means, box = e["means"], e["viewBox"]
    else:
        filled = "\n".join("        " + l for l in jsx(e["svg"]))
        drawn = "\n".join("        " + l for l in jsx(line["svg"], keep_fill=True))
        body = (
            '      <g className="glim-glyph-filled" transform="%s">\n%s\n      </g>\n'
            '      <g className="glim-glyph-line" fill="none" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round">\n%s\n      </g>'
        ) % (on_grid(e["viewBox"]), filled, drawn)
        means, box = e["means"], "0 0 24 24"
    return '\n/** %s. */\nexport function %s() {\n  return (\n    <G box="%s"%s>\n%s\n    </G>\n  );\n}\n' % (
        means,
        name,
        box,
        mirror,
        body,
    )


def write(path, headline, names):
    used = []
    for name in names:
        sources = [ASSORTMENT[name]["source"]] + ([LINES[name]["source"]] if name in LINES else [])
        for source in sources:
            line = licence(name, source)
            if line and line not in used:
                used.append(line)
    licences = "\n".join("//   " + line for line in sorted(used, key=[l for _, l in LICENCES].index))
    marks = [(n, TRADEMARKS[n]) for n in names if n in TRADEMARKS]
    trademarks = ""
    if marks:
        listed = ["%s (%s)" % m for m in marks]
        joined = listed[0] if len(listed) == 1 else ", ".join(listed[:-1]) + " and " + listed[-1]
        verb = "is a trademark" if len(listed) == 1 else "are trademarks"
        text = (
            "%s %s of %s, used unmodified and only to name what the control "
            "leads to, with no claim of endorsement or affiliation."
            % (joined, verb, "its owner" if len(listed) == 1 else "their owners")
        )
        trademarks = "//\n" + wrap(text) + "\n"
    out = [HEADER % {"headline": headline, "licences": licences, "trademarks": trademarks}]
    out.extend(component(n) for n in names)
    path.write_text("".join(out), encoding="utf-8", newline="")
    print("wrote %d glyphs to %s" % (len(names), path.relative_to(ROOT)))


def wrap(text, width=80):
    lines, line = [], "//"
    for word in text.split():
        if len(line) + 1 + len(word) > width:
            lines.append(line)
            line = "//"
        line += " " + word
    lines.append(line)
    return "\n".join(lines)


components = ROOT / "web" / "src" / "components"
write(components / "glyphs.tsx", "Action glyphs, the verbs buttons wear.", ACTION)
write(components / "navGlyphs.tsx", "Navigation, domain and Settings tab glyphs, re-exported by Sidebar.tsx.", NAV)
