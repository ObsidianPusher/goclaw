package sqlitestore

import (
	"strings"
	"unicode"
)

const memorySearchMaxFTSTerms = 8

var memorySearchStopwords = map[string]struct{}{
	"的": {}, "了": {}, "和": {}, "与": {}, "及": {}, "而": {}, "或": {},
	"在": {}, "是": {}, "有": {}, "也": {}, "就": {}, "都": {}, "很": {},
	"这": {}, "那": {}, "其": {}, "我": {}, "你": {}, "他": {}, "她": {},
	"它": {}, "们": {}, "为": {}, "被": {}, "对": {}, "把": {}, "于": {},
	"上": {}, "下": {}, "中": {}, "里": {}, "从": {}, "到": {}, "以": {},
	"之": {}, "并": {}, "但": {}, "且": {}, "或是": {}, "以及": {}, "但是": {},
	"因为": {}, "如果": {}, "所以": {}, "可以": {}, "需要": {}, "应该": {},
	"然后": {}, "同时": {}, "已经": {}, "没有": {}, "还有": {}, "一个": {},
	"一些": {}, "这个": {}, "那个": {}, "这些": {}, "那些": {}, "我们": {},
	"你们": {}, "他们": {}, "她们": {}, "它们": {},
}

var memorySearchLexicon = []string{
	"应用层", "中文分词", "中文检索", "检索质量", "召回质量", "召回链路", "查询表达式",
	"全文检索", "模糊搜索", "模糊召回", "精确召回", "子串匹配", "短片段", "路径前缀",
	"候选文档", "文档候选", "文档搜索", "结果排序", "排序质量", "覆盖率", "核心文档",
	"置顶功能", "置顶", "对话", "会话", "记忆", "搜索", "检索", "分词", "索引", "查询",
	"候选", "路由", "返回", "结果", "权重", "内容", "文本", "片段", "标题", "摘要",
	"用户", "决定", "继续", "全仓", "持有", "黄金", "交易", "记录", "知识图谱", "知识", "图谱",
	"项目", "配置", "规则", "注释", "依赖", "清理", "逻辑", "边界", "异常", "类型",
	"性能", "稳定", "维护", "扩展", "兼容", "迁移", "备份", "恢复", "路由", "结果",
	"片段", "内容", "标题", "摘要", "路径", "文件", "文件名", "代码", "技术", "术语",
	"商业产品", "可用性", "可访问性", "生产级", "重构", "优化", "实现", "测试", "运行",
	"编译", "打包", "提交", "当前", "全部", "残留", "自动", "分词", "词串", "标准化",
	"token", "tokenize", "search", "memory", "sqlite", "fts", "fts5", "trigram", "unicode61",
	"pgsql", "postgres", "postgresql", "like", "fuzzy", "bm25", "coverage", "document",
	"rank", "boost", "path", "prefix", "chunk", "chunked", "index", "query", "querying",
}

type memorySearchTrieNode struct {
	children map[rune]*memorySearchTrieNode
	terminal bool
}

var memorySearchTrie = buildMemorySearchTrie(memorySearchLexicon)

func buildMemorySearchTrie(words []string) *memorySearchTrieNode {
	root := &memorySearchTrieNode{children: make(map[rune]*memorySearchTrieNode)}
	for _, word := range words {
		word = normalizeMemorySearchToken(word)
		if word == "" {
			continue
		}
		node := root
		for _, r := range []rune(word) {
			if node.children == nil {
				node.children = make(map[rune]*memorySearchTrieNode)
			}
			next, ok := node.children[r]
			if !ok {
				next = &memorySearchTrieNode{children: make(map[rune]*memorySearchTrieNode)}
				node.children[r] = next
			}
			node = next
		}
		node.terminal = true
	}
	return root
}

func tokenizeMemorySearchText(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	runes := []rune(text)
	tokens := make([]string, 0, len(runes)/2+1)
	for i := 0; i < len(runes); {
		r := runes[i]
		switch {
		case isCJKRune(r):
			j := i + 1
			for j < len(runes) && isCJKRune(runes[j]) {
				j++
			}
			tokens = append(tokens, segmentCJKRun(runes[i:j])...)
			i = j
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			j := i + 1
			for j < len(runes) && (unicode.IsLetter(runes[j]) || unicode.IsDigit(runes[j])) {
				j++
			}
			tokens = append(tokens, splitLatinToken(runes[i:j])...)
			i = j
		default:
			i++
		}
	}
	return filterMemorySearchTokens(tokens)
}

