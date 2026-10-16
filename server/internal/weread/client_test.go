package weread

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCallUpgradeInfoIncludesVersions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"skill_version":"1.0.4"`) {
			t.Errorf("request body %s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"upgrade_info":{"message":"请升级到 1.0.5 后重试","required_version":"1.0.5"}}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "wrk-test", "1.0.4")
	_, err := c.Call("/user/notebooks", map[string]any{"count": 1})
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *APIError
	if !asAPIError(err, &apiErr) {
		t.Fatalf("type %T", err)
	}
	if apiErr.Code != 426 {
		t.Fatalf("code %d", apiErr.Code)
	}
	want := "微信读书 API 需要升级 skill_version：当前 1.0.4，请在设置中改为 1.0.5。官方提示：请升级到 1.0.5 后重试"
	if apiErr.Error() != want {
		t.Fatalf("got %q", apiErr.Error())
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
			want:    "微信读书 API 需要升级 skill_version：当前 1.0.4，请在设置中改为 1.0.5。官方提示：skill_version 需升级至 1.0.5",
		},
		{
			name:    "message without version",
			current: "1.0.4",
			upgrade: map[string]any{"message": "请更新 Skill 后重试"},
			want:    "微信读书 API 需要升级 skill_version：当前 1.0.4。官方提示：请更新 Skill 后重试",
		},
		{
			name:    "string payload",
			current: "",
			upgrade: "请升级到 1.0.5",
			want:    "微信读书 API 需要升级 skill_version：当前 （空），请在设置中改为 1.0.5。官方提示：请升级到 1.0.5",
		},
		{
			name:    "prefers required_version over message text",
			current: "1.0.3",
			upgrade: map[string]any{"message": "从 1.0.3 升到 1.0.4", "required_version": "1.0.5"},
			want:    "微信读书 API 需要升级 skill_version：当前 1.0.3，请在设置中改为 1.0.5。官方提示：从 1.0.3 升到 1.0.4",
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

func asAPIError(err error, dst **APIError) bool {
	apiErr, ok := err.(*APIError)
	if ok {
		*dst = apiErr
	}
	return ok
}
