package doc

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LoadFile reads a local file and parses it based on its extension.
func LoadFile(path string) (*Document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取文件: %w", err)
	}
	base := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(base))
	title := strings.TrimSuffix(base, filepath.Ext(base))

	var d *Document
	switch ext {
	case ".md", ".markdown", ".mdx":
		d = ParseMarkdown(DecodeTextBytes(data), "")
		if d.Title == "Markdown 文档" {
			d.Title = title
		}
	case ".docx":
		d, err = ParseDocx(data, title)
	case ".doc":
		return nil, fmt.Errorf("暂不支持旧版二进制 .doc 格式，请先另存为 .docx 或复制到剪贴板后按快捷键阅读")
	case ".pptx":
		d, err = ParsePPTX(data, title)
	case ".ppt":
		return nil, fmt.Errorf("暂不支持旧版二进制 .ppt 格式，请先另存为 .pptx 后再导入阅读")
	case ".csv":
		d, err = ParseCSV(data, title, false)
	case ".tsv":
		d, err = ParseCSV(data, title, true)
	case ".xlsx":
		d, err = ParseXLSX(data, title)
	case ".pdf":
		d, err = ParsePDF(data, title)
	case ".html", ".htm", ".xhtml":
		d = ParseHTML(DecodeTextBytes(data), "")
		if d.Title == "网页文档" {
			d.Title = title
		}
	default:
		text := DecodeTextBytes(data)
		if LooksLikeMarkdown(text) {
			d = ParseMarkdown(text, title)
		} else {
			d = ParsePlainText(text, title)
		}
	}
	if err != nil {
		return nil, err
	}
	d.SourcePath = path
	return d, nil
}

// PasteOptions controls how pasted/captured text is parsed.
type PasteOptions struct {
	Markdown bool // render pasted plain text as Markdown + LaTeX (default true)
}

// LoadPasted parses pasted text, HTML, or fetches an HTTP(S) article URL
// with Markdown rendering enabled by default.
func LoadPasted(input string, htmlFallback string, title string) (*Document, error) {
	return LoadPastedWithOptions(input, htmlFallback, title, PasteOptions{Markdown: true})
}

// LoadPastedWithOptions parses pasted text, HTML, or fetches an HTTP(S) article URL.
func LoadPastedWithOptions(input string, htmlFallback string, title string, opts PasteOptions) (*Document, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" && strings.TrimSpace(htmlFallback) == "" {
		return nil, fmt.Errorf("内容为空")
	}

	// Single-line URL -> fetch webpage and extract main article
	if !strings.ContainsAny(trimmed, "\r\n ") && (strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://")) {
		return FetchURL(trimmed)
	}

	// Prefer rich HTML fragment faithfully (NO Readability pruning so 100% of selection stays intact!)
	if htmlStr := strings.TrimSpace(UnwrapCFHTML(htmlFallback)); htmlStr != "" && hasRichHTMLMarkup(htmlStr) {
		d := ParseHTMLFragment(htmlStr, title)
		if len(d.Blocks) > 0 {
			d.Format = "selection"
			if title == "" && len(d.Headings) == 0 {
				d.Title = ""
			}
			return d, nil
		}
	}

	// Raw HTML pasted directly
	if strings.HasPrefix(strings.ToLower(trimmed), "<!doctype html") || strings.HasPrefix(strings.ToLower(trimmed), "<html") {
		return ParseHTML(trimmed, title), nil
	}

	// Markdown vs Plain Text
	if opts.Markdown {
		d := ParseMarkdown(trimmed, title)
		if title == "" && d.Title == "Markdown 文档" {
			d.Title = ""
		}
		return d, nil
	}
	d := ParsePlainText(trimmed, title)
	if title == "" {
		d.Format = "selection"
		if len(d.Headings) == 0 {
			d.Title = ""
		}
	}
	return d, nil
}

func hasRichHTMLMarkup(h string) bool {
	lower := strings.ToLower(h)
	for _, tag := range []string{
		"<h1", "<h2", "<h3", "<table", "<ul", "<ol", "<blockquote", "<pre", "<strong", "<b", "<a ",
		"<math", "mwe-math", "katex", "mjx-container", "data-latex", "data-tex", "data-math", "ztext-math", "math/tex",
	} {
		if strings.Contains(lower, tag) {
			return true
		}
	}
	return false
}

func fallbackSelectionTitle(d *Document, preferred string) string {
	if preferred != "" {
		return preferred
	}
	for _, b := range d.Blocks {
		if b.Text != "" {
			rs := []rune(b.Text)
			if len(rs) > 24 {
				return string(rs[:24]) + "…"
			}
			return string(rs)
		}
	}
	return "选文阅读"
}

// FetchURL downloads a web page and extracts its main readable article.
func FetchURL(rawURL string) (*Document, error) {
	client := &http.Client{Timeout: 12 * time.Second}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain;q=0.9,*/*;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法获取网页: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("网页返回状态码 %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	d := ParseHTML(DecodeTextBytes(body), "")
	d.SourcePath = rawURL
	return d, nil
}

// DemoDocument returns the built-in showcase article based on Jian 0.6.1 plus rich formatting examples.
func DemoDocument() *Document {
	return ParseMarkdown(demoMarkdown, "少等了四分钟，为什么还是赶不上车？")
}

const demoMarkdown = `# 少等了四分钟，为什么还是赶不上车？

## 一、平均数背后的盲区

一座城市的三条公交线路都换上了新时刻表。试运行一个月后，平均候车时间从 12 分钟降至 8 分钟。乘客却没有觉得等车更轻松。

问题出在统计方式上。过去，工作人员只记录每辆车到站的时间，默认乘客均匀抵达车站。但在早高峰，大多数乘客会在同一班地铁到站后涌向站台。

> 如果公交车比地铁早走两分钟，整批乘客就要多等一班车。即使一天的发车总数没有变化，换乘体验也可能完全不同。

## 二、一次三分钟的调度实验

于是，调度员选了一条线路做实验。他们没有增加车辆，只把早高峰的发车时间推迟了 3 分钟。两周后，错过换乘的乘客比例从 27% 降至 9%。

### 2.1 工作日与周末的差异

这项调整只在工作日早晨有效。到了周末，地铁到站时间更分散，照搬同一张时刻表反而延长了部分乘客的等待时间。

最后，公交公司保留了两套时刻表。站牌上也增加了一个数字，告诉人们下一班车预计何时抵达。

| 方案阶段 | 早高峰发车偏移 | 平均候车时间 | 错过换乘比例 |
| :--- | :--- | :--- | :--- |
| 旧时刻表 | 基准时刻 | 12 分钟 | 27% |
| 提速初版 | 提前 2 分钟 | 8 分钟 | 31% |
| 节律对齐版 | 推迟 3 分钟 | 8.5 分钟 | 9% |

### 2.2 双语混排与英文节律

A shorter average wait can hide a missed connection. For passengers arriving by train, a shift of just three minutes made a real difference — especially during peak hours when **check-in** and transfer queues peak.

## 三、Rhythmic Reading 快捷操作

- **导入文档**：按 ` + "`Ctrl+O`" + ` 或直接将 Markdown、TXT、Word（docx）、CSV/Excel、PDF、HTML 文件拖入窗口。
- **全局划词速读**：在任意软件中选中文字，按 ` + "`Ctrl+Shift+R`" + ` 即可唤起本窗口直接阅读。
- **左侧悬浮控制条**：快速调节字号（A+ / A-）、提示密度（5 档）、明暗对比（4 档）与更多设置（=）。
`
