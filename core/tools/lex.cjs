const fs = require('node:fs')
const bins = ['', '', '']
for (const l of fs.readFileSync(process.argv[2], 'utf8').split(/\r?\n/)) {
  const [w, f] = l.split(' ')
  if (/^[\u3400-\u9fff]{2}$/.test(w) && +f >= 200) bins[+f >= 4000 ? 2 : +f >= 800 ? 1 : 0] += w
}
console.log(bins.map((b) => b.length / 2))
fs.writeFileSync(__dirname + '/pairs.json', JSON.stringify(bins))
