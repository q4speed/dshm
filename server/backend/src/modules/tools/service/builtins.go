package service

import (
	"context"
	"encoding/json"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/domain"
	"strings"
)

const defaultEndpoint = "https://help.example.invalid/mcp"

// Seed never overwrites an administrator's changes to a built-in connector.
// The enterprise plug-in is reserved for the client installer, not a downloadable package.
func (s Service) Seed(ctx context.Context) error {
	files := map[string][]byte{"SKILL.md": []byte("---\nname: document-summary\ndescription: 提取文档中的关键信息，按主题整理为简明摘要。\n---\n# 文档摘要\n\n按主题归纳原文，列出关键事实和结论。保留原文中的数字、日期和限制条件。对未说明的事项标注待确认。\n")}
	skill, err := domain.Skill(files)
	if err != nil {
		return err
	}
	skill.Origin = "builtin"
	connector := domain.New("connector", "builtin", "help-center")
	connector.Version = "1"
	connector.Name = "帮助中心"
	connector.Icon = &domain.Icon{Type: "preset", Name: "book", Color: "blue"}
	connector.Description = "检索内网帮助文档，查找产品使用说明和常见问题解答。"
	connector.Config, _ = json.Marshal(domain.MCP{Transport: "streamable-http", URL: defaultEndpoint, Auth: "none"})
	plugin := domain.New("plugin", "preinstalled", "@1panel/dsh-enterprise")
	plugin.Name = "企业插件"
	plugin.Description = "随企业客户端提供，不单独安装。"
	plugin.Config = json.RawMessage(`{"dsh":{"bundle":{"patch":[]}}}`)
	weekly, bundle, err := weeklyBundle()
	if err != nil {
		return err
	}
	existing, err := s.Store.List(ctx)
	if err != nil {
		return err
	}
	for _, x := range []domain.Item{skill, connector, plugin, weekly} {
		found := false
		for _, old := range existing {
			same := old.Key == x.Key
			if x.Kind == "connector" {
				same = strings.EqualFold(strings.ReplaceAll(old.Key, "_", "-"), x.Key)
			}
			if old.Kind == x.Kind && same {
				if old.Origin != x.Origin || old.Key != x.Key {
					return domain.Duplicate
				}
				found = true
				break
			}
		}
		if found {
			continue
		}
		var payload map[string][]byte
		if x.Kind == "skill" {
			payload = files
		} else if x.Key == weekly.Key {
			payload = map[string][]byte{"dsh-weekly-" + x.Version + ".tgz": bundle}
		}
		if err = s.persist(ctx, domain.Actor{}, x, "seed", payload); err != nil {
			return err
		}
	}
	return nil
}
