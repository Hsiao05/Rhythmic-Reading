# Rhythmic Reading Core 0.6.1

本次沿用 0.6.1。新增按需分页和只读窗口，详见 [实测与交接](RESULTS.md)。独立引擎直接处理本地文本，输出分级提示和断行建议。使用方负责字体、颜色、实际换行和绘制。旧版网页与扩展各有内嵌副本。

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
| pages(text, options, size) | 逐批返回文档，默认 12 个非空段。前文复现信息延续，后文统计限于当批。保护区和段偏移始终相对完整输入。 |
| doc.view(start, end, options) | 返回只读的段落窗口，范围为 [start, end)。保持同一份 doc 可复用相邻窗口的重叠部分。 |
| words() / boundaries(text) | 前者提供带规则的词区间。后者是 Core 上的基础切分函数，返回 [start,end] 数组。ranges('leads', 2) 保留原版前缀接口。 |

### 坐标和渲染

每个段落有 text、offset、runs 和 keeps。区间是段内 UTF-16 左闭右开坐标，加上 offset 得到原文坐标。保留空行时从输入中回取段间内容。runs 全覆盖，strength 取 1、0.5、0。keeps 有序且彼此互斥，可跨多个 run。先按同排组切分，再按各段与 run 的交集着色。客户端应允许特别长的内容折行。一个阅读组内可以包含几个词。

常见用法是把技术名称放入 terms，把已有格式的内容放入 protectedRanges。两者冲突时保护区优先。文档很长时，先 prepare，再对屏幕内段落调用 composeParagraph。滚动时可复用同一对象。文档改变后重新 prepare。大量文本可在 Worker 内分析。

## 模型与维护

分词校正使用字、相邻字对、三字上下文、原始词界、相邻词界、双字词频档位与重叠词典区间。系统与回退模型分别有 31,992 和 49,999 项非零权重，按环境加载一套。981 组繁简对应仅用于内部匹配。阅读分组使用 90,178 条筛选词条及内置规则。提示位置由词长、复现、逻辑词和间距共同决定，同排建议通过加权区间调度解决冲突。全文不会发往服务端。

结果与局限见 RESULTS.md，语料、词典与许可见 NOTICE.md。engine.js 为单文件成品。训练数据、词典原文件、浏览器与测试语料需另备。Node 24.24 与 ICU 78.3 下可按以下步骤复核，平台词典不同会影响结果。

1. 依 NOTICE.md 将语料存入 data/，对照 tools/checksums.txt。日常开发只需运行基本自检。
2. 运行 `node tools/coverage.cjs data`、`node tools/boundary.cjs data`、`node tools/bench.cjs data`。coverage 加 --no-model 可关闭校正。phrases.cjs 检查孤立表达，整词计数与同排标记含义不同。
3. 运行 `node tools/stress.cjs` 检查混合文字和遮罩，`node tools/metrics.cjs data` 计算强调位置。可在 data 后附加旧 engine.js 路径。运行 `RR_SAMPLE=/tmp/rr-sample.txt node --expose-gc tools/speed.cjs data` 导出同一份性能样本，随后运行 `node tools/cold.cjs /tmp/rr-sample.txt`。生成的样本只在本地使用。Go 在 app 目录运行 `go test ./...`、`go vet ./...`，设置 RR_DATA 为 data 的绝对路径、RR_SAMPLE 为样本绝对路径后执行 `go test ./internal/engine -v -bench . -benchmem -benchtime=350ms -count=3`。
4. 权重复现顺序为 `node tools/lexicon.cjs data/dict.txt`、`node tools/lex.cjs data/dict.txt`、`node tools/map.cjs data/zh_train.conllu data/train.conllu`、`node tools/train.cjs data`、`node tools/train.cjs data --fallback`。训练使用准备好的两类词典，开发集选择系统阈值 0、回退阈值 6。运行 `node tools/rebuild-data.cjs` 比较生成版本，`node tools/score-check.cjs /tmp/rr-sample.txt` 对比字符串和整数打分。运行 `node tools/export.cjs 目标目录` 重建 Go 的 core_weights.gz、core_pairs.gz，目录须已存在。其余词典与繁简映射沿用原构建。
5. `node tools/prior.cjs data/train.conllu` 与 `node tools/verbs.cjs data/train.conllu` 分别输出语料提取的虚词倾向词和谓词倾向词。两端源码保留这些先验及手工规则，重训时同步更新。tools 下的训练和测试工具不进入运行时。引擎 JS 支持无 Node 的本地环境，Go 源码放在原项目 app/internal/engine。
