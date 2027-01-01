// Package engine implements Rhythmic Reading Core 0.6.1 in pure Go.
//
// Based on Rhythmic Reading Core 0.6.1:
//   - Lexicon-aware sparse logistic Chinese word-boundary classifier trained on
//     UD Chinese GSDSimp (Peng Qi, Koichi Yasuoka & UD contributors, CC BY-SA 4.0)
//   - 981-pair Traditional-to-Simplified alignment table from UD Chinese GSD (CC BY-SA 4.0)
//   - 90,178-entry filtered Jieba compound reading-group lexicon (Copyright (c) 2013 Sun Junyi, MIT)
//   - Weighted interval scheduling for non-breaking reading groups (keeps)
//   - Dynamic-programming visual rhythm anchor selection (leads & toned runs)
package engine

import (
	"iter"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Interval is a half-open UTF-8 byte range [Start, End) in a paragraph or document.
type Interval struct {
	Start int
	End   int
}

// Run represents a styled text slice within a paragraph.
// Strength is 0 (plain body), 0.5 (minor/transition), or 1.0 (main lead/anchor).
type Run struct {
	Start    int     // UTF-8 byte offset (inclusive)
	End      int     // UTF-8 byte offset (exclusive)
	Strength float64 // 0, 0.5, or 1.0
}

// Keep is a non-breaking reading group hint for line-wrapping.
type Keep struct {
	Start int // UTF-8 byte offset (inclusive)
	End   int // UTF-8 byte offset (exclusive)
	Kind  string
}

// ComposedParagraph is the render-ready output for a single non-empty paragraph.
type ComposedParagraph struct {
	Text   string
	Offset int // UTF-8 byte offset in original document text
	Runs   []Run
	Keeps  []Keep
}

// PrepareOptions customizes Core 0.6.1 analysis.
type PrepareOptions struct {
	Model           *bool      // defaults to true
	Terms           []string   // caller-supplied exact terms (case-sensitive, single line, <=128 chars)
	ProtectedRanges []Interval // absolute UTF-8 byte intervals skipped for emphasis and keeps
}

// ComposeOptions controls dynamic visual rhythm composition.
type ComposeOptions struct {
	Rapid   bool
	Density int // 0..4 (default 2)
	Columns int // approximate full-width characters per line (default 32)
}

// LayoutSpec mirrors Rhythmic Reading Core 0.6.1 layout().
type LayoutSpec struct {
	Size      float64
	Column    float64
	Columns   int
	Padding   float64
	Tracking  float64
	Leading   float64
	Paragraph float64
	LatinCh   float64
}

// Layout computes responsive reading geometry for a given viewport width in DIPs.
func Layout(width float64, zoom float64, measure string) LayoutSpec {
	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		width = 320
	}
	w := math.Max(1, width)
	padding := math.Min(32, w*0.048)
	baseSize := 20.0
	if w < 480 {
		baseSize = 18
	} else if w < 720 {
		baseSize = 19
	}
	size := math.Max(16, math.Min(34, baseSize+zoom))
	capacity := (w - 2*padding) / size

	var target float64
	switch {
	case measure == "short":
		target = 24
	case measure == "compact" || measure == "28":
		target = 28
	case measure == "standard" || measure == "32":
		target = 32
	case measure == "wide" || measure == "38":
		target = 38
	case measure == "xl" || measure == "48":
		target = 48
	case measure == "full":
		target = math.Max(20, capacity)
	case strings.HasPrefix(measure, "custom:"):
		if v, err := strconv.Atoi(strings.TrimPrefix(measure, "custom:")); err == nil && v >= 16 {
			target = float64(v)
		} else {
			target = 44
		}
	default:
		// Responsive auto mode: large screens cap comfortably at 44 full-width chars.
		switch {
		case capacity < 25:
			target = 22
		case capacity < 32:
			target = 28
		case capacity < 38:
			target = 32
		case capacity < 44:
			target = 38
		default:
			target = 44
		}
	}

	cols := math.Min(capacity, target)
	tracking := 0.015
	if cols < 22 {
		tracking = 0
	} else if cols < 30 {
		tracking = 0.01
	}
	column := math.Min(w-2*padding, math.Ceil(target*(1+tracking)*size))
	columns := int(math.Floor(column/(size*(1+tracking)) + 0.001))
	if columns < 8 {
		columns = 8
	}

	leading := 1.84
	switch {
	case columns < 22:
		leading = 1.68
	case columns < 30:
		leading = 1.74
	case columns < 35:
		leading = 1.8
	}
	paraGap := 1.0
	if columns < 22 {
		paraGap = 0.88
	}
	return LayoutSpec{
		Size:      size,
		Column:    column,
		Columns:   columns,
		Padding:   padding,
		Tracking:  tracking,
		Leading:   leading,
		Paragraph: paraGap,
		LatinCh:   math.Min(65, target*1.86),
	}
}

// --- Static wordlists & regexes matching Rhythmic Reading Core 0.6.1 ---

