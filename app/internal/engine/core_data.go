package engine

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strconv"
	"strings"
	"sync"
)

// Core metadata matching Rhythmic Reading Core 0.6.1.
const (
	CoreName    = "Rhythmic Reading Core"
	CoreVersion = "0.6.1"
)

//go:embed core_weights.gz
var coreWeightsGZ []byte

//go:embed core_lexicon.gz
var coreLexiconGZ []byte

//go:embed core_tsmap.txt
var coreTSPairs string

const longCharsStr = "越卡梅隆维纳丹帕森阿尔茨默平米奥利弗里马赫卢普布赖德耳曼苏千氯亚斯西班牙索颌郎伯兹贝格兰特顿伦俄罗莫俱尼拉蒂葛丝威百万姆坦克柯巴塔蒙伊吾哈萨乌吉辛恩哥莉迪芬托瓦芝桑雷堡洛霍乔爱夫塞鲁匈皮尺凯佐诺艾莱扎旁什韦逊奇辐鳍喀菲墨林匹拜拿埃佩麦涅乃罕荷宾勒朗彭娜丽莎犬斐杉矶纽瑟酸甘慕玛詹龙齐穆叙戴耶劳仑歇孟摩谢坡夕努雅戈翼盛沃杜琳苯乙卑蛋伽滨贾陀鲍猪"

var (
	longCharSet map[rune]bool

	tsOnce   sync.Once
	tsMap    map[rune]rune

	weightsOnce sync.Once
	coreWeights map[string]int

	lexOnce    sync.Once
	coreVocab  map[string]struct{}
)

func init() {
	longCharSet = make(map[rune]bool, len([]rune(longCharsStr)))
	for _, r := range longCharsStr {
		longCharSet[r] = true
	}
}

func getTSMap() map[rune]rune {
	tsOnce.Do(func() {
		rs := []rune(coreTSPairs)
		tsMap = make(map[rune]rune, len(rs)/2)
		for i := 0; i+1 < len(rs); i += 2 {
			tsMap[rs[i]] = rs[i+1]
		}
	})
	return tsMap
}

// foldRunes maps Traditional Chinese variants in the 981-pair GSD alignment table
// to Simplified Chinese for internal boundary/lexicon matching without altering output text.
func foldRunes(rs []rune) []rune {
	m := getTSMap()
	out := make([]rune, len(rs))
	for i, r := range rs {
		if r >= 0x3400 && r <= 0x9FFF {
			if v, ok := m[r]; ok {
				out[i] = v
				continue
			}
		}
		out[i] = r
	}
	return out
}

// getCoreWeights lazily unpacks the 49,999-feature Rhythmic Reading Core 0.6.1
// sparse logistic boundary model (UD Chinese GSDSimp, CC BY-SA 4.0).
func getCoreWeights() map[string]int {
	weightsOnce.Do(func() {
		coreWeights = make(map[string]int, 50500)
		gz, err := gzip.NewReader(bytes.NewReader(coreWeightsGZ))
		if err != nil {
			return
		}
		defer gz.Close()
		sc := bufio.NewScanner(gz)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := sc.Text()
			t1 := strings.IndexByte(line, '\t')
			if t1 <= 0 {
				continue
			}
			t2 := strings.IndexByte(line[t1+1:], '\t')
			if t2 <= 0 {
				continue
			}
			t2 += t1 + 1
			score, err1 := strconv.Atoi(line[:t1])
			width, err2 := strconv.Atoi(line[t1+1 : t2])
			if err1 != nil || err2 != nil || width <= 0 {
				continue
			}
			keys := []rune(line[t2+1:])
			for i := 0; i+width <= len(keys); i += width {
				coreWeights[string(keys[i:i+width])] = score
			}
		}
	})
	return coreWeights
}

// getCoreLexicon lazily unpacks the 90,178-entry Jieba-derived compound lexicon
// plus everyday words used for Chinese reading-group binding (MIT license).
func getCoreLexicon() map[string]struct{} {
	lexOnce.Do(func() {
		coreVocab = make(map[string]struct{}, 91000)
		for w := range everydaySet {
			coreVocab[w] = struct{}{}
		}
		gz, err := gzip.NewReader(bytes.NewReader(coreLexiconGZ))
		if err != nil {
			return
		}
		defer gz.Close()
		sc := bufio.NewScanner(gz)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		idx := 0
		for sc.Scan() {
			size := idx + 3
			idx++
			rs := []rune(sc.Text())
			for i := 0; i+size <= len(rs); i += size {
				coreVocab[string(rs[i:i+size])] = struct{}{}
			}
		}
	})
	return coreVocab
}
