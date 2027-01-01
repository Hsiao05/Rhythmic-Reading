const fs = require('node:fs')
const words = new Map()
for (const row of fs.readFileSync(process.argv[2], 'utf8').split('\n')) {
  const [id, w, , tag] = row.split('\t')
  if (!/^\d+$/.test(id) || !/^\p{Script=Han}{2,5}$/u.test(w)) continue
  const counts = words.get(w) || [0, 0]
  counts[0]++
  if (/^(PRON|AUX|DET|PART|ADP|CCONJ|SCONJ|ADV|NUM)$/.test(tag)) counts[1]++
  words.set(w, counts)
}
console.log(
  [...words]
    .filter(([, [n, f]]) => n >= 6 && f / n >= 0.85)
    .map(([w]) => w)
    .sort()
    .join(' '),
)