func makeWordSet(s string) map[string]bool {
	m := make(map[string]bool)
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	skipSet = makeWordSet("上了 到了 中的 一天 但在 这项 一起 其中 同一 目前 大多 部分 完全 就是 一些 一旦 何时 的话 这些 那些 这次 这样 这种 一个 一个个 一种 一些 这些 这个 那个 他们 它们 我们 你们 大家 自己 可以 可能 需要 已经 以及 还有 其中 而且 因为 所以 关于 通过 在于 时候 进行 由于 基本 对于 就是 可能 只是 并且 然后 之后 之前 最后 于是 目前 这里 过去 这样 觉得 许多 每个 超过 那么 还是 如何 什么 里面 一般 了的 是在 就要 the and for are then you they their our its his her she this that these those from have will was were than can with would should could there also very into had been more some much through where which when what")

	negateSet = makeWordSet("不要 并非 并没有 并未 并不 不得 不准 未必 并未能 绝非 切勿 未曾 不曾 不能 不等于 请勿 无法 未经 未获 不予 不许 不得不 不应该 不可能 不能不 不 没 未 无 非 并未 并不 没有 不会 不可 不必 不再 不应 不能 不得 未能 未必 无法 无须 无需 不一定 不等于 不代表 不意味着 并不意味着 并不会 并不是 并不能 不能够 不是 不超过 不低于 不少于 不高于 不足 尚未 未经 严禁 禁止 无权 绝不 不宜 未发现 not never cannot no without can't won't don't doesn't didn't isn't aren't shouldn't mustn't couldn't wouldn't hasn't haven't hadn't wasn't weren't needn't")

	limitSet = makeWordSet("仅 仅在 只在 只有 仅当 除非 仅限 至少 至多 如果 只要 前提是 即使 但 然而 但是 反而 却 取决于 因此 意味着 导致 关键在于 必须 才能 only unless except however although despite must but instead")

	changeSet = makeWordSet("提高 增加 下降 上升 减少 降低 延长 缩短 提前 推迟 改善 延误 降至 升至 增至 降到 减至 提高到 增加到 减少到 变为 延迟 降为 约 超过 低于 达到 接近 提升 减半 翻倍 增长")

	knownSet = makeWordSet("中文 英文 汉语 工作效率 人工标注 标注 训练成本 数据标注 阅读速度 统计方法 注意缺陷 语言学 心理学家 决策树 高铁站 交通工具 工作时间 工作记忆 阅读障碍 流畅度 理解力 可读性 词边界 认知科学 统计学 志愿者 公交车 公交线路 公交 候车时间 早高峰 晚高峰 工作日 工作人员 发车时间 发车 到站 换乘 等车 车站 时刻表 统计方式 人工智能 自然语言处理 大语言模型 机器学习 深度学习 自监督学习 神经网络 语言模型 注意力 记忆力 认知负荷 阅读理解 眼动追踪 信息量 心理学 计算机 互联网 数据库 电子书 高速公路 研究人员 科学家 普通话 分词算法 源代码 应用程序 浏览器 研究生 长江大桥 风险管理 生产力 可持续发展")

	everydaySet = makeWordSet("收银台 保温杯 笔记本 眼镜盒 运动鞋 身份证明 电风扇 洗发水 洗面奶 录音笔 电脑包 耳机盒 收件人 申请人 联系人 办公楼 邮政编码 短信验证码 快递包裹 图书馆 美术馆 博物馆 科技馆 体育馆 展览馆 纪念馆 圖書館 博物館 體育館 银行卡 身份证 身份證 社保卡 信用卡 公交卡 门禁卡 护照号 驾驶证 学生证 通行证 银行账单 快递柜 储物柜 洗衣机 充电宝 打印机 复印机 咖啡机 饮水机 洗碗机 空调机 吹风机 计算器 路由器 充电器 地铁站 汽车站 火车站 加油站 公交站 地鐵站 停车场 机场线 电影院 办公室 教学楼 候车室 便利店 包裹柜 数字化 日程表 电子邮件 电子邮箱 订阅号 手机号 二维码 验证码 用户名 下载量 服务器 客户端 操作系统 个人信息 生产线 出租车 救护车 自行车 电动车 公交车 安全带 运动场 洗手间 红绿灯 高速路")

	functionPrior = makeWordSet("一直 不会 不可 不能 不过 专门 为了 之下 之前 之外 也是 二十 于是 互相 亦是 什么 仍然 从此 他们 以上 以下 以及 以外 以来 任何 但是 依然 借由 先后 全部 关于 其他 其它 其实 再度 再次 几乎 分别 十一 十八 十分 即使 原来 另外 可以 可是 可能 各种 因为 因而 大大 大约 她们 如果 它们 完全 容易 对于 尤其 尽管 左右 已经 常常 并且 彼此 往往 很多 必须 我们 或是 或者 所以 所有 整个 无论 时常 更加 曾经 有时 未能 某些 根据 每个 每年 然后 然而 甚至 由于 的话 直到 直至 立刻 第一 第七 第三 第二 第五 第四 终于 经常 而且 能够 自己 虽然 许多 越来越 较为 还是 这些 这样 这里 透过 逐渐 通常 那么 那里 重新 随即 随后 非常 首先 首次 本次 主要 相关 具体 方面 情况 一般 其实 尽管 只是 但是 可能 did does would also very really though 应该 需要 主要 本身 因此 可见")
	pivots        = makeWordSet("但 而 却 然而 可是 不过 反而 因此 所以 结果 关键 关键在于 但是 才能 instead however but therefore 而是 否则 反之")
	decision      = makeWordSet("只在 仅在 仅 只有 仅当 除非 必须 仅限 至少 至多 unless only must")
	weakIntro     = makeWordSet("报告 调查 数据 研究 研究人员 专家 结果 实验")
	introVerb     = makeWordSet("显示 表明 指出 发现 认为 证明 说明")
	softChange    = makeWordSet("约 接近")
	capsProseStop = makeWordSet("the of and to in is or for as be by at on with not no but any all from that this these those are was were have has had will shall may can do does did if it an its our your their his her we you they into out up over under upon such each more most must only than then when where which while who whom")
	predicates    = makeWordSet("一样 上升 上市 上映 上演 上阵 下令 下降 不及 不好 不等 不足 中止 丰富 主张 主持 主演 举办 举行 乘搭 了解 交给 产生 享受 享年 介入 介绍 从事 任命 企图 优异 体现 余下 作出 使得 使用 例如 依法 促进 保持 保留 信奉 修建 做出 停止 停留 允许 入侵 入选 公开 关心 兴奋 兴建 具有 决定 减少 出任 出发 出售 出土 出战 出版 出现 出生 出租 出身 击败 分布 分成 分配 划分 列入 创办 创建 创立 创造 利用 到达 制成 前往 办理 加上 加入 加强 加热 加盟 包含 包括 升任 协助 占地 占据 占领 历任 去世 参与 参加 反对 反映 发出 发动 发现 发生 发行 发表 发起 发送 发酵 取代 取得 取消 受伤 受到 变成 叫做 召开 合并 同意 否认 含有 启用 吸引 吸收 呈现 命名 喜欢 回到 回国 回来 在此 坚持 培养 增加 声称 复杂 失去 失败 夺得 如下 如同 如此 始建 存在 安排 安装 完成 定居 实施 实现 实行 宣布 宣称 容纳 察觉 对应 对抗 寻找 导致 尝试 就读 居住 展出 展开 展示 希望 带来 带走 带领 帮助 干燥 并非 幽默 庆祝 庞大 废除 度过 延伸 延长 建成 建立 建造 开始 开展 开放 开设 开辟 引发 引起 强调 当选 录制 形容 形成 得到 得名 得知 怀孕 恢复 感到 成熟 成立 战死 战败 打击 打算 执行 扩展 扩张 扮演 批准 找到 承担 承认 投入 抵达 担任 担心 拍摄 拒绝 招募 拥有 持有 持续 指出 授予 掌握 排列 排行 接受 接收 接替 接管 接触 接近 推出 推动 提供 提出 提到 提升 提高 撤销 播出 播放 支援 收到 收录 收集 改制 改名 改编 攻克 攻入 攻占 放弃 效力 教导 新鲜 无关 无意 无法 明确 显示 更名 更换 最多 有些 有权 杀害 杀死 来到 来往 构成 栖息 欢迎 正确 死亡 死后 比如 毕业 没有 注入 派遣 涉及 深入 游行 潮湿 灭亡 灭绝 爆发 爆炸 狩猎 理解 生下 生存 生长 用作 申请 留下 病逝 登记 相似 相信 相比 相近 看到 着重 知道 研发 确定 确认 禁止 离开 称作 移动 移居 突破 符合 签订 简称 管辖 组成 终止 经营 结婚 结束 给予 继任 继承 继续 维持 缺乏 罕见 考察 考虑 聚集 自称 艰难 获得 落后 落成 行走 表明 表示 表达 覆盖 觉得 解决 解散 认为 讨论 讲述 设有 设立 设置 访问 证明 试图 诞生 说服 调整 象征 负责 购买 赢得 超过 身亡 躲避 转投 转换 轰炸 较多 较小 较少 辞去 辞职 达到 达成 返回 进入 进军 进行 连任 连接 退出 退役 适合 逃往 选出 选择 通往 通车 逝世 造成 遭到 遭遇 避免 采取 采用 针对 镇压 长大 长达 阻止 降低 陷入 隶属 集中 雕刻 靠近 面对 食用 驻守 高达")
	stopMeasureRe = regexp.MustCompile(`^[这那每一二三四五六七八九十两几][次位辆年座篇条套家项本张个名只台种行份场段章部]$`)
	singleStopZh  = makeWordSet("一 二 三 四 五 六 七 八 九 十 的 了 也 不 在 于 和 是 或 与 及 对 有 要 让 给 到 由 用 都 被 把 很 从 但 就 还 才 将 向 为 可 只 来 会 能 上 下 中 时 后 前 每 这 那 而 地 得 之")

	technicalRe   = regexp.MustCompile(`(?:\b[A-Z]{2,}[a-z]*[-_][a-zA-Z0-9]+(?:[.-][a-zA-Z0-9]+)*\b|\b[A-Za-z]+\d+[A-Za-z0-9]*\b|\b(?:[a-z]+[A-Z]\w*|[A-Z][a-z]+[A-Z]\w*)\b|\b(?:[A-Za-z]\.){2,}|\bv?\d+(?:\.\d+){2,}\b)`)
	protectedRe   = regexp.MustCompile(`(?i)(?:https?://|www\.)[^\s\x{3000}-\x{9fff}]+|[\w.+-]{1,64}@[\w.-]{1,253}\.[a-z]{2,63}|` + "`" + `[^` + "`" + `\n]+` + "`" + `|\b[A-Za-z0-9]+(?:(?:\.|_+)[A-Za-z0-9]+)+\b`)
	versionNum    = regexp.MustCompile(`^\d+(?:\.\d+)+$`)
	numberRe      = regexp.MustCompile(`(?i)[+−-]?\d[\d,]*(?:\.\d+)?(?:[ \t]?(?:个百分点|千米|公里|分钟|小时|万元|美元|毫秒|个月|万亿|亿|万|元|秒|倍|天|周|年|人|次|[%％℃]|ms\b|kg\b|km\b|days?\b|hours?\b|minutes?\b|seconds?\b))?`)
	hyphenRe      = regexp.MustCompile(`\p{Latin}[\p{Latin}\p{M}]{0,30}(?:[-‐‑]\p{Latin}[\p{Latin}\p{M}]{0,30}){1,6}`)
	phrasesRe     = regexp.MustCompile(`(?:[零〇一二三四五六七八九十两半几数]{1,3}(?:个?月|分钟|小时|天|周|年|秒|公里|米)(?:之?[前后内]|以来)?|(?:同一|[上下]一|这[一]?|每一|那一|第[一二三四五六七八九十]{1,2})(?:班车?|次|个|项|步|段|条|组|套|页|章|种|张|件|轮|位|批|家))`)
	quantityRe    = regexp.MustCompile(`(?i)(?:\d{4}[ \x{00a0}]?年[ \x{00a0}]?\d{1,2}[ \x{00a0}]?月(?:[ \x{00a0}]?\d{1,2}[ \x{00a0}]?日)?|\d{1,2}:\d{2}(?::\d{2})?(?:[ \x{00a0}]?[ap]m\b)?|\d{4}[-/]\d{1,2}[-/]\d{1,2}|[+−-]?\d{1,9}(?:,\d{3}){0,5}(?:\.\d+)?[ \x{00a0}\x{202f}]?(?:万亿元|亿美元|万元人民币|个工作日|个百分点|摄氏度|华氏度|平方公里|平方千米|平方米|立方米|千瓦时|千瓦|米每秒|千米|公里|厘米|毫米|公斤|千克|毫克|毫升|分鐘|分钟|小时|萬元|万元|美元|毫秒|个月|万亿|亿|万|元|秒|倍|天|周|年|月|人|次|页|岁|个|只|项|组|字|件|张|升|克|米|度|°[CF]|[%％℃°]|(?:[kmgt]i?b|[kmg]?hz|[mk]?g|km/h|m/s|km|ms|cm|mm|px|[kmg]bps|[kmg]b/s|kcal|nm|μm|μg|m|ml|kwh|kw|mph|lbs?|oz|ft|dpi|am|pm|days?|weeks?|months?|years?|mins?|minutes?|hours?|hrs?|seconds?|secs?|miles?|lit(?:er|re)s?|meters?)\b))`)
	expressRe     = regexp.MustCompile(`(?i)(?:从某种意义上说|在这种情况下|例如说|归根结底|也就是|尽管如此|与此同时|除此以外|从这个角度|相比之下|除此之外|换句话说|总的来说|一方面|另一方面|说实话|无论如何|事实上|一般来说|也就是说|举例来说|简而言之|相对而言|总而言之|在此之前|由此可见|不仅如此|无论怎样|\b(?:as a result|in addition to|according to|as far as|more or less|in particular|in general|as soon as|in fact|at least|because of|in order to|by the way|as well as|even though|for example|such as|instead of|rather than|in case|at most|as long as|in spite of|due to|more than|less than|so that|of course|in other words|on the other hand)\b)`)
	tailRe        = regexp.MustCompile(`(?:\p{Han}{2,3}|[a-zA-Z]{1,6} [a-zA-Z]{1,9})[。！？….!?」』】”’）)"]*[ \t]*$`)
	negEndingRe   = regexp.MustCompile(`(?i)n['’]t$`)
	exceptionTrie *trieNode
)

