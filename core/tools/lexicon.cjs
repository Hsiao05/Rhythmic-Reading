const fs = require('node:fs')
const groups = { 3: [], 4: [], 5: [], 6: [] }
for (const line of fs.readFileSync(process.argv[2], 'utf8').trim().split(/\r?\n/)) {
  const [word, freq, pos] = line.split(' ')
  if (!/^[\u3400-\u9fff]{3,6}$/.test(word)) continue
  const threshold = {
    n: 3,
    nz: 3,
    nt: 5,
    nrt: 6,
    ns: 8,
    an: 5,
    vn: 5,
    i: 6,
    l: 12,
    nr: 18,
    j: 8,
    a: 10,
    v: 20,
  }[pos]
  if (threshold && +freq >= threshold) groups[word.length].push(word)
}
console.log(Object.keys(groups).map((k) => groups[k].length))
fs.writeFileSync(
  __dirname + '/lexicon.json',
  JSON.stringify(Object.values(groups).map((ws) => ws.join(''))),
)
