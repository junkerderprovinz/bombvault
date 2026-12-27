// Writes the offline sources the Flatpak build reads, after go.mod,
// desktop/go.mod, web/package-lock.json, the restic or rclone version in the
// Dockerfile, scripts/fetch-tool.sh or the resvg version in desktop.yml
// changed. Needs Linux, Go and Node:
//
//     node flatpak/update-sources.mjs
//
// go-sources.json holds every module file building the app fetches, as
// proxy.golang.org serves it, and tool-sources.json what restic and rclone need
// on top. The manifest points GOPROXY at the folder both land in.
//
// node-sources.json is flatpak-node-generator's, with the icon renderer
// desktop/build.mjs loads from the global modules added. The generator has to
// be on the PATH:
//
//     pipx install "git+https://github.com/flatpak/flatpak-builder-tools.git#subdirectory=node"

import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const root = dirname(here)
const proxy = 'https://proxy.golang.org'

function run(command, args, { cwd = root, env = {} } = {}) {
  const res = spawnSync(command, args, { cwd, stdio: 'inherit', env: { ...process.env, ...env } })
  if (res.error || res.status !== 0) {
    console.error(`failed: ${command} ${args.join(' ')}${res.error ? `: ${res.error.message}` : ''}`)
    process.exit(res.status ?? 1)
  }
}

function pinned(file, pattern) {
  const found = readFileSync(join(root, file), 'utf8').match(pattern)?.[1]
  if (!found) {
    console.error(`${file} has nothing that matches ${pattern}`)
    process.exit(1)
  }
  return found
}

function* files(dir) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) yield* files(path)
    else yield path
  }
}

// goModules is every module file that fill, handed the environment of a module
// cache of its own, has Go download. It holds what the build needs and nothing
// the developer's cache happens to carry.
function goModules(fill) {
  const cache = mkdtempSync(join(tmpdir(), 'bombvault-gomod-'))
  try {
    fill({ GOMODCACHE: cache, GOPROXY: proxy, GOFLAGS: '-modcacherw', GOTOOLCHAIN: 'local' }, cache)
    // The cache's download folder has the proxy's layout already, module
    // paths escaped the same way.
    const download = join(cache, 'cache', 'download')
    const sources = new Map()
    for (const path of files(download)) {
      const rel = relative(download, path).split(sep).join('/')
      if (!rel.includes('/@v/')) continue
      const at = rel.lastIndexOf('/')
      const dest = { dest: `gomod/${rel.slice(0, at)}`, 'dest-filename': rel.slice(at + 1) }
      if (/\.(mod|zip)$/.test(path)) {
        sources.set(rel, {
          type: 'file',
          url: `${proxy}/${rel}`,
          sha256: createHash('sha256').update(readFileSync(path)).digest('hex'),
          ...dest,
        })
      } else if (path.endsWith('.info')) {
        // fetch-tool.sh asks for its modules by version, which reads these.
        // Go keeps more in them than the proxy serves, so a download could
        // not be checked.
        const { Version, Time } = JSON.parse(readFileSync(path, 'utf8'))
        sources.set(rel, { type: 'inline', contents: JSON.stringify({ Version, Time }), ...dest })
      }
    }
    return sources
  } finally {
    rmSync(cache, { recursive: true, force: true })
  }
}

function app(env) {
  for (const arch of ['amd64', 'arm64']) {
    // -e, because the icons and tools the app embeds are only there after
    // desktop/build.mjs ran.
    run('go', ['list', '-e', '-deps', '-tags', 'production,gtk3', '.'], {
      cwd: join(root, 'desktop'),
      env: { ...env, GOOS: 'linux', GOARCH: arch, CGO_ENABLED: '1' },
    })
  }
}

function tools(env, cache) {
  const versions = {
    restic: pinned('Dockerfile', /ARG RESTIC_VERSION=(\S+)/),
    rclone: pinned('Dockerfile', /ARG RCLONE_VERSION=(\S+)/),
  }
  for (const arch of ['amd64', 'arm64']) {
    for (const [tool, version] of Object.entries(versions)) {
      run('sh', ['scripts/fetch-tool.sh', tool, version, arch, join(cache, 'built')], { env })
    }
  }
}

async function iconRenderer() {
  const version = pinned('.github/workflows/desktop.yml', /@resvg\/resvg-js@(\S+)/)
  const packages = [
    ['@resvg/resvg-js'],
    ['@resvg/resvg-js-linux-x64-gnu', 'x86_64'],
    ['@resvg/resvg-js-linux-arm64-gnu', 'aarch64'],
  ]
  return Promise.all(packages.map(async ([name, arch]) => {
    const res = await fetch(`https://registry.npmjs.org/${name}/${version}`)
    if (!res.ok) throw new Error(`${res.url}: ${res.status}`)
    const { dist } = await res.json()
    return {
      type: 'archive',
      url: dist.tarball,
      sha512: Buffer.from(dist.integrity.replace(/^sha512-/, ''), 'base64').toString('hex'),
      dest: `npm-global/lib/node_modules/${name}`,
      ...(arch && { 'only-arches': [arch] }),
    }
  }))
}

function write(name, sources) {
  writeFileSync(join(here, name), JSON.stringify(sources, null, 4) + '\n')
  console.log(`${name}: ${sources.length} sources`)
}

const sorted = (modules) => [...modules].sort(([a], [b]) => (a < b ? -1 : 1)).map(([, source]) => source)

const ofApp = goModules(app)
write('go-sources.json', sorted(ofApp))
write('tool-sources.json', sorted([...goModules(tools)].filter(([file]) => !ofApp.has(file))))

const nodeFile = join(here, 'node-sources.json')
run('flatpak-node-generator', ['npm', join(root, 'web', 'package-lock.json'), '-o', nodeFile])
write('node-sources.json', [...JSON.parse(readFileSync(nodeFile, 'utf8')), ...(await iconRenderer())])
