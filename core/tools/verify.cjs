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
            (r) => r.kind === 'term' && all[0].text.slice(r.start, r.end) === 'Rhythmic Reading Core',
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
console.log('PASS', core.name, core.version, process.version)
