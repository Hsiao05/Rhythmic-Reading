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
  - [3. 词典感知稀疏逻辑回归中文词界校正模型](#3-词典感知稀疏逻辑回归中文词界校正模型)
  - [4. 阅读分组词典与加权区间调度断行保护](#4-阅读分组词典与加权区间调度断行保护)
  - [5. 注意力校准的语义锚点与动态规划选点](#5-注意力校准的语义锚点与动态规划选点)
  - [6. 按需分页（Pages）、只读滑动窗口（View）与保护区间](#6-按需分页pages只读滑动窗口view与保护区间)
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
   ├─► ② 词典感知词界切分与稀疏逻辑回归校正
   │      ├─ 结合 15,970 双字词三档词频 + 90,178 复合词典重叠特征
   │      ├─ 有 Intl.Segmenter：系统初切 + 31,992 特征双态校正模型
   │      └─ 无系统分词器 / Go 端口：基础切分 + 49,999 特征回退模型
   │
   ├─► ③ 词法保护与全文/分页上下文统计
   │      ├─ URL / Email / 行内代码 / 版本号 / 技术标识符 / 数量词 / 专有例外表
   │      ├─ 跨段局部高频复现合成词发现 (localTerms: 频次 ≥ 3, 左右邻接多样, 结合度 ≥ 0.65)
   │      └─ 词频 (freq)、前文复现延续 (prior)、近邻窗口复现标记 (recent) + 语料虚词/谓词先验
   │
   ├─► ④ 阅读分组与断行保护 (groups → keeps)
   │      ├─ 90,178 词筛选词典复合词 (compound) + 术语 Trie (term) + 数量单位 (unit)
   │      ├─ 固定搭配 (idiom/phrase) + 英文连字符词 (hyphen) + 句首孤字保护 (opening) + 句尾防孤词 (tail)
   │      └─ 按当前栏宽 columns 过滤 (fits) + 加权区间调度 DP 输出互斥 keeps[]
   │
   └─► ⑤ 注意力校准选点与三级强度输出 (candidates → leads → runs)
          ├─ 综合词长、新颖度、虚词/谓词倾向、局部转折、同前缀对比位移、逻辑极性与引述套语抑制
          ├─ 拥挤惩罚 DP（目标间距 gaps[0..4] × 栏宽缩放）分别约束主强调间距与次级密度
          ├─ 邻近竞争压制 (rival suppression) 将主强调占比稳定在 ~10–12%
          └─ 生成全覆盖不重叠 runs[]，strength ∈ {1, 0.5, 0}，支持 compose / composeParagraph / pages / view
```

---

### 3. 词典感知稀疏逻辑回归中文词界校正模型

Core 不依赖庞大的神经网络或在线分词 API，而是采用经过特征筛选、再训练与整数量化压缩的**词典感知稀疏逻辑回归（Lexicon-Aware Sparse Logistic Regression）词界分类器**。对任意相邻两个汉字之间的候选边界 $`i`$，模型计算线性得分：

$$
S(i) = \sum_{f \in \Phi(s, i, \text{cuts}_0, h)} w_f
$$

其中 $`w_f`$ 为整数量化后的稀疏特征权重，$`\text{cuts}_0`$ 为系统初始分词快照（独立打分，消除从左到右扫描的顺序依赖），$`h = (h_{\text{end}}[i], h_{\text{mid}}[i], h_{\text{start}}[i])`$ 为**词典重叠提示向量**：
- **15,970 个双字词三档词频**（`k ∈ {1, 2, 3}`）与 **90,178 条三至六字复合词典**（编码为 `k = len + 1 ∈ {4, 5, 6, 7}`）共同写入每个位置的起/中/止提示；
- 若边界 $`i`$ 的 $`h_{\text{mid}}[i]`$ 较大，说明它落在词典词**内部**（倾向合并）；若 $`h_{\text{end}}[i]`$ 与 $`h_{\text{start}}[i]`$ 较大，说明它落在词典词**交界**（倾向切分），避免机械最长匹配把所有词典短语强行粘连。

Core 按运行环境懒加载两套模型之一（仅在首次遇到中文段落时解包）：

| 运行环境 | 非零特征数 | 特征模板 | 判定规则 |
|---|---:|---|---|
| 系统分词增强模型（浏览器 / Node `Intl.Segmenter`） | **31,992** | **36 维上下文模板**：20 维基础模板（6 维词典起/中/止重叠特征 `A–F` + 14 维单/双/三字及跨位字符上下文 `l/r/b/u/v/p/n/c/e/j/k/q/t/o`）+ 16 维系统切分交互模板（原切分状态 `split`、左右邻切形态 `shape`、长词/音译字掩码 `longChars` 及其与字/词典的交叉项）；JS 采用定长整数键 + 开放寻址哈希零临时字符串打分 | 基于原切分快照独立打分；**`S(i) > 0` 切分，`S(i) < 0` 合并**，`S(i) = 0` 保留原切；同时保留系统已识别的孤立二字词 |
| 独立回退模型（无 `Intl.Segmenter` / 纯 Go 桌面端） | **49,999** | **22 维模板**：20 维基础字符与词典重叠模板 + 偏置项 `*` + 长词/音译字掩码 `m`（Go 端采用 `uint64` 打包权重键与双字标志表，大幅降低内存分配） | 仅凭字符与词典上下文独立预测相邻汉字间词界，**`S(i) > 6` 切分**，否则合并（阈值由开发集选定） |

- **繁简兼容机制**：从对齐的 UD Chinese GSD 与 GSDSimp 平行训练集中抽取 **981 组高一致性繁简字符对**（`variants`）。在特征提取、词典匹配与例外词检索时先将内部工作副本折叠为简体（`fold(s)`），而最终输出区间始终严格对应原文的 UTF-16 / UTF-8 坐标，确保繁体文档无需转码即可保持同等分词精度；
- **跨段局部合成词发现（`localTerms`）**：对连续 2–4 个合资格中文词（总长 ≤ 7 字），若在本文/当前页内出现频次 $`n \ge 3`$、左右紧邻字符均不唯一（独立语境）、且结合度 $`\frac{n}{\max(\text{freq}(a), \text{freq}(b))} \ge 0.65`$，则自动合并为本文局部术语并赋予领域加权。

---

### 4. 阅读分组词典与加权区间调度断行保护

为了让视觉锚点与行尾折行都符合自然阅读单位，Core 内置了经过词频、词长与词类筛选的 **90,178 条中文复合阅读词组**（派生自 Jieba 词典）以及覆盖日常高频复合词、数量单位、惯用连接词、英文连字符词的规则集。

在生成 `keeps` 时，不同候选区间往往存在嵌套或重叠（例如短词嵌套在复合词或数量表达中）。Core 先剔除与 `protectedRanges` 相交的区间并按起点升序、终点降序排列为 $`r_0, \dots, r_{N-1}`$，再按**当前栏宽 `columns`** 检查宽度约束 `fits`（对 `term`/`idiom`/`hyphen` 分别按小写/数字/空格 `0.55 em`、大写 `0.77 em`、汉字 `1.0 em` 估算视觉宽度），最后通过 **$`O(N \log N)`$ 加权区间调度动态规划**求解最优互斥子集：

$$
\text{DP}[i] = \max\Big(\text{DP}[i+1], \quad \mathbf{1}_{\text{fits}(r_i)} \cdot \big[\text{priority}(\text{kind}_i) + \min(6, \text{end}_i - \text{start}_i) + \text{DP}[\text{next}(i)]\big]\Big)
$$

其中 $`\text{next}(i) = \min\{m > i \mid \text{start}_m \ge \text{end}_i\}`$ 通过二分查找获得。当窄栏导致外层大词组无法通过 `fits` 校验时，DP 会自然回退到其内部更小的合法词组，而不会将整个短语直接放弃。

| 分组类型 (`kind`) | 优先级权重 (`priority`) | 栏宽上限 (`columns` 占比) | 典型示例 |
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

### 5. 注意力校准的语义锚点与动态规划选点

Core 0.6.1 沿用并升级了**「候选信息打分 → 拥挤惩罚动态规划 → 主锚点排斥半径分级 → 三级明暗输出」**四阶段节律选点算法（纯表查找、局部规则与动态规划，零网络、零大模型）。

#### ① 视觉坐标建模与候选信息价值打分（`candidates`）
引擎首先为段落内每个词计算近似视觉横坐标 `at`（汉字计 `1.0`、拉丁字母计 `0.54`、词间间隔计 `0.5` 视觉单位），跳过保护区、停用词、数量单位内部、普通单汉字及混排中的短英文缩写（同时完整支持全大写英文正文与标题）后，对每个候选词计算综合信息价值 $`\text{value}_i`$（低于 `0.1` 的候选直接丢弃；第 1–3 档还会进一步过滤 $`\text{value}_i < 0.37`$ 的弱候选）：

$$
\text{value}_i = 1.0 + \text{novelty}_i + \text{lenBonus}_i + \text{semanticBonus}_i - \text{weakPenalty}_i
$$

| 组成项 | 触发条件 | 权重变化 | 设计意图 |
|---|---|---:|---|
| 基础分 | 所有候选词 | `+1.00` | 基准信息权重 |
| 新颖度 `novelty` | 首次出现 / 前文出现过（`prior > 0`） / 近 16 词内复现（`recent`） | `+0.24` / `−0.40` / `−0.85` | 奖励新概念，自动跳过刚读过的重复词 |
| 词长奖励 `lenBonus` | 中文 $`\min(0.65, (n-2)\times 0.24)`$；英文 $`\min(0.64, (n-4)\times 0.12)`$ | `≤ +0.65` / `≤ +0.64` | 优先托举信息密度更高的多字词与长词 |
| 强逻辑极性 `strongLogic` | 否定词（`并非`/`并没有`/`不要`/`cannot`/`without` 等）或决策限定词（`只有`/`除非`/`必须`/`至少`/`unless`/`only` 等），同时标记 `force = true` | **`+2.00`** | 防扫读看反句意（其余一般限定/弱变化词 `+0.26`） |
| 变化方向 / 谓词先验 | 明确变化词（`降低`/`提高`/`改善`/`延迟` 等，排除 `约`/`接近`）**或**命中 UD 语料谓词先验表（非弱词） | `+0.86` / `+0.64` | 把主强调向句子核心动作与依存根词倾斜 |
| 显式术语 / 领域与局部术语 | 调用方 `options.terms` / 内置领域词或 `localTerms` 发现词 | `+0.85` / `+0.55` | 强化专业词汇与本文高频复现主题词 |
| 局部转折焦点 `focus` | 同分句内紧跟转折/因果词（`但`/`然而`/`因此`/`否则`/`however` 等）后的前 4 个非弱词 | `+0.43` | 引导视线落到转折后的核心结论上 |
| 首次亮相高频词 | 全文/当前批频次 `freq > 1` 且当前为首次出现（`prior == 0`） | `+0.25` | 主题词首次登场时建立视觉记忆点 |
| 弱词与引述套语抑制 `weak` | 命中 UD 虚词先验表、转折连接词自身、或「报告/研究/专家 + 显示/表明/指出」引述套语（且非 `strongLogic`/`explicit`） | **`−1.06`** | 压低虚词与套话，把最重一级留给实词 |
| 同前缀局部对比位移 `contrastPairs` | 同分句内相距 ≤ 18 字、由「比/与/和/或/而/及/跟/对照/相较」连接的两个不同四字词且前两字相同 | 锚点后移 2 字且 **`+0.72`** | 焦点移至区分位，如「阅读**理**解比阅读**速**度更重要」 |

#### ② 分句感知的拥挤惩罚动态规划（`leads`）
5 档密度对应目标视觉间距 `gaps = [7.6, 5.2, 3.4, 2.7, 2.12]` 与档位门槛惩罚 `penalty = [0.49, 0.22, 0, -0.04, -0.08]`；窄栏时自动按栏宽放大间距系数 `spacing`（`columns < 22` 取 `1.17`，`< 31` 取 `1.07`，其余 `1.00`），有效目标间距 $`\text{gap} = \text{gaps}[\text{level}] \times \text{spacing}`$。

DP 求解段落内总收益最大的锚点子序列。记 $`\text{sum}[k]`$ 为以候选 $`k`$ 结尾的最优累积得分，$`d_{k,i} = \text{at}_i - \text{at}_k`$ 为两候选的视觉距离：
- **跨分句或远距离转移**（$`\text{clause}_k \ne \text{clause}_i`$ 或 $`d_{k,i} \ge \text{gap}`$）：拥挤惩罚归零，直接承接前缀最优值 $`\text{dp}[\text{far}+1]`$；
- **同分句近距离转移**（$`d_{k,i} < \text{gap}`$）：要求区间不重叠（$`z_k \le a_i`$），且除非至少一方为强逻辑词（`force`），否则硬性禁止 $`d_{k,i} < 1.8`$；合法前驱 $`k \to i`$ 的转移方程为：

$$
\text{score}(k \to i) = \text{sum}[k] - C_{k,i} \cdot \left(1 - \frac{d_{k,i}}{\text{gap}}\right)^{1.4} + \text{value}_i - \text{penalty}_{\text{level}}
$$

其中拥挤代价系数 $`C_{k,i}`$ 针对强逻辑词做了双态区分：

$$
C_{k,i} = \begin{cases}
0.45, & \text{force}_k \land \text{force}_i \text{（相邻否定/条件词互相豁免，防止漏标关键逻辑）} \\
3.3, & \text{其他情况（距离越近，拥挤惩罚按 1.4 次幂陡增）}
\end{cases}
$$

最终取 $`\text{sum}[i] = \max\big(\text{dp}[\text{far}+1] + \text{value}_i - \text{penalty}_{\text{level}}, \max_k \text{score}(k \to i)\big)`$，并在末尾沿 `trace` 回溯出最优锚点序列。由于仅需回看同分句内距离 $`< \text{gap}`$ 的局部窗口，实际复杂度接近线性 $`O(N)`$。

#### ③ 主强调排斥半径与三级强度输出（`main` → `toned` → `runs`）
DP 选出的序列并非全部给予最重强调，而是再通过**主次分级**实现“提密度不压眼”：
1. **主锚点准入**：仅当 $`\text{force}_i \lor (\neg \text{weak}_i \land \text{value}_i \ge 1.1)`$ 时候选可晋升为主锚点（`main = true`），其余保持为次强调（`strength = 0.5`）；
2. **主锚点独立排斥半径（Rival Suppression）**：定义主强调排斥半径 $`R = \max(5.6, 1.12 \times \text{gap})`$。同分句内若两个主锚点间距 $`< R`$（同组对比位移词对豁免），则保留优先级更高者（`force` 优先，同级比 `value`），较弱者降级为次强调（`main = false`）。正因为 $`R`$ 拥有 **`5.6` 的硬下限**，即便从第 3 档调高到第 5 档（`gap` 从 `3.4` 降至 `2.12`），**主强调字符占比仍克制地稳定在 ~10–12%**，提高密度主要补充柔和的次强调（1–5 档主次总覆盖为 **19.80% → 25.21% → 30.43% → 33.88% → 35.48%**）；
3. **三级明暗区间生成（`toned`）**：
   - **主锚点（`main = true`）**：词首 `[a, z)` 赋 `strength = 1`（中文常规 1 字、强逻辑 2–3 字；英文 `clamp(round(0.38n), 1, 4)` 字素，并对 `don't`/`cannot` 等否定缩略专门保护 `n't` 尾缀不跌入弱正文），紧接过渡尾段 `[z, fadeEnd)` 赋 `strength = 0.5`；
   - **次锚点（`main = false`）**：仅词首 `[a, z)` 赋 `strength = 0.5`；
   - **普通正文**：其余未覆盖区间赋 `strength = 0`，共同拼成全覆盖、不重叠的 `runs[]`，供客户端映射为**字重 + 墨色阶梯**（字重模式）或**两档低饱和浅色块**（色块模式）。

---

### 6. 按需分页（Pages）、只读滑动窗口（View）与保护区间

- **按需流式分页（`pages` / `Pages`）**：针对长文档提供增量分页迭代器（默认每批 12 个非空段），延续跨页前文复现记录（超过 8,192 词键后自动淘汰距离超 4,096 词位的旧键），且 `offset` 与 `protectedRanges` 始终对齐完整原文坐标；
- **只读滑动窗口（`doc.view(start, end, options)` / `doc.View(...)`）**：滚动阅读时复用相邻窗口的重叠段落（JS 返回冻结快照，Go 返回只读切片借用），将滑动查询耗时降至亚微秒级；
- **`options.protectedRanges`**：接收原文绝对坐标区间数组（允许交叠与跨段），保护区内跳过强调与 `keeps` 绑定（用于 LaTeX 公式、行内代码、维基引用 `[1][2]`、表格数字等），同时内置保护 URL、邮箱、版本号与代码标识符；
- **`options.terms`**：基于字符 Trie 按原文精确最长匹配，以最高优先级 `1000` 保护专有术语不被断行拆开。

---

### 7. 评测数据与性能表现

以下数据来自 [`core/RESULTS.md`](core/RESULTS.md)（Apple M5 · Node 24.24.0 / ICU 78.3 · Go 1.27.5 · `darwin/arm64` · `CGO_ENABLED=0`；训练仅使用 UD Chinese GSDSimp train）：

#### 词界与多字整词命中（对比旧版基线）

| 评测指标 | 旧版基线 | Core 0.6.1 (Attention) |
|---|---:|---:|
| JS 系统分词 + 校正，简体 500 句词界 F1 | 96.14% | **96.64%** |
| JS 系统分词 + 校正，繁体 1,000 句词界 F1 | 95.32% | **95.62%** |
| Go / JS 无系统分词器（回退模型），简体词界 F1 | 94.04% | **96.06%** |
| Go / JS 无系统分词器（回退模型），繁体词界 F1 | 93.94% | **95.44%** |
| 简体多字整词匹配 | 5,000 / 5,434 | **5,042 / 5,434** |
| 繁体多字整词匹配 | 8,964 / 10,061 | **9,012 / 10,061** |
| 繁体四字及以上整词匹配 | 174 / 357 | **200 / 357** |
| 英语 PUD / EWT 普通词整词匹配 | 17,498 / 17,542 · 19,515 / 19,542 | **同左** |

#### 注意力锚点质量（第 3 档 · 栏宽 38）

| 指标 | 简体变化 | 繁体变化 |
|---|---:|---:|
| 主强调字符占比 | 12.27% → **11.65%** | 13.10% → **12.16%** |
| 主强调误落虚词比例（越低越好） | 5.25% → **3.55%** | 4.54% → **2.60%** |
| 多字依存根词主强调覆盖（越高越好） | 131 → **212 / 353 (60.1%)** | 309 → **418 / 730 (57.3%)** |
| 否定词主强调覆盖（越高越好） | 44 → **48 / 49 (98.0%)** | 116 → **123 / 129 (95.4%)** |

#### 运行性能与资源体积（5 万 UTF-16 字符 / 1,333 段语料）

| 工作量 | 旧版基线 | 本次 | 加速 |
|---|---:|---:|---:|
| JS 全文分析 + 首次完整标注 | 115.96 ms | **65.56 ms** | **1.77×** |
| Go 全文分析 + 首次完整标注 | 102.00 ms | **50.99 ms** | **2.00×** |
| JS 同一文档切换密度 | 1.70 ms | **1.50 ms** | 1.14× |
| JS 全文输入到前 12 段可用（`pages` 热运行） | 103.23 ms | **0.398 ms** | **259×** |
| Go 全文输入到前 12 段可用（`Pages` 热运行） | 75.65 ms | **0.431 ms** | **176×** |
| JS 滚动一段取 12 段（`view` 窗口复用） | 6.09 μs | **0.895 μs** | **6.8×** |
| Go 滚动一段取 12 段（`View` 窗口复用） | 4.21 μs | **0.306 μs** | **13.8×** |

- 体积与内存：`core/engine.js` 约 1.61 MB（gzip 约 868 KB）；Go 全文分析与首次排版单次分配由 **42.28 MB → 30.90 MB**，分配次数由 **75.6 万 → 10.4 万**。

---

### 8. 内核接入示例（JS/TS & Go）

#### JavaScript / TypeScript（[`core/`](core/)）

```js
import Core from './core/index.mjs'

const text = '阅读理解比阅读速度更重要。\nRead the field notes at 08:30 AM.'
// 1. 短文 / 全篇一致模式
const doc = Core.prepare(text, {
  terms: ['field notes'],
  protectedRanges: [] // 可传入公式 / 引用区间 { start, end }
})
const { columns } = Core.layout(618)
const rows = doc.view(0, doc.paragraphCount, { density: 2, columns })

// 2. 长文按需流式分页（每批 12 段）
for (const page of Core.pages(text, { terms: ['field notes'] }, 12)) {
  const chunk = page.view(0, page.paragraphCount, { density: 2, columns })
  console.log(chunk)
}
```

#### Go（[`app/internal/engine/`](app/internal/engine/)）

```go
// 1. 全文分析 + 只读滑动窗口
doc := engine.PrepareWithOptions(text, engine.PrepareOptions{
    Terms:           []string{"field notes"},
    ProtectedRanges: []engine.Interval{{Start: 0, End: 4}},
})
lay := engine.Layout(618, 0, "auto")
rows, _ := doc.View(0, doc.ParagraphCount(), engine.ComposeOptions{
    Rapid: true, Density: 2, Columns: lay.Columns,
})

// 2. 长文按需流式分页（每批 12 段）
for page := range engine.Pages(text, engine.PrepareOptions{}, 12) {
    if win, ok := page.View(0, page.ParagraphCount(), engine.ComposeOptions{
        Rapid: true, Density: 2, Columns: lay.Columns,
    }); ok {
        _ = win
    }
}
```

---

## 二、配套客户端与扩展

基于 Rhythmic Reading Core 0.6.1，本仓库同时提供**纯原生桌面客户端**与 **Chrome 浏览器扩展**，共享统一的极简黑白灰排版美学（纯白 / 暖纸 / 炭黑 / 自动跟随）与双模式阅读体验。

### 桌面端（Windows / macOS / Linux）
- **零 WebView / 零 Electron**：纯 Go（`CGO_ENABLED=0`）+ [MyGo](https://github.com/egoist/mygo) 原生 GPU 渲染，虚拟化长文列表 + 原生高分全局界面缩放（`75%–175%`），跨平台编译单文件即开即用；
- **双强调模式（字重模式 / 色块模式）**：
  - **字重模式（默认）**：5 档密度 + 4 档对比 + 正文/过渡/强调三档字重独立微调；
  - **色块模式**：中文不加粗、不降透明度，在字底铺设低饱和度同色系两档柔和色块（支持墨色 / 雾蓝 / 青灰 / 暖沙 / 烟紫五种低饱和色系）；英文默认保持 Bionic 加粗并自动按中英比例衰减中文色块深度实现混排平衡，亦可在设置中开启「色块模式用于英文」；
- **多格式原生渲染与智能宽表**：支持 Markdown（含 CommonMark 转义与软换行）、原生 LaTeX 块级/内联公式、TXT、Word（`.docx`）、PPTX、CSV/TSV/XLSX 表格、纯文本 PDF 与网页 HTML/URL；表格支持自适应列宽、视口底部固定横向滚动条与「表格 Rhythmic」开关（自动跳过表头/多列首列并保护数字）；
- **Typora 风格大纲与三级精准定位 Lookup 划词弹窗**：悬停浮空预览目录、点击常驻停靠；在任意软件选中文字按全局快捷键（Windows/Linux 默认 `Ctrl+Shift+R`，macOS 默认 `Cmd+Shift+R`）直接覆写原选区呼出轻量速读浮窗，点击框外或 `Esc` 即关；
- **极简零干扰细节**：默认 `Noto Sans` / `Noto Serif` 并支持独立导入本机字体；大屏自动行宽上限 44 字、推荐最大档 48 字并附 20–80 字自由滑块与温和右侧光学对齐；自动隐藏左侧工具胶囊与顶部网址/粘贴栏（零文字位移），网页超链接在系统浏览器新开，百科引用 `[1][2]` 与列表序号自动淡化。

### Chrome 网页直管扩展
- **直接接管网页正文（Manifest V3）**：内置最新 Core 0.6.1 Attention 内核，支持浅色/暗黑网页与 Shadow DOM（如 B 站评论区），跨行内标签统一分词着色，关闭后无损还原原始 DOM；
- **与桌面端功能对齐**：工具栏弹出页支持一键开关当前网页（快捷键 `Alt+Shift+R`）、按域名「记住此网站」、**字重 / 色块双模式**、5 种低饱和色块色系与「色块模式用于英文」、密度/对比/三档线性字重、等线/衬线自定义本机字体、表格 Rhythmic、超链接去色（保留原有下划线状态，不强加下划线）、引用弱化，以及一键 **「在 Rhythmic Reading 中打开」**（经本地回环 `127.0.0.1:47832` 桥接至桌面端）。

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
# 1. 验证 Core 0.6.1 JS 内核（含 600 篇混合文档压力测试）
cd core && node tools/verify.cjs && node tools/stress.cjs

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
  - 中文词界统计权重、语料虚词/谓词先验表与 981 组繁简对齐映射派生自 [UD Chinese GSDSimp](https://github.com/UniversalDependencies/UD_Chinese-GSDSimp) 与 [UD Chinese GSD](https://github.com/UniversalDependencies/UD_Chinese-GSD)，按 [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) 许可分发；
  - 90,178 条中文阅读分组词典子集及 15,970 条双字词频分档派生自 [fxsjy/jieba](https://github.com/fxsjy/jieba)（Copyright (c) 2013 Sun Junyi），按 MIT License 分发。
- 完整版权声明见 [NOTICE.md](NOTICE.md) 与 [`core/NOTICE.md`](core/NOTICE.md)。