func init() {
	seen := make(map[string]bool)
	var specials []string
	for _, set := range []map[string]bool{everydaySet, knownSet, negateSet, limitSet, changeSet} {
		for k := range set {
			if seen[k] {
				continue
			}
			seen[k] = true
			if isAllHan(k) && utf8.RuneCountInString(k) >= 2 {
				specials = append(specials, k)
			}
		}
	}
	exceptionTrie = makeGlossary(specials)
}

func isHanRune(r rune) bool {
	return unicode.Is(unicode.Han, r)
}

func isCJKModelRune(r rune) bool {
	return r >= 0x3400 && r <= 0x9FFF
}

func isAllHan(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !isHanRune(r) {
			return false
		}
	}
	return true
}

func isLatinWord(s string) bool {
	if s == "" {
		return false
	}
	first := true
	for _, r := range s {
		if first {
			first = false
			if !unicode.Is(unicode.Latin, r) {
				return false
			}
			continue
		}
		if !unicode.Is(unicode.Latin, r) && !unicode.Is(unicode.Mn, r) && r != '\'' && r != '’' {
			return false
		}
	}
	return true
}

func isLatinOrNumOrMark(r rune) bool {
	return unicode.Is(unicode.Latin, r) || unicode.IsNumber(r) || r == '_' || unicode.Is(unicode.Mn, r)
}

func isWordOrHyphenASCII(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '‐' || r == '‑'
}

func isJoinedNegPrefix(r rune) bool {
	switch r {
	case '却', '也', '都', '还', '并', '就', '又', '更', '而', '但':
		return true
	}
	return false
}

func hasHanPair(rs []rune) bool {
	for i := 1; i < len(rs); i++ {
		if isCJKModelRune(rs[i-1]) && isCJKModelRune(rs[i]) {
			return true
		}
	}
	return false
}

// --- Fallback boundary classifier (Rhythmic Reading Core 0.6.1, 49,999 weights) ---

type runeSpan struct {
	a, z int // rune indices [a, z)
}

func basicSegment(rs []rune) ([]runeSpan, []bool) {
	n := len(rs)
	cuts := make([]bool, n+1)
	cuts[0] = true
	cuts[n] = true
	base := make([]runeSpan, 0, n)

	for i := 0; i < n; {
		cuts[i] = true
		r := rs[i]
		if isHanRune(r) {
			base = append(base, runeSpan{i, i + 1})
			i++
			continue
		}
		if unicode.Is(unicode.Latin, r) || unicode.Is(unicode.Mn, r) {
			start := i
			i++
			for i < n {
				c := rs[i]
				if unicode.Is(unicode.Latin, c) || unicode.Is(unicode.Mn, c) {
					i++
					continue
				}
				if (c == '\'' || c == '’') && i+1 < n && (unicode.Is(unicode.Latin, rs[i+1]) || unicode.Is(unicode.Mn, rs[i+1])) {
					i += 2
					continue
				}
				break
			}
			base = append(base, runeSpan{start, i})
			continue
		}
		if unicode.IsNumber(r) {
			start := i
			i++
			for i < n && unicode.IsNumber(rs[i]) {
				i++
			}
			base = append(base, runeSpan{start, i})
			continue
		}
		if unicode.IsLetter(r) {
			base = append(base, runeSpan{i, i + 1})
		}
		i++
	}
	return base, cuts
}

func boundaries(rs []rune, model bool) ([]runeSpan, []bool) {
	base, cuts := basicSegment(rs)
	if !model || !hasHanPair(rs) {
		return base, cuts
	}
	wmap := getCoreWeights()
	n := len(rs)
	h := lexHints(rs)

	for i := 1; i < n; i++ {
		left, right := rs[i-1], rs[i]
		if !isCJKModelRune(left) || !isCJKModelRune(right) {
			continue
		}
		cuts[i] = scoreBoundary(wmap, rs, i, h[i]) > 6
	}
	nextBase := make([]runeSpan, 0, len(base))
	for _, sp := range base {
		start := sp.a
		if !cuts[sp.a] && len(nextBase) > 0 && nextBase[len(nextBase)-1].z == sp.a {
			start = nextBase[len(nextBase)-1].a
			nextBase = nextBase[:len(nextBase)-1]
		}
		for i := sp.a + 1; i < sp.z; i++ {
			if cuts[i] {
				nextBase = append(nextBase, runeSpan{start, i})
				start = i
			}
		}
		nextBase = append(nextBase, runeSpan{start, sp.z})
	}
	return nextBase, cuts
}

// Boundaries returns word boundaries [start, end) as UTF-8 byte offsets for s.
func Boundaries(s string, model bool) [][2]int {
	rs := []rune(s)
	b2r := runeByteOffsets(s, len(rs))
	canon := foldRunes(rs)
	spans, _ := boundaries(canon, model)
	out := make([][2]int, len(spans))
	for i, sp := range spans {
		out[i] = [2]int{b2r[sp.a], b2r[sp.z]}
	}
	return out
}

// --- Internal structures ---

type token struct {
	a, z   int // rune offsets
	w      string
	key    string
	zh     bool
	en     bool
	kind   string // "word", "block", "number", "term", "local"
	op     string // "", "neg", "limit", "change"
	known  bool
	stop   bool
	prior  int
	recent bool
	freq   int
}

type groupSpan struct {
	start, end int // rune offsets
	kind       string
}

type candidate struct {
	a, z        int // rune offsets
	fadeEnd     int // rune offset
	at          float64
	value       float64
	force, weak bool
	clause      int
	topic       string
	shifted     bool
	sum         float64
	from        int
	main        bool
}

type paraState struct {
	text           string
	offset         int // UTF-8 byte offset in document
	runes          []rune
	canon          []rune
	canonStr       string
	canonBytes     []int
	runeBytes      []int // len(runes)+1 mapping rune index -> UTF-8 byte offset in text
	protectedSpans []runeSpan
	terms          []groupSpan
	tokens         []token
	groups         []groupSpan
	groupsReady    bool
	candidates     []candidate
	candsReady     bool
	cacheKey       int
	cacheCues      []candidate
	wrapCols       int
	wrapKeeps      []groupSpan
}

