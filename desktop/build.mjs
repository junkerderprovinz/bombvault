// Builds BombVault's desktop app for the system and processor it runs on
// into desktop/build/bin: BombVault.exe on Windows, the bare program on
// Linux, or with --appimage a BombVault AppImage in its place, and with
// --flatpak the program for the sandbox, which reaches no disks, and
// BombVault.app on macOS, with --dmg also BombVault.dmg. With --installer,
// Windows also gets desktop/build/installer/BombVault-installer.exe, built
// from desktop/installer with PommelPorter.
//
//     node desktop/build.mjs [--appimage | --flatpak] [--installer] [--dmg]
//
// It builds the interface into web/dist, which the instance embeds, draws the
// icons from .github/assets/icon.svg, packs the restic and rclone the
// container ships (versions from the Dockerfile, checked by
// scripts/fetch-tool.sh) into the program, on Linux with the disk image
// helper from cmd/bombvault-imager (macOS and the Flatpak have neither),
// and links it with the Wails CLI of the version go.mod names. Windows links
// without cgo, Linux against GTK 3 and WebKitGTK 4.1, macOS against the
// system's WebKit. Needs web/node_modules and @resvg/resvg-js installed
// globally, on macOS also Xcode 26 for the icon. BV_VERSION sets the version
// the program reports.

import { execSync, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'

import { writeMacIcon } from './macicon.mjs'

const here = dirname(fileURLToPath(import.meta.url))
const root = dirname(here)
const build = join(here, 'build')
const bin = join(build, 'bin')
const windows = process.platform === 'win32'
const macos = process.platform === 'darwin'
const goos = windows ? 'windows' : macos ? 'darwin' : 'linux'
const goarch = process.arch === 'arm64' ? 'arm64' : 'amd64'
const appimage = process.argv.includes('--appimage')
const flatpak = process.argv.includes('--flatpak')
const installer = process.argv.includes('--installer')
const dmg = process.argv.includes('--dmg')

function run(command, args, cwd = here, env = {}, tries = 1) {
  // npm is a batch file on Windows, which only a shell starts.
  const shell = windows && command === 'npm'
  const res = spawnSync(command, args, { cwd, stdio: 'inherit', shell, env: { ...process.env, ...env } })
  if (res.status !== 0 && tries > 1) {
    spawnSync('sleep', ['10'])
    run(command, args, cwd, env, tries - 1)
  } else if (res.status !== 0) {
    console.error(`failed: ${command} ${args.join(' ')}`)
    process.exit(res.status ?? 1)
  }
}

const wailsVersion = readFileSync(join(here, 'go.mod'), 'utf8').match(/github\.com\/wailsapp\/wails\/v3 (v\S+)/)?.[1]
if (!wailsVersion) {
  console.error('go.mod names no Wails version')
  process.exit(1)
}
// go run rather than go install, so the wails3 already on the machine stays
// the version other projects build with. On Linux the CLI links the webview
// too, and without the tag it wants GTK 4.
const wails3 = (...args) => run('go', ['run', '-tags', 'gtk3', `github.com/wailsapp/wails/v3/cmd/wails3@${wailsVersion}`, ...args])

const version = process.env.BV_VERSION || '0.0.0'
// The manifest, the version resource and the installer take numbers only.
const numbers = /^v?(\d+\.\d+\.\d+)/.exec(version)?.[1] ?? '0.0.0'
const ldflags = `-s -w -X github.com/junkerderprovinz/bombvault/internal/api.Version=${version}`

rmSync(build, { recursive: true, force: true })
mkdirSync(join(build, 'windows'), { recursive: true })
mkdirSync(join(build, 'tools'), { recursive: true })

// Vite keeps what earlier builds left in web/dist, and the program would
// carry all of it.
rmSync(join(root, 'web', 'dist', 'assets'), { recursive: true, force: true })
run('npm', ['run', 'build'], join(root, 'web'), { VITE_DISK_IMAGES: macos || flatpak ? 'off' : 'on' })

// The same restic and rclone as the container, by the versions its
// Dockerfile pins.
const dockerfile = readFileSync(join(root, 'Dockerfile'), 'utf8')
const fetched = join(build, 'fetched')
for (const tool of ['restic', 'rclone']) {
  const pinned = dockerfile.match(new RegExp(`ARG ${tool.toUpperCase()}_VERSION=(\\S+)`))?.[1]
  if (!pinned) {
    console.error(`the Dockerfile pins no ${tool} version`)
    process.exit(1)
  }
  run('sh', [join(root, 'scripts', 'fetch-tool.sh'), tool, pinned, goarch, fetched, goos])
}
// The disk image helper runs as root once the person allows whole-disk
// backups, copied out of the app to a root-owned place, so it is linked
// static and small.
if (goos === 'linux' && !flatpak) {
  run('go', ['build', '-trimpath', '-buildvcs=false', '-ldflags', `-s -w -X main.version=${version}`, '-o', join(fetched, 'bombvault-imager'), './cmd/bombvault-imager'],
    root, { CGO_ENABLED: '0' })
}
for (const file of readdirSync(fetched)) {
  writeFileSync(join(build, 'tools', `${file}.gz`), gzipSync(readFileSync(join(fetched, file)), { level: 9 }))
}
rmSync(fetched, { recursive: true, force: true })

// Each frame is drawn from the SVG at its own size, so the small ones stay
// sharp. The logo is wider than tall and fills the frame's width.
const require = createRequire(import.meta.url)
const { Resvg } = require(join(execSync('npm root -g').toString().trim(), '@resvg', 'resvg-js'))
const logo = readFileSync(join(root, '.github', 'assets', 'icon.svg'), 'utf8').replace(/<\?xml[^>]*\?>\s*/, '')
const [vbW, vbH] = logo.match(/viewBox="[\d.-]+\s+[\d.-]+\s+([\d.]+)\s+([\d.]+)"/).slice(1).map(Number)

function square(size) {
  const h = (vbH / vbW) * size
  const y = (size - h) / 2
  const inner = logo.replace(/<svg\b[^>]*>/, `<svg x="0" y="${y.toFixed(3)}" width="${size}" height="${h.toFixed(3)}" viewBox="0 0 ${vbW} ${vbH}" xmlns="http://www.w3.org/2000/svg">`)
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${size}" height="${size}" viewBox="0 0 ${size} ${size}">${inner}</svg>`
}

function render(size) {
  return new Resvg(square(size), { fitTo: { mode: 'width', value: size } }).render()
}

// bitmap is a frame in the ICO's own form: a header counting the colour and
// the mask rows together, BGRA pixels bottom row first, and a mask the alpha
// channel makes redundant. Some readers misread a small PNG entry.
function bitmap(size) {
  const { pixels } = render(size)
  const maskRow = Math.ceil(size / 32) * 4
  const out = Buffer.alloc(40 + size * size * 4 + maskRow * size)
  out.writeUInt32LE(40, 0)
  out.writeInt32LE(size, 4)
  out.writeInt32LE(size * 2, 8)
  out.writeUInt16LE(1, 12)
  out.writeUInt16LE(32, 14)
  out.writeUInt32LE(size * size * 4 + maskRow * size, 20)
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const from = (y * size + x) * 4
      const to = 40 + ((size - 1 - y) * size + x) * 4
      out[to] = pixels[from + 2]
      out[to + 1] = pixels[from + 1]
      out[to + 2] = pixels[from]
      out[to + 3] = pixels[from + 3]
    }
  }
  return out
}

