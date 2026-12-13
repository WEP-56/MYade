package agent

import (
	"context"
	"errors"
)

// OpenConsultant deliberately bypasses ConfigFromEnv and the host MCP
// catalog: a worker never receives the parent's tools or runtime ID.
func OpenConsultant(ctx context.Context, id, cwd string) (Session, error) {
	if id != Codex && id != Claude {
		return nil, errors.New("不支持此只读协作目标")
	}
	exe, err := Resolve(id)
	if err != nil {
		return nil, err
	}
	p, _ := Lookup(id)
	return p.Driver.Open(ctx, Config{Executable: exe, Cwd: cwd, consult: true, env: map[string]string{
		"MYADE_MCP_SERVERS": "", "MYADE_SESSION_PORT": "", "MYADE_SESSION_PROVIDER": "", "MYADE_SESSION_KEY": "",
	}})
}
