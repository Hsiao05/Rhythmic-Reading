const fs = require('node:fs')
const path = require('node:path')
const fallback = process.argv.includes('--fallback')
const seg = new Intl.Segmenter('zh', { granularity: 'word' })
const data = process.argv[2] || 'data'
function corpus(file) {
  return fs
    .readFileSync(path.join(data, file + '.conllu'), 'utf8')
    .trim()
    .split(/\r?\n\r?\n/)
    .map((c) =>
      c
        .split('\n')
        .filter((s) => /^\d+\t/.test(s))
        .map((s) => s.split('\t')[1]),
    )
}
const train = corpus('train'),
  dev = corpus('dev')
const frequencies = new Map(),
  names = new Map()
for (const sentence of train)
  for (const w of sentence) {
    if (!/^[\u3400-\u9fff]+$/u.test(w)) continue
    for (const c of w) {
      frequencies.set(c, 1 + (frequencies.get(c) || 0))
      if (w.length >= 3) names.set(c, 1 + (names.get(c) || 0))
    }
  }
const longChars = [...names]
  .filter(([c, n]) => n >= 4 && n / frequencies.get(c) > 0.32)
  .map((t) => t[0])
  .join('')
const doubles = new Map(),
  longer = new Set()
require('./pairs.json').forEach((b, i) => {
  for (let j = 0; j < b.length; j += 2) doubles.set(b.slice(j, j + 2), i + 1)
})
require('./lexicon.json').forEach((b, i) => {
  for (let j = 0; j < b.length; j += 3 + i) longer.add(b.slice(j, j + 3 + i))
})
function hints(s) {
  const start = new Uint8Array(s.length + 1),
    end = start.slice(),
    mid = start.slice()
  for (let i = 0; i < s.length; i++) {
    if (!/[\u3400-\u9fff]/.test(s[i])) continue
    for (let n = 2; n <= 6 && i + n <= s.length; n++) {
      if (!/[\u3400-\u9fff]/.test(s[i + n - 1])) break
      const word = s.slice(i, i + n),
        k = n === 2 ? doubles.get(word) : longer.has(word) ? n + 1 : 0
      if (!k) continue
      start[i] = k
      end[i + n] = Math.max(k, end[i + n])
      for (let j = i + 1; j < i + n; j++) mid[j] = Math.max(mid[j], k)
    }
  }
  return { start, end, mid }
}

function features(text, i, cuts, h) {
  const a = h.end[i],
    b = h.mid[i],
    c = h.start[i]
  const extra = [
    'A' + a + b + c,
    'B' + a + b,
    'C' + b + c,
    'D' + b,
    'E' + b + text[i - 1],
    'F' + b + text[i],
  ]
  if (!fallback) extra.push('G' + +cuts.has(i) + b, 'H' + +cuts.has(i) + a + c)

  const left = text[i - 1],
    right = text[i],
    prev = text[i - 2] || '',
    next = text[i + 1] || ''
  const split = +cuts.has(i),
    before = +cuts.has(i - 1),
    after = +cuts.has(i + 1)
  const shape = before * 2 + after
  const mask = +longChars.includes(left) * 2 + +longChars.includes(right)
  if (fallback)
    return [
      ...extra,
      '*',
      'm' + mask,
      'l' + left,
      'r' + right,
      'b' + left + right,
      'p' + prev + left,
      'n' + right + next,
      'u' + prev,
      'v' + next,
      'j' + left + next,
      'k' + prev + right,
      'q' + prev + left + right,
      't' + left + right + next,
      'o' + prev + next,
      'c' + (i >= 3 ? text.slice(i - 3, i - 1) : ''),
      'e' + text.slice(i + 1, i + 3),
    ]
  return [
    ...extra,
    split + '*',
    split + 's' + shape,
    split + 'm' + mask,
    'l' + left,
    'r' + right,
    'b' + left + right,
    'p' + prev + left,
    'n' + right + next,
    'u' + prev,
    'v' + next,
    split + 'l' + left,
    split + 'r' + right,
    split + 'b' + left + right,
    'a' + shape + left,
    'z' + shape + right,
    'j' + left + next,
    'k' + prev + right,
    'd' + split + shape + mask,
    'f' + left + shape + split,
    'g' + right + shape + split,
    'q' + prev + left + right,
    't' + left + right + next,
    'h' + shape + left + right,
    'm' + prev + shape,
    'y' + next + shape,
    'o' + prev + next,
    'c' + (i >= 3 ? text.slice(i - 3, i - 1) : ''),
    'e' + text.slice(i + 1, i + 3),
  ]
}
function examples(sentences) {
  const result = []
  for (const ws of sentences) {
    const s = ws.join(''),
      gold = new Set()
    let j = 0
    for (const w of ws) gold.add((j += w.length))
    const cuts = fallback ? new Set() : new Set(Array.from(seg.segment(s), (t) => t.index))
    cuts.add(s.length)
    const h = hints(s)
    for (let i = 1; i < s.length; i++)
      if (/^[\u3400-\u9fff]{2}$/.test(s.slice(i - 1, i + 1)))
        result.push([+cuts.has(i), +gold.has(i), features(s, i, cuts, h)])
  }
  return result
}
const trainSet = examples(train),
  devSet = examples(dev)
const counts = new Map()
for (const [, , keys] of trainSet) for (const k of keys) counts.set(k, (counts.get(k) || 0) + 1)
const pool = [...counts].filter(([, n]) => n >= 2).map(([k, n]) => ({ k, n, w: 0, avg: 0 }))
function fit(entries) {
  const map = new Map(entries.map((f) => [f.k, f]))
  const a = trainSet.map(([, y, keys]) => [y, keys.map((k) => map.get(k)).filter(Boolean)])
  for (let epoch = 0; epoch < 14; epoch++) {
    const rate = 0.26 / (1 + epoch * 0.25)
    for (let i = 0; i < a.length; i++) {
      const [y, ks] = a[(i * 271 + epoch * 151) % a.length]
      let sum = 0
      for (const f of ks) sum += f.w
      const diff = y - 1 / (1 + Math.exp(-sum))
      for (const f of ks) f.w += rate * (diff - (0.45 * f.w) / f.n)
    }
    if (epoch >= 8) for (const f of entries) f.avg += f.w / 6
  }
  return entries.sort((a, b) => Math.abs(b.avg) - Math.abs(a.avg))
}
const ranked = fit(pool)
console.log('longChars', longChars.length, trainSet.length)
for (const size of [fallback ? 50000 : 32000]) {
  const selected = fit(ranked.slice(0, size).map(({ k, n }) => ({ k, n, w: 0, avg: 0 })))
  const weights = Object.fromEntries(selected.map(({ k, avg }) => [k, Math.round(avg * 16)]))
  const scores = devSet.map(([x, y, keys]) => [
    x,
    y,
    keys.reduce((a, k) => a + (weights[k] || 0), 0),
  ])
  const results = []
  for (const margin of [0, 2, 4, 6, 8, 10]) {
    let tp = 0,
      gold = 0,
      total = 0
    for (const [x, y, s] of scores) {
      const v = s > margin ? 1 : s < -margin ? 0 : x
      gold += y
      tp += v * y
      total += v
    }
    results.push((((2 * tp) / (gold + total)) * 100).toFixed(2))
  }
  console.log(size, results)
  fs.writeFileSync(
    path.join(__dirname, (fallback ? 'backup' : 'model') + size + '.json'),
    JSON.stringify({ weights, longChars }),
  )
}
