package weread

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCallUpgradeInfoKeepsPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"skill_version":"1.0.6"`) {
			t.Errorf("request body %s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"books":[{"bookId":"1"}],"upgrade_info":{"message":"请升级到 1.0.7","required_version":"1.0.7"}}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "wrk-test", "1.0.6")
	data, err := c.Call("/user/notebooks", map[string]any{"count": 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := data["upgrade_info"]; ok {
		t.Fatal("upgrade_info should be stripped from the payload")
	}
	books, _ := data["books"].([]any)
	if len(books) != 1 {
		t.Fatalf("books %#v", data["books"])
	}
	want := "微信读书提示 skill_version 可升级：当前 1.0.6，可在设置中改为 1.0.7。当次返回的数据仍可使用。官方提示：请升级到 1.0.7"
	if c.UpgradeNotice() != want {
		t.Fatalf("notice %q", c.UpgradeNotice())
	}
}

func TestCallErrorStillFailsWhenUpgradeInfoPresent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"errcode":-1,"errmsg":"参数错误","upgrade_info":{"message":"请升级到 1.0.7"}}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "wrk-test", "1.0.6")
	_, err := c.Call("/user/notebooks", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if c.UpgradeNotice() == "" {
		t.Fatal("expected notice")
	}
}

func TestSkillUpgradeMessage(t *testing.T) {
	cases := []struct {
		name    string
		current string
		upgrade any
		want    string
	}{
		{
			name:    "version only in message",
			current: "1.0.4",
			upgrade: map[string]any{"message": "skill_version 需升级至 1.0.5"},
			want:    "微信读书提示 skill_version 可升级：当前 1.0.4，可在设置中改为 1.0.5。当次返回的数据仍可使用。官方提示：skill_version 需升级至 1.0.5",
		},
		{
			name:    "message without version",
			current: "1.0.4",
			upgrade: map[string]any{"message": "请更新 Skill 后重试"},
			want:    "微信读书提示 skill_version 可升级：当前 1.0.4。当次返回的数据仍可使用。官方提示：请更新 Skill 后重试",
		},
		{
			name:    "string payload",
			current: "",
			upgrade: "请升级到 1.0.5",
			want:    "微信读书提示 skill_version 可升级：当前 （空），可在设置中改为 1.0.5。当次返回的数据仍可使用。官方提示：请升级到 1.0.5",
		},
		{
			name:    "prefers required_version over message text",
			current: "1.0.3",
			upgrade: map[string]any{"message": "从 1.0.3 升到 1.0.4", "required_version": "1.0.5"},
			want:    "微信读书提示 skill_version 可升级：当前 1.0.3，可在设置中改为 1.0.5。当次返回的数据仍可使用。官方提示：从 1.0.3 升到 1.0.4",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := skillUpgradeMessage(tc.current, tc.upgrade)
			if got != tc.want {
				t.Fatalf("got %q", got)
			}
		})
	}
}