// prepareMemorySearchQuery normalizes free-form search input before tokenization.
// It strips path/query punctuation and collapses separators so a value like
// "dav/a/video WebDAV 路径 目录" becomes searchable tokens rather than raw FTS
// syntax that can break on "/" or other punctuation.
func prepareMemorySearchQuery(text string) string {
	text = normalizeMemorySearchInput(text)
	if text == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(text))
	lastSpace := false
	for _, r := range text {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), unicode.Is(unicode.Han, r):
			b.WriteRune(r)
			lastSpace = false
		case unicode.IsSpace(r):
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
		default:
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func buildMemoryFTSIndexText(text string) string {
	tokens := tokenizeMemorySearchText(text)
	if len(tokens) == 0 {
		return ""
	}
	return strings.Join(tokens, " ")
}

func buildFTSQuery(query string) string {
	tokens := tokenizeMemorySearchText(prepareMemorySearchQuery(query))
	if len(tokens) == 0 {
		return ""
	}

	terms := make([]string, 0, len(tokens))
	seen := make(map[string]struct{}, len(tokens))
	for _, token := range tokens {
		term := token
		if shouldUseFTSPrefix(token) {
			term += "*"
		}
		if _, ok := seen[term]; ok {
			continue
		}
		seen[term] = struct{}{}
		terms = append(terms, term)
		if len(terms) >= memorySearchMaxFTSTerms {
			break
		}
	}
	return strings.Join(terms, " ")
}

func buildFTSTrigramQuery(query string) string {
	q := prepareMemorySearchQuery(query)
	if q == "" {
		return ""
	}
	return q
}

func buildPathPrefixFilter(column, prefix string) (string, []any) {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return "", nil
	}
	return " AND substr(" + column + ", 1, length(?)) = ?", []any{prefix, prefix}
}

func normalizeMemorySearchInput(text string) string {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(text))
	lastSpace := false
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
		case r == 0 || unicode.IsControl(r):
			continue
		default:
			b.WriteRune(r)
			lastSpace = false
		}
	}
	return strings.TrimSpace(b.String())
}

func normalizeMemorySearchToken(token string) string {
	token = strings.TrimSpace(strings.ToLower(token))
	token = strings.ReplaceAll(token, "\u3000", " ")
	token = strings.TrimSpace(token)
	return token
}

func filterMemorySearchTokens(tokens []string) []string {
	if len(tokens) == 0 {
		return nil
	}
	out := make([]string, 0, len(tokens))
	for _, token := range tokens {
		token = normalizeMemorySearchToken(token)
		if token == "" {
			continue
		}
		if _, stop := memorySearchStopwords[token]; stop {
			continue
		}
		if runeCount := len([]rune(token)); runeCount == 1 && isCJKRune([]rune(token)[0]) {
			continue
		}
		out = append(out, token)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func segmentCJKRun(runes []rune) []string {
	if len(runes) == 0 {
		return nil
	}

	tokens := make([]string, 0, len(runes)/2+1)
	for i := 0; i < len(runes); {
		if n := longestMemorySearchMatch(runes, i); n > 0 {
			tokens = append(tokens, string(runes[i:i+n]))
			i += n
			continue
		}
		size := 2
		if remain := len(runes) - i; remain < size {
			size = remain
		}
		tokens = append(tokens, string(runes[i:i+size]))
		i += size
	}
	return tokens
}

func longestMemorySearchMatch(runes []rune, start int) int {
	node := memorySearchTrie
	longest := 0
	for i := start; i < len(runes); i++ {
		if node == nil {
			break
		}
		next, ok := node.children[runes[i]]
		if !ok {
			break
		}
		node = next
		if node.terminal {
			longest = i - start + 1
		}
	}
	return longest
}

func splitLatinToken(runes []rune) []string {
	if len(runes) == 0 {
		return nil
	}

	tokens := make([]string, 0, 2)
	start := 0
	for i := 1; i < len(runes); i++ {
		if latinBoundary(runes[i-1], runes[i], nextRune(runes, i+1), i-start) {
			tokens = append(tokens, normalizeMemorySearchToken(string(runes[start:i])))
			start = i
		}
	}
	tokens = append(tokens, normalizeMemorySearchToken(string(runes[start:])))
	return tokens
}

func latinBoundary(prev, curr, next rune, tokenLen int) bool {
	switch {
	case unicode.IsDigit(prev) != unicode.IsDigit(curr):
		return true
	case unicode.IsLower(prev) && unicode.IsUpper(curr):
		return true
	case unicode.IsUpper(prev) && unicode.IsUpper(curr) && unicode.IsLower(next) && tokenLen > 1:
		return true
	default:
		return false
	}
}

func shouldUseFTSPrefix(token string) bool {
	if token == "" {
		return false
	}
	if len([]rune(token)) > 2 {
		return false
	}
	for _, r := range token {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func nextRune(runes []rune, idx int) rune {
	if idx < 0 || idx >= len(runes) {
		return 0
	}
	return runes[idx]
}

func isCJKRune(r rune) bool {
	return unicode.Is(unicode.Han, r)
}
