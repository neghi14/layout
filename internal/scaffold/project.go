package scaffold

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Project describes an existing project created by layout init.
type Project struct {
	Dest       string
	Name       string
	ModulePath string
	App        string
	EnvPrefix  string
}

var envAddrRE = regexp.MustCompile(`env:"([A-Z][A-Z0-9_]*)ADDR"`)

// DetectProject finds the single app under server/apps and reads its metadata.
func DetectProject(dest string) (Project, error) {
	if dest == "" {
		dest = "."
	}
	abs, err := filepath.Abs(dest)
	if err != nil {
		return Project{}, err
	}
	appsDir := filepath.Join(abs, "server", "apps")
	entries, err := os.ReadDir(appsDir)
	if err != nil {
		return Project{}, fmt.Errorf("not a layout project (no server/apps): %w", err)
	}
	app := ""
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(appsDir, e.Name(), "go.mod")); err != nil {
			continue
		}
		if app != "" {
			return Project{}, errors.New("multiple apps under server/apps; expected exactly one")
		}
		app = e.Name()
	}
	if app == "" {
		return Project{}, errors.New("no application module found under server/apps/<app>")
	}

	gomod, err := os.ReadFile(filepath.Join(appsDir, app, "go.mod"))
	if err != nil {
		return Project{}, err
	}
	firstLine, _, _ := strings.Cut(string(gomod), "\n")
	modulePath, ok := strings.CutPrefix(strings.TrimSpace(firstLine), "module ")
	suffix := "/server/apps/" + app
	if !ok || !strings.HasSuffix(modulePath, suffix) {
		return Project{}, fmt.Errorf("unexpected module path in server/apps/%s/go.mod: %q", app, modulePath)
	}
	modulePath = strings.TrimSuffix(modulePath, suffix)

	envPrefix := strings.ToUpper(app) + "_"
	if cfg, err := os.ReadFile(filepath.Join(appsDir, app, "config", "config.go")); err == nil {
		if m := envAddrRE.FindSubmatch(cfg); len(m) > 1 {
			envPrefix = string(m[1])
		}
	}
	name := app
	if readme, err := os.ReadFile(filepath.Join(abs, "README.md")); err == nil {
		line, _, _ := strings.Cut(string(readme), "\n")
		if title := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "# ")); title != "" && strings.HasPrefix(strings.TrimSpace(line), "# ") {
			name = title
		}
	}
	return Project{
		Dest:       abs,
		Name:       name,
		ModulePath: modulePath,
		App:        app,
		EnvPrefix:  envPrefix,
	}, nil
}

func (p Project) renderData() renderData {
	return renderData{
		ProjectName: p.Name,
		ModulePath:  p.ModulePath,
		App:         p.App,
		EnvPrefix:   p.EnvPrefix,
	}
}

// newResult seeds a Result from the detected project.
func (p Project) newResult() *Result {
	return &Result{Dest: p.Dest, Name: p.Name, App: p.App, EnvPrefix: p.EnvPrefix}
}

// newWriter returns a write callback matching Run's semantics: create
// directories, never overwrite existing files, and record what happened.
func (p Project) newWriter(log func(string, ...any), result *Result) func(string, []byte) error {
	return func(rel string, content []byte) error {
		full := filepath.Join(p.Dest, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		created, err := writeExclusive(full, content)
		if err != nil {
			return err
		}
		if !created {
			log("skip (exists): %s\n", full)
			result.Skipped = append(result.Skipped, rel)
			return nil
		}
		result.Written = append(result.Written, rel)
		return nil
	}
}

func addToGoWork(dest, entry string) (bool, error) {
	path := filepath.Join(dest, "server", "go.work")
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	s := string(b)
	if strings.Contains(s, "\t"+entry+"\n") {
		return false, nil
	}
	idx := strings.LastIndex(s, "\n)")
	if idx < 0 {
		return false, fmt.Errorf("unexpected server/go.work format: missing closing )")
	}
	s = s[:idx+1] + "\t" + entry + "\n" + s[idx+1:]
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

func appendToFile(path, block string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out := strings.TrimRight(string(b), "\n") + "\n\n" + strings.TrimSpace(block) + "\n"
	return os.WriteFile(path, []byte(out), 0o644)
}