// Document holds a prepared multi-paragraph document ready for fast re-composition.
type Document struct {
	paras       []*paraState
	viewStart   int
	viewOptions ComposeOptions
	view        []ComposedParagraph
}

// ParagraphCount returns the number of non-empty paragraphs in the prepared document.
func (d *Document) ParagraphCount() int {
	if d == nil {
		return 0
	}
	return len(d.paras)
}

// --- Glossary trie for caller terms ---

type trieNode struct {
	children map[rune]*trieNode
	terminal bool
}

func makeGlossary(terms []string) *trieNode {
	if len(terms) == 0 {
		return nil
	}
	root := &trieNode{}
	for _, raw := range terms {
		t := strings.TrimSpace(raw)
		if t == "" || strings.ContainsAny(t, "\n\r") || utf8.RuneCountInString(t) > 128 {
			continue
		}
		cur := root
		for _, r := range t {
			if cur.children == nil {
				cur.children = make(map[rune]*trieNode)
			}
			nxt := cur.children[r]
			if nxt == nil {
				nxt = &trieNode{}
				cur.children[r] = nxt
			}
			cur = nxt
		}
		cur.terminal = true
	}
	if len(root.children) == 0 {
		return nil
	}
	return root
}

func lookupGlossary(rs []rune, root *trieNode) []groupSpan {
	if root == nil {
		return nil
	}
	var results []groupSpan
	n := len(rs)
	for start := 0; start < n; start++ {
		node := root.children[rs[start]]
		if node == nil {
			continue
		}
		if start > 0 && isLatinOrNumOrMark(rs[start]) && isLatinOrNumOrMark(rs[start-1]) {
			continue
		}
		best := start
		for i := start; node != nil && i < n; i++ {
			if node.terminal {
				if !(i+1 < n && isLatinOrNumOrMark(rs[i]) && isLatinOrNumOrMark(rs[i+1])) {
					best = i + 1
				}
			}
			if i+1 < n {
				node = node.children[rs[i+1]]
			} else {
				node = nil
			}
		}
		if best > start {
			results = append(results, groupSpan{start: start, end: best, kind: "term"})
			start = best - 1
		}
	}
	return results
}

func mergeRuneSpans(spans []runeSpan, maxLen int) []runeSpan {
	if len(spans) == 0 {
		return nil
	}
	clean := make([]runeSpan, 0, len(spans))
	for _, sp := range spans {
		a := sp.a
		z := sp.z
		if a < 0 {
			a = 0
		}
		if z > maxLen {
			z = maxLen
		}
		if a < z {
			clean = append(clean, runeSpan{a, z})
		}
	}
	if len(clean) == 0 {
		return nil
	}
	sort.Slice(clean, func(i, j int) bool {
		if clean[i].a != clean[j].a {
			return clean[i].a < clean[j].a
		}
		return clean[i].z < clean[j].z
	})
	out := []runeSpan{clean[0]}
	for _, sp := range clean[1:] {
		last := &out[len(out)-1]
		if sp.a <= last.z {
			if sp.z > last.z {
				last.z = sp.z
			}
		} else {
			out = append(out, sp)
		}
	}
	return out
}

func runeByteOffsets(s string, runeCount int) []int {
	off := make([]int, runeCount+1)
	ri := 0
	for bi := range s {
		off[ri] = bi
		ri++
	}
	off[runeCount] = len(s)
	return off
}

func byteToRuneIndex(runeBytes []int, byteIdx int) int {
	return sort.Search(len(runeBytes), func(i int) bool {
		return runeBytes[i] >= byteIdx
	})
}

func regexRuneMatches(re *regexp.Regexp, s string, runeBytes []int) []runeSpan {
	switch re {
	case protectedRe:
		if !strings.ContainsAny(s, "@.:_`") {
			return nil
		}
	case technicalRe:
		if !strings.ContainsAny(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.") {
			return nil
		}
	case hyphenRe:
		if !strings.ContainsAny(s, "-‐‑") {
			return nil
		}
	case numberRe, quantityRe:
		if !strings.ContainsAny(s, "0123456789") {
			return nil
		}
	}
	locs := re.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return nil
	}
	out := make([]runeSpan, 0, len(locs))
	for _, loc := range locs {
		a := byteToRuneIndex(runeBytes, loc[0])
		z := byteToRuneIndex(runeBytes, loc[1])
		if z > a {
			out = append(out, runeSpan{a, z})
		}
	}
	return out
}

// --- Core preparation ---

// Prepare analyzes a newline-delimited document using Rhythmic Reading Core 0.6.1.
func Prepare(text string) *Document {
	return PrepareWithOptions(text, PrepareOptions{})
}

// PrepareWithOptions analyzes text with optional model toggle, custom terms, and protectedRanges.
func PrepareWithOptions(text string, opts PrepareOptions) *Document {
	var result *Document
	prepareChunks(text, opts, 0, func(d *Document) bool { result = d; return false })
	return result
}

// Pages lazily groups non-empty paragraphs without splitting long paragraphs.
// Absolute offsets are preserved. Future context and automatic local terms are page-local.
// A non-positive size selects the default of twelve paragraphs.
func Pages(text string, opts PrepareOptions, size int) iter.Seq[*Document] {
	if size <= 0 {
		size = 12
	}
	return func(yield func(*Document) bool) { prepareChunks(text, opts, size, yield) }
}
func prepareChunks(text string, opts PrepareOptions, size int, yield func(*Document) bool) {
	history := newHistory()
	model := true
	if opts.Model != nil {
		model = *opts.Model
	}
	glossary := makeGlossary(opts.Terms)

	// Merge and sort absolute byte protectedRanges
	var blocked []Interval
	if len(opts.ProtectedRanges) > 0 {
		tmp := make([]Interval, 0, len(opts.ProtectedRanges))
		for _, iv := range opts.ProtectedRanges {
			a, z := iv.Start, iv.End
			if a < 0 {
				a = 0
			}
			if z > len(text) {
				z = len(text)
			}
			if a < z {
				tmp = append(tmp, Interval{a, z})
			}
		}
		sort.Slice(tmp, func(i, j int) bool { return tmp[i].Start < tmp[j].Start })
		for _, iv := range tmp {
			if len(blocked) > 0 && iv.Start <= blocked[len(blocked)-1].End {
				if iv.End > blocked[len(blocked)-1].End {
					blocked[len(blocked)-1].End = iv.End
				}
			} else {
				blocked = append(blocked, iv)
			}
		}
	}

	var paras []*paraState
	cursor := 0
	for i := 0; i < len(text); {
		j := i
		for j < len(text) && text[j] != '\r' && text[j] != '\n' {
			j++
		}
		seg := text[i:j]
		if strings.TrimSpace(seg) != "" {
			rs := []rune(seg)
			rb := runeByteOffsets(seg, len(rs))
			for cursor < len(blocked) && blocked[cursor].End <= i {
				cursor++
			}
			var pSpans []runeSpan
			for k := cursor; k < len(blocked) && blocked[k].Start < j; k++ {
				bs := blocked[k].Start - i
				if bs < 0 {
					bs = 0
				}
				be := blocked[k].End - i
				if be > len(seg) {
					be = len(seg)
				}
				ra := byteToRuneIndex(rb, bs)
				rz := byteToRuneIndex(rb, be)
				if rz > ra {
					pSpans = append(pSpans, runeSpan{ra, rz})
				}
			}
			canon := foldRunes(rs)
			paras = append(paras, &paraState{
				text:           seg,
				offset:         i,
				runes:          rs,
				canon:          canon,
				canonStr:       string(canon),
				runeBytes:      rb,
				protectedSpans: mergeRuneSpans(pSpans, len(rs)),
				terms:          lookupGlossary(rs, glossary),
			})
			if size > 0 && len(paras) == size {
				analyze(paras, model, history)
				if !yield(&Document{paras: paras}) {
					return
				}
				paras = nil
			}
		}
		if j < len(text) && text[j] == '\r' && j+1 < len(text) && text[j+1] == '\n' {
			i = j + 2
		} else {
			i = j + 1
		}
	}
	if size == 0 || len(paras) > 0 {
		analyze(paras, model, history)
		yield(&Document{paras: paras})
	}
}

// PrepareParagraphs prepares an explicit slice of paragraphs (e.g., extracted from Markdown/DOCX/PDF).
func PrepareParagraphs(texts []string) *Document {
	return PrepareParagraphsWithProtected(texts, nil)
}

