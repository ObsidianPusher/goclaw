package memory

import (
	"strings"
	"unicode"
)

// trivialStopwords are common filler words that don't carry search intent.
var trivialStopwords = map[string]bool{
	"hi": true, "hello": true, "hey": true, "ok": true, "okay": true,
	"yes": true, "no": true, "thanks": true, "thank": true, "you": true,
	"sure": true, "right": true, "got": true, "it": true, "the": true,
	"a": true, "an": true, "is": true, "are": true, "was": true, "i": true,
	"me": true, "my": true, "we": true, "do": true, "did": true, "please": true,
	"good": true, "great": true, "nice": true, "hmm": true, "ah": true,
	"oh": true, "um": true, "well": true, "so": true, "and": true,
	"but": true, "or": true, "that": true, "this": true,
}

var trivialExactMessages = map[string]bool{
	"":   true,
	"你好": true, "您好": true, "嗨": true, "哈喽": true, "在吗": true,
	"好的": true, "好的呀": true, "好": true, "嗯": true, "嗯嗯": true,
	"哦": true, "噢": true, "收到": true, "知道了": true, "行": true,
	"谢谢": true, "谢谢你": true, "多谢": true,
}

var recallFollowUpMarkers = []string{
	"继续", "然后呢", "还有呢", "详细", "具体", "展开", "说下", "说说",
	"刚才", "之前", "上次", "那个", "这个", "那件", "这件", "项目",
	"方案", "问题", "进度", "结果", "原因", "它", "他", "她", "呢", "吗", "么",
	"什么", "啥", "谁", "哪", "几", "叫", "名字", "名称", "记得", "偏好", "习惯",
	"多久", "多少", "为什么", "为啥", "怎么", "如何", "何时", "什么时候", "哪儿", "哪里",
}

// isTrivialMessage returns true if the message has fewer than 3 meaningful words.
// Skips memory injection for greetings, acknowledgments, and single-word responses.
func isTrivialMessage(msg string) bool {
	normalized := normalizeTrivialMessage(msg)
	if trivialExactMessages[normalized] {
		return true
	}
	if hasQuestionPunctuation(msg) {
		return false
	}
	if shouldForceRecallForFollowUp(normalized) {
		return false
	}
	if containsCJK(normalized) {
		return cjkMessageIsTrivial(normalized)
	}
	words := strings.Fields(strings.ToLower(normalized))
	meaningful := 0
	for _, w := range words {
		w = strings.Trim(w, ".,!?;:'\"()-")
		if len(w) > 0 && !trivialStopwords[w] {
			meaningful++
			if meaningful >= 3 {
				return false
			}
		}
	}
	return true
}

func normalizeTrivialMessage(msg string) string {
	msg = strings.TrimSpace(strings.ToLower(msg))
	msg = strings.Trim(msg, " \t\r\n.,!?;:'\"()[]{}<>，。！？；：“”‘’（）【】、")
	return msg
}

func shouldForceRecallForFollowUp(msg string) bool {
	if msg == "" {
		return false
	}
	for _, marker := range recallFollowUpMarkers {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

func hasQuestionPunctuation(msg string) bool {
	return strings.ContainsAny(msg, "?？")
}

func containsCJK(msg string) bool {
	for _, r := range msg {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func cjkMessageIsTrivial(msg string) bool {
	meaningful := 0
	for _, r := range msg {
		switch {
		case unicode.IsSpace(r):
			continue
		case unicode.IsPunct(r), unicode.IsSymbol(r):
			continue
		case unicode.Is(unicode.Han, r), unicode.IsLetter(r), unicode.IsDigit(r):
			meaningful++
			if meaningful >= 4 {
				return false
			}
		}
	}
	return true
}
