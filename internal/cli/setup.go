package cli

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// Setup is the state displayed in Settings. It is independent of data
// access, so a user can remove the integration after switching access off.
type Setup struct {
	Program       string        `json:"program"`
	Available     bool          `json:"available"`
	OnPath        bool          `json:"onPath"`
	PathSupported bool          `json:"pathSupported"`
	PathProblem   string        `json:"pathProblem"`
	Conflict      string        `json:"conflict"`
	Skills        []SkillStatus `json:"skills"`
}

type SkillStatus struct {
	Target string `json:"target"`
	Path   string `json:"path"`
	// missing, current, update, or protected (foreign, edited or unreadable).
	State   string `json:"state"`
	Problem string `json:"problem"`
}

func Entry() string { return entry }

func launcher(resources string) string {
	name := "vibe-atlas"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(resources, "bin", name)
}

func Inspect(resources string) (Setup, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Setup{}, err
	}
	program := launcher(resources)
	st := Setup{Program: program, PathSupported: runtime.GOOS == "windows"}
	info, err := os.Lstat(program)
	st.Available = err == nil && info.Mode().IsRegular()
	if st.PathSupported {
		path, err := userPath()
		if err != nil {
			st.PathProblem = err.Error()
		} else {
			st.OnPath = hasDir(path, filepath.Dir(program))
		}
	}
	if found, err := exec.LookPath("vibe-atlas"); err == nil {
		if !sameDir(found, program) {
			st.Conflict = found
		} else if !st.PathSupported {
			st.OnPath = true
		}
	}
	for _, target := range []string{"codex", "claude"} {
		path, err := skillPath(home, target)
		if err != nil {
			return Setup{}, err
		}
		st.Skills = append(st.Skills, inspectSkill(target, path))
	}
	return st, nil
}

var setupMu sync.Mutex

// Change accepts only built-in destinations. A web view cannot supply a
// path, a command, or the contents of a file to install.
func Change(resources, target string, install bool) error {
	setupMu.Lock()
	defer setupMu.Unlock()
	if target == "path" {
		program := launcher(resources)
		if info, err := os.Lstat(program); install && (err != nil || !info.Mode().IsRegular()) {
			return errors.New("未找到随应用提供的 bin/vibe-atlas，请检查安装目录")
		}
		return changeUserPath(filepath.Dir(program), install)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path, err := skillPath(home, target)
	if err != nil {
		return err
	}
	return changeSkill(target, path, install)
}

func skillPath(home, target string) (string, error) {
	var base string
	switch target {
	case "codex":
		// Codex discovers personal Agent Skills in the shared .agents folder.
		base = filepath.Join(home, ".agents")
	case "claude":
		base = os.Getenv("CLAUDE_CONFIG_DIR")
		if base == "" {
			base = filepath.Join(home, ".claude")
		}
	default:
		return "", errors.New("不支持这个 Skill 安装目标")
	}
	if !filepath.IsAbs(base) {
		return "", errors.New("Skill 配置目录必须是绝对路径")
	}
	return filepath.Join(base, "skills", "vibe-atlas", "SKILL.md"), nil
}

// Include the hash of the exact installed body in the same file. A later
// version can recognize an unchanged older install without a second file
// that could get out of sync.
func managedSkill(body string) string {
	return body + fmt.Sprintf("\n<!-- vibe-atlas-managed %x -->\n", sha256.Sum256([]byte(body)))
}

func inspectSkill(target, path string) SkillStatus {
	st := SkillStatus{Target: target, Path: path, State: "protected"}
	dir := filepath.Dir(path)
	if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
		st.Problem = "同名目录是链接或文件，已保留原样"
		return st
	}
	info, err := os.Lstat(path)
	switch {
	case os.IsNotExist(err):
		st.State = "missing"
		return st
	case err != nil:
		st.Problem = err.Error()
		return st
	case !info.Mode().IsRegular() || info.Size() > 1<<20:
		st.Problem = "已有同名文件或链接，已保留原样"
		return st
	}
	data, err := os.ReadFile(path)
	if err != nil {
		st.Problem = err.Error()
		return st
	}
	i := bytes.LastIndex(data, []byte("\n<!-- vibe-atlas-managed "))
	switch {
	case i < 0 || managedSkill(string(data[:i])) != string(data):
		st.Problem = "已有自定义或改过的 SKILL.md，已保留原样"
	case string(data[:i]) != entry:
		st.State = "update"
	default:
		st.State = "current"
	}
	return st
}

func changeSkill(target, path string, install bool) error {
	state := inspectSkill(target, path)
	if state.Problem != "" {
		return errors.New(state.Problem)
	}
	dir := filepath.Dir(path)
	if !install {
		if state.State == "missing" {
			return nil
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		_ = os.Remove(dir) // Only succeeds if the directory is empty.
		return nil
	}
	if state.State == "current" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".skill-*.tmp")
	if err != nil {
		return err
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	_, err = io.WriteString(file, managedSkill(entry))
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if state.State == "missing" {
		// No overwrite even if another installer created the file meanwhile.
		return os.Link(tmp, path)
	}
	if inspectSkill(target, path).State != "update" {
		return errors.New("Skill 刚刚有变化，请刷新后再试")
	}
	return os.Rename(tmp, path)
}

func sameDir(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func hasDir(path, dir string) bool {
	for _, part := range filepath.SplitList(path) {
		if part != "" && sameDir(part, dir) {
			return true
		}
	}
	return false
}

// Change just this installation's bin directory. Preserve the spelling,
// order and variable references of the user's other entries.
func editPath(path, dir string, install bool) (string, error) {
	sep := string(os.PathListSeparator)
	if !filepath.IsAbs(dir) || strings.ContainsAny(dir, sep+"\"\r\n%") {
		return "", errors.New("这个安装位置不能安全地加入 PATH，请用完整命令路径")
	}
	if install {
		if hasDir(path, dir) {
			return path, nil
		}
		if path == "" {
			return dir, nil
		}
		return path + sep + dir, nil
	}
	parts := strings.Split(path, sep)
	for i, part := range parts {
		if sameDir(strings.Trim(part, "\""), dir) {
			return strings.Join(append(parts[:i], parts[i+1:]...), sep), nil
		}
	}
	return path, nil
}
