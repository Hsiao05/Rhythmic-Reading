const fs = require('node:fs')
function read(file) {
  return new Map(
    fs
      .readFileSync(file, 'utf8')
      .trim()
      .split(/\r?\n\r?\n/)
      .map((block) => [block.match(/^# parallel_id = (.+)$/m)[1], block.match(/^# text = (.+)$/m)[1]]),
  )
}
const source = read(process.argv[2]),
  target = read(process.argv[3])
const mapping = new Map()
for (const [id, trad] of source) {
  const simp = target.get(id)
  if (simp?.length !== trad.length) continue
  for (let i = 0; i < trad.length; i++) {
    const c = trad[i],
      s = simp[i]
    if (!/^[\u3400-\u9fff]{2}$/.test(c + s)) continue
    if (!mapping.has(c)) mapping.set(c, new Map())
    const counts = mapping.get(c)
    counts.set(s, (counts.get(s) || 0) + 1)
  }
}
let pairs = ''
for (const [c, counts] of mapping) {
  const [s, n] = [...counts].sort((a, b) => b[1] - a[1])[0]
  if (c !== s && n >= 2 && n / [...counts.values()].reduce((a, b) => a + b) >= 0.95) pairs += c + s
}
fs.writeFileSync(__dirname + '/variants.txt', pairs)
console.log(pairs.length / 2)
