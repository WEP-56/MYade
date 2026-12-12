package agent

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
)

// Command names are one token. Paths, URLs and inline slashes are not
// commands. Preserve case: providers may dispatch exact names only.
func validCommand(name string) bool {
	if name == "" || len(name) > 256 || strings.HasPrefix(name, "__") {
		return false
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("-_:.$", r) {
			return false
		}
	}
	return true
}

func ParseCommand(text string) (name, args string, ok bool) {
	tail, ok := strings.CutPrefix(text, "/")
	if !ok {
		return "", "", false
	}
	name = tail
	if i := strings.IndexFunc(tail, unicode.IsSpace); i >= 0 {
		name, args = tail[:i], strings.TrimSpace(tail[i:])
	}
	return name, args, validCommand(name)
}

func commands(rows []Command) []Command {
	out := make([]Command, 0, len(rows))
	seen := map[string]bool{}
	for _, item := range rows {
		name := strings.TrimPrefix(item.Name, "/")
		if !validCommand(name) || seen[name] {
			continue
		}
		seen[name] = true
		item.Name = name
		item.Description = diagnostic(item.Description)
		item.Hint = diagnostic(item.Hint)
		out = append(out, item)
	}
	return out
}

// The probe runs outside the project. Re-check against the session catalog
// before dispatch, including after a reconnect or configuration change.
func (c Catalog) command(text string) (Command, error) {
	name, _, ok := ParseCommand(text)
	if !ok {
		return Command{}, nil
	}
	for _, row := range c.Commands {
		if row.Name == name {
			return row, nil
		}
	}
	return Command{}, errors.New("此会话未提供该命令，未将其作为普通消息发送。请重新输入 / 查看可用命令")
}

// Optional metadata never replaces the existing model handshake.
func (s *codexSession) skills(ctx context.Context, cwd string) []Command {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	var list struct {
		Data []struct {
			Skills []struct {
				Name, Description, ShortDescription, Path string
				Enabled                                   bool
			}
		}
	}
	if s.rpc.call(ctx, "skills/list", map[string]any{"cwds": []string{cwd}}, &list) != nil {
		return nil
	}
	var rows []Command
	for _, entry := range list.Data {
		for _, skill := range entry.Skills {
			if skill.Enabled && validCommand(skill.Name) && skill.Path != "" {
				desc := skill.ShortDescription
				if desc == "" {
					desc = skill.Description
				}
				rows = append(rows, Command{Name: "$" + skill.Name, Description: desc, skillPath: skill.Path})
			}
		}
	}
	return commands(rows)
}

func (s *codexSession) commandInput(text string) ([]map[string]string, error) {
	cmd, err := s.catalog.command(text)
	if err != nil {
		return nil, err
	}
	if cmd.skillPath != "" {
		// Codex app-server does not implement the terminal UI's /commands.
		// Send a native, enabled skill chosen by the user, not a path from text.
		return []map[string]string{
			{"type": "text", "text": strings.TrimPrefix(text, "/")},
			{"type": "skill", "name": strings.TrimPrefix(cmd.Name, "$"), "path": cmd.skillPath},
		}, nil
	}
	return []map[string]string{{"type": "text", "text": text}}, nil
}

func (t *piTurn) commands(ctx context.Context) []Command {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	var result struct{ Commands []Command }
	if t.call(ctx, "get_commands", nil, &result) != nil {
		return nil
	}
	return commands(result.Commands)
}

func (s *ocServer) commands(ctx context.Context) []Command {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	// Decode metadata only, never expand templates or run shell substitutions.
	var result struct{ Data []Command }
	if s.call(ctx, "GET", "/command"+s.location, nil, &result) != nil {
		return nil
	}
	return commands(result.Data)
}
