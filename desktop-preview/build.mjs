// Builds the tray preview into desktop-preview/build/bin/BombVault.exe.
//
//     node desktop-preview/build.mjs
//
// It builds the app and web/desk.html into build/frontend with the shim that
// answers the app from the e2e staging, draws the icons from
// .github/assets/icon.svg, writes the Windows manifest and version resource
// with the Wails CLI of the version go.mod names, and links a GUI program
// without cgo, as KnightLoader's desktop build does. Needs web/node_modules
// and @resvg/resvg-js installed globally.

import { execSync, spawnSync } from 'node:child_process'
import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const root = dirname(here)
const build = join(here, 'build')

function run(command, args, cwd = here, env = {}) {
  // npx is a batch file on Windows, which only a shell starts.
  const shell = command === 'npx' && process.platform === 'win32'
  const res = spawnSync(command, args, { cwd, stdio: 'inherit', shell, env: { ...process.env, ...env } })
  if (res.status !== 0) {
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
// the version other projects build with.
const wails3 = (...args) => run('go', ['run', `github.com/wailsapp/wails/v3/cmd/wails3@${wailsVersion}`, ...args])

rmSync(build, { recursive: true, force: true })
mkdirSync(join(build, 'windows'), { recursive: true })

const web = join(root, 'web')
const frontend = join(build, 'frontend')
run('npx', ['vite', 'build', '--outDir', frontend, '--emptyOutDir'], web)
run('npx', ['vite', 'build', '--config', 'vite.desk.config.ts', '--outDir', frontend, '--emptyOutDir', 'false'], web)
run('npx', ['rolldown', '-c', join(here, 'app', 'rolldown.config.mjs')], web)
// The shim has to replace fetch before the app's first request.
const index = join(frontend, 'index.html')
writeFileSync(index, readFileSync(index, 'utf8').replace('<head>', '<head><script src="/app-shim.js"></script>'))

// Each frame is drawn from the SVG at its own size, so the small ones stay
// sharp. The logo is wider than tall and fills the frame's width.
const require = createRequire(import.meta.url)
const { Resvg } = require(join(execSync('npm root -g').toString().trim(), '@resvg', 'resvg-js'))
const logo = readFileSync(join(root, '.github', 'assets', 'icon.svg'), 'utf8').replace(/<\?xml[^>]*\?>\s*/, '')
const [vbW, vbH] = logo.match(/viewBox="[\d.-]+\s+[\d.-]+\s+([\d.]+)\s+([\d.]+)"/).slice(1).map(Number)

function render(size) {
  const h = (vbH / vbW) * size
  const y = (size - h) / 2
  const inner = logo.replace(/<svg\b[^>]*>/, `<svg x="0" y="${y.toFixed(3)}" width="${size}" height="${h.toFixed(3)}" viewBox="0 0 ${vbW} ${vbH}" xmlns="http://www.w3.org/2000/svg">`)
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${size}" height="${size}" viewBox="0 0 ${size} ${size}">${inner}</svg>`
  return new Resvg(svg, { fitTo: { mode: 'width', value: size } }).render()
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
writeFileSync(join(build, 'windows', 'icon.ico'), ico([16, 20, 24, 32, 40, 48, 64, 256]))
writeFileSync(join(build, 'appicon.png'), render(256).asPng())

wails3('update', 'build-assets', '-silent', '-name', 'BombVault', '-binaryname', 'BombVault', '-config', 'config.yml', '-dir', 'build', '-productversion', '0.0.0')
// Wails writes its version resource under language 0000, which Windows does
// not read, and the properties dialog would show every string blank.
writeFileSync(join(build, 'windows', 'info.json'), JSON.stringify({
  fixed: { file_version: '0.0.0.0', product_version: '0.0.0.0' },
  info: { '0409': { ProductVersion: 'preview', CompanyName: 'junkerderprovinz', FileDescription: 'BombVault', ProductName: 'BombVault', Comments: 'Preview of the tray app with stand-in data' } },
}, null, '\t'))
const syso = join(here, 'wails_windows_amd64.syso')
wails3('generate', 'syso', '-arch', 'amd64', '-icon', 'build/windows/icon.ico', '-manifest', 'build/windows/wails.exe.manifest', '-info', 'build/windows/info.json', '-out', syso)
try {
  run('go', ['build', '-tags', 'production', '-trimpath', '-buildvcs=false', '-ldflags', '-s -w -H windowsgui', '-o', join(build, 'bin', 'BombVault.exe'), '.'],
    here, { GOOS: 'windows', GOARCH: 'amd64', CGO_ENABLED: '0' })
} finally {
  // Go links every .syso in the package, so none may be left lying around.
  rmSync(syso, { force: true })
}
console.log(`built ${join(build, 'bin', 'BombVault.exe')}`)
