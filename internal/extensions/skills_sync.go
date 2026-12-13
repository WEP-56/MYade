package extensions

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"
)

// Like Paseo, synchronize directory packages including scripts and references,
// but keep ownership records outside the provider tree. A third-party skill
// must not be able to declare itself MYade-owned. No implicit installs or
// polling. Only a deliberate repeat of the same operation updates a copy.
var skillWrites sync.Mutex

const (
	skillPackageEntries = 512
	skillPackageBytes   = 32 << 20
	skillPackageDepth   = 12
)

func skillLibrary() (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil || !skillLocal(cfg) {
		return "", errors.New("MYade 技能库不可用")
	}
	return filepath.Join(cfg, "MYade", "skills"), nil
}

func skillFolder(path string) (string, error) {
	if !skillLocal(path) || !strings.EqualFold(filepath.Base(path), skillManifest) {
		return "", errors.New("请选择本地技能目录或 SKILL.md")
	}
	dir := filepath.Dir(path)
	name := filepath.Base(dir)
	if !skillLocal(dir) || !skillSafeName(name) || strings.HasPrefix(name, ".") {
		return "", errors.New("技能文件夹名称不可用")
	}
	return dir, nil
}

// SkillTargetPath has no side effects; UI previews the exact manifest path.
// Empty cwd requests a user install. Nonempty cwd always means project-only.
func SkillTargetPath(skill Skill, providerID, cwd string) (string, error) {
	src, err := skillFolder(skill.Path)
	if err != nil {
		return "", err
	}
	scope := "user"
	if cwd != "" {
		scope = "project"
	} else {
		// A malformed override must not silently turn a provider-specific
		// install into a write in a shared compatibility directory.
		overrides := map[string]string{"pi": "PI_CODING_AGENT_DIR", "opencode": "OPENCODE_CONFIG_DIR", "claude-code": "CLAUDE_CONFIG_DIR"}
		if key := overrides[providerID]; key != "" {
			if d := os.Getenv(key); d != "" && !skillLocal(filepath.Clean(d)) {
				return "", fmt.Errorf("%s 不是本地绝对路径", key)
			}
		}
		if providerID == "opencode" && os.Getenv("OPENCODE_CONFIG_DIR") == "" {
			if d := os.Getenv("XDG_CONFIG_HOME"); d != "" && !skillLocal(filepath.Clean(d)) {
				return "", errors.New("XDG_CONFIG_HOME 不是本地绝对路径")
			}
		}
	}
	roots, _ := skillLocations(cwd)
	for _, r := range roots {
		if r.scope != scope {
			continue
		}
		for _, id := range r.agents {
			if id == providerID {
				return filepath.Join(r.dir, filepath.Base(src), skillManifest), nil
			}
		}
	}
	return "", errors.New("该 Agent 的技能目标目录不可用")
}

// ImportSkill accepts a user-selected skill directory or its SKILL.md. Only
// the private MYade library changes; provider installation is a separate act.
func ImportSkill(path string) (Skill, error) {
	skillWrites.Lock()
	defer skillWrites.Unlock()
	if !skillLocal(path) && !skillLocal(strings.TrimRight(path, string(filepath.Separator))) {
		return Skill{}, errors.New("请选择本地技能目录或 SKILL.md")
	}
	path = filepath.Clean(path)
	if !strings.EqualFold(filepath.Base(path), skillManifest) {
		path = filepath.Join(path, skillManifest)
	}
	src, err := skillFolder(path)
	if err != nil {
		return Skill{}, err
	}
	lib, err := skillLibrary()
	if err != nil {
		return Skill{}, err
	}
	folder := filepath.Base(src)
	if err = skillPublish(src, filepath.Join(lib, folder)); err != nil {
		return Skill{}, err
	}
	r, err := skillOpenDir(lib, false)
	if err != nil {
		return Skill{}, err
	}
	defer r.Close()
	return skillReadEntry(r, folder, skillLocation{dir: lib, scope: "myade"})
}

