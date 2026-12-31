<p align="center">
  <img src="assets/icon-512.png" width="92" height="92" alt="Rhythmic Reading" />
</p>

<h1 align="center">Rhythmic Reading</h1>

<p align="center">
  以 <strong>Rhythmic Reading Core 0.6.1</strong> 为核心的离线节律阅读引擎与跨平台阅读生态<br/>
  纯离线本地运行 · 独立内核（JS/TS &amp; Pure Go）· Windows / macOS / Linux 原生桌面端 · Chrome 网页直管扩展
</p>

---

## 目录

- [一、Rhythmic Reading Core 0.6.1：设计原理与核心实现](#一rhythmic-reading-core-061设计原理与核心实现)
  - [1. 为什么不是机械首字加粗？](#1-为什么不是机械首字加粗)
  - [2. 核心处理流水线](#2-核心处理流水线)
  - [3. 稀疏逻辑回归中文词界校正模型](#3-稀疏逻辑回归中文词界校正模型)
  - [4. 阅读分组词典与加权区间调度断行保护](#4-阅读分组词典与加权区间调度断行保护)
  - [5. 动态规划视觉节律锚点与两级明暗衰减](#5-动态规划视觉节律锚点与两级明暗衰减)
  - [6. 保护区间、自定义术语与坐标规范](#6-保护区间自定义术语与坐标规范)
  - [7. 评测数据与性能表现](#7-评测数据与性能表现)
  - [8. 内核接入示例（JS/TS & Go）](#8-内核接入示例jsts--go)
- [二、配套客户端与扩展](#二配套客户端与扩展)
  - [桌面端（Windows / macOS / Linux）](#桌面端windows--macos--linux)
  - [Chrome 网页直管扩展](#chrome-网页直管扩展)
- [三、仓库结构与构建指南](#三仓库结构与构建指南)
- [四、数据来源与开源许可](#四数据来源与开源许可)

---

## 一、Rhythmic Reading Core 0.6.1：设计原理与核心实现

[`core/`](core/) 目录包含完整、零外部运行时依赖的 **Rhythmic Reading Core 0.6.1**（单文件 `engine.js` 同时支持浏览器脚本、CommonJS 与 ESM，并在 [`app/internal/engine/`](app/internal/engine/) 提供 1:1 算法对齐的纯 Go 实现）。

Core 的职责被严格限定为**纯文本分析与排版坐标计算**：输入原始字符串，输出精确的**分级视觉提示区间（`runs`）**与**非断行阅读分组建议（`keeps`）**；字体、颜色、实际折行与渲染完全交由宿主客户端完成。所有计算均在本地离线执行，全文绝不发送至任何服务端。

### 1. 为什么不是机械首字加粗？

传统“仿生阅读（Bionic Reading）”往往对**每一个词**的前若干字符无差别加粗，容易造成：
- 中文缺少天然空格，粗粒度切词或逐词加粗会让整段文字变成密集的黑点，反而增加视觉噪点；
- 高频虚词（“可以”“因此”“这样”“the”“which”）与已经刚读过的重复词被反复强调，稀释了真正的新信息与逻辑转折；
- 逻辑反转词（“并非”“除非”“不能”“without”）被淹没在普通词里，快速扫读时极易看反句意；
- 窄栏或中英混排时，固定短语、数量单位（`128 GB`、`08:30 AM`）和四字词组经常在行尾被拦腰折断，破坏眼动跳读（saccade）节奏。

**Rhythmic Reading Core** 将问题重构为两个协同的组合优化任务：
1. **词法与语义权重建模 + 动态规划稀疏节律选点**：只在“信息密度高、距离舒适、不拥挤”的位置放置视觉锚点；
2. **阅读分组识别 + 加权区间调度（Weighted Interval Scheduling）**：在词义单元与版心栏宽之间求最优不重叠断行保护集合。

---

### 2. 核心处理流水线

```text
原始文本 text (+ terms, protectedRanges)
   │
   ├─► ① 繁简归一化折叠 (981 组 GSD 繁简映射，仅用于内部匹配，原文原字输出)
   │
   ├─► ② 词界切分与稀疏逻辑回归校正
   │      ├─ 有 Intl.Segmenter：系统初切 + 31,990 特征双态校正模型
   │      └─ 无系统分词器 / Go 端口：基础切分 + 49,999 特征回退模型
   │
   ├─► ③ 词法保护与全文上下文统计
   │      ├─ URL / Email / 行内代码 / 版本号 / 技术标识符 / 数量词 / 专有例外表
   │      ├─ 跨段局部高频复现合成词发现 (localTerms: 频次 ≥ 3, 左右邻接多样, 结合度 ≥ 0.65)
   │      └─ 词频 (freq)、前文出现次数 (prior)、近邻 16 词窗口复现标记 (recent)
   │
   ├─► ④ 阅读分组与断行保护 (groups → keeps)
   │      ├─ 90,178 词筛选词典复合词 (compound) + 术语 Trie (term) + 数量单位 (unit)
   │      ├─ 固定搭配 (idiom/phrase) + 英文连字符词 (hyphen) + 句首孤字保护 (opening) + 句尾防孤词 (tail)
   │      └─ 按当前栏宽 columns 过滤 (fits) + 加权区间调度 DP 输出互斥 keeps[]
   │
   └─► ⑤ 动态规划节律选点与三级明暗输出 (candidates → leads → toned → runs)
          ├─ 综合词长、新颖度、领域词、逻辑极性打分
          ├─ 拥挤惩罚 DP（目标间距 gaps[0..4] × 栏宽缩放）求解最大总收益锚点序列
          ├─ 邻近强词竞争压制 (rival suppression) 区分主锚点与次锚点
          └─ 生成全覆盖不重叠 runs[]，strength ∈ {1, 0.5, 0}
```

---

### 3. 稀疏逻辑回归中文词界校正模型

Core 不依赖庞大的神经网络或在线分词 API，而是采用经过特征筛选、再训练与整数量化压缩的**稀疏逻辑回归（Sparse Logistic Regression）词界分类器**，按运行环境懒加载两套模型之一（仅在首次遇到中文段落时解包）：

| 运行环境 | 非零特征数 | 特征模板 | 判定规则 |
|---|---:|---|---|
| 系统分词增强模型（浏览器 / Node `Intl.Segmenter`） | **31,990** | 28 维上下文模板：原切分状态 `split`、左右邻切形态 `shape`、音译/长词字符掩码 `longChars`、单字 `l/r`、双字 `b`、三字 `q/t`、跨位 `j/k/o`、前后二字窗 `p/n/c/e` 及交互项 | 基于原切分快照独立打分（消除扫描顺序依赖）；`score > 0` 切分，`score < 0` 合并；保留系统已识别的孤立二字词 |
| 独立回退模型（无 `Intl.Segmenter` / 纯 Go 桌面端） | **49,999** | 16 维纯字符上下文模板：`*`、`m(mask)`、`l`、`r`、`b`、`p`、`n`、`u`、`v`、`j`、`k`、`q`、`t`、`o`、`c`、`e` | 仅凭字符上下文独立预测相邻汉字间词界，`score > 2` 切分，否则合并 |

- **繁简兼容机制**：从对齐的 UD Chinese GSD 与 GSDSimp 平行训练集中抽取 **981 组高一致性繁简字符对**（`variants`）。在特征提取、词典匹配与例外词检索时先将内部工作副本折叠为简体（`fold(s)`），而最终输出区间始终严格对应原文的 UTF-16 / UTF-8 坐标，确保繁体文档无需转码即可保持同等分词精度。

---

### 4. 阅读分组词典与加权区间调度断行保护

为了让视觉锚点与行尾折行都符合自然阅读单位，Core 内置了经过词频、词长与词类筛选的 **90,178 条中文复合阅读词组**（派生自 Jieba 词典）以及覆盖日常高频复合词、数量单位、惯用连接词、英文连字符词的规则集。

在生成 `keeps` 时，不同候选区间往往存在嵌套或重叠（例如短词嵌套在复合词或数量表达中）。Core 按**当前栏宽 `columns`** 过滤候选长度（`fits`，对中英文分别按 `1.0 / 0.77 / 0.55 em` 估算视觉宽度），再用 **O(N log N) 加权区间调度动态规划**求解最优互斥子集：

| 分组类型 (`kind`) | 优先级权重 | 栏宽上限 (`columns` 占比) | 典型示例 |
|---|---:|---:|---|
| `term` | 1000 | 0.68 em | 调用方通过 `options.terms` 指定的专有术语 |
| `unit` | 150 | 0.82 | `128 GB`、`08:30 AM`、`2026 年 12 月 31 日`、`12 分钟` |
| `tail` | 76 | 0.54 | 段落末尾 2–3 字及标点，避免孤立单字或孤标点掉行 |
| `hyphen` | 65 | 0.56 em | `state-of-the-art`、`end-to-end` |
| `idiom` | 64 | 0.46 em | `换句话说`、`与此同时`、`on the other hand` |
| `compound` | 34 | 0.34 | 90,178 词典命中的 3–6 字阅读词组（如 `工作记忆`、`图书馆`） |
| `phrase` | 30 | 0.34 | `三个月以来`、`第一班车` |
| `opening` | 15 | 0.26 | 句号/问号后的单字起句与其后实词绑定，防行尾孤立起句字 |
| `word` | 5 | 0.26 | 2–6 字普通中文词 |

---

### 5. 动态规划视觉节律锚点与两级明暗衰减

#### 候选词打分（`candidates`）
对每个非保护、非停用词候选词计算综合信息价值 `value`：
- **新颖度（`novelty`）**：首次出现 `+0.24`，前文出现过 `−0.40`，最近 16 词内重复出现 `−0.85`（自动跳过刚读过的词）；
- **词长与领域权重**：随有效字素长度递增（中文最高 `+0.65`，英文最高 `+0.64`）；已知术语或局部发现术语 `+0.55`；全篇多次出现且首次亮相 `+0.25`；
- **逻辑极性强化（`strongLogic`）**：否定词（`不`、`没有`、`并非`、`cannot`、`without` 等）与关键限定词（`仅`、`只有`、`除非`、`必须`、`unless`、`only`、`must`）获得 `+1.20` 强加权并强制标记为主锚点（`force = true`）；英文否定缩略（如 `don't`、`cannot`）专门保护 `n't` 尾缀不落入弱字重。

#### 拥挤惩罚动态规划（`leads`）
5 档密度对应目标视觉间距 `gaps = [7.6, 5.2, 3.4, 2.7, 2.12]`（并随窄栏宽自动乘以 `1.07` 或 `1.17` 防止拥挤）。DP 在满足最小距离（≥ 1.8 视觉单位）的前提下最大化总收益：

$$\text{score}(k \to i) = \text{sum}[k] - 3.3 \cdot \left(1 - \frac{d_{k,i}}{\text{gap}}\right)^{1.4} + \text{value}_i - \text{penalty}_{\text{level}}$$

- 当两个锚点距离超过 `gap` 时，拥挤惩罚归零；距离越近，惩罚按 1.4 次幂快速上升；
- 选出最优序列后执行**邻近竞争压制（rival suppression）**：在 `1.33 × gap` 范围内若存在更高分邻居，次优锚点自动降级为过渡级（`strength = 0.5`），形成疏密有致的节奏感；
- 每个主锚点（`strength = 1`）后附带平滑的**过渡尾段（`strength = 0.5`）**，其余正文为 `strength = 0`，即使在仅有两个字重的字体上也能通过字重+明暗呈现出清晰的三级阶梯。

---

### 6. 保护区间、自定义术语与坐标规范

- **`options.protectedRanges`**：接收原文坐标区间数组（允许交叠与跨段），Core 在保护区间内同时跳过视觉强调与 `keeps` 绑定（例如 LaTeX 公式、行内代码、维基百科 `[1][2]` 引用标记），且自动屏蔽 URL、邮箱、驼峰技术标识符、版本号与 `C++`/`C#`；
- **`options.terms`**：基于字符 Trie 按原文精确最长匹配，强制以最高优先级 `1000` 保护专业名词不被断行拆开；
- **增量按段渲染**：长文档只需调用一次 `prepare(text, options)`，滚动时按可见段落序号调用 `composeParagraph(index, options)` 即可，修改密度档位仅重算毫秒级 DP。

---

### 7. 评测数据与性能表现

以下数据来自 [`core/RESULTS.md`](core/RESULTS.md)（测试环境：macOS、Node 24.24、ICU 78.3、Chromium 151，训练集仅使用 UD Chinese GSDSimp train）：

#### 词界与多字词命中对比（对比旧版 0.6.1）

| 评测指标 | 旧版 | Core 0.6.1 |
|---|---:|---:|
| 简体 GSDSimp 500 句，词界 F1 | 90.45% | **96.14%** |
| 繁体 PUD 1,000 句，词界 F1 | 90.25% | **95.32%** |
| 无系统分词器（回退模型 / Go 端口），简体词界 F1 | 73.05% | **94.04%** |
| 无系统分词器（回退模型 / Go 端口），繁体词界 F1 | 71.74% | **93.94%** |
| 简体多字词完整命中 | 4,292 / 5,434 | **5,000 / 5,434** |
| 简体三字词完整命中 | 69 / 229 | **163 / 229** |
| 简体四字及以上完整命中 | 39 / 155 | **87 / 155** |
| 繁体多字词完整命中 | 8,327 / 10,061 | **8,964 / 10,061** |
| 英语 PUD 普通词完整命中 | 17,498 / 17,542 | **17,498 / 17,542** |

#### 浏览器实测断行保护效果（简体 500 句 + 英文 GUM 连字符 105 处）

| 视口宽度 | 中文词中断行 | 英文连字符跨行 |
|---|---:|---:|
| 375 px | 72 → **24** | 16 → **2** |
| 618 px | 44 → **14** | 4 → **3** |
| 1080 px | 17 → **5** | — |

#### 体积与运行延迟
- `core/engine.js` 单文件约 1.52 MB（gzip 约 809 KB）；纯 Go 端口压缩资源约 643 KB；
- 5 万 UTF-16 字符语料热运行中位数：`prepare` **100.2 ms**、首次 `compose` **15.3 ms**、切换密度档位 **1.6 ms**。

---

### 8. 内核接入示例（JS/TS & Go）

#### JavaScript / TypeScript（[`core/`](core/)）

```js
import Core from './core/index.mjs'

const text = '今天讨论工作记忆与阅读理解。\nRead the field notes at 08:30 AM.'
const doc = Core.prepare(text, {
  terms: ['field notes'],
  protectedRanges: [] // 可传入公式 / 引用区间 { start, end }
})
const { columns } = Core.layout(618)
const para = doc.composeParagraph(1, { density: 2, columns })
const all = doc.compose({ density: 2, columns })
```

#### Go（[`app/internal/engine/`](app/internal/engine/)）

```go
doc := engine.PrepareWithOptions(text, engine.PrepareOptions{
    Terms:           []string{"field notes"},
    ProtectedRanges: []engine.Interval{{Start: 0, End: 4}},
})
lay := engine.Layout(618, 0, "auto")
composed := doc.Compose(engine.ComposeOptions{
    Rapid:   true,
    Density: 2,
    Columns: lay.Columns,
})
```

---

## 二、配套客户端与扩展

基于 Rhythmic Reading Core 0.6.1，本仓库同时提供**纯原生桌面客户端**与 **Chrome 浏览器扩展**，共享统一的极简黑白灰排版美学（纯白 / 暖纸 / 炭黑 / 自动跟随）。

### 桌面端（Windows / macOS / Linux）
- **零 WebView / 零 Electron**：纯 Go（`CGO_ENABLED=0`）+ [MyGo](https://github.com/egoist/mygo) 原生 GPU 渲染，跨平台编译单文件即开即用；
- **多格式原生渲染**：支持 Markdown（含 CommonMark 反斜杠转义与软换行保留）、原生 LaTeX 块级/内联公式（`$$...$$` / `\[...\]` / `$...$` / `\(...\)`）、TXT、Word（`.docx`）、CSV/TSV/XLSX 表格、纯文本 PDF 与网页 HTML/URL；
- **三级精准定位 Lookup 划词速读弹窗**：在任意软件选中文字并按全局快捷键（Windows/Linux 默认 `Ctrl+Shift+R`，macOS 默认 `Cmd+Shift+R`，支持按键录制自定义）：
  - Windows 通过纯 Go UI Automation COM（`TextPattern::GetSelection().GetBoundingRectangles()`）+ 被动鼠标拖选追踪 + 插入符三级回退获取精确选区矩形，并按排版模型反推宽高直接覆写原语料区域；
  - 点击框外或按 `Esc` 退出，左上角一键转入主窗口，右上角支持拖动，右下角支持自由缩放；
- **高度可定制且零干扰**：默认 `Noto Sans` / `Noto Serif` 并支持独立导入本机字体，5 档密度 + 4 档对比 + 正文/过渡/强调三档字重独立微调；自动隐藏左侧工具胶囊与顶部网址/粘贴栏（零文字位移），常驻「清空」与「默认方式打开」；网页超链接统一去色加细灰下划线，百科引用 `[1][2]` 与列表序号自动淡化。

### Chrome 网页直管扩展
- **直接接管网页正文（Manifest V3）**：直接在原网页 DOM 文本节点上跨行内标签统一分词与节律着色，无视网页原有加粗，自动适配浅色与深色网站；内置 `MutationObserver` 兼容流式生成与动态页面，关闭后无损还原原始 DOM；
- **弹出页精细调节 + 桌面端联动**：点击工具栏图标即可开关当前网页（快捷键 `Alt+Shift+R`）、按域名「记住此网站」、实时调节密度/对比/三档字重/字体/超链接去色/引用弱化，并支持一键 **「在 Rhythmic Reading 中打开」**（经本地回环 `127.0.0.1:47832` 桥接至桌面端）。

---

## 三、仓库结构与构建指南

```text
.
├── core/                        # Rhythmic Reading Core 0.6.1 完整内核、类型定义、自检与评测工具
├── app/                         # Pure Go + MyGo 跨平台桌面端源码（含 Core 0.6.1 Go 端口）
├── chrome-extension/            # Chrome Manifest V3 网页直管扩展源码与黑白图标
├── assets/                      # 官方黑白图标（512px PNG / Windows ICO / macOS ICNS）
├── scripts/build.sh             # 一键构建 Windows / macOS (.app) / Linux / Chrome 扩展
├── .github/workflows/release.yml# GitHub Actions 多平台自动发布工作流
├── LICENSE                      # MIT License
└── NOTICE.md                    # 核心模型与词典第三方数据许可说明
```

### 运行自检与一键构建

需要 Go 1.24+（推荐 1.27+）、Node.js 20+ 与 Python 3：

```bash
# 1. 验证 Core 0.6.1 JS 内核
cd core && node tools/verify.cjs

# 2. 运行桌面端 Go 单元测试
cd ../app && go test -v ./...

# 3. 一键跨平台构建（输出 Windows .exe / macOS arm64 & amd64 .app.zip / Linux amd64 & arm64 / Chrome 扩展 zip）
cd .. && ./scripts/build.sh
```

### 安装 Chrome 扩展
1. 打开 `chrome://extensions/` 并开启右上角「开发者模式」；
2. 点击「加载已解压的扩展程序」，选择 `chrome-extension/` 目录；
3. 按 `Alt+Shift+R` 或点击工具栏图标即可在任意网页启用。

### macOS 首次运行提示
由于未经过 Apple Developer 公证，下载 `RhythmicReading-macos-*.zip` 解压后若提示“无法验证开发者”，请在终端执行一次：
```bash
xattr -cr "/path/to/Rhythmic Reading.app"
```
如需在 macOS 使用全局划词自动复制，请在「系统设置 → 隐私与安全性 → 辅助功能」中允许 `Rhythmic Reading`。

---

## 四、数据来源与开源许可

- 本仓库应用与扩展代码采用 [MIT License](LICENSE)；
- **Rhythmic Reading Core 0.6.1** 中：
  - 中文词界统计权重与 981 组繁简对齐映射派生自 [UD Chinese GSDSimp](https://github.com/UniversalDependencies/UD_Chinese-GSDSimp) 与 [UD Chinese GSD](https://github.com/UniversalDependencies/UD_Chinese-GSD)，按 [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) 许可分发；
  - 90,178 条中文阅读分组词典子集派生自 [fxsjy/jieba](https://github.com/fxsjy/jieba)（Copyright (c) 2013 Sun Junyi），按 MIT License 分发。
- 完整版权声明见 [NOTICE.md](NOTICE.md) 与 [`core/NOTICE.md`](core/NOTICE.md)。
