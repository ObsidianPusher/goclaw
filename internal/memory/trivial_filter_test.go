package memory

import "testing"

func TestIsTrivialMessage_ChineseGreeting(t *testing.T) {
	if !isTrivialMessage("你好") {
		t.Fatal("expected Chinese greeting to be trivial")
	}
}

func TestIsTrivialMessage_ChineseFollowUpIsNotTrivial(t *testing.T) {
	for _, msg := range []string{"继续说这个项目", "那个方案呢", "刚才那个问题再展开下"} {
		if isTrivialMessage(msg) {
			t.Fatalf("expected follow-up message %q to be non-trivial", msg)
		}
	}
}

func TestIsTrivialMessage_ShortChineseAcknowledgement(t *testing.T) {
	for _, msg := range []string{"好的", "谢谢", "收到"} {
		if !isTrivialMessage(msg) {
			t.Fatalf("expected acknowledgement %q to be trivial", msg)
		}
	}
}

func TestIsTrivialMessage_ShortRecallQuestionIsNotTrivial(t *testing.T) {
	for _, msg := range []string{"叫什么", "啥时候", "我记得吗", "what?"} {
		if isTrivialMessage(msg) {
			t.Fatalf("expected recall question %q to be non-trivial", msg)
		}
	}
}
