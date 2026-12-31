// Writes list.json from the application files of Mackup, at the newest commit
// of its main branch or at the tag or commit given:
//
//     node internal/programs/mackup/update.mjs [REF]

import { spawnSync } from 'node:child_process'
import { mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const source = 'https://github.com/lra/mackup'

function git(...args) {
  const res = spawnSync('git', args, { encoding: 'utf8' })
  if (res.error || res.status !== 0) throw new Error(`git ${args.join(' ')}: ${res.error?.message ?? res.stderr}`)
  return res.stdout.trim()
}

// The files are INI with bare keys: a path per line below its section.
function sections(text) {
  const found = {}
  let lines = []
  for (const line of text.split(/\r?\n/).map((l) => l.trim())) {
    if (line === '' || line.startsWith('#') || line.startsWith(';')) continue
    const head = line.match(/^\[(.+)\]$/)
    if (head) found[head[1]] = lines = []
    else lines.push(line)
  }
  return found
}

// A folder in the home counts only when the list names all of it, so a program
// with nothing but files inside one has no folder to offer.
const mayHaveFolder = ({ home, config }) =>
  config.length > 0 || home.some((file) => !/^\.[^/]+\/./.test(file) || /^\.(config|local\/share)\//.test(file))

const clone = mkdtempSync(join(tmpdir(), 'mackup-'))
try {
  git('init', '-q', clone)
  git('-C', clone, 'fetch', '-q', '--depth', '1', source, process.argv[2] ?? 'HEAD')
  git('-C', clone, 'checkout', '-q', 'FETCH_HEAD')
  const apps = join(clone, 'src', 'mackup', 'applications')
  const programs = readdirSync(apps)
    .filter((file) => file.endsWith('.cfg'))
    .sort()
    .map((file) => {
      const cfg = sections(readFileSync(join(apps, file), 'utf8'))
      const name = cfg.application?.map((l) => l.match(/^name\s*=\s*(.+)$/)?.[1]).find(Boolean)
      if (!name) throw new Error(`${file} names no program`)
      return { id: file.slice(0, -'.cfg'.length), name, home: cfg.configuration_files ?? [], config: cfg.xdg_configuration_files ?? [] }
    })
    .filter(mayHaveFolder)
  const commit = git('-C', clone, 'rev-parse', 'HEAD')
  const rows = programs.map((p) => `    ${JSON.stringify(p)}`).join(',\n')
  writeFileSync(join(here, 'list.json'), `{\n  "source": "${source}",\n  "commit": "${commit}",\n  "programs": [\n${rows}\n  ]\n}\n`)
  writeFileSync(join(here, 'LICENSE'), readFileSync(join(clone, 'LICENSE'), 'utf8').replaceAll('\r\n', '\n'))
  console.log(`${programs.length} programs from ${commit}`)
} finally {
  rmSync(clone, { recursive: true, force: true })
}
