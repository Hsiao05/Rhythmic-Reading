console.log('Node', process.version, 'ICU', process.versions.icu)
const fs = require('fs'),
  E = require('../engine.js'),
  assert = require('node:assert/strict'),
  vm = require('vm')
const ctx = { Intl: {} }
vm.runInNewContext(
  fs.readFileSync(__dirname + '/../engine.js', 'utf8') + ';globalThis.api=ReaderEngine;',
  ctx,
)
const test = fs
  .readFileSync(process.argv[2] + '/test.conllu', 'utf8')
  .trim()
  .split(/\r?\n\r?\n/)
  .map((c) =>
    c
      .split('\n')
      .filter((s) => /^\d+\t/.test(s))
      .map((s) => s.split('\t')[1]),
  )
const sample = test.map((x) => x.join('')).join('\n'),
  demo = '新时刻表。'
for (const e of [E, ctx.api])
  for (const text of [
    demo,
    sample,
    '',
    '\r\n𠮷🙂测试é中文 English for readers.\n  \n👩🏻‍💻不会说话。',
    '用户在 09:52 收到了一个 12.5 GB 的文档，新版示例长达 10000 字。',
    '他买了 1,280 个，总价 3.5 万元。',
    '测试\n\n运行 12 分钟后。',
  ]) {
    const doc = e.prepare(text)
    for (const columns of [9, 18, 28, 32])
      for (let density = 0; density < 5; density++) {
        const a = [0, 0, 0]
        for (const p of doc.compose({ density, columns })) {
          assert.equal(text.slice(p.offset, p.offset + p.text.length), p.text)
          let last = 0
          for (const r of p.runs) {
            assert(r.start === last && r.end > last)
            last = r.end
            assert([0, 0.5, 1].includes(r.strength))
            a[2 * r.strength] += r.end - r.start
          }
          assert.equal(last, p.text.length)
          last = 0
          for (const k of p.keeps) {
            assert(k.start >= last && k.end > k.start && k.end <= p.text.length)
            last = k.end
          }
        }
        if (columns === 32 && e === E && text === sample)
          console.log(
            'density',
            density,
            a,
            ((100 * (a[1] + a[2])) / sample.replaceAll('\n', '').length).toFixed(2),
          )
      }
  }
for (const model of [false, true]) {
  let tp = 0,
    total = 0,
    gold = 0
  for (const ws of test) {
    let i = 0
    const s = ws.join(''),
      a = new Set(ws.map((w) => (i += w.length))),
      b = new Set(
        E.prepare(s, { model })
          .words()[0]
          .words.map((t) => t.end),
      )
    for (const m of s.matchAll(/\p{Script=Han}(?=\p{Script=Han})/gu)) {
      const j = m.index + m[0].length
      gold += +a.has(j)
      total += +b.has(j)
      tp += +(a.has(j) && b.has(j))
    }
  }
  console.log(model, tp, total, gold, (2 * tp) / (gold + total))
}
for (const N of [5000, 50000]) {
  const t = sample.repeat(6).slice(0, N)
  let times = [[], [], []]
  for (let i = 0; i < 13; i++) {
    const start = performance.now(),
      d = E.prepare(t)
    const split = performance.now(),
      r = d.compose(),
      a = performance.now(),
      r2 = d.compose({ density: 3 }),
      b = performance.now()
    times[0].push(split - start)
    times[1].push(a - split)
    times[2].push(b - a)
  }
  console.log(
    N,
    t.length,
    times.map((t) => t.sort((a, b) => a - b)[6]),
  )
}