func SyncSkill(skill Skill, providerID, cwd string) error {
	skillWrites.Lock()
	defer skillWrites.Unlock()
	path, err := SkillTargetPath(skill, providerID, cwd)
	if err != nil {
		return err
	}
	if cwd != "" {
		project, err := skillOpenDir(cwd, false)
		if err != nil {
			return fmt.Errorf("项目目录不可用：%w", err)
		}
		project.Close()
	}
	return skillPublish(filepath.Dir(skill.Path), filepath.Dir(path))
}

type skillFile struct {
	path string
	mode os.FileMode
	data []byte
}

type skillPackage struct {
	files  []skillFile
	digest [sha256.Size]byte
}

// Bound work by total entries and bytes, not by what was read successfully.
// This path is only used on explicit import/sync; discovery never walks it.
func skillSnapshot(dir *os.Root) (skillPackage, error) {
	var b skillPackage
	h := sha256.New()
	left := int64(skillPackageBytes)
	meta, err := dir.Lstat(skillManifest)
	if err != nil || skillLink(meta) || !meta.Mode().IsRegular() {
		return skillPackage{}, errors.New("请选择含普通 SKILL.md 文件的技能目录")
	}
	manifest := false
	var visit func(*os.Root, string, int) error
	visit = func(r *os.Root, prefix string, depth int) error {
		if depth > skillPackageDepth {
			return errors.New("技能目录嵌套过深")
		}
		entries, err := skillDirEntries(r, skillPackageEntries-len(b.files))
		if err != nil {
			return err
		}
		for _, e := range entries {
			if len(b.files) >= skillPackageEntries {
				return errors.New("技能目录超过 512 个条目")
			}
			name := e.Name()
			if !skillSafeName(name) {
				return errors.New("技能包中有不可用的文件名")
			}
			relative := filepath.Join(prefix, name)
			info, err := r.Lstat(name)
			if err != nil {
				return err
			}
			if skillLink(info) || (!info.IsDir() && !info.Mode().IsRegular()) {
				return fmt.Errorf("不复制链接或特殊文件：%s", relative)
			}
			lower := strings.ToLower(name)
			if lower == ".git" || lower == ".env" || lower == ".ssh" || lower == "node_modules" || (strings.HasPrefix(lower, ".env.") && lower != ".env.example") {
				return fmt.Errorf("请只选择技能目录，不要包含 %s", name)
			}
			item := skillFile{path: relative, mode: info.Mode()}
			fmt.Fprintf(h, "%q:%d:", relative, info.Mode())
			if info.IsDir() {
				b.files = append(b.files, item)
				sub, err := r.OpenRoot(name)
				if err != nil {
					return err
				}
				err = visit(sub, relative, depth+1)
				sub.Close()
				if err != nil {
					return err
				}
				continue
			}
			if info.Size() > left {
				return errors.New("技能包不能超过 32 MiB")
			}
			f, err := r.Open(name)
			if err != nil {
				return err
			}
			item.data, err = io.ReadAll(io.LimitReader(f, left+1))
			f.Close()
			if err != nil {
				return err
			}
			if int64(len(item.data)) != info.Size() {
				return errors.New("技能文件在读取过程中发生变化，请重试")
			}
			left -= int64(len(item.data))
			if relative == skillManifest {
				if !utf8.Valid(item.data) || len(bytes.TrimSpace(item.data)) == 0 || bytes.IndexByte(item.data, 0) >= 0 {
					return errors.New("SKILL.md 必须是非空 UTF-8 文本")
				}
				manifest = true
			}
			fmt.Fprintf(h, "%d:", len(item.data))
			h.Write(item.data)
			b.files = append(b.files, item)
		}
		return nil
	}
	if err := visit(dir, "", 0); err != nil {
		return skillPackage{}, err
	}
	if !manifest {
		return skillPackage{}, errors.New("此目录缺少 SKILL.md")
	}
	copy(b.digest[:], h.Sum(nil))
	return b, nil
}

func skillReadPackage(path string) (skillPackage, error) {
	r, err := skillOpenDir(path, false)
	if err != nil {
		return skillPackage{}, err
	}
	defer r.Close()
	return skillSnapshot(r)
}

