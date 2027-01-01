const assert = require('node:assert/strict'),
  fs = require('fs'),
  vm = require('vm')
const ctx = { Intl: {} }
vm.runInNewContext(fs.readFileSync(__dirname + '/../engine.js', 'utf8'), ctx)
let seed = 7001
const r = (n) => (seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0) % n
const atoms = [
  '甲',
  '阅读速度',
  '阅读理解',
  '比',
  '和',
  '，',
  '。',
  '阅读障碍',
  '但是',
  '不应该',
  '👩🏾‍💻',
  '不得不',
  '\n',
  '📚',
  '保持',
  'cannot',
  "don't",
  'in-depth',
  'e\u0301cole',
  '不',
  '明显下降',
  ' 3.14% ',
  '因为',
  '所以',
  'https://example.org/a',
  '13:00',
  '第一',
  '进行',
  '，然而',
  '如果',
  '无论',
  '因此',
  '\r\n',
  '！',
  '𠮷野家',
  '机器学习',
  '代码',
  '和',
  '并没有',
  '责任',
  '應該',
  '<tag>',
  '1.5 GB',
  '计算',
  '，',
  '必须',
]
for (const e of [require('../engine.js'), ctx.RhythmicReadingCore]) {
  for (let i = 0; i < 300; i++) {
    let s = '',
      protectedRanges = []
    for (let k = 0; k < 30; k++) {
      const start = s.length
      s += atoms[r(atoms.length)]
      if (r(8) === 0) protectedRanges.push({ start, end: s.length })
    }
    const doc = e.prepare(s, { terms: ['阅读速度', '保持', '机器学习'], protectedRanges })
    for (let density = 0; density < 5; density++) {
      const cfg = { density, columns: [8, 18, 24, 32, 38, 44, 48, 64][r(8)] }
      const view = doc.view(0, doc.paragraphCount, cfg)
      assert.deepEqual(view, doc.compose(cfg))
      for (const p of view) {
        assert.equal(s.slice(p.offset, p.offset + p.text.length), p.text)
        for (const list of [p.runs, p.keeps]) {
          let end = 0
          for (const item of list) {
            assert(item.start >= end && item.end > item.start && item.end <= p.text.length)
            if (list === p.runs) assert.equal(end, item.start)
            for (const j of [item.start, item.end]) assert(!/[\udc00-\udfff]/.test(p.text[j]))
            if (item.strength !== 0)
              for (const x of protectedRanges)
                assert(x.end <= p.offset + item.start || x.start >= p.offset + item.end)
            end = item.end
          }
          if (list === p.runs) assert.equal(end, p.text.length)
        }
      }
    }
  }
}
console.log('PASS 600 mixed documents x 5 densities')
