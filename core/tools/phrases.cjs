const E = require('../engine.js')
const cases = {
  日常词: ['早餐', '朋友', '天气', '会议', '地址', '手机', '医院', '周末'],
  普通英语: ['breakfast', 'friend', 'weather', 'meeting', 'address', 'phone', 'hospital', 'weekend'],
  中文复合词: ['快递柜', '身份证', '银行卡', '洗衣机', '充电宝', '停车场', '地铁站', '图书馆'],
  英语复合形式: [
    'Wi-Fi',
    'check-in',
    'e-mail',
    'part-time',
    'well-known',
    'follow-up',
    'real-time',
    'state-of-the-art',
  ],
  中文逻辑词: ['没有', '不会', '不能', '除非', '只有', '必须', '不一定', '不超过'],
  英语逻辑词: ["can't", 'won’t', "don't", 'isn’t', 'not', 'only', 'unless', 'must'],
  中文多词表达: [
    '换句话说',
    '总的来说',
    '一方面',
    '与此同时',
    '说实话',
    '无论如何',
    '尽管如此',
    '事实上',
  ],
  英语多词表达: [
    'as soon as',
    'in fact',
    'at least',
    'because of',
    'in order to',
    'by the way',
    'as well as',
    'even though',
  ],
  中文数量: ['12 分钟', '3.5 公里', '25%', '08:30', '2026年12月31日', '5 毫升', '20 摄氏度', '100 元'],
  英语数量: ['128 GB', '5 kg', '10 km', '45 minutes', '30 mph', '20 °C', '3 liters', '8 pm'],
  代码与地址: [
    'https://example.org/file',
    'hello@example.org',
    'www.example.net',
    'foo_bar',
    'foo.bar',
    '`const value`',
    'file.txt',
    'v2.1.0',
  ],
  首字母缩写: ['CPU', 'USB', 'AI', 'PDF', 'API', 'ADHD', 'NASA', 'HTML'],
}
module.exports = cases
if (require.main === module)
  for (const [name, items] of Object.entries(cases)) {
    let N = 0,
      cues = 0
    const missing = []
    const mode = name.includes('数量') ? 'unit' : /代码|缩写/.test(name) ? 'quiet' : 'word'
    for (const str of items) {
      const text = str + (/\p{Script=Han}/u.test(str) ? '。' : '!'),
        d = E.prepare(text),
        o = d.compose({ density: 2, columns: 32 })[0]
      const cue = o.runs.some((r) => r.strength && r.start < str.length)
      const ok =
        mode === 'unit'
          ? o.keeps.some((r) => r.kind === 'unit' && r.start === 0 && r.end >= str.length)
          : mode === 'quiet'
            ? !cue
            : d.words()[0].words.some((w) => w.start === 0 && w.end === str.length)
      N += +ok
      cues += +cue
      if (!ok) missing.push(str)
    }
    console.log(name, mode, N + '/' + items.length, 'any cue', cues, 'miss', missing.join(' / '))
  }