func (bundle skillPackage) stage(dst *os.Root) error {
	for _, item := range bundle.files {
		if item.mode.IsDir() {
			if err := dst.Mkdir(item.path, 0700); err != nil {
				return err
			}
			continue
		}
		f, err := dst.OpenFile(item.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600|item.mode.Perm()&0100)
		if err != nil {
			return err
		}
		_, writeErr := f.Write(item.data)
		if err = errors.Join(writeErr, f.Close()); err != nil {
			return err
		}
	}
	return nil
}

func skillContains(path, child string) bool {
	rel, err := filepath.Rel(path, child)
	return err == nil && filepath.IsLocal(rel)
}

func skillPublish(src, dst string) error {
	bundle, err := skillReadPackage(src)
	if err != nil {
		return fmt.Errorf("无法读取技能包：%w", err)
	}
	if src == dst {
		return nil
	}
	if skillContains(src, dst) || skillContains(dst, src) {
		return errors.New("源目录与目标目录不能相互嵌套")
	}
	parent, err := skillOpenDir(filepath.Dir(dst), true)
	if err != nil {
		return err
	}
	defer parent.Close()
	folder := filepath.Base(dst)
	lib, err := skillLibrary()
	if err != nil {
		return err
	}
	ledger, err := skillOpenDir(filepath.Join(filepath.Dir(lib), "skill-sync"), true)
	if err != nil {
		return err
	}
	defer ledger.Close()
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(dst)))
	stamp := func(snapshot skillPackage) string {
		return fmt.Sprintf("1:%x:%x", sha256.Sum256([]byte(src)), snapshot.digest)
	}
	prev, statErr := parent.Lstat(folder)
	replace := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	var prior string
	if replace {
		conflict := fmt.Errorf("目标已有独立技能或本地修改，未覆盖：%s", dst)
		if skillLink(prev) || !prev.IsDir() {
			return conflict
		}
		receipt, err := ledger.Lstat(key)
		if err != nil || skillLink(receipt) || !receipt.Mode().IsRegular() || receipt.Size() > 256 {
			return conflict
		}
		record, err := ledger.ReadFile(key)
		if err != nil {
			return err
		}
		prior = string(record)
		if !strings.HasPrefix(prior, fmt.Sprintf("1:%x:", sha256.Sum256([]byte(src)))) {
			return conflict
		}
	}
	// Publish a fully written, validated directory, never a partial skill.
	tmp := ".myade-stage-" + rand.Text()
	if err := parent.Mkdir(tmp, 0700); err != nil {
		return err
	}
	defer parent.RemoveAll(tmp)
	stage, err := parent.OpenRoot(tmp)
	if err != nil {
		return err
	}
	err = bundle.stage(stage)
	stage.Close()
	if err != nil {
		return err
	}
	// Read the staged copy: mode bits and directory metadata differ by platform.
	fresh, err := skillReadPackage(filepath.Join(filepath.Dir(dst), tmp))
	if err != nil {
		return err
	}
	if replace {
		old, err := skillReadPackage(dst)
		if err != nil {
			return err
		}
		if stamp(old) != prior {
			return fmt.Errorf("目标有本地修改，未覆盖：%s", dst)
		}
		if old.digest == fresh.digest {
			return nil
		}
	}
	if err := ledger.WriteFile(tmp, []byte(stamp(fresh)), 0600); err != nil {
		return err
	}
	defer ledger.Remove(tmp)
	backup := ".myade-previous-" + rand.Text()
	if replace {
		if err := parent.Rename(folder, backup); err != nil {
			return err
		}
		// A local editor may have saved just before the rename. Recheck the
		// exact old directory before discarding anything it contains.
		old, err := skillReadPackage(filepath.Join(filepath.Dir(dst), backup))
		if err != nil || stamp(old) != prior {
			return errors.Join(errors.New("目标发生变化，未覆盖"), parent.Rename(backup, folder))
		}
	}
	if err := parent.Rename(tmp, folder); err != nil {
		if replace {
			return errors.Join(err, parent.Rename(backup, folder))
		}
		return err
	}
	if err := ledger.Rename(tmp, key); err != nil {
		if undo := parent.Rename(folder, tmp); undo != nil {
			return errors.Join(err, undo)
		}
		if replace {
			return errors.Join(err, parent.Rename(backup, folder))
		}
		return err
	}
	if replace {
		return parent.RemoveAll(backup)
	}
	return nil
}
