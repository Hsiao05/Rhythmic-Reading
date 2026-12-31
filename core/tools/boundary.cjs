const vm = require('node:vm'),
  fs = require('node:fs')
const dir = process.argv[2] + '/'
const samples = ['test', 'zh'].map((name) =>
  fs
    .readFileSync(dir + name + '.conllu', 'utf8')
    .trim()
    .split(/\r?\n\r?\n/)
    .map((c) =>
      c
        .split('\n')
        .filter((s) => /^\d+\t/.test(s))
        .map((s) => s.split('\t')[1]),
    ),
)
for (const file of ['engine.js']) {
  const ctx = { Intl: {} }
  vm.runInNewContext(
    fs.readFileSync(__dirname + '/../' + file, 'utf8') + ';globalThis.E=ReaderEngine',
    ctx,
  )
  for (const E of [require('../' + file), ctx.E]) {
    for (const test of samples) {
      let tp = 0,
        total = 0,
        gold = 0,
        all = 0,
        matches = 0,
        long = 0,
        longKept = 0
      for (const ws of test) {
        let i = 0
        const s = ws.join(''),
          a = new Set(ws.map((w) => (i += w.length))),
          d = E.prepare(s),
          b = new Set(d.words()[0].words.map((t) => t.end)),
          g = d.compose({ columns: 18 })[0].keeps
        for (const m of s.matchAll(/\p{Script=Han}(?=\p{Script=Han})/gu)) {
          const j = m.index + m[0].length
          gold += +a.has(j)
          total += +b.has(j)
          tp += +(a.has(j) && b.has(j))
        }
        i = 0
        for (const w of ws) {
          if (/^\p{Script=Han}{2,}$/u.test(w)) {
            all++
            const ok = g.some((x) => x.start <= i && x.end >= i + w.length)
            matches += +ok
            if (w.length >= 3) {
              long++
              longKept += +ok
            }
          }
          i += w.length
        }
      }
      console.log({
        file,
        native: E.hasSegmenter,
        count: test.length,
        f1: (2 * tp) / (gold + total),
        all,
        matches,
        long,
        longKept,
      })
    }
  }
}
