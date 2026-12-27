package memos

import (
	"reflect"
	"testing"
)

func TestExtractAppendRemoveTags(t *testing.T) {
	content := "# 标题\n这是一条测试 #工作/周报 和 #生活\n```go\n// #not-a-tag\n```\n`#inline-code`"
	got := ExtractTags(content)
	want := []string{"工作/周报", "生活"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractTags = %v, want %v", got, want)
	}

	added := AppendTag("你好世界", "随笔")
	if added != "你好世界\n\n#随笔" {
		t.Fatalf("AppendTag = %q", added)
	}
	added2 := AppendTag(added, "#鹦鹉")
	if added2 != "你好世界\n\n#随笔 #鹦鹉" {
		t.Fatalf("AppendTag second = %q", added2)
	}
	removed := RemoveTag(added2, "随笔")
	if !reflect.DeepEqual(ExtractTags(removed), []string{"鹦鹉"}) {
		t.Fatalf("RemoveTag left tags %v in %q", ExtractTags(removed), removed)
	}
}

func TestToggleTaskLine(t *testing.T) {
	src := "计划:\n- [ ] 买鹦鹉粮\n- [x] 换水"
	got := ToggleTaskLine(src, 2, true)
	if got != "计划:\n- [x] 买鹦鹉粮\n- [x] 换水" {
		t.Fatalf("ToggleTaskLine(true) = %q", got)
	}
	got2 := ToggleTaskLine(got, 3, false)
	if got2 != "计划:\n- [x] 买鹦鹉粮\n- [ ] 换水" {
		t.Fatalf("ToggleTaskLine(false) = %q", got2)
	}
}
