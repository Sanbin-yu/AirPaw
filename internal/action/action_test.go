package action

import "testing"

func TestParseValid(t *testing.T) {
	tests := []struct {
		name, args string
		kind       Kind
	}{
		{"click", `{"x":500,"y":250}`, Click},
		{"double_click", `{"x":0,"y":1000}`, DoubleClick},
		{"right_click", `{"x":10,"y":10}`, RightClick},
		{"scroll", `{"x":500,"y":500,"direction":"down","amount":3}`, Scroll},
		{"type", `{"text":"你好 hello"}`, Type},
		{"hotkey", `{"keys":"cmd+shift+s"}`, Hotkey},
		{"hotkey", `{"keys":"enter"}`, Hotkey},
		{"open_app", `{"name":"Notes"}`, OpenApp},
		{"wait", `{"seconds":2}`, Wait},
		{"ask_confirm", `{"what":"send the message"}`, AskConfirm},
		{"reply", `{"text":"done here","finished":true}`, Reply},
		{"done", `{"summary":"opened Notes"}`, Done},
		{"done", ``, Done},
	}
	for _, tc := range tests {
		a, err := Parse(tc.name, tc.args)
		if err != nil {
			t.Errorf("Parse(%s, %s): %v", tc.name, tc.args, err)
		} else if a.Kind != tc.kind {
			t.Errorf("Parse(%s): kind = %s, want %s", tc.name, a.Kind, tc.kind)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	tests := []struct{ name, args string }{
		{"click", `{"x":1001,"y":0}`}, // out of range
		{"click", `{"x":-1,"y":0}`},   // negative
		{"click", `{"y":500}`},        // missing x must not become 0
		{"click", `not json`},         // malformed
		{"scroll", `{"x":1,"y":1,"direction":"left","amount":1}`},
		{"scroll", `{"x":1,"y":1,"direction":"down","amount":0}`},
		{"scroll", `{"x":1,"y":1,"direction":"down","amount":99}`},
		{"type", `{"text":""}`},
		{"hotkey", `{"keys":""}`},
		{"hotkey", `{"keys":"banana+c"}`},   // banana is not a modifier
		{"hotkey", `{"keys":"cmd+banana"}`}, // unsupported key
		{"open_app", `{"name":" "}`},
		{"wait", `{"seconds":31}`},
		{"ask_confirm", `{"what":""}`},
		{"reply", `{"text":""}`},
		{"explode", `{}`}, // unknown action
	}
	for _, tc := range tests {
		if _, err := Parse(tc.name, tc.args); err == nil {
			t.Errorf("Parse(%s, %s) should error", tc.name, tc.args)
		}
	}
}

func TestToolsCoverAllKinds(t *testing.T) {
	tools := Tools()
	if len(tools) != 11 {
		t.Fatalf("Tools() = %d, want 11", len(tools))
	}
	seen := map[string]bool{}
	for _, tool := range tools {
		fn := tool["function"].(map[string]any)
		seen[fn["name"].(string)] = true
	}
	for _, k := range []Kind{Click, DoubleClick, RightClick, Scroll, Type, Hotkey,
		OpenApp, Wait, AskConfirm, Reply, Done} {
		if !seen[string(k)] {
			t.Errorf("tool schema missing %s", k)
		}
	}
}