// PrepareParagraphsWithProtected prepares an explicit slice of paragraphs along with
// optional per-paragraph UTF-8 byte intervals (e.g., inline math, code, citations) that
// Rhythmic Reading Core 0.6.1 excludes from emphasis and non-breaking keeps.
func PrepareParagraphsWithProtected(texts []string, protected [][]Interval) *Document {
	var paras []*paraState
	offset := 0
	for idx, s := range texts {
		if strings.TrimSpace(s) != "" {
			rs := []rune(s)
			rb := runeByteOffsets(s, len(rs))
			canon := foldRunes(rs)
			var pSpans []runeSpan
			if idx < len(protected) {
				for _, iv := range protected[idx] {
					if iv.Start < 0 || iv.End > len(s) || iv.Start >= iv.End {
						continue
					}
					ra := byteToRuneIndex(rb, iv.Start)
					rz := byteToRuneIndex(rb, iv.End)
					if rz > ra {
						pSpans = append(pSpans, runeSpan{ra, rz})
					}
				}
			}
			paras = append(paras, &paraState{
				text:           s,
				offset:         offset,
				runes:          rs,
				canon:          canon,
				canonStr:       string(canon),
				runeBytes:      rb,
				protectedSpans: mergeRuneSpans(pSpans, len(rs)),
			})
		}
		offset += len(s) + 1
	}
	analyze(paras, true, newHistory())
	return &Document{paras: paras}
}

// --- Tokenization & document-level analysis ---

type fixedEvent struct {
	a, z int
	kind string
}

func tokenizePara(p *paraState, model bool) []token {
	rs := p.runes
	canon := p.canon
	s := p.text
	base, breaks := boundaries(canon, model)

	var fixed []fixedEvent
	for _, sp := range p.protectedSpans {
		fixed = append(fixed, fixedEvent{sp.a, sp.z, "block"})
	}
	for _, sp := range regexRuneMatches(protectedRe, s, p.runeBytes) {
		seg := string(rs[sp.a:sp.z])
		if versionNum.MatchString(seg) {
			continue
		}
		// Match JS (?![%％]) negative lookahead on dotted identifiers
		if sp.z < len(rs) && (rs[sp.z] == '%' || rs[sp.z] == '％') {
			continue
		}
		fixed = append(fixed, fixedEvent{sp.a, sp.z, "block"})
	}
	for _, sp := range regexRuneMatches(numberRe, s, p.runeBytes) {
		end := sp.z
		for end > sp.a && rs[end-1] == ',' {
			end--
		}
		if end > sp.a {
			fixed = append(fixed, fixedEvent{sp.a, end, "number"})
		}
	}
	// Run exceptions on canonical (T->S folded) string
	for _, g := range lookupGlossary(canon, exceptionTrie) {
		sp := runeSpan{g.start, g.end}
		m := p.canonStr[p.canonBytes[sp.a]:p.canonBytes[sp.z]]
		leftOK := breaks[sp.a] || (sp.a > 0 && isJoinedNegPrefix(rs[sp.a-1]))
		rightOK := breaks[sp.z]
		notAgent := !((knownSet[m] || everydaySet[m]) && sp.z < len(canon) && canon[sp.z] == '者')
		if leftOK && rightOK && notAgent {
			fixed = append(fixed, fixedEvent{sp.a, sp.z, "term"})
		}
	}

	sort.Slice(fixed, func(i, j int) bool {
		if fixed[i].a != fixed[j].a {
			return fixed[i].a < fixed[j].a
		}
		return fixed[i].z > fixed[j].z
	})
	events := make([]fixedEvent, 0, len(fixed))
	endCursor := 0
	pCur := 0
	for _, ev := range fixed {
		if ev.a < endCursor {
			continue
		}
		for pCur < len(p.protectedSpans) && p.protectedSpans[pCur].z <= ev.a {
			pCur++
		}
		if ev.kind != "block" && pCur < len(p.protectedSpans) && p.protectedSpans[pCur].a < ev.z {
			continue
		}
		endCursor = ev.z
		events = append(events, ev)
	}

	result := make([]token, 0, len(base))
	emit := func(a, z int, kind string) {
		if z <= a {
			return
		}
		w := p.text[p.runeBytes[a]:p.runeBytes[z]]
		key := strings.ReplaceAll(strings.ToLower(p.canonStr[p.canonBytes[a]:p.canonBytes[z]]), "’", "'")
		zh := isAllHan(w)
		en := isLatinWord(w)
		op := ""
		if kind != "block" {
			if negateSet[key] {
				op = "neg"
			} else if limitSet[key] {
				op = "limit"
			} else if changeSet[key] {
				op = "change"
			}
		}
		stop := op == "" && (skipSet[key] || stopMeasureRe.MatchString(key))
		result = append(result, token{
			a:     a,
			z:     z,
			w:     w,
			key:   key,
			zh:    zh,
			en:    en,
			kind:  kind,
			op:    op,
			known: knownSet[key],
			stop:  stop,
		})
	}

	j, last := 0, 0
	for _, sp := range base {
		start := sp.a
		if last > start {
			start = last
		}
		for j < len(events) && events[j].a < sp.z {
			ev := events[j]
			j++
			if ev.a > start {
				emit(start, ev.a, "word")
			}
			emit(ev.a, ev.z, ev.kind)
			start = ev.z
			last = ev.z
		}
		if start < sp.z {
			emit(start, sp.z, "word")
		}
	}
	for j < len(events) {
		ev := events[j]
		j++
		emit(ev.a, ev.z, ev.kind)
	}
	return result
}

func localTerms(paras []*paraState) {
	type phraseRow struct {
		left, right rune
		lvar, rvar  bool
		n           int
	}
	phrases := make(map[string]*phraseRow)
	freq := make(map[string]int)

	eligible := func(t token) bool {
		if t.kind == "block" || !t.zh || t.stop || t.op != "" {
			return false
		}
		rc := utf8.RuneCountInString(t.w)
		if rc > 5 {
			return false
		}
		if rc == 1 && singleStopZh[t.w] {
			return false
		}
		return true
	}

	for _, p := range paras {
		ts := p.tokens
		for i := 0; i < len(ts); i++ {
			a := ts[i]
			if !eligible(a) {
				continue
			}
			freq[a.w]++
			for j := i + 1; j < len(ts) && j <= i+3; j++ {
				b := ts[j]
				if b.a != ts[j-1].z || !eligible(b) || b.z-a.a > 7 {
					break
				}
				key := string(p.runes[a.a:b.z])
				var l, r rune
				if a.a > 0 {
					l = p.runes[a.a-1]
				}
				if b.z < len(p.runes) {
					r = p.runes[b.z]
				}
				row := phrases[key]
				if row != nil {
					row.n++
					if row.left != l {
						row.lvar = true
					}
					if row.right != r {
						row.rvar = true
					}
				} else {
					phrases[key] = &phraseRow{left: l, right: r, n: 1}
				}
			}
		}
	}

	for _, p := range paras {
		ts := p.tokens
		out := make([]token, 0, len(ts))
		for i := 0; i < len(ts); i++ {
			a := ts[i]
			best := i
			if eligible(a) {
				for j := i + 1; j < len(ts) && j <= i+3; j++ {
					b := ts[j]
					if b.a != ts[j-1].z || !eligible(b) || b.z-a.a > 7 {
						break
					}
					key := string(p.runes[a.a:b.z])
					row := phrases[key]
					denom := freq[a.w]
					if freq[b.w] > denom {
						denom = freq[b.w]
					}
					if row != nil && row.n >= 3 && row.lvar && row.rvar && denom > 0 && float64(row.n)/float64(denom) >= 0.65 {
						best = j
					}
				}
			}
			if best > i {
				z := ts[best].z
				w := string(p.runes[a.a:z])
				merged := a
				merged.w = w
				merged.key = w
				merged.z = z
				merged.known = true
				merged.kind = "local"
				out = append(out, merged)
				i = best
			} else {
				out = append(out, a)
			}
		}
		p.tokens = out
	}
}

type wordHistory struct {
	freq, recent map[string]int
	pos          int
}

