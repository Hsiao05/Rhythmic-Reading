const fs = require('node:fs')
const data = new Map()
for (const row of fs.readFileSync(process.argv[2], 'utf8').split('\n')) {
  const [id, w, , pos, , , , rel] = row.split('\t')
  if (!/^\d+$/.test(id) || !/^\p{Script=Han}{2,4}$/u.test(w)) continue
  const v = data.get(w) || [0, 0, 0]
  v[0]++
  if (/^(VERB|ADJ)$/.test(pos)) {
    v[1]++
    if (/^(root|conj|advcl|parataxis|ccomp)$/.test(rel)) v[2]++
  }
  data.set(w, v)
}
console.log(
  [...data]
    .filter(([, [n, v, p]]) => n >= 4 && v / n >= 0.75 && p >= 2 && p / n >= 0.33)
    .map(([w]) => w)
    .sort()
    .join(' '),
)
