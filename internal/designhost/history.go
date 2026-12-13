package designhost

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	vettaui "myade/design-vetta"
)

var objectID = regexp.MustCompile(`^[0-9a-f]{40}$`)

type historyRequest struct {
	Cmd              string `json:"cmd"`
	Dir              string `json:"dir"`
	Title            string `json:"title,omitempty"`
	SHA              string `json:"sha,omitempty"`
	Filepath         string `json:"filepath,omitempty"`
	Limit            int    `json:"limit,omitempty"`
	Out              string `json:"out,omitempty"`
	From             string `json:"from,omitempty"`
	SkipManifestOnly bool   `json:"skipManifestOnly,omitempty"`
}

func validatePack(path string) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	var sum uint64
	for _, f := range z.File {
		if !fs.ValidPath(f.Name) || strings.ContainsAny(f.Name, `\:`) || !filepath.IsLocal(filepath.FromSlash(f.Name)) ||
			!f.Mode().IsRegular() || f.UncompressedSize64 > 64<<20 {
			return errScope
		}
		sum += f.UncompressedSize64
		if sum > 192<<20 {
			return errors.New("历史包过大")
		}
	}
	return nil
}

func (h *Host) history(ctx context.Context, dir string, args json.RawMessage) (any, error) {
	h.historyMu.Lock()
	defer h.historyMu.Unlock()
	var req historyRequest
	if err := json.Unmarshal(args, &req); err != nil {
		return nil, err
	}
	req.Dir = dir
	if len(req.Title) > 4096 || len(req.Filepath) > 4096 || strings.ContainsAny(dir, "*") {
		return nil, errScope
	}
	if _, err := h.scope(filepath.Join(dir, ".history"), false); err != nil {
		return nil, err
	}
	switch req.Cmd {
	case "init", "status", "commit":
	case "log":
		req.Limit = min(1000, max(0, req.Limit))
	case "show", "restore", "checkout":
		if !objectID.MatchString(req.SHA) || req.Cmd == "show" && !filepath.IsLocal(req.Filepath) {
			return nil, errScope
		}
	case "pack", "unpack":
		pack := filepath.Join(dir, ".history-pack.zip")
		if _, err := h.scope(pack, false); err != nil {
			return nil, err
		}
		if req.Cmd == "pack" {
			req.Out = pack
		} else {
			req.From = pack
			if err := validatePack(pack); err != nil {
				return nil, err
			}
		}
	default:
		return nil, errScope
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	runner := vettaui.History()
	file := filepath.Join(h.dir, fmt.Sprintf("history-%x.mjs", sha256.Sum256(runner)))
	if _, err = os.Stat(file); errors.Is(err, os.ErrNotExist) {
		r, err := os.OpenRoot(h.dir)
		if err != nil {
			return nil, err
		}
		err = writeFile(r, filepath.Base(file), runner, false)
		r.Close()
		if err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	// Restrict the bundled runner to one design even when restoring an external
	// pack. Node 20 / early 22 used the older spelling for the permission flag.
	var output []byte
	for _, flag := range []string{"--permission", "--experimental-permission"} {
		cmd, cmdErr := nodeCmd(ctx, dir, flag, "--allow-fs-read="+file, "--allow-fs-read="+dir, "--allow-fs-write="+dir, file, string(payload))
		if cmdErr != nil {
			return nil, cmdErr
		}
		output, err = run(cmd)
		if err == nil || !strings.Contains(err.Error(), "bad option: --permission") {
			break
		}
	}
	var status struct {
		OK    bool
		Error string
	}
	if json.Unmarshal(output, &status) != nil {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("版本管理未返回有效数据")
	}
	if !status.OK {
		return nil, errors.New(status.Error)
	}
	return json.RawMessage(output), nil
}
