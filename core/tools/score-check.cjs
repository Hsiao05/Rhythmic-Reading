const fs = require('fs'),
  vm = require('vm'),
  assert = require('assert')
const text = fs.readFileSync(process.argv[2], 'utf8').split('\n')
const script = fs
  .readFileSync(__dirname + '/../engine.js', 'utf8')
  .replace('return {\n    name:', 'return {getWeights, hints, fold,segment,\n    name:')
const trainer = fs.readFileSync(__dirname + '/train.cjs', 'utf8')
for (const fallback of [true, false]) {
  const ctx = { Intl: fallback ? {} : Intl }
  vm.runInNewContext(script, ctx)
  const { getWeights, hints, fold, segment } = ctx.RhythmicReadingCore
  const model = require('./' + (fallback ? 'backup50000' : 'model32000') + '.json')
  const feat = new Function(
    'longChars',
    'fallback',
    trainer.slice(trainer.indexOf('function features'), trainer.indexOf('function examples')) +
      ';return features',
  )(model.longChars, fallback)
  let n = 0
  for (const line of text) {
    const s = fold(line),
      cuts = new Set([s.length, ...Array.from(segment.segment(s), (x) => x.index)]),
      orig = new Uint8Array(s.length + 1),
      h = hints(s)
    for (const k of cuts) orig[k] = 1
    for (let i = 1; i < s.length; i++) {
      if (!/^[\u3400-\u9fff]{2}$/.test(s.slice(i - 1, i + 1))) continue
      const ref = feat(s, i, cuts, h).reduce((sum, k) => sum + (model.weights[k] || 0), 0)
      assert.equal(getWeights()(s, i, orig, h), ref, s + ' ' + i)
      n++
    }
  }
  console.log('exact scores', n, { fallback })
}
