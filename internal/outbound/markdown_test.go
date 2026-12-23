package outbound

import "testing"

// TestEscapeMarkdown 期望值已在 QQ 客户端核对，显示结果与原文一致。
func TestEscapeMarkdown(t *testing.T) {
	for text, want := range map[string]string{
		"[方] (圆) {花} Hello. World! a - b | c # d > e": "[方] (圆) {花} Hello. World! a - b | c # d > e",
		"2 * 3 snake_case ~单~ C:\\dir a<1":            "2 * 3 snake_case ~单~ C:\\dir a\\<1",
		"*星* 后 _下_ `码` ~~删~~":                         "\\*星\\*&nbsp;后 \\_下\\_&nbsp;\\`码\\`&nbsp;\\~\\~删\\~\\~",
		"[字](https://a.test) <b> $5 $6":               "[字]\\(https://a.test) \\<b> \\$5 \\$6",
		"# 甲\n- 乙\n> 丙\n1. 丁\n---\n3.14 -5":           "\\#&nbsp;甲\n\\-&nbsp;乙\n\\>&nbsp;丙\n1\\.&nbsp;丁\n\\---\n3.14 -5",
	} {
		if got := escapeMarkdown(text); got != want {
			t.Errorf("escapeMarkdown(%q)\n got %q\nwant %q", text, got, want)
		}
	}
}
