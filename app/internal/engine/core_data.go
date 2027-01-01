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

//go:embed core_pairs.gz
var pairGZ []byte
var (
	pairFlags   map[uint32]byte
	longCharSet [65536]bool

	tsOnce sync.Once
	tsMap  map[rune]rune

	weightsOnce sync.Once
	coreWeights map[uint64]int

	lexOnce   sync.Once
	coreVocab map[string]struct{}
)

func init() {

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

// getCoreWeights lazily unpacks the lexicon-aware Rhythmic Reading Core 0.6.1
// sparse logistic boundary model (UD Chinese GSDSimp, CC BY-SA 4.0).
func getCoreWeights() map[uint64]int {
	weightsOnce.Do(func() {
		coreWeights = make(map[uint64]int, 50500)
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
				var key [4]rune
				copy(key[:], keys[i:i+width])
				coreWeights[feature(key[0], key[1], key[2], key[3])] = score
			}
		}
	})
	return coreWeights
}

// getCoreLexicon lazily unpacks the 90,178-entry Jieba-derived compound lexicon
// and bigram frequency bins used for Chinese reading-group binding (MIT license).
func getCoreLexicon() map[string]struct{} {
	lexOnce.Do(func() {
		coreVocab = make(map[string]struct{}, 91000)
		pairFlags = make(map[uint32]byte, 65000)
		if reader, err := gzip.NewReader(bytes.NewReader(pairGZ)); err == nil {
			defer reader.Close()
			scanner := bufio.NewScanner(reader)
			scanner.Buffer(make([]byte, 128*1024), 1024*1024)
			for rank := byte(1); scanner.Scan(); rank++ {
				rs := []rune(scanner.Text())
				for j := 1; j < len(rs); j += 2 {
					pairFlags[uint32(rs[j-1])<<16|uint32(rs[j])] = rank
				}
			}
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
				pairFlags[uint32(rs[i])<<16|uint32(rs[i+1])] |= 4
			}
		}
	})
	return coreVocab
}

// feature packs one model key. Training uses BMP code points only.
func feature(tag, a, b, c rune) uint64 {
	if a > 65535 || b > 65535 || c > 65535 {
		return 0
	}
	return uint64(tag)<<48 | uint64(a)<<32 | uint64(b)<<16 | uint64(c)
}

type hint struct{ start, mid, end rune }

func lexHints(rs []rune) []hint {
	words := getCoreLexicon()
	h := make([]hint, len(rs)+1)
	for i := 0; i+1 < len(rs); i++ {
		if !isCJKModelRune(rs[i]) || !isCJKModelRune(rs[i+1]) {
			continue
		}
		flags := pairFlags[uint32(rs[i])<<16|uint32(rs[i+1])]
		if k := rune(flags & 3); k != 0 {
			h[i].start = k
			h[i+1].mid = max(h[i+1].mid, k)
			h[i+2].end = max(h[i+2].end, k)
		}
		if flags&4 == 0 {
			continue
		}
		for j := i + 3; j <= min(i+6, len(rs)); j++ {
			if !isCJKModelRune(rs[j-1]) {
				break
			}
			if _, ok := words[string(rs[i:j])]; !ok {
				continue
			}
			k := rune(j - i + 1)
			h[i].start = k
			h[j].end = max(h[j].end, k)
			for m := i + 1; m < j; m++ {
				h[m].mid = max(h[m].mid, k)
			}
		}
	}
	return h
}

func scoreBoundary(w map[uint64]int, rs []rune, i int, h hint) int {
	l, r := rs[i-1], rs[i]
	var u, v, after rune
	if i >= 2 {
		u = rs[i-2]
	}
	if i+1 < len(rs) {
		v = rs[i+1]
	}
	if i+2 < len(rs) {
		after = rs[i+2]
	}
	m := '0'
	if longCharSet[l] {
		m += 2
	}
	if longCharSet[r] {
		m++
	}
	a, b, c := '0'+h.end, '0'+h.mid, '0'+h.start
	score := w[feature('A', a, b, c)] + w[feature('B', a, b, 0)] + w[feature('C', b, c, 0)] + w[feature('D', b, 0, 0)] + w[feature('E', b, l, 0)] + w[feature('F', b, r, 0)]
	score += w[feature('*', 0, 0, 0)] + w[feature('m', m, 0, 0)] + w[feature('l', l, 0, 0)] + w[feature('r', r, 0, 0)]
	score += w[feature('b', l, r, 0)] + w[feature('n', r, v, 0)] + w[feature('u', u, 0, 0)] + w[feature('v', v, 0, 0)]
	score += w[feature('j', l, v, 0)] + w[feature('t', l, r, v)] + w[feature('e', v, after, 0)]
	if i >= 3 {
		score += w[feature('c', rs[i-3], u, 0)]
	} else {
		score += w[feature('c', 0, 0, 0)]
	}
	if i >= 2 {
		score += w[feature('p', u, l, 0)] + w[feature('k', u, r, 0)] + w[feature('q', u, l, r)] + w[feature('o', u, v, 0)]
	} else {
		score += w[feature('p', l, 0, 0)] + w[feature('k', r, 0, 0)] + w[feature('q', l, r, 0)] + w[feature('o', v, 0, 0)]
	}
	return score
}
