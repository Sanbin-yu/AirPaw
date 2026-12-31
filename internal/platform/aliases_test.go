package platform

import "testing"

func TestResolveAppName(t *testing.T) {
	if got := ResolveAppName("备忘录"); got != "Notes" {
		t.Errorf("备忘录 -> %q, want Notes", got)
	}
	if got := ResolveAppName("Notes"); got != "Notes" {
		t.Errorf("Notes -> %q, want Notes", got)
	}
	if got := ResolveAppName("WeChat"); got != "WeChat" {
		t.Errorf("WeChat -> %q, want WeChat", got)
	}
}
