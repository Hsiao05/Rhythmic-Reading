import Core from './index.mjs'

const text = '今天讨论工作记忆与阅读理解。\nRead the field notes at 08:30 AM.'
const { columns } = Core.layout(618)
const doc = Core.prepare(text, { terms: ['field notes'] })
for (let i = 0; i < doc.paragraphCount; i++) {
  const p = doc.composeParagraph(i, { density: 2, columns })
  const slice = ({ start, end }) => text.slice(p.offset + start, p.offset + end)
  console.log(p.runs.map((run) => [slice(run), run.strength]))
  console.log('建议同排', p.keeps.map(slice))
}