function ico(sizes) {
  const frames = sizes.map((size) => ({ size, data: size >= 256 ? render(size).asPng() : bitmap(size) }))
  const header = Buffer.alloc(6 + 16 * frames.length)
  header.writeUInt16LE(1, 2)
  header.writeUInt16LE(frames.length, 4)
  let offset = header.length
  frames.forEach(({ size, data }, i) => {
    const at = 6 + 16 * i
    // The format writes a side of 256 as zero.
    header.writeUInt8(size >= 256 ? 0 : size, at)
    header.writeUInt8(size >= 256 ? 0 : size, at + 1)
    header.writeUInt16LE(1, at + 4)
    header.writeUInt16LE(32, at + 6)
    header.writeUInt32LE(data.length, at + 8)
    header.writeUInt32LE(offset, at + 12)
    offset += data.length
  })
  return Buffer.concat([header, ...frames.map((f) => f.data)])
}

// The notification area draws 16 px at 100 % scaling and up to 40 at 250 %.
writeFileSync(join(build, 'tray.ico'), ico([16, 20, 24, 32, 40, 48, 64]))
// A Linux panel scales the one picture a StatusNotifierItem hands it.
writeFileSync(join(build, 'tray.png'), render(64).asPng())
writeFileSync(join(build, 'windows', 'icon.ico'), ico([16, 20, 24, 32, 40, 48, 64, 256]))
writeFileSync(join(build, 'appicon.png'), render(256).asPng())
// Flatpak takes square icons only.
if (flatpak) writeFileSync(join(build, 'appicon.svg'), square(256))

