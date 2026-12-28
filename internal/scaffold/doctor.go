package scaffold

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// AvailableLibs lists every library shipped in the template.
func AvailableLibs(templateFS fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(templateFS, "server/libs")
	if err != nil {
		return nil, err
	}
	libs := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			libs = append(libs, e.Name())
		}
	}
	slices.Sort(libs)
	return libs, nil
}

// Doctor inspects an existing project and returns human-readable issues.
func Doctor(dest string) ([]string, error) {
	if dest == "" {
		dest = "."
	}
	p, err := DetectProject(dest)
	if err != nil {
		return []string{err.Error()}, nil
	}
	var issues []string
	add := func(format string, args ...any) {
		issues = append(issues, fmt.Sprintf(format, args...))
	}

	workPath := filepath.Join(p.Dest, "server", "go.work")
	workBytes, err := os.ReadFile(workPath)
	if err != nil {
		add("missing server/go.work")
	} else {
		work := string(workBytes)
		if !strings.Contains(work, "./apps/"+p.App) {
			add("server/go.work does not list ./apps/%s", p.App)
		}
		for _, line := range strings.Split(work, "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "./") {
				continue
			}
			if _, err := os.Stat(filepath.Join(p.Dest, "server", filepath.FromSlash(line))); err != nil {
				add("server/go.work lists missing directory %s", line)
			}
		}
		libEntries, err := os.ReadDir(filepath.Join(p.Dest, "server", "libs"))
		if err == nil {
			for _, e := range libEntries {
				if e.IsDir() && !strings.Contains(work, "./libs/"+e.Name()) {
					add("server/libs/%s is not listed in server/go.work", e.Name())
				}
			}
		}
	}

	appDir := filepath.Join(p.Dest, "server", "apps", p.App)
	for _, rel := range []string{
		"go.mod", "doc.go", "config/config.go", "internal/bootstrap/bootstrap.go",
		"cmd/console/main.go", "cmd/runtime/main.go", "cmd/specgen/main.go",
	} {
		if _, err := os.Stat(filepath.Join(appDir, filepath.FromSlash(rel))); err != nil {
			add("missing server/apps/%s/%s", p.App, rel)
		}
	}

	configSrc, _ := os.ReadFile(filepath.Join(appDir, "config", "config.go"))
	bootstrapSrc, _ := os.ReadFile(filepath.Join(appDir, "internal", "bootstrap", "bootstrap.go"))
	modules, err := existingModules(appDir)
	if err != nil {
		add("read modules: %v", err)
	}
	if len(modules) == 0 {
		add("no modules found under server/apps/%s/modules", p.App)
	}
	for _, mod := range modules {
		modDir := filepath.Join(appDir, "modules", mod.Context, mod.Name)
		for _, rel := range []string{"module.go", "config/config.go"} {
			if _, err := os.Stat(filepath.Join(modDir, filepath.FromSlash(rel))); err != nil {
				add("missing module file %s/%s/%s", mod.Context, mod.Name, rel)
			}
		}
		importBase := p.ModulePath + "/server/apps/" + p.App + "/modules/" + mod.Context + "/" + mod.Name
		if !strings.Contains(string(configSrc), importBase+"/config\"") {
			add("module %s/%s is not imported in app config/config.go", mod.Context, mod.Name)
		}
		if !strings.Contains(string(bootstrapSrc), "\""+importBase+"\"") {
			add("module %s/%s is not wired in internal/bootstrap/bootstrap.go", mod.Context, mod.Name)
		}
	}

	tokens := []string{"__MODULE_PATH__", "__PROJECT_NAME__", "__APP__", "__ENV_PREFIX__"}
	_ = filepath.WalkDir(p.Dest, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, "go.sum") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		if isBinary(b) {
			return nil
		}
		for _, token := range tokens {
			if strings.Contains(string(b), token) {
				rel, _ := filepath.Rel(p.Dest, path)
				add("%s contains unresolved token %s", filepath.ToSlash(rel), token)
			}
		}
		return nil
	})
	return issues, nil
}

func isBinary(b []byte) bool {
	for _, c := range b {
		if c == 0 {
			return true
		}
	}
	return false
}
