// Separate Node processes. Includes require, model initialization and first twelve paragraphs.
const fs = require('node:fs'),
  cp = require('node:child_process'),
  path = require('node:path')
const file = path.resolve(process.argv[3] || __dirname + '/../engine.js')
if (process.argv.includes('--once')) {
  const s = fs.readFileSync(process.argv[2], 'utf8')
  const t = performance.now(),
    e = require(file)
  const d = e.pages ? e.pages(s, {}, 12).next().value : e.prepare(s)
  for (let i = 0; i < 12; i++) d.composeParagraph(i)
  console.log(performance.now() - t)
} else {
  const values = Array.from({ length: 9 }, () =>
    Number(
      cp.execFileSync(process.execPath, [__filename, process.argv[2], file, '--once'], {
        encoding: 'utf8',
      }),
    ),
  )
  console.log('cold_median_ms', values.sort((a, b) => a - b)[4])
}
