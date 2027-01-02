// The Mac app's icon as an Icon Composer document, drawn from
// .github/assets/icon.svg. macOS 26 and later draw the tile, the shadows and
// the dark, clear and tinted versions from its layers, and Xcode renders flat
// ones from it for older systems.

import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const logo = readFileSync(join(dirname(fileURLToPath(import.meta.url)), '..', '.github', 'assets', 'icon.svg'), 'utf8')
const size = 1024
// The right half is shaded down to #161616, split down the middle like the logo.
const ground = '#2b2b2b'
const shade = 0.49
const width = 740

// In the logo the safe's frame comes first, then the spark and the bomb, then
// the safe's rivets and hinges.
function layers() {
  const [, w, h] = logo.match(/viewBox="0 0 ([\d.]+) ([\d.]+)"/)
  const scale = width / w
  const shapes = logo.match(/<(?:path|rect|circle|ellipse|polygon)\b[^>]*\/>/g)
  const spark = shapes.findIndex((shape) => shape.includes('fill="#f68e32"'))
  const rivets = shapes.findIndex((shape) => shape.startsWith('<circle fill="#4e5051"'))
  if (spark < 0 || rivets < spark) throw new Error('icon.svg: the spark and the rivets are not where they were')
  const layer = (body) => `<svg xmlns="http://www.w3.org/2000/svg" width="${size}" height="${size}" viewBox="0 0 ${size} ${size}">
<g transform="translate(${((size - width) / 2).toFixed(3)} ${((size - h * scale) / 2).toFixed(3)}) scale(${scale.toFixed(5)})">
${body.join('\n')}
</g>
</svg>
`
  return { bomb: layer(shapes.slice(spark, rivets)), safe: layer([...shapes.slice(0, spark), ...shapes.slice(rivets)]) }
}

/** writeMacIcon writes the document into dir, which ends in .icon. */
export function writeMacIcon(dir) {
  mkdirSync(join(dir, 'Assets'), { recursive: true })
  const drawn = layers()
  for (const [name, svg] of Object.entries(drawn)) writeFileSync(join(dir, 'Assets', `${name}.svg`), svg)
  writeFileSync(join(dir, 'Assets', 'shade.svg'), `<svg xmlns="http://www.w3.org/2000/svg" width="${size}" height="${size}" viewBox="0 0 ${size} ${size}">
<rect x="${size / 2}" width="${size / 2}" height="${size}" fill="#000" fill-opacity="${shade}"/>
</svg>
`)
  const channels = ground.match(/\w\w/g).map((c) => (parseInt(c, 16) / 255).toFixed(5))
  writeFileSync(join(dir, 'icon.json'), JSON.stringify({
    fill: { solid: `extended-srgb:${channels.join(',')},1.00000` },
    // Front to back.
    groups: [
      ...Object.keys(drawn).map((name) => ({
        layers: [{ 'image-name': `${name}.svg`, name }],
        shadow: { kind: 'neutral', opacity: 0.5 },
        specular: true,
        translucency: { enabled: false, value: 0 },
      })),
      {
        layers: [{ 'image-name': 'shade.svg', name: 'shade', glass: false }],
        shadow: { kind: 'none', opacity: 0 },
        specular: false,
        translucency: { enabled: false, value: 0 },
      },
    ],
    'supported-platforms': { squares: ['macOS'] },
  }, null, 2) + '\n')
}
