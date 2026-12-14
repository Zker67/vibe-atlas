package mcp

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/Zker67/vibe-atlas/internal/store"
)

// world is what one tool call reads of the organizations and projects.
type world struct {
	b        Backend
	orgList  []store.Org
	orgs     map[int64]store.Org
	projects []store.Project
	byID     map[int64]store.Project
	modules  map[int64]map[int64]string // project → module → name
}

func load(b Backend) (*world, error) {
	orgs, err := b.Orgs()
	if err != nil {
		return nil, err
	}
	projects, err := b.Projects()
	if err != nil {
		return nil, err
	}
	w := &world{b: b, orgList: orgs, orgs: map[int64]store.Org{}, projects: projects,
		byID: map[int64]store.Project{}, modules: map[int64]map[int64]string{}}
	for _, o := range orgs {
		w.orgs[o.ID] = o
	}
	for _, p := range projects {
		w.byID[p.ID] = p
	}
	return w, nil
}

// where is 组织 › 项目 for the project with id.
func (w *world) where(projectID int64) string {
	p := w.byID[projectID]
	return w.orgs[p.OrgID].Name + " › " + p.Name
}

// moduleNames maps the modules of a project to their names.
func (w *world) moduleNames(projectID int64) map[int64]string {
	if m, ok := w.modules[projectID]; ok {
		return m
	}
	m := map[int64]string{}
	if mods, err := w.b.Modules(projectID); err == nil {
		for _, x := range mods {
			m[x.ID] = x.Name
		}
	}
	w.modules[projectID] = m
	return m
}

func (w *world) item(it store.Item, withWhere bool) ItemView {
	v := itemView(it, w.moduleNames(it.ProjectID))
	if withWhere {
		v.Where = w.where(it.ProjectID)
	}
	return v
}

// line is it as a line of a list, with 组织 › 项目 in lists across
// projects.
func (w *world) line(it store.Item, withWhere bool) ItemLine {
	v := itemLine(it, w.moduleNames(it.ProjectID))
	if withWhere {
		v.Where = w.where(it.ProjectID)
	}
	return v
}

func (w *world) project(p store.Project) ProjectView { return projectView(p, w.orgs) }

// org finds an organization by id or name; "" is the one open in the main
// window.
func (w *world) org(ref string) (store.Org, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		if o, ok := w.orgs[w.b.CurrentOrgID()]; ok {
			return o, nil
		}
		return w.orgs[store.PersonalOrg], nil
	}
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		if o, ok := w.orgs[id]; ok {
			return o, nil
		}
	}
	for _, o := range w.orgList {
		if strings.EqualFold(o.Name, ref) {
			return o, nil
		}
	}
	names := make([]string, len(w.orgList))
	for i, o := range w.orgList {
		names[i] = o.Name
	}
	return store.Org{}, fmt.Errorf("找不到组织「%s」。现有的组织：%s", ref, strings.Join(names, "、"))
}

// findProject finds a project by id, by name (ignoring the case of Latin
// letters), or by a path in its folder. An explicit organization always
// constrains the result. Only the aliases 杂务 and chores default to the
// open organization: a renamed chores project can share another's name.
func (w *world) findProject(ref, org string) (store.Project, error) {
	ref = strings.TrimSpace(ref)
	org = strings.TrimSpace(org)
	if ref == "" {
		return store.Project{}, fmt.Errorf("请指定项目：id、名称或项目文件夹里的路径")
	}
	alias := ref == "杂务" || strings.EqualFold(ref, "chores")
	var target store.Org
	if org != "" || alias {
		o, err := w.org(org)
		if err != nil {
			return store.Project{}, err
		}
		target = o
	}
	check := func(p store.Project) (store.Project, error) {
		if target.ID != 0 && p.OrgID != target.ID {
			return store.Project{}, fmt.Errorf("项目「%s」不属于组织「%s」", p.Name, target.Name)
		}
		return p, nil
	}
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		if p, ok := w.byID[id]; ok {
			return check(p)
		}
		return store.Project{}, fmt.Errorf("找不到 id 为 %d 的项目", id)
	}
	var match store.Project
	for _, p := range w.projects {
		if target.ID != 0 && p.OrgID != target.ID {
			continue
		}
		if alias && p.Kind == store.KindChores {
			return p, nil
		}
		if strings.EqualFold(p.Name, ref) {
			if match.ID != 0 {
				return store.Project{}, fmt.Errorf("多个组织有名为「%s」的项目或杂务，请指定组织或使用项目 ID", ref)
			}
			match = p
		}
	}
	if match.ID != 0 {
		return match, nil
	}
	if looksLikePath(ref) {
		if p, ok := w.projectAt(ref); ok {
			return check(p)
		}
		return store.Project{}, fmt.Errorf("没有项目绑定了包含「%s」的文件夹", ref)
	}
	if target.ID != 0 {
		return store.Project{}, fmt.Errorf("组织「%s」里找不到项目「%s」", target.Name, ref)
	}
	return store.Project{}, fmt.Errorf("找不到项目「%s」。相近的项目：%s", ref, strings.Join(w.near(ref), "、"))
}

// near lists up to three project names like ref.
func (w *world) near(ref string) []string {
	low := strings.ToLower(ref)
	var close, rest []string
	for _, p := range w.projects {
		if p.Kind == store.KindChores {
			continue
		}
		n := strings.ToLower(p.Name)
		if strings.Contains(n, low) || strings.Contains(low, n) || sharesRune(n, low) {
			close = append(close, p.Name)
		} else {
			rest = append(rest, p.Name)
		}
	}
	out := append(close, rest...)
	if len(out) > 3 {
		out = out[:3]
	}
	if len(out) == 0 {
		return []string{"（还没有项目）"}
	}
	return out
}

func sharesRune(a, b string) bool {
	for _, r := range a {
		if r > 127 && strings.ContainsRune(b, r) {
			return true
		}
	}
	return false
}

func looksLikePath(s string) bool {
	return filepath.IsAbs(s) || strings.ContainsAny(s, `/\`)
}

// projectAt finds the project whose folder is path or holds it, the
// deepest when folders nest.
func (w *world) projectAt(path string) (store.Project, bool) {
	target := normPath(path)
	if target == "" {
		return store.Project{}, false
	}
	var best store.Project
	bestLen := -1
	for _, p := range w.projects {
		if p.FolderPath == "" {
			continue
		}
		folder := normPath(p.FolderPath)
		if folder == "" || !(target == folder || strings.HasPrefix(target, folder+"/")) {
			continue
		}
		if len(folder) > bestLen {
			best, bestLen = p, len(folder)
		}
	}
	return best, bestLen >= 0
}

// normPath makes a path comparable: cleaned, with forward slashes, no
// trailing slash, and lower case where the file system ignores case.
func normPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(filepath.Clean(p), `\`, "/")
	p = strings.TrimRight(p, "/")
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		p = strings.ToLower(p)
	}
	return p
}
