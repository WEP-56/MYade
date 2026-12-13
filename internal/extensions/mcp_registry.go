package extensions

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// RegistryEntry contains display-only public metadata and, at most, drafts
// for literal HTTPS remotes. Registry content never starts a process or
// auto-enables a server, and package commands are not synthesized from it.
type RegistryEntry struct {
	Name, Title, Description, Website, Repository, Version string
	Remotes                                                []MCPEntry
}

const registryURL = "https://registry.modelcontextprotocol.io/v0.1/servers"

var registryNamePart = regexp.MustCompile(`[^a-z0-9_-]+`)

func SearchMCPRegistry(ctx context.Context, query string) ([]RegistryEntry, error) {
	client := &http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return searchMCPRegistry(ctx, client, registryURL, query)
}

func searchMCPRegistry(ctx context.Context, client *http.Client, endpoint, query string) ([]RegistryEntry, error) {
	query = strings.TrimSpace(query)
	if n := utf8.RuneCountInString(query); n < 3 || n > 120 {
		return nil, errors.New("在线查找请输入 3 至 120 个字符")
	}
	v := url.Values{"search": {query}, "version": {"latest"}, "limit": {"20"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+v.Encode(), nil)
	if err != nil {
		return nil, errors.New("无法创建目录请求")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("暂时无法连接官方 MCP 目录")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("官方 MCP 目录暂未返回结果，请稍后重试")
	}
	const limit = 2 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(body) > limit {
		return nil, errors.New("读取 MCP 目录响应失败")
	}
	var result struct {
		Servers []struct {
			Server struct {
				Name, Title, Description, Version, WebsiteURL string
				Repository                                    struct{ URL string }
				Remotes                                       []struct{ Type, URL string }
			}
			Meta struct {
				Official struct {
					Status   string
					IsLatest bool
				} `json:"io.modelcontextprotocol.registry/official"`
			} `json:"_meta"`
		}
	}
	if json.Unmarshal(body, &result) != nil {
		return nil, errors.New("无法解析 MCP 目录响应")
	}
	seen := map[string]bool{}
	var entries []RegistryEntry
	for _, item := range result.Servers {
		s := item.Server
		if item.Meta.Official.Status != "active" || !item.Meta.Official.IsLatest || s.Name == "" || seen[s.Name] {
			continue
		}
		seen[s.Name] = true
		e := RegistryEntry{
			Name: s.Name, Title: s.Title, Description: s.Description,
			Website: publicHTTPS(s.WebsiteURL, false), Repository: publicHTTPS(s.Repository.URL, false), Version: s.Version,
		}
		id := strings.Trim(registryNamePart.ReplaceAllString(strings.ToLower(s.Name), "-"), "-_")
		if len(id) > 54 {
			id = id[:54]
		}
		if id != "" && id != "myade" {
			for _, remote := range s.Remotes {
				kind := remote.Type
				if kind == "streamable-http" {
					kind = "http"
				}
				if kind != "http" && kind != "sse" {
					continue
				}
				if address := publicHTTPS(remote.URL, true); address != "" {
					e.Remotes = append(e.Remotes, MCPEntry{Name: id, Type: kind, URL: address})
				}
			}
		}
		entries = append(entries, e)
		if len(entries) == 20 {
			break
		}
	}
	return entries, nil
}

// Do not turn templates, credentials, or a publisher's serialized headers into
// usable configuration. A draft may be edited and must be explicitly enabled.
func publicHTTPS(raw string, endpoint bool) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "{}\r\n\t") {
		return ""
	}
	if endpoint && (u.RawQuery != "" || u.Fragment != "") {
		return ""
	}
	return raw
}
