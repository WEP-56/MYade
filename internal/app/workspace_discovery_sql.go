package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"myade/internal/agent"
)

// Kettu's usage/readers/{opencode,antigravity}.ts provide the database
// layouts. Read ONLY directory fields, not titles, accounts or messages.
// Immutable URI avoids creating WAL/SHM files in a user's native store.
const workspaceSQLite = `
const {DatabaseSync}=require("node:sqlite");
const {pathToFileURL}=require("node:url");
const indexes=JSON.parse(require("node:fs").readFileSync(0,"utf8"));
const results=indexes.map(index=>{
 let db;
 try {
   const uri=pathToFileURL(index.path).href+"?mode=ro&immutable=1";
   db=new DatabaseSync(uri,{readOnly:true,allowExtension:false});
   db.exec("PRAGMA trusted_schema=OFF;PRAGMA temp_store=MEMORY;PRAGMA query_only=ON;PRAGMA cache_size=-512");
   const has=t=>db.prepare("SELECT 1 FROM sqlite_schema WHERE type='table' AND name=? AND sql LIKE 'CREATE TABLE%'").get(t);
   const [table,col]=index.agy?["conversation_summaries","workspace_uris"]:[has("session_v2")?"session_v2":"session","directory"];
   if(!has(table))return null;
   const found=new Set();
   let budget=128*1024;
   for(const {v} of db.prepare("SELECT substr("+col+",1,8193) AS v FROM "+table+" ORDER BY rowid DESC LIMIT 512").iterate()){
     if(typeof v!=="string" || !v || v.length>8192 || found.has(v))continue;
     budget-=Buffer.byteLength(JSON.stringify(v));
     if(budget<0)break;
     found.add(v);
     if(found.size>=129)break;
   }
   return [...found]
 } catch {return null}
 finally {db?.close()}
});
process.stdout.write(JSON.stringify(results));
`

type workspaceDB struct {
	Path string `json:"path"`
	Agy  bool   `json:"agy"`
}

func workspaceDatabases(ctx context.Context, home string, enabled map[string]bool, paths map[string][]string, notes map[string]string) {
	var indexes []workspaceDB
	add := func(id, path string) {
		if _, err := localWorkspaceInfo(path, false); err != nil {
			if !os.IsNotExist(err) {
				notes[id] = "无法读取本机目录索引，可手动添加"
			}
			return
		}
		indexes = append(indexes, workspaceDB{path, id == agent.Antigravity})
	}
	if enabled[agent.OpenCode] {
		db := os.Getenv("OPENCODE_DB")
		if db == "" {
			db = "opencode.db"
		}
		if db != ":memory:" {
			if filepath.IsLocal(db) {
				db = filepath.Join(workspaceRoot("XDG_DATA_HOME", filepath.Join(home, ".local", "share")), "opencode", db)
			}
			add(agent.OpenCode, db)
		}
	}
	if enabled[agent.Antigravity] {
		base := workspaceRoot("ANTIGRAVITY_GEMINI_DIR", filepath.Join(home, ".gemini"))
		for _, name := range []string{"antigravity-cli", "antigravity", "antigravity-ide", "antigravity-idea"} {
			add(agent.Antigravity, filepath.Join(base, name, "conversation_summaries.db"))
		}
		if len(indexes) == 0 || !indexes[len(indexes)-1].Agy {
			notes[agent.Antigravity] = "未找到本机工作区索引，可手动添加"
		}
	}
	if len(indexes) == 0 {
		return
	}
	results := readWorkspaceDBs(ctx, indexes)
	for i, index := range indexes {
		id := agent.OpenCode
		if index.Agy {
			id = agent.Antigravity
		}
		if len(results) != len(indexes) {
			notes[id] = "读取本机索引需要 Node.js 22.13+，也可手动添加"
			continue
		}
		if results[i] == nil {
			notes[id] = "目录索引不可用或版本不兼容，可手动添加"
			continue
		}
		for _, v := range results[i] {
			if len(paths[id]) > workspaceSourceLimit {
				break
			}
			if !index.Agy {
				paths[id] = append(paths[id], v)
				continue
			}
			paths[id] = append(paths[id], agyWorkspacePaths(v)...)
		}
	}
}

func readWorkspaceDBs(ctx context.Context, indexes []workspaceDB) [][]string {
	node, err := exec.LookPath("node")
	if err != nil || !workspaceLocalPath(node) || (runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(node), ".exe")) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2200*time.Millisecond)
	defer cancel()
	payload, _ := json.Marshal(indexes)
	cmd := exec.CommandContext(ctx, node, "--no-warnings", "--no-addons", "--input-type=commonjs", "-e", workspaceSQLite)
	cmd.Dir = filepath.Dir(node)
	cmd.Env = []string{"NO_COLOR=1"} // no NODE_OPTIONS, NODE_PATH or agent credentials
	cmd.Stdin = bytes.NewReader(payload)
	hideDiscoveryProcess(cmd)
	r, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(r, 1<<20))
	r.Close()
	var rows [][]string
	if cmd.Wait() != nil || err != nil || json.Unmarshal(data, &rows) != nil {
		return nil
	}
	return rows
}

func agyWorkspacePaths(raw string) []string {
	var uris, paths []string
	if json.Unmarshal([]byte(raw), &uris) != nil {
		var single string
		if json.Unmarshal([]byte(raw), &single) != nil {
			single = raw
		}
		uris = []string{single}
	}
	for _, uri := range uris {
		if filepath.IsAbs(uri) {
			paths = append(paths, uri)
			continue
		}
		u, err := url.Parse(uri)
		if err != nil || u.Scheme != "file" || u.Host != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
			continue
		}
		path := u.Path
		if runtime.GOOS == "windows" {
			path = strings.TrimPrefix(path, "/")
		}
		if filepath.IsAbs(path) {
			paths = append(paths, filepath.FromSlash(path))
		}
	}
	return paths
}
