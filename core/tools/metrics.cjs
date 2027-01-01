const fs = require('node:fs')
const path = require('node:path')
const E = require(path.resolve(process.argv[3] || __dirname + '/../engine.js'))
for (const k of ['test', 'zh']) {
  const corpus = fs
    .readFileSync(process.argv[2] + '/' + k + '.conllu', 'utf8')
    .trim()
    .split(/\r?\n\r?\n/)
  const counts = Array.from({ length: 5 }, () => ({
    main: 0,
    weak: 0,
    mainChars: 0,
    all: 0,
    chars: 0,
    roots: 0,
    rootMain: 0,
    rootAny: 0,
    neg: 0,
    negHit: 0,
  }))
  for (const raw of corpus) {
    let text = '',
      ws = []
    for (const l of raw.split('\n')) {
      if (!/^\d+\t/.test(l)) continue
      const t = l.split('\t'),
        a = text.length
      text += t[1]
      ws.push({ a, z: text.length, w: t[1], pos: t[3], dep: t[7] })
    }
    let d = E.prepare(text)
    for (let density = 0; density < 5; density++) {
      let c = counts[density],
        p = d.compose({ density, columns: 38 })[0]
      c.chars += text.length
      const major = new Uint8Array(text.length),
        all = major.slice()
      let j = 0
      for (const r of p.runs) {
        if (!r.strength) continue
        c.all += r.end - r.start
        all.fill(1, r.start, r.end)
        if (r.strength !== 1) continue
        major.fill(1, r.start, r.end)
        while (ws[j].z <= r.start) j++
        c.main++
        c.mainChars += r.end - r.start
        if (/^(PRON|AUX|DET|PART|ADP|CCONJ|SCONJ)$/.test(ws[j].pos)) c.weak++
      }
      for (const t of ws) {
        if (t.dep === 'root' && /^\p{Script=Han}{2,}$/u.test(t.w)) {
          c.roots++
          c.rootMain += +major.subarray(t.a, t.z).includes(1)
          c.rootAny += +all.subarray(t.a, t.z).includes(1)
        }
        if (
          /^(不|没|没有|未|并非|不能|不会|不是|不得|并未|无|不再|無|沒有|不會|並非|並未)$/.test(t.w)
        ) {
          c.neg++
          c.negHit += +major.subarray(t.a, t.z).includes(1)
        }
      }
    }
  }
  for (const [d, c] of counts.entries()) {
    const pct = (a, b) => ((100 * a) / b).toFixed(2)
    console.log(
      k,
      d,
      'coverage%',
      pct(c.all, c.chars),
      'main%',
      pct(c.mainChars, c.chars),
      'function%',
      pct(c.weak, c.main),
      'root-major%',
      pct(c.rootMain, c.roots),
      'root-any%',
      pct(c.rootAny, c.roots),
      'negative-major%',
      pct(c.negHit, c.neg),
    )
    if (d === 2) console.log(JSON.stringify(c))
  }
}
