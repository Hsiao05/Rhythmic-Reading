const assert = require('node:assert/strict')
const fs = require('node:fs'),
  vm = require('node:vm')
const core = require('../engine.js'),
  source = fs.readFileSync(__dirname + '/../engine.js', 'utf8')
const context = { Intl: {} }
vm.runInNewContext(source, context)
assert.equal(context.ReaderEngine, context.RhythmicReadingCore)
assert.equal(context.ReaderEngine.hasSegmenter, false)
for (const E of [core, context.RhythmicReadingCore]) {
  assert.equal(E.version, '0.6.1')
  assert.equal(E.name, 'Rhythmic Reading Core')
  const text =
    '🙂 新时刻表包含 Rhythmic Reading Core。\r\n\r\n保护这一段。\n2026-07-03 08:30 AM，限速 3.5 km/h。\nPlease don’t split state-of-the-art tools.'
  const start = text.indexOf('保护')
  const d = E.prepare(text, {
    terms: ['Rhythmic Reading Core', 'Rhythmic Reading'],
    protectedRanges: [{ start, end: start + 6 }],
  })
  assert.equal(d.paragraphCount, 4)
  for (let density = 0; density < 5; density++)
    for (const columns of [12, 18, 28, 32, 38]) {
      const opt = { density, columns }
      const all = d.compose(opt)
      all.forEach((p, i) => {
        assert.deepEqual(d.composeParagraph(i, opt), p)
        assert.equal(p.text, text.slice(p.offset, p.offset + p.text.length))
        assert.equal(p.runs.map((r) => p.text.slice(r.start, r.end)).join(''), p.text)
        let last = 0
        for (const r of p.keeps) {
          assert(r.start >= last && r.end > r.start && r.end <= p.text.length)
          last = r.end
        }
      })
      assert.ok(all[1].runs.every((r) => r.strength === 0))
      assert.equal(all[1].keeps.length, 0)
      if (columns >= 28) {
        assert(
          all[0].keeps.some(
            (r) =>
              r.kind === 'term' && all[0].text.slice(r.start, r.end) === 'Rhythmic Reading Core',
          ),
        )
        for (const target of ['2026-07-03', '08:30 AM', '3.5 km/h'])
          assert(all[2].keeps.some((r) => all[2].text.slice(r.start, r.end) === target))
        assert(all[3].keeps.some((r) => r.kind === 'hyphen'))
      }
      all[0].runs[0].start = 42
      assert.equal(d.composeParagraph(0, opt).runs[0].start, 0)
    }
  assert.throws(() => d.compose({ density: 5 }))
  assert.throws(() => d.composeParagraph(4))
  assert.throws(() => E.prepare(text, { protectedRanges: [{ start: 1, end: 5 }] }))
  assert(d.compose({ rapid: false }).every((p) => p.runs.every((r) => !r.strength)))
  for (const input of [
    'https://x.org/a-b',
    'foo_bar@example.org',
    'Node.js',
    'API_KEY',
    'C++',
    'v2.1.0',
    '`example code`',
  ]) {
    const p = E.prepare(input).compose()[0]
    assert(
      p.runs.every((r) => !r.strength),
      input,
    )
  }
  assert.equal(E.prepare('   \n').paragraphCount, 0)
  assert(E.prepare('Rhythmic Reading').ranges('leads', 2)[0].spans.length)
}
if (core.hasSegmenter) {
  const s = '研究生命起源'
  assert.equal(
    core
      .prepare(s)
      .words()[0]
      .words.map((r) => s.slice(r.start, r.end))
      .join('/'),
    '研究/生命/起源',
  )
}
for (const E of [core, context.RhythmicReadingCore]) {
  const text = '  \r\n报告显示，损失下降。\n\n阅读理解比阅读速度更重要。\r\n不要删除。\n最后一段。'
  const opt = { density: 2, columns: 44 }
  const d = E.prepare(text)
  const p = d.view(0, 3, opt)
  assert.deepEqual(p, d.compose(opt).slice(0, 3))
  assert(Object.isFrozen(p) && Object.isFrozen(p[0].runs[0]) && Object.isFrozen(p[1].keeps))
  assert.equal(d.view(0, 3, opt), p)
  assert.equal(d.view(1, 4, opt)[0], p[1])
  assert.notEqual(d.view(1, 4, { ...opt, rapid: false })[0], p[1])
  assert.throws(() => d.view(-1, 2))
  assert.throws(() => d.view(2, 5))
  assert.throws(() => E.pages(text, {}, 0))
  const major = (para) =>
    para.runs
      .filter((r) => r.strength === 1)
      .map((r) => para.text.slice(r.start, r.end))
      .join('')
  assert(!/报告|显示|报|显/.test(major(p[0])))
  assert(major(p[1]).includes('理速'), major(p[1]))
  assert(major(p[2]).includes('不要'))
  assert(!major(E.prepare('无论如何都要继续。').compose()[0]).includes('无'))
  const a = text.indexOf('阅读理解'),
    z = text.indexOf('删除') + 2
  const pages = [...E.pages(text, { protectedRanges: [{ start: a, end: z }] }, 2)]
  assert.equal(pages.length, 2)
  const rows = pages.flatMap((page) => [...page.compose()])
  assert(rows[1].runs.every((r) => !r.strength) && rows[2].runs.every((r) => !r.strength))
  for (const row of rows)
    assert.equal(row.text, text.slice(row.offset, row.offset + row.text.length))
  assert.equal([...E.pages(' \t\n')].length, 0)
  for (const s of [
    '并不是这样。',
    '不得不重新申请。',
    '运行时不允许中断。',
    '不要覆盖原文件。',
    '只有一次机会。',
    '不是成本，而是时间。',
    '至少等待三分钟。',
    '必须提交订单。',
  ]) {
    const doc = E.prepare(s)
    for (let density = 0; density < 5; density++) {
      assert(/[不只至必]/.test(major(doc.compose({ density })[0])), s + density)
    }
  }
  // ALL-CAPS prose must match mixed-case rhythm while short acronyms stay unemphasized.
  const mitUpper =
    'THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY.'
  const mitLower = mitUpper.toLowerCase()
  const runSig = (p) =>
    p.runs.filter((r) => r.strength > 0).map((r) => `${r.start}:${r.end}:${r.strength}`)
  assert.deepEqual(
    runSig(E.prepare(mitUpper).compose({ density: 2, columns: 38 })[0]),
    runSig(E.prepare(mitLower).compose({ density: 2, columns: 38 })[0]),
  )
  const acronymPara = E.prepare('使用 HTTP 和 JSON 接口连接 API。').compose({ density: 4 })[0]
  for (const acr of ['HTTP', 'JSON', 'API']) {
    const idx = acronymPara.text.indexOf(acr)
    assert(
      acronymPara.runs.every((r) => r.strength === 0 || r.end <= idx || r.start >= idx + acr.length),
      'acronym should stay plain: ' + acr,
    )
  }
}

console.log('PASS', core.name, core.version, process.version)