// The installer carries WinFsp's own MSI, which it runs only on a computer
// without WinFsp. The MSI has the x64, x86 and arm64 libraries in it.
async function bundleWinFsp(payload, pin) {
  const url = `https://github.com/winfsp/winfsp/releases/download/v${pin.WINFSP_VERSION}/winfsp-${pin.WINFSP_BUILD}.msi`
  const res = await fetch(url)
  if (!res.ok) {
    console.error(`${url}: ${res.status}`)
    process.exit(1)
  }
  const msi = Buffer.from(await res.arrayBuffer())
  const sum = createHash('sha256').update(msi).digest('hex')
  if (sum !== pin.WINFSP_SHA256) {
    console.error(`${url}: checksum ${sum}, want ${pin.WINFSP_SHA256}`)
    process.exit(1)
  }
  writeFileSync(join(payload, 'winfsp.msi'), msi)
  cpSync(join(here, 'installer', 'LICENSE-winfsp.txt'), join(payload, 'LICENSE-winfsp.txt'))
}

if (windows) {
  wails3('update', 'build-assets', '-silent', '-name', 'BombVault', '-binaryname', 'BombVault', '-config', 'config.yml', '-dir', 'build', '-productversion', numbers)
  // Wails writes its version resource under language 0000, which Windows does
  // not read, and the properties dialog would show every string blank.
  writeFileSync(join(build, 'windows', 'info.json'), JSON.stringify({
    fixed: { file_version: `${numbers}.0`, product_version: `${numbers}.0` },
    info: { '0409': { ProductVersion: version, CompanyName: 'junkerderprovinz', FileDescription: 'BombVault', ProductName: 'BombVault', Comments: "Backups of this computer's folders" } },
  }, null, '\t'))
  // The Info page names the installer the app comes in and the WinFsp it carries.
  const pommelPorter = readFileSync(join(here, 'installer', 'go.mod'), 'utf8').match(/github\.com\/junkerderprovinz\/pommelporter (v\S+)/)?.[1]
  if (!pommelPorter) throw new Error('installer/go.mod names no PommelPorter version')
  const winFsp = Object.fromEntries(
    readFileSync(join(here, 'winfsp.pin'), 'utf8').split('\n').filter((l) => /^\w+=/.test(l)).map((l) => l.split('=')),
  )
  const api = 'github.com/junkerderprovinz/bombvault/internal/api'
  const comesIn = installer ? ` -X ${api}.Installer=${pommelPorter} -X ${api}.WinFsp=${winFsp.WINFSP_VERSION}` : ''
  const syso = join(here, `wails_windows_${goarch}.syso`)
  wails3('generate', 'syso', '-arch', goarch, '-icon', 'build/windows/icon.ico', '-manifest', 'build/windows/wails.exe.manifest', '-info', 'build/windows/info.json', '-out', syso)
  try {
    run('go', ['build', '-tags', 'production', '-trimpath', '-buildvcs=false', '-ldflags', `${ldflags}${comesIn} -H windowsgui`, '-o', join(bin, 'BombVault.exe'), '.'],
      here, { GOOS: 'windows', GOARCH: goarch, CGO_ENABLED: '0' })
  } finally {
    // Go links every .syso in the package, so none may be left lying around.
    rmSync(syso, { force: true })
  }
  console.log(`built ${join(bin, 'BombVault.exe')}`)

  if (installer) {
    const dir = join(here, 'installer')
    const work = join(dir, 'build')
    rmSync(work, { recursive: true, force: true })
    mkdirSync(join(work, 'payload'), { recursive: true })
    cpSync(join(bin, 'BombVault.exe'), join(work, 'payload', 'BombVault.exe'))
    await bundleWinFsp(join(work, 'payload'), winFsp)
    cpSync(join(root, '.github', 'assets', 'icon.svg'), join(work, 'logo.svg'))
    const syso = join(dir, `installer_windows_${goarch}.syso`)
    wails3('generate', 'syso', '-arch', goarch, '-icon', 'build/windows/icon.ico', '-manifest', 'installer/installer.manifest', '-info', 'build/windows/info.json', '-out', syso)
    const out = join(build, 'installer', 'BombVault-installer.exe')
    try {
      run('go', ['build', '-trimpath', '-buildvcs=false', '-ldflags', `-s -w -H windowsgui -X main.version=${numbers}`, '-o', out, '.'],
        dir, { GOOS: 'windows', GOARCH: goarch, CGO_ENABLED: '0' })
    } finally {
      rmSync(syso, { force: true })
      rmSync(work, { recursive: true, force: true })
    }
    console.log(`built ${out}`)
  }
} else if (macos) {
  const app = join(bin, 'BombVault.app')
  const contents = join(app, 'Contents')
  mkdirSync(join(contents, 'MacOS'), { recursive: true })
  mkdirSync(join(contents, 'Resources'), { recursive: true })
  const floor = '11.0'
  run('go', ['build', '-tags', 'production', '-trimpath', '-buildvcs=false', '-ldflags', ldflags, '-o', join(contents, 'MacOS', 'BombVault'), '.'],
    here, { CGO_ENABLED: '1', CGO_CFLAGS: `-mmacosx-version-min=${floor}`, CGO_LDFLAGS: `-mmacosx-version-min=${floor}` })

  writeMacIcon(join(build, 'BombVault.icon'))
  run('xcrun', ['actool', join(build, 'BombVault.icon'), '--compile', join(contents, 'Resources'), '--app-icon', 'BombVault',
    '--platform', 'macosx', '--target-device', 'mac', '--minimum-deployment-target', floor,
    '--output-partial-info-plist', join(build, 'icon.plist'), '--output-format', 'human-readable-text', '--warnings', '--errors'])
  // An Xcode older than 26 writes nothing and still reports success.
  for (const file of ['Assets.car', 'BombVault.icns']) {
    if (!existsSync(join(contents, 'Resources', file))) {
      console.error(`actool wrote no ${file}, the icon needs Xcode 26 or later`)
      process.exit(1)
    }
  }

  writeFileSync(join(contents, 'Info.plist'), `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>en</string>
	<key>CFBundleExecutable</key>
	<string>BombVault</string>
	<key>CFBundleIconFile</key>
	<string>BombVault</string>
	<key>CFBundleIconName</key>
	<string>BombVault</string>
	<key>CFBundleIdentifier</key>
	<string>com.junkerderprovinz.bombvault.desktop</string>
	<key>CFBundleName</key>
	<string>BombVault</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>${numbers}</string>
	<key>CFBundleVersion</key>
	<string>${numbers}</string>
	<key>LSApplicationCategoryType</key>
	<string>public.app-category.utilities</string>
	<key>LSMinimumSystemVersion</key>
	<string>${floor}</string>
	<key>NSHighResolutionCapable</key>
	<true/>
	<key>NSHumanReadableCopyright</key>
	<string>junkerderprovinz</string>
</dict>
</plist>
`)
  // Apple silicon refuses code without a signature. The ad-hoc one proves
  // the bundle is whole, it does not name a developer.
  run('codesign', ['--force', '--deep', '--sign', '-', app])

  if (dmg) {
    const stage = join(build, 'dmg')
    mkdirSync(stage, { recursive: true })
    cpSync(app, join(stage, 'BombVault.app'), { recursive: true, verbatimSymlinks: true })
    symlinkSync('/Applications', join(stage, 'Applications'))
    // Without -size, hdiutil estimates its scratch image, and a short estimate
    // fails inside that image with "No space left on device" however much the
    // runner has free.
    // It also fails with "Resource busy" while macOS still looks at the new app.
    const need = Number(execSync(`du -sm "${stage}"`, { encoding: 'utf8' }).split(/\s/)[0])
    run('hdiutil', ['create', '-volname', 'BombVault', '-srcfolder', stage, '-format', 'UDZO', '-size', `${need + 200}m`, '-ov', join(bin, 'BombVault.dmg')], here, {}, 4)
    rmSync(stage, { recursive: true, force: true })
  }
  console.log(`built ${bin}`)
} else {
  const exe = join(bin, 'bombvault-desktop')
  run('go', ['build', '-tags', 'production,gtk3', '-trimpath', '-buildvcs=false', '-ldflags', ldflags, '-o', exe, '.'], here, { CGO_ENABLED: '1' })
  if (appimage) {
    const dir = join(build, 'appimage')
    mkdirSync(dir, { recursive: true })
    const icon = join(dir, 'bombvault-desktop.png')
    cpSync(join(build, 'appicon.png'), icon)
    // KWin takes a window's icon from the entry named after its app id, and
    // this app id ends in .desktop itself.
    const entry = join(dir, 'com.junkerderprovinz.bombvault.desktop.desktop')
    writeFileSync(entry, [
      '[Desktop Entry]',
      'Type=Application',
      'Name=BombVault',
      'GenericName=Backup',
      "Comment=Backups of this computer's folders",
      'Exec=bombvault-desktop',
      'Icon=bombvault-desktop',
      'Terminal=false',
      'Categories=Utility;Archiving;',
      'Keywords=backup;restore;restic;',
      'StartupWMClass=BombVault',
      'SingleMainWindow=true',
      '',
    ].join('\n'))
    wails3('generate', 'appimage', '-binary', exe, '-icon', icon, '-desktopfile', entry, '-outputdir', bin, '-builddir', join(dir, 'build'))
    rmSync(exe)
    rmSync(dir, { recursive: true, force: true })
  }
  console.log(`built ${bin}`)
}