func newHistory() *wordHistory {
	return &wordHistory{freq: make(map[string]int), recent: make(map[string]int)}
}
func analyze(paras []*paraState, model bool, h *wordHistory) {
	for _, p := range paras {
		p.canonBytes = p.runeBytes
		if len(p.canonStr) != len(p.text) {
			p.canonBytes = runeByteOffsets(p.canonStr, len(p.canon))
		}
		p.tokens = tokenizePara(p, model)
		mask := append([]runeSpan(nil), p.protectedSpans...)
		for _, t := range p.tokens {
			if t.kind == "block" {
				mask = append(mask, runeSpan{t.a, t.z})
			}
		}
		for _, sp := range regexRuneMatches(technicalRe, p.text, p.runeBytes) {
			mask = append(mask, sp)
		}
		// Also handle C++ / C# pattern (RE2 has no negative lookahead)
		for i := 0; i < len(p.runes); i++ {
			if !unicode.Is(unicode.Latin, p.runes[i]) {
				continue
			}
			if i > 0 && isLatinOrNumOrMark(p.runes[i-1]) {
				continue
			}
			j := i + 1
			for j < len(p.runes) && (unicode.Is(unicode.Latin, p.runes[j]) || unicode.IsDigit(p.runes[j])) {
				j++
			}
			if j+1 < len(p.runes) && p.runes[j] == '+' && p.runes[j+1] == '+' {
				if j+2 == len(p.runes) || !isLatinOrNumOrMark(p.runes[j+2]) {
					mask = append(mask, runeSpan{i, j + 2})
					i = j + 1
				}
			} else if j < len(p.runes) && p.runes[j] == '#' {
				if j+1 == len(p.runes) || !isLatinOrNumOrMark(p.runes[j+1]) {
					mask = append(mask, runeSpan{i, j + 1})
					i = j
				}
			}
		}
		if len(mask) > 0 {
			p.protectedSpans = mergeRuneSpans(mask, len(p.runes))
		}
	}
	localTerms(paras)

	freq, recent, pos := h.freq, h.recent, h.pos
	for _, p := range paras {
		for i := range p.tokens {
			t := &p.tokens[i]
			n := freq[t.key]
			t.prior = n
			if lastPos, ok := recent[t.key]; ok && pos-lastPos < 16 {
				t.recent = true
			}
			freq[t.key] = n + 1
			recent[t.key] = pos
			pos++
		}
	}
	for _, p := range paras {
		for i := range p.tokens {
			p.tokens[i].freq = freq[p.tokens[i].key]
		}
	}
	h.pos = pos
	if len(freq) > 8192 {
		for k, at := range recent {
			if pos-at > 4096 {
				delete(freq, k)
				delete(recent, k)
			}
		}
	}
}

// --- Reading groups & weighted interval scheduling (keeps) ---

func hasCompound(words map[string]struct{}, s string) bool { _, ok := words[s]; return ok }
func compoundGroups(ts []token, canon []rune, list *[]groupSpan) {
	if !hasHanPair(canon) {
		return
	}
	words := getCoreLexicon()
	for i := 0; i < len(ts); i++ {
		a := ts[i]
		if !a.zh || a.op != "" || a.kind == "block" {
			continue
		}
		for j := i + 1; j < len(ts) && j <= i+5; j++ {
			b := ts[j]
			if b.a != ts[j-1].z || !b.zh || b.op != "" || b.kind == "block" || b.z-a.a > 6 {
				break
			}
			if b.z-a.a >= 3 {
				if w := string(canon[a.a:b.z]); everydaySet[w] || hasCompound(words, w) {
					if b.z >= len(canon) || canon[b.z] != '者' {
						*list = append(*list, groupSpan{start: a.a, end: b.z, kind: "compound"})
					}
				}
			}
		}
	}
}

func getGroups(p *paraState) []groupSpan {
	if p.groupsReady {
		return p.groups
	}
	rs := p.runes
	canon := p.canon
	canonBytes := p.canonBytes // folded Han characters keep their UTF-8 length
	var list []groupSpan

	list = append(list, p.terms...)
	compoundGroups(p.tokens, canon, &list)

	for _, sp := range regexRuneMatches(quantityRe, p.canonStr, canonBytes) {
		if sp.a > 0 && rs[sp.a-1] >= '0' && rs[sp.a-1] <= '9' && rs[sp.a] >= '0' && rs[sp.a] <= '9' {
			continue
		}
		list = append(list, groupSpan{start: sp.a, end: sp.z, kind: "unit"})
	}
	for _, sp := range regexRuneMatches(expressRe, p.canonStr, canonBytes) {
		list = append(list, groupSpan{start: sp.a, end: sp.z, kind: "idiom"})
	}
	for _, sp := range regexRuneMatches(hyphenRe, p.text, p.runeBytes) {
		leftBad := sp.a > 0 && isWordOrHyphenASCII(rs[sp.a-1])
		rightBad := sp.z < len(rs) && isWordOrHyphenASCII(rs[sp.z])
		if !leftBad && !rightBad {
			list = append(list, groupSpan{start: sp.a, end: sp.z, kind: "hyphen"})
		}
	}
	for _, sp := range regexRuneMatches(phrasesRe, p.canonStr, canonBytes) {
		list = append(list, groupSpan{start: sp.a, end: sp.z, kind: "phrase"})
	}
	for _, t := range p.tokens {
		if t.zh {
			wl := t.z - t.a
			if wl >= 2 && wl <= 6 {
				kind := "word"
				if everydaySet[t.key] {
					kind = "compound"
				}
				list = append(list, groupSpan{start: t.a, end: t.z, kind: kind})
			}
		}
	}
	// Avoid leaving a single opening character of a new sentence at the right edge.
	for i := 0; i < len(p.tokens)-1; i++ {
		t, u := p.tokens[i], p.tokens[i+1]
		if !t.zh || t.z-t.a != 1 || !u.zh || t.z != u.a || u.z-u.a > 3 {
			continue
		}
		if t.a > 0 {
			switch rs[t.a-1] {
			case '。', '！', '？', '；':
				list = append(list, groupSpan{start: t.a, end: u.z, kind: "opening"})
			}
		}
	}
	if loc := tailRe.FindStringIndex(p.text); loc != nil {
		start := byteToRuneIndex(p.runeBytes, loc[0])
		isASCII := start < len(rs) && ((rs[start] >= 'a' && rs[start] <= 'z') || (rs[start] >= 'A' && rs[start] <= 'Z'))
		prevWord := start > 0 && (isLatinOrNumOrMark(rs[start-1]) || rs[start-1] == '\'' || rs[start-1] == '’' || rs[start-1] == '-' || rs[start-1] == '‐' || rs[start-1] == '‑')
		if !isASCII || !prevWord {
			for _, g := range list {
				if g.kind != "unit" && g.kind != "hyphen" && g.kind != "idiom" && g.kind != "term" && g.start < start && g.end > start {
					start = g.start
				}
			}
			trimEnd := len(rs)
			for trimEnd > start && (rs[trimEnd-1] == ' ' || rs[trimEnd-1] == '\t') {
				trimEnd--
			}
			if trimEnd > start {
				list = append(list, groupSpan{start: start, end: trimEnd, kind: "tail"})
			}
		}
	}

	sort.Slice(list, func(i, j int) bool {
		if list[i].start != list[j].start {
			return list[i].start < list[j].start
		}
		return list[i].end > list[j].end
	})

	// Exclude any group intersecting protectedSpans
	blocks := p.protectedSpans
	bi := 0
	filtered := make([]groupSpan, 0, len(list))
	for _, r := range list {
		for bi < len(blocks) && blocks[bi].z <= r.start {
			bi++
		}
		if bi == len(blocks) || r.end <= blocks[bi].a {
			filtered = append(filtered, r)
		}
	}
	p.groups = filtered
	p.groupsReady = true
	return filtered
}

var keepPriority = map[string]float64{
	"term":     1000,
	"unit":     150,
	"tail":     76,
	"hyphen":   65,
	"idiom":    64,
	"compound": 34,
	"phrase":   30,
	"opening":  15,
	"word":     5,
}

