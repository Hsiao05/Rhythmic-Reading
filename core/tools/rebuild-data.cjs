// Update only the generated data sections after train, map and lexicon have run.
const fs = require('node:fs')
const path = require('node:path')
const read = (name) => fs.readFileSync(path.join(__dirname, name), 'utf8')
const primary = JSON.parse(read('model32000.json'))
const backup = JSON.parse(read('backup50000.json'))
const variants = read('variants.txt')
const lexicon = JSON.parse(read('lexicon.json'))
function pack(weights) {
  const groups = new Map()
  for (const [key, value] of Object.entries(weights)) {
    if (!value) continue
    const id = value + '/' + key.length
    if (!groups.has(id)) groups.set(id, [value, key.length, ''])
    groups.get(id)[2] += key
  }
  return '[\n' + Array.from(groups.values(), (row) => JSON.stringify(row)).join(',\n') + '\n]'
}
if (
  primary.longChars !== backup.longChars ||
  !/^[\u3400-\u9fff]+$/.test(variants) ||
  variants.length % 2
)
  throw Error('Mismatched training files')
let source = read('../engine.js')
const begin = source.indexOf('let packedModel=native ? ')
const end = source.indexOf('\n  let weights', begin)
if (begin < 0 || end < 0) throw Error('Model markers missing')
source =
  source.slice(0, begin) +
  'let packedModel=native ? ' +
  pack(primary.weights) +
  ' : ' +
  pack(backup.weights) +
  source.slice(end)
source = source.replace(/const longChars\s*=\s*'[^']*'/, (m) =>
  m.replace(/'[^']*'/, "'" + primary.longChars + "'"),
)
source = source.replace(/const pairs='[^']*'/, () => "const pairs='" + variants + "'")
source = source.replace(
  /let packedLexicon=\[.*\]/,
  () => 'let packedLexicon=' + JSON.stringify(lexicon),
)
source = source.replace(
  /let packedPairs=\[.*\]/,
  () => 'let packedPairs=' + read('pairs.json').trim(),
)
const file = path.join(__dirname, 'candidate.cjs')
fs.writeFileSync(file, source)
console.log('Reproduces the distributed engine:', source === read('../engine.js'))
