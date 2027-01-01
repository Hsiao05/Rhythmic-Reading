// node --expose-gc tools/speed.cjs data [path/to/engine.js]
const fs = require('node:fs'),
  path = require('node:path'),
  zip = require('node:zlib')
const data = process.argv[2] + '/'
function get(k) {
  return fs
    .readFileSync(data + k + '.conllu', 'utf8')
    .trim()
    .split(/\r?\n\r?\n/)
    .map((b) =>
      b
        .split('\n')
        .filter((l) => /^\d+\t/.test(l))
        .map((l) => l.split('\t')[1])
        .join(''),
    )
    .join('\n')
}
const sample = [get('test'), get('zh'), get('dev')].join('\n').slice(0, 50000)
if (process.env.RR_SAMPLE) fs.writeFileSync(process.env.RR_SAMPLE, sample)
const file = path.resolve(process.argv[3] || __dirname + '/../engine.js')
const opts = { density: 2, columns: 32 },
  s = fs.readFileSync(file)
console.log(process.version, process.versions.icu, process.arch, s.length, zip.gzipSync(s).length)
const mem = () => {
  global.gc?.()
  const m = process.memoryUsage()
  return m.heapUsed + m.arrayBuffers
}
const m0 = mem(),
  t0 = performance.now(),
  e = require(file)
e.prepare('这是第一次阅读测试。').compose(opts)
console.log('load+first_short_ms', performance.now() - t0, 'retained_approx_bytes', mem() - m0)
const mid = (a) => a.sort((a, b) => a - b)[a.length >> 1]
const prep = [],
  render = [],
  total = [],
  first = [],
  change = []
const top = (d, i = 0) => Array.from({ length: 12 }, (_, j) => d.composeParagraph(i + j, opts))
let result
for (let n = -3; n < 15; n++) {
  const t = performance.now(),
    d = e.prepare(sample),
    a = performance.now()
  result = d.compose(opts)
  const b = performance.now()
  result = d.compose({ ...opts, density: 3 })
  const c = performance.now()
  result = top(e.prepare(sample))
  const end = performance.now()
  if (n >= 0) {
    prep.push(a - t)
    render.push(b - a)
    total.push(b - t)
    first.push(end - c)
    change.push(c - b)
  }
}
console.log(
  'median_ms',
  JSON.stringify({
    prepare: mid(prep),
    compose: mid(render),
    total: mid(total),
    newDensity: mid(change),
    fullToFirst12: mid(first),
  }),
)
const d = e.prepare(sample)
const firstSlice = sample.slice(0, d.composeParagraph(12).offset)
const n = d.paragraphCount - 11
console.log('paragraphs', d.paragraphCount, 'first12_end', d.composeParagraph(12).offset)
function run(label, count, f) {
  let values = []
  for (let j = -3; j < 15; j++) {
    const t = performance.now()
    for (let i = 0; i < count; i++) result = f(i)
    if (j >= 0) values.push((performance.now() - t) / count)
  }
  console.log(label, mid(values), 'rows', result.length)
}
run('manualSlice12_ms', 40, () => top(e.prepare(firstSlice)))
run('moving12_ms', n, (i) => top(d, i))
run('stable12_ms', n, () => top(d))
if (e.pages) {
  run('page12_ms', 40, () => e.pages(sample, {}, 12).next().value.view(0, 12, opts))
  run('viewMoving12_ms', n, (i) => d.view(i, i + 12, opts))
  run('viewStable12_ms', 100000, () => d.view(0, 12, opts))
  const full = d.compose(opts),
    pages = [...e.pages(sample, {}, 12)].flatMap((p) => p.compose(opts))
  let changed = 0,
    any = 0,
    total = 0
  const mask = (row) => row.runs.map((r) => String(r.strength * 2).repeat(r.end - r.start)).join('')
  full.forEach((r, i) => {
    const a = mask(r),
      b = mask(pages[i])
    if (r.text !== pages[i].text || r.offset !== pages[i].offset) throw Error('drift')
    for (let j = 0; j < a.length; j++) {
      changed += +(a[j] !== b[j])
      any += +(a[j] !== '0' || b[j] !== '0')
      total++
    }
  })
  console.log('page_vs_full', JSON.stringify({ changed, any, total }))
}
