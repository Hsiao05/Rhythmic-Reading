# Rhythmic Reading Core 0.6.1

本次沿用原版版本号。独立引擎直接处理本地文本，输出分级提示和断行建议。使用方负责字体、颜色、实际换行和绘制。旧版网页与扩展各有内嵌副本。

## 快速接入

文件夹里运行 `node example.mjs` 查看结果，运行 `node tools/verify.cjs` 自检。无需安装运行依赖。浏览器用普通 script 加载 engine.js 后可使用全局 RhythmicReadingCore，保留 ReaderEngine 旧名称。CommonJS 可用 require('./engine.js')。ES 模块示例如下。

```js
import Core from './index.mjs'
const text = '今天讨论工作记忆与阅读理解。\nRead the field notes at 08:30 AM.'
const doc = Core.prepare(text, {terms: ['field notes']})
const {columns} = Core.layout(618)
const page = doc.composeParagraph(1, {density: 2, columns})
const all = doc.compose({density: 3, columns})
```

| 接口 | 用法 |
|---|---|
| prepare(text, options) | 每篇调用一次，包含整篇分词与上下文分析。返回对象可复用。 |
| options.terms | 字符串数组。按原文精确匹配，区分大小写，同一起点取最长。每项单行且至多 128 个 UTF-16 单位。建议词内同排，过窄时自然换行。 |
| options.protectedRanges | 传入原文的 {start, end} 数组，在该区域跳过强调和同排提示。允许交叠和跨段，端点需避开代理对内部。可用于公式、引用、专有标记。 |
| options.model | 默认 true。false 关闭统计校正，保留规则。hasSegmenter 标明是否使用系统分词。无 Intl.Segmenter 时自动使用另一组权重。 |
| layout(width, zoom, measure) | 传窗口宽度、字号增量、auto / short / standard / wide。column 是版心宽度，columns 是估算全角字数。 |
| compose / composeParagraph | 前者返回全部非空段，后者按从 0 开始的序号生成一个段。paragraphCount 给出段数。rapid 默认为 true，关闭时只保留断行建议。density 为 0–4，默认 2。columns 默认 32。 |
| words() / boundaries(text) | 前者提供带规则的词区间。后者是 Core 上的基础切分函数，返回 [start,end] 数组。ranges('leads', 2) 保留原版前缀接口。 |

### 坐标和渲染

每个段落有 text、offset、runs 和 keeps。区间是段内 UTF-16 左闭右开坐标，加上 offset 得到原文坐标。保留空行时从输入中回取段间内容。runs 全覆盖，strength 取 1、0.5、0。keeps 有序且彼此互斥，可跨多个 run。先按同排组切分，再按各段与 run 的交集着色。客户端应允许特别长的内容折行。一个阅读组内可以包含几个词。

常见用法是把技术名称放入 terms，把已有格式的内容放入 protectedRanges。两者冲突时保护区优先。文档很长时，先 prepare，再对屏幕内段落调用 composeParagraph。滚动时可复用同一对象。文档改变后重新 prepare。大量文本可在 Worker 内分析。

## 模型与维护

分词校正使用字、相邻字对、三字上下文、原始词界及邻近词界。系统与回退模型分别有 31,990 和 49,999 项非零权重，按环境加载一套。981 组繁简对应仅用于内部匹配。阅读分组使用 90,178 条筛选词条及内置规则。提示位置由词长、复现、逻辑词和间距共同决定，同排建议通过加权区间调度解决冲突。全文不会发往服务端。

结果与局限见 RESULTS.md，语料、词典与许可见 NOTICE.md。engine.js 为单文件成品。训练数据、词典原文件、浏览器与测试语料需另备。Node 24.24 与 ICU 78.3 下可按以下步骤复核，平台词典不同会影响结果。

1. 依 NOTICE.md 将语料存入 data/，对照 tools/checksums.txt。日常开发只需运行基本自检。
2. 运行 `node tools/coverage.cjs data`、`node tools/boundary.cjs data`、`node tools/bench.cjs data`。coverage 加 --no-model 可关闭校正。phrases.cjs 检查孤立表达，整词计数与同排标记含义不同。
3. 如需复现权重，依次运行 `node tools/train.cjs data`、`node tools/train.cjs data --fallback`、`node tools/map.cjs data/zh_train.conllu data/train.conllu` 和 `node tools/lexicon.cjs data/dict.txt`。
4. 运行 `node tools/rebuild-data.cjs` 生成 tools/candidate.cjs 并比较分发文件。特征提取的实现应在训练与运行时保持一致。
