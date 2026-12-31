const E = require('../engine.js'),
  fs = require('node:fs')
const load = (k) =>
  fs
    .readFileSync(process.argv[2] + '/' + k + '.conllu', 'utf8')
    .trim()
    .split(/\r?\n\r?\n/)
function corpus(k, zh) {
  const freq = new Map(),
    rows = load(k)
  let ok = 0,
    n = 0,
    p = 0,
    r = 0,
    g = 0,
    cues = 0,
    chars = 0,
    marked = 0,
    contractions = [0, 0],
    whole = 0,
    lens = {}
  for (const raw of rows) {
    let items = [],
      text = '',
      skip = 0
    for (const line of raw.split('\n')) {
      if (!/^\d+(?:-\d+)?\t/.test(line)) continue
      const fields = line.split('\t'),
        [i, end] = fields[0].split('-').map(Number)
      if (i <= skip) continue
      if (end) skip = end
      const w = fields[1]
      items.push([w, text.length, text.length + w.length])
      text += w + (zh || fields[9].includes('SpaceAfter=No') ? '' : ' ')
    }
    text = text.trimEnd()
    if (!text) continue
    const doc = E.prepare(text, { model: !process.argv.includes('--no-model') }),
      words = doc.words()[0].words,
      output = doc.compose({ density: 2, columns: 32 })[0]
    const pairs = new Set(words.map((w) => w.start + ',' + w.end)),
      gold = new Set(items.map((t) => t[2])),
      cuts = new Set(words.map((t) => t.end))
    const leads = new Set(output.runs.filter((x) => x.strength).map((x) => x.start))
    for (const [word, a, z] of items) {
      if (!zh && /^[a-z]+['’][a-z]+$/i.test(word)) {
        contractions[0] += +pairs.has(a + ',' + z)
        contractions[1]++
      }
      if (!(zh ? /^\p{Script=Han}{2,}$/u : /^[a-z]{2,}$/i).test(word)) continue
      const key = Math.min(4, word.length)
      lens[key] ??= [0, 0]
      lens[key][1]++
      lens[key][0] += +pairs.has(a + ',' + z)
      const t = word.toLowerCase(),
        row = freq.get(t) || { word: t, n: 0, ok: 0, cue: 0 }
      row.n++
      n++
      if (pairs.has(a + ',' + z)) {
        row.ok++
        ok++
      }
      if (leads.has(a)) {
        row.cue++
        cues++
      }
      freq.set(t, row)
    }
    if (zh)
      for (const m of text.matchAll(/\p{Script=Han}(?=\p{Script=Han})/gu)) {
        const j = m.index + m[0].length
        g += +gold.has(j)
        p += +cuts.has(j)
        r += +(gold.has(j) && cuts.has(j))
      }
    const count = output.runs.filter((r) => r.strength > 0).reduce((a, r) => a + r.end - r.start, 0)
    chars += text.length
    marked += count
    whole += +(count > 0)
  }
  const top = [...freq.values()].sort((a, b) => b.n - a.n || (a.word < b.word ? -1 : 1)).slice(0, 100)
  const sum = (key) => top.reduce((a, b) => a + b[key], 0)
  console.log(
    k,
    JSON.stringify({
      rows: rows.length,
      lens,
      n,
      ok,
      recall: ok / n,
      cues,
      whole,
      top100: [sum('ok'), sum('n'), sum('ok') / sum('n'), sum('cue')],
      always: top.filter((x) => x.ok === x.n).length,
      coverage: marked / chars,
      contractions,
      f1: zh ? (2 * r) / (p + g) : null,
    }),
  )
  console.log(
    'frequent errors',
    top
      .filter((x) => x.ok < x.n)
      .sort((a, b) => b.n - b.ok - (a.n - a.ok))
      .slice(0, 4),
  )
}
for (const k of ['test', 'zh', 'en', 'ewt']) corpus(k, k === 'zh' || k === 'test')
