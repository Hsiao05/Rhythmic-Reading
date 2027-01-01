// Rebuild the native model assets from the same training outputs.
const fs = require('node:fs'),
  zlib = require('node:zlib')
const weights = require('./backup50000.json').weights
const groups = new Map()
for (const [key, val] of Object.entries(weights)) {
  if (!val) continue
  if (/[\r\n\t]/.test(key) || [...key].length !== key.length) throw Error('invalid model key')
  const tag = val + '\t' + key.length
  groups.set(tag, (groups.get(tag) || '') + key)
}
function save(name, rows) {
  fs.writeFileSync(
    process.argv[2] + '/core_' + name + '.gz',
    zlib.gzipSync(rows.join('\n') + '\n', { level: 9 }),
  )
}
save(
  'weights',
  [...groups].map(([k, v]) => k + '\t' + v),
)
save('pairs', require('./pairs.json'))
