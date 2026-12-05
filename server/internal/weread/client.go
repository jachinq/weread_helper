package weread

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Client struct {
	mu            sync.Mutex
	http          *http.Client
	gatewayURL    string
	apiKey        string
	skillVersion  string
	upgradeNotice string
}

func New(gatewayURL, apiKey, skillVersion string) *Client {
	return &Client{
		http: &http.Client{
			Timeout: 30 * time.Second,
		},
		gatewayURL:   gatewayURL,
		apiKey:       apiKey,
		skillVersion: skillVersion,
	}
}

func (c *Client) Update(gatewayURL, apiKey, skillVersion string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gatewayURL = gatewayURL
	c.apiKey = apiKey
	c.skillVersion = skillVersion
}

type APIError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Upgrade any    `json:"upgrade,omitempty"`
}

func (e *APIError) Error() string {
	return e.Message
}

func (c *Client) Call(apiName string, params map[string]any) (map[string]any, error) {
	c.mu.Lock()
	gw, key, ver := c.gatewayURL, c.apiKey, c.skillVersion
	c.mu.Unlock()

	payload := map[string]any{
		"api_name":      apiName,
		"skill_version": ver,
	}
	for k, v := range params {
		payload[k] = v
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, gw, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &APIError{Code: resp.StatusCode, Message: fmt.Sprintf("gateway HTTP %d: %s", resp.StatusCode, truncate(string(raw), 300))}
	}

	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("invalid json: %w", err)
	}

	if upgrade, ok := data["upgrade_info"]; ok && upgrade != nil {
		c.noteUpgrade(ver, upgrade)
		delete(data, "upgrade_info")
	} else {
		c.clearUpgradeNotice()
	}

	if code, ok := asInt(data["errcode"]); ok && code != 0 {
		msg, _ := data["errmsg"].(string)
		if msg == "" {
			msg = "微信读书 API 调用失败"
		}
		return nil, &APIError{Code: code, Message: msg}
	}

	return data, nil
}

func (c *Client) Notebooks(count int, lastSort int64) (map[string]any, error) {
	params := map[string]any{"count": count}
	if lastSort > 0 {
		params["lastSort"] = lastSort
	}
	return c.Call("/user/notebooks", params)
}

func (c *Client) Highlights(bookID string) (map[string]any, error) {
	return c.Call("/book/bookmarklist", map[string]any{"bookId": bookID})
}

func (c *Client) MyReviews(bookID string, count int, synckey int64) (map[string]any, error) {
	params := map[string]any{
		"bookid": bookID,
		"count":  count,
	}
	if synckey > 0 {
		params["synckey"] = synckey
	}
	return c.Call("/review/list/mine", params)
}

func (c *Client) ReadStats(mode string, baseTime int64) (map[string]any, error) {
	params := map[string]any{"mode": mode}
	if baseTime > 0 {
		params["baseTime"] = baseTime
	}
	return c.Call("/readdata/detail", params)
}

func (c *Client) BookInfo(bookID string) (map[string]any, error) {
	return c.Call("/book/info", map[string]any{"bookId": bookID})
}

func (c *Client) Chapters(bookID string) (map[string]any, error) {
	return c.Call("/book/chapterinfo", map[string]any{"bookId": bookID})
}

func (c *Client) Progress(bookID string) (map[string]any, error) {
	return c.Call("/book/getprogress", map[string]any{"bookId": bookID})
}

func (c *Client) Shelf() (map[string]any, error) {
	return c.Call("/shelf/sync", nil)
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	default:
		return 0, false
	}
}

var skillVersionPattern = regexp.MustCompile(`\d+\.\d+(?:\.\d+)?`)

func (c *Client) UpgradeNotice() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.upgradeNotice
}

func (c *Client) noteUpgrade(current string, upgrade any) {
	msg := skillUpgradeMessage(current, upgrade)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.upgradeNotice == msg {
		return
	}
	c.upgradeNotice = msg
	log.Printf("weread: %s", msg)
}

func (c *Client) clearUpgradeNotice() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.upgradeNotice = ""
}

func skillUpgradeMessage(current string, upgrade any) string {
	target, hint := upgradeTarget(current, upgrade)
	cur := strings.TrimSpace(current)
	if cur == "" {
		cur = "（空）"
	}
	msg := "微信读书提示 skill_version 可升级：当前 " + cur
	if target != "" && target != cur {
		msg += "，可在设置中改为 " + target
	}
	msg += "。当次返回的数据仍可使用"
	if hint != "" {
		msg += "。官方提示：" + truncateRunes(hint, 160)
	}
	return msg
}

func upgradeTarget(current string, upgrade any) (target, hint string) {
	switch v := upgrade.(type) {
	case string:
		hint = strings.TrimSpace(v)
		return versionFromText(hint, current), hint
	case map[string]any:
		hint = strings.TrimSpace(stringField(v, "message"))
		for _, key := range []string{
			"required_version",
			"latest_version",
			"target_version",
			"new_version",
			"skill_version",
			"version",
		} {
			if ver := versionField(stringField(v, key)); ver != "" {
				return ver, hint
			}
		}
		return versionFromText(hint, current), hint
	default:
		return "", ""
	}
}

func stringField(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func versionField(s string) string {
	matches := skillVersionPattern.FindAllString(strings.TrimSpace(s), -1)
	if len(matches) == 1 {
		return matches[0]
	}
	return ""
}

func versionFromText(text, current string) string {
	matches := skillVersionPattern.FindAllString(text, -1)
	current = strings.TrimSpace(current)
	for _, m := range matches {
		if m != current {
			return m
		}
	}
	if len(matches) == 1 {
		return matches[0]
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
