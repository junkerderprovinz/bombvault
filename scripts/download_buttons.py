"""The download buttons the README shows, read by gen_download_buttons.py.

Each entry names a button the generator knows and where it leads. The rows,
their order, the colours and the words are the generator's, the same in every
repository.
"""

import json
from urllib.parse import quote

REPO = "bombvault"
RELEASE = "https://github.com/junkerderprovinz/bombvault/releases/latest/download/"

BUTTONS = {
    "unraid": "https://ca.unraid.net/apps/bombvault-06cz2zq1itlcy2",
    "mos": "https://mos-official.net/apps.html?search=BombVault",
    "zimaos": "https://github.com/junkerderprovinz/zimaos-apps#bombvault",
    "truenas": "https://apps.truenas.com/catalog/bombvault_community/",
    # A browser cannot download an image, so this opens the package page, which
    # carries the pull command and every tag.
    "compose": "https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/deploy/docker-compose.generic.yml",
    "proxmox": "#proxmox-ve",
    "synology": "#synology",
    "qnap": "#qnap",
    "ugreen": "#ugreen",
    "docs": "https://junkerderprovinz.github.io/bombvault/",
    "windows": RELEASE + "bombvault-windows-installer.exe",
    "windows-arm": RELEASE + "bombvault-windows-arm64-installer.exe",
    # Apple silicon and Intel are two files, and the release page offers both.
    "macos-split": "https://github.com/junkerderprovinz/bombvault/releases/latest",
    "appimage": RELEASE + "bombvault-linux-x86_64.AppImage",
    "appimage-arm": RELEASE + "bombvault-linux-aarch64.AppImage",
    "flatpak": RELEASE + "bombvault-linux-amd64.flatpak",
    "flatpak-arm": RELEASE + "bombvault-linux-arm64.flatpak",
    "google-play": "https://play.google.com/store/apps/details?id=bombvault.halleluja.design",
    "f-droid": "https://f-droid.org/packages/bombvault.halleluja.design/",
    "obtainium": "https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/" + quote(json.dumps({
        "id": "bombvault.halleluja.design",
        "url": "https://github.com/junkerderprovinz/bombvault",
        "author": "junkerderprovinz",
        "name": "BombVault",
    }, separators=(",", ":")), safe=""),
    "apk": RELEASE + "bombvault-android.apk",
    "parleyport": "https://github.com/junkerderprovinz/parleyport",
    "tollroll": "https://github.com/junkerderprovinz/tollroll",
}

NOTES = {
    "flatpak": "Flatpak keeps every app away from whole disks and administrator rights. That is why disk images, protected folders and the rescue stick only come with the AppImage.",
}