func fitsColumn(rs []rune, r groupSpan, columns float64) bool {
	length := float64(r.end - r.start)
	switch r.kind {
	case "unit":
		return length <= columns*0.82
	case "tail":
		return length <= columns*0.54
	case "term", "idiom", "hyphen":
		em := 0.0
		for _, ch := range rs[r.start:r.end] {
			switch {
			case (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == ' ' || ch == '\'' || ch == '’' || ch == '-':
				em += 0.55
			case ch >= 'A' && ch <= 'Z':
				em += 0.77
			default:
				em += 1.0
			}
		}
		lim := 0.46
		if r.kind == "term" {
			lim = 0.68
		} else if r.kind == "hyphen" {
			lim = 0.56
		}
		return em <= columns*lim
	case "phrase", "compound":
		return length <= columns*0.34
	default:
		return length <= columns*0.26
	}
}

func computeKeeps(p *paraState, columns int) []groupSpan {
	if p.wrapCols == columns && p.wrapKeeps != nil {
		return p.wrapKeeps
	}
	items := getGroups(p)
	count := len(items)
	if count == 0 {
		p.wrapCols = columns
		p.wrapKeeps = []groupSpan{}
		return p.wrapKeeps
	}
	colsF := float64(columns)
	rewards := make([]float64, count+1)
	nextIdx := make([]int, count) // 0 means skipped; >0 means jump target (1-based or sentinel count+1)

	for i := count - 1; i >= 0; i-- {
		r := items[i]
		rewards[i] = rewards[i+1]
		if !fitsColumn(p.runes, r, colsF) {
			continue
		}
		lo, hi := i+1, count
		for lo < hi {
			mid := (lo + hi) >> 1
			if items[mid].start < r.end {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		spanBonus := float64(r.end - r.start)
		if spanBonus > 6 {
			spanBonus = 6
		}
		score := keepPriority[r.kind] + spanBonus + rewards[lo]
		if score > rewards[i] {
			nextIdx[i] = lo + 1 // +1 so 0 means "not picked"
			rewards[i] = score
		}
	}

	var value []groupSpan
	for i := 0; i < count; {
		if nextIdx[i] == 0 {
			i++
			continue
		}
		value = append(value, items[i])
		i = nextIdx[i] - 1
	}
	p.wrapCols = columns
	p.wrapKeeps = value
	return value
}

// --- Rhythm anchor candidates & DP selection (leads & toned) ---

func splitGraphemes(w string) []string {
	rs := []rune(w)
	var out []string
	for i := 0; i < len(rs); {
		j := i + 1
		for j < len(rs) && unicode.Is(unicode.Mn, rs[j]) {
			j++
		}
		out = append(out, string(rs[i:j]))
		i = j
	}
	return out
}

func hasLatinVowelRune(s string) bool {
	for _, r := range s {
		switch r {
		case 'A', 'E', 'I', 'O', 'U', 'Y', 'a', 'e', 'i', 'o', 'u', 'y':
			return true
		}
	}
	return false
}

// markAllCapsProse distinguishes ALL-CAPS English prose/headings (e.g. MIT license, TERMS OF SERVICE)
// from short technical acronyms (e.g. HTTP, JSON, NASA, API) inside mixed-case or CJK text.
func markAllCapsProse(tokens []token) []bool {
	n := len(tokens)
	flags := make([]bool, n)
	enCount := 0
	hasLowerEn := false
	hasZh := false
	for i := 0; i < n; i++ {
		t := tokens[i]
		if t.zh {
			hasZh = true
		}
		if t.en {
			enCount++
			if t.w != strings.ToUpper(t.w) {
				hasLowerEn = true
			}
		}
	}
	isAllCaps := func(t token) bool {
		return t.en && t.kind != "block" && t.w == strings.ToUpper(t.w) && t.w != strings.ToLower(t.w)
	}
	for i := 0; i < n; {
		if !isAllCaps(tokens[i]) {
			i++
			continue
		}
		var idxs []int
		hasStop := false
		hasLongVowel := false
		vowelWords4 := 0
		for i < n {
			t := tokens[i]
			if isAllCaps(t) {
				idxs = append(idxs, i)
				if capsProseStop[t.key] {
					hasStop = true
				}
				rc := utf8.RuneCountInString(t.w)
				if rc >= 5 && hasLatinVowelRune(t.w) {
					hasLongVowel = true
				}
				if rc >= 4 && hasLatinVowelRune(t.w) {
					vowelWords4++
				}
				i++
			} else if t.kind == "number" {
				i++
			} else {
				break
			}
		}
		runLen := len(idxs)
		isProse := (runLen >= 3 && (hasStop || hasLongVowel)) ||
			(runLen == 2 && ((!hasLowerEn && (hasLongVowel || hasStop)) || (hasLongVowel && vowelWords4 == 2))) ||
			(runLen == 1 && !hasLowerEn && !hasZh && enCount == 1 && utf8.RuneCountInString(tokens[idxs[0]].w) >= 6 && hasLatinVowelRune(tokens[idxs[0]].w))
		if isProse {
			for _, k := range idxs {
				flags[k] = true
			}
		}
	}
	return flags
}

func getCandidates(p *paraState) []candidate {
	if p.candsReady {
		return p.candidates
	}
	capsProse := markAllCapsProse(p.tokens)
	allGroups := getGroups(p)
	guards := make([]groupSpan, 0, len(allGroups))
	for _, g := range allGroups {
		if g.kind == "unit" || g.kind == "hyphen" || g.kind == "compound" || g.kind == "term" {
			guards = append(guards, g)
		}
	}

	var choices []candidate
	block := 0
	x := 0.0
	prev := 0
	j := 0

	clause, focus := 0, 0
	for ti, t := range p.tokens {
		a, z, w := t.a, t.z, t.w
		if strings.ContainsAny(p.text[p.runeBytes[prev]:p.runeBytes[a]], "。，,！？；;!?：:.") {
			clause++
			focus = 0
		}
		pivot := pivots[t.key]
		bonus := focus > 0 && !pivot
		if pivot {
			focus = 4
		} else if focus > 0 {
			focus--
		}
		zh, en, op := t.zh, t.en, t.op
		x += float64(a-prev) * 0.5
		prev = z
		at := x
		wLen := z - a
		if zh {
			x += float64(wLen)
		} else {
			x += float64(wLen) * 0.54
		}

		for block < len(p.protectedSpans) && p.protectedSpans[block].z <= a {
			block++
		}
		if block < len(p.protectedSpans) && p.protectedSpans[block].a < z {
			continue
		}
		for j < len(guards) && guards[j].end <= a {
			j++
		}
		if j < len(guards) && guards[j].start <= a && (guards[j].kind == "unit" || (guards[j].start < a && op != "neg")) {
			continue
		}
		if t.kind == "block" || t.kind == "number" || (!zh && !en) || wLen > 50 {
			continue
		}

		compound := zh && j < len(guards) && guards[j].start == a && guards[j].kind == "compound"
		if compound {
			z = guards[j].end
			w = string(p.runes[a:z])
			wLen = z - a
		} else if t.stop {
			continue
		}

		strongLogic := op == "neg" || decision[t.key]
		explicit := j < len(guards) && guards[j].kind == "term" && guards[j].start == a
		direction := op == "change" && !softChange[t.key]
		framing := (weakIntro[t.key] && ti+1 < len(p.tokens) && introVerb[p.tokens[ti+1].key]) || (introVerb[t.key] && ti > 0 && weakIntro[p.tokens[ti-1].key])
		weak := !strongLogic && !explicit && (framing || pivot || functionPrior[t.key])
		if zh && wLen < 2 && !strongLogic {
			continue
		}
		allCaps := en && w == strings.ToUpper(w) && w != strings.ToLower(w)
		if en && ((wLen < 3 && !strongLogic) || (!strongLogic && allCaps && !capsProse[ti])) {
			continue
		}

		var gs []string
		n := wLen
		if !zh {
			gs = splitGraphemes(w)
			n = len(gs)
		}
		if n < 2 && !strongLogic {
			continue
		}

		var prefix int
		if zh {
			if strongLogic && n >= 2 {
				prefix = 2
				if op == "neg" && n == 3 {
					prefix = 3
				}
			} else {
				prefix = 1
			}
		} else {
			prefix = int(math.Round(float64(n) * 0.38))
			if prefix < 1 {
				prefix = 1
			}
			if prefix > 4 {
				prefix = 4
			}
		}
		if prefix > n {
			prefix = n
		}

		var headRunes int
		if zh {
			headRunes = prefix
		} else if strongLogic && en && n <= 3 {
			headRunes = wLen
		} else {
			prefStr := strings.Join(gs[:prefix], "")
			if idx := strings.IndexAny(prefStr, "'’"); idx >= 0 {
				prefStr = prefStr[:idx]
			}
			headRunes = utf8.RuneCountInString(prefStr)
		}

		novelty := 0.24
		if t.recent {
			novelty = -0.85
		} else if t.prior > 0 {
			novelty = -0.4
		}
		lenBonus := 0.0
		if zh {
			lenBonus = math.Min(0.65, float64(n-2)*0.24)
		} else {
			lenBonus = math.Min(0.64, float64(n-4)*0.12)
		}
		val := 1.0 + novelty + lenBonus
		if t.known {
			val += 0.55
		}
		if strongLogic {
			val += 2
		} else if op != "" {
			val += 0.26
		}
		if t.freq > 1 && t.prior == 0 {
			val += 0.25
		}
		if explicit {
			val += 0.85
		}
		if bonus && !weak {
			val += 0.43
		}
		if direction {
			val += 0.86
		} else if predicates[t.key] && !weak {
			val += 0.64
		}
		if weak {
			val -= 1.06
		}
		if val < 0.1 {
			continue
		}

		contraction := -1
		for ri, ch := range []rune(w) {
			if ch == '\'' || ch == '’' {
				contraction = ri
				break
			}
		}
		var stepEnd int
		if zh {
			stepEnd = min(n-1, prefix+1)
		} else {
			stepEnd = min(n-1, max(prefix+1, int(math.Round(float64(n)*0.67))))
		}
		var fadeEnd int
		if zh && n == 2 && prefix == 1 {
			fadeEnd = z
		} else if zh && stepEnd > prefix {
			fadeEnd = a + stepEnd
		} else if stepEnd > prefix {
			fadeEnd = a + utf8.RuneCountInString(strings.Join(gs[:stepEnd], ""))
		} else {
			fadeEnd = a + headRunes
		}

		negativeEnding := op == "neg" && negEndingRe.MatchString(w)
		headEnd := headRunes
		if negativeEnding {
			headEnd = max(1, wLen-3)
		}
		middleEnd := fadeEnd
		if negativeEnding {
			middleEnd = z
		} else if contraction > 0 {
			if a+contraction < middleEnd {
				middleEnd = a + contraction
			}
		}
		if headEnd > 0 {
			topic := ""
			if zh && n == 4 && len(w) == 12 && op == "" && !weak && !explicit {
				topic = w
			}
			choices = append(choices, candidate{topic: topic, weak: weak, clause: clause,
				a:       a,
				z:       a + headEnd,
				fadeEnd: middleEnd,
				at:      at,
				value:   val,
				force:   strongLogic,
			})
		}
	}
	// Shift the lead to the distinguishing suffix in a local comparison.
	var last *candidate
	for i := range choices {
		c := &choices[i]
		if c.topic == "" {
			continue
		}
		if last != nil && c.clause == last.clause && c.a-last.a <= 18 && c.a >= last.a+4 && last.topic[:6] == c.topic[:6] && last.topic != c.topic {
			sep := p.text[p.runeBytes[last.a+4]:p.runeBytes[c.a]]
			if strings.ContainsAny(sep, "比与和或而及跟") || strings.Contains(sep, "对照") || strings.Contains(sep, "相较") {
				for _, v := range []*candidate{last, c} {
					if !v.shifted {
						v.a += 2
						v.z += 2
						v.at += 2
						v.fadeEnd = v.z + 1
						v.value += 0.72
						v.shifted = true
					}
				}
			}
		}
		last = c
	}
	p.candidates = choices
	p.candsReady = true
	return choices
}

var (
	densityGaps    = [5]float64{7.6, 5.2, 3.4, 2.7, 2.12}
	densityPenalty = [5]float64{0.49, 0.22, 0, -0.04, -0.08}
)

func computeLeads(p *paraState, level int, spacing float64) []candidate {
	if level < 0 {
		level = 0
	} else if level > 4 {
		level = 4
	}
	key := level*1000 + int(spacing*100+0.5)
	if p.cacheKey == key {
		return p.cacheCues
	}
	gap := densityGaps[level] * spacing
	all := getCandidates(p)
	var choices []candidate
	if level <= 2 {
		for _, c := range all {
			if c.value >= 0.37 {
				choices = append(choices, c)
			}
		}
	} else {
		choices = append(choices, all...)
	}

	if len(choices) == 0 {
		p.cacheKey = key
		p.cacheCues = nil
		return nil
	}

	dp := make([]float64, len(choices)+1)
	trace := make([]int, len(choices))
	pen := densityPenalty[level]
	far := -1

	for i := range choices {
		c := &choices[i]
		for far+1 < i && (c.clause != choices[far+1].clause || c.at-choices[far+1].at >= gap) {
			far++
		}
		best := dp[far+1]
		from := far
		for k := i - 1; k > far; k-- {
			dist := c.at - choices[k].at
			if choices[k].z > c.a || (dist < 1.8 && !c.force && !choices[k].force) {
				continue
			}
			cost := 3.3
			if c.force && choices[k].force {
				cost = 0.45
			}
			score := choices[k].sum - cost*math.Pow(1-dist/gap, 1.4)
			if score > best {
				best = score
				from = k
			}
		}
		c.sum = best + c.value - pen
		c.from = from
		if from == far {
			if far >= 0 {
				c.from = trace[far]
			} else {
				c.from = -1
			}
		}
		if c.sum > dp[i] {
			dp[i+1] = c.sum
			trace[i] = i
		} else {
			dp[i+1] = dp[i]
			if i > 0 {
				trace[i] = trace[i-1]
			} else {
				trace[i] = -1
			}
		}
	}

	var out []candidate
	for idx := trace[len(trace)-1]; idx >= 0; idx = choices[idx].from {
		out = append(out, choices[idx])
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}

	var last *candidate
	radius := math.Max(5.6, gap*1.12)
	for i := range out {
		c := &out[i]
		c.main = c.force || (!c.weak && c.value >= 1.1)
		if !c.main {
			continue
		}
		if last != nil && c.clause == last.clause && c.at-last.at < radius && !(last.shifted && c.shifted) {
			if !c.force && (last.force || last.value >= c.value) {
				c.main = false
				continue
			}
			if !last.force {
				last.main = false
			}
		}
		last = c
	}

	p.cacheKey = key
	p.cacheCues = out
	return out
}

func composeOne(p *paraState, opts ComposeOptions) ComposedParagraph {
	density := opts.Density
	if density < 0 {
		density = 0
	} else if density > 4 {
		density = 4
	}
	cols := opts.Columns
	if cols <= 0 {
		cols = 32
	}
	spacing := 1.0
	if cols < 22 {
		spacing = 1.17
	} else if cols < 31 {
		spacing = 1.07
	}

	rb := p.runeBytes
	n := len(p.runes)
	var runs []Run
	cursor := 0
	if opts.Rapid {
		cues := computeLeads(p, density, spacing)
		runs = make([]Run, 0, len(cues)*3+1)
		for _, r := range cues {
			if r.a > cursor {
				runs = append(runs, Run{Start: rb[cursor], End: rb[r.a], Strength: 0})
			}
			strength := 0.5
			if r.main {
				strength = 1
			}
			runs = append(runs, Run{rb[r.a], rb[r.z], strength})
			cursor = r.z
			if r.main && r.fadeEnd > r.z {
				runs = append(runs, Run{rb[r.z], rb[r.fadeEnd], 0.5})
				cursor = r.fadeEnd
			}
		}
	}
	if cursor < n {
		runs = append(runs, Run{Start: rb[cursor], End: rb[n], Strength: 0})
	}

	rawKeeps := computeKeeps(p, cols)
	keeps := make([]Keep, len(rawKeeps))
	for i, k := range rawKeeps {
		keeps[i] = Keep{Start: rb[k.start], End: rb[k.end], Kind: k.kind}
	}
	return ComposedParagraph{
		Text:   p.text,
		Offset: p.offset,
		Runs:   runs,
		Keeps:  keeps,
	}
}

// Compose generates styled runs and non-breaking keeps for every non-empty paragraph.
func (d *Document) Compose(opts ComposeOptions) []ComposedParagraph {
	if d == nil {
		return nil
	}
	out := make([]ComposedParagraph, len(d.paras))
	for i, p := range d.paras {
		out[i] = composeOne(p, opts)
	}
	return out
}

// ComposeParagraph generates styled runs and keeps for a single 0-indexed paragraph.
func (d *Document) ComposeParagraph(index int, opts ComposeOptions) (ComposedParagraph, bool) {
	if d == nil || index < 0 || index >= len(d.paras) {
		return ComposedParagraph{}, false
	}
	return composeOne(d.paras[index], opts), true
}

// View returns a borrowed read-only window [start,end). Treat the slice and
// its nested slices as immutable. Use Compose for owned, editable output.
// The document retains one window and reuses overlapping paragraphs on scroll.
// Like Compose this requires callers to serialize access to a Document.
func (d *Document) View(start, end int, opts ComposeOptions) ([]ComposedParagraph, bool) {
	if d == nil || start < 0 || end < start || end > len(d.paras) {
		return nil, false
	}
	same := d.view != nil && d.viewOptions == opts
	if same && start == d.viewStart && end-start == len(d.view) {
		return d.view, true
	}
	out := make([]ComposedParagraph, end-start)
	for i := range out {
		j := start + i - d.viewStart
		if same && j >= 0 && j < len(d.view) {
			out[i] = d.view[j]
		} else {
			out[i] = composeOne(d.paras[start+i], opts)
		}
	}
	d.viewStart = start
	d.viewOptions = opts
	d.view = out
	return out, true
}
