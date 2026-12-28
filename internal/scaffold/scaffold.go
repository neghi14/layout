// Package scaffold copies the standard project arrangement into a target
// directory without overwriting existing files.
package scaffold

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"
	"unicode"
)

var nameRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Module is one bounded-context module under modules/<Context>/<Name>.
type Module struct {
	Context string
	Name    string
}

// Options describes one scaffold run.
type Options struct {
	Dest       string
	Name       string
	ModulePath string
	App        string
	Modules    []Module
	API        bool
	MCP        bool
	SeedAdmin  bool
	SDKGo      bool
	SDKTS      bool
	SkipVerify bool
}

// Result reports what Run wrote or skipped.
type Result struct {
	Dest      string
	Name      string
	App       string
	EnvPrefix string
	Written   []string
	Skipped   []string
}

// ParseModules parses a comma-separated list of context/module pairs.
func ParseModules(list string) ([]Module, error) {
	parts := strings.Split(list, ",")
	modules := make([]Module, 0, len(parts))
	for _, raw := range parts {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return nil, fmt.Errorf("empty module entry in %q", list)
		}
		contextName, moduleName, ok := strings.Cut(raw, "/")
		if !ok || contextName == "" || moduleName == "" || strings.Contains(moduleName, "/") {
			return nil, fmt.Errorf("module %q must be written as context/module", raw)
		}
		if !nameRE.MatchString(contextName) {
			return nil, fmt.Errorf("invalid context name %q (lowercase letters, digits, underscores; start with a letter)", contextName)
		}
		if !nameRE.MatchString(moduleName) {
			return nil, fmt.Errorf("invalid module name %q (lowercase letters, digits, underscores; start with a letter)", moduleName)
		}
		modules = append(modules, Module{Context: contextName, Name: moduleName})
	}
	return modules, nil
}

// ParseSDKs parses the --sdk list: none, go, ts or go,ts.
func ParseSDKs(list string) (goSDK, tsSDK bool, err error) {
	list = strings.ToLower(strings.TrimSpace(list))
	if list == "" || list == "none" {
		return false, false, nil
	}
	for _, raw := range strings.Split(list, ",") {
		switch strings.TrimSpace(raw) {
		case "go":
			goSDK = true
		case "ts":
			tsSDK = true
		default:
			return false, false, fmt.Errorf("invalid --sdk value %q (use none, go, ts or go,ts)", list)
		}
	}
	return goSDK, tsSDK, nil
}

type moduleView struct {
	Context  string
	Name     string
	Field    string
	CfgAlias string
	ModAlias string
	Var      string
	EnvName  string
}

type renderData struct {
	ProjectName string
	ModulePath  string
	App         string
	EnvPrefix   string
	API         bool
	MCP         bool
	SeedAdmin   bool
	SDKGo       bool
	SDKTS       bool
	DevCount    int
	Modules     []moduleView
	Contexts    []string
}

func (d renderData) ModulesByContext(ctx string) []moduleView {
	out := make([]moduleView, 0, len(d.Modules))
	for _, m := range d.Modules {
		if m.Context == ctx {
			out = append(out, m)
		}
	}
	return out
}

type moduleTemplateData struct {
	renderData
	Module moduleView
}

func title(name string) string {
	var b strings.Builder
	for _, part := range strings.Split(name, "_") {
		if part == "" {
			continue
		}
		r := []rune(part)
		r[0] = unicode.ToUpper(r[0])
		b.WriteString(string(r))
	}
	return b.String()
}

func lowerFirst(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	r[0] = unicode.ToLower(r[0])
	return string(r)
}

func slug(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	s := strings.TrimLeft(b.String(), "0123456789_")
	if s == "" {
		return "app"
	}
	return s
}

func substitute(s string, d renderData) string {
	return strings.NewReplacer(
		"__MODULE_PATH__", d.ModulePath,
		"__PROJECT_NAME__", d.ProjectName,
		"__APP__", d.App,
		"__ENV_PREFIX__", d.EnvPrefix,
	).Replace(s)
}

func renderTemplate(name string, text string, data any) ([]byte, error) {
	tmpl, err := template.New(name).Parse(text)
	if err != nil {
		return nil, fmt.Errorf("parse template %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("render template %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

func normalize(opts Options) (Options, renderData, error) {
	if opts.Dest == "" {
		opts.Dest = "."
	}
	if strings.TrimSpace(opts.Name) == "" {
		abs, err := filepath.Abs(opts.Dest)
		if err != nil {
			return opts, renderData{}, err
		}
		opts.Name = filepath.Base(abs)
	}
	opts.Name = strings.TrimSpace(opts.Name)
	if strings.TrimSpace(opts.ModulePath) == "" {
		return opts, renderData{}, errors.New("module path is required")
	}
	opts.ModulePath = strings.TrimSpace(opts.ModulePath)
	if strings.ContainsAny(opts.ModulePath, " \t\n") || strings.HasSuffix(opts.ModulePath, "/") {
		return opts, renderData{}, fmt.Errorf("invalid module path %q", opts.ModulePath)
	}
	if opts.App == "" {
		opts.App = slug(opts.Name)
	}
	if !nameRE.MatchString(opts.App) {
		return opts, renderData{}, fmt.Errorf("invalid app name %q (lowercase letters, digits, underscores; start with a letter)", opts.App)
	}
	if len(opts.Modules) == 0 {
		opts.Modules = []Module{{Context: "core", Name: "core"}}
	}
	reserved := map[string]bool{"Addr": true, "APIAddr": true, "MCPAddr": true, "DatabaseURL": true, "Env": true}
	seen := map[string]bool{}
	contexts := make([]string, 0)
	contextSeen := map[string]bool{}
	views := make([]moduleView, 0, len(opts.Modules))
	for _, m := range opts.Modules {
		if !nameRE.MatchString(m.Context) {
			return opts, renderData{}, fmt.Errorf("invalid context name %q", m.Context)
		}
		if !nameRE.MatchString(m.Name) {
			return opts, renderData{}, fmt.Errorf("invalid module name %q", m.Name)
		}
		if seen[m.Name] {
			return opts, renderData{}, fmt.Errorf("duplicate module name %q across contexts", m.Name)
		}
		seen[m.Name] = true
		field := title(m.Name)
		if reserved[field] {
			return opts, renderData{}, fmt.Errorf("module name %q conflicts with a config field; rename it", m.Name)
		}
		if !contextSeen[m.Context] {
			contextSeen[m.Context] = true
			contexts = append(contexts, m.Context)
		}
		views = append(views, moduleViewFor(m))
	}
	envPrefix := strings.ToUpper(opts.App) + "_"
	devCount := 2
	if opts.API {
		devCount++
	}
	if opts.MCP {
		devCount++
	}
	data := renderData{
		ProjectName: opts.Name,
		ModulePath:  opts.ModulePath,
		App:         opts.App,
		EnvPrefix:   envPrefix,
		API:         opts.API,
		MCP:         opts.MCP,
		SeedAdmin:   opts.SeedAdmin,
		SDKGo:       opts.SDKGo,
		SDKTS:       opts.SDKTS,
		DevCount:    devCount,
		Modules:     views,
		Contexts:    contexts,
	}
	return opts, data, nil
}

// Run scaffolds the arrangement into opts.Dest. Existing files are skipped and
// reported to log; nothing is overwritten.
func Run(templateFS fs.FS, opts Options, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	opts, data, err := normalize(opts)
	if err != nil {
		return nil, err
	}
	result := &Result{Dest: opts.Dest, Name: opts.Name, App: opts.App, EnvPrefix: data.EnvPrefix}
	write := func(rel string, content []byte) error {
		full := filepath.Join(opts.Dest, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		created, err := writeExclusive(full, content)
		if err != nil {
			return err
		}
		if !created {
			fmt.Fprintf(log, "skip (exists): %s\n", full)
			result.Skipped = append(result.Skipped, rel)
			return nil
		}
		result.Written = append(result.Written, rel)
		return nil
	}

	err = fs.WalkDir(templateFS, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel := p
		var target string
		if strings.HasPrefix(rel, "server/libs/mcpx/") && !opts.MCP {
			return nil
		}
		switch {
		case strings.HasPrefix(rel, "docs/"):
			target = rel
		case strings.HasPrefix(rel, "root/"):
			sub := strings.TrimPrefix(rel, "root/")
			if sub == "env.example.tmpl" {
				sub = ".env.example.tmpl"
			} else if sub == "env.example.gtmpl" {
				sub = ".env.example.gtmpl"
			}
			target = sub
		case strings.HasPrefix(rel, "sdk/"):
			sub := strings.TrimPrefix(rel, "sdk/")
			switch {
			case sub == "README.md":
				if !opts.SDKGo && !opts.SDKTS {
					return nil
				}
			case strings.HasPrefix(sub, "go/"):
				if !opts.SDKGo {
					return nil
				}
			case strings.HasPrefix(sub, "ts/"):
				if !opts.SDKTS {
					return nil
				}
			}
			target = "sdk/" + sub
		case strings.HasPrefix(rel, "server/apps/app/"):
			sub := strings.TrimPrefix(rel, "server/apps/app/")
			if strings.HasPrefix(sub, "cmd/api/") && !opts.API {
				return nil
			}
			if strings.HasPrefix(sub, "cmd/mcp/") && !opts.MCP {
				return nil
			}
			if strings.HasPrefix(sub, "cmd/seedadmin/") && !opts.SeedAdmin {
				return nil
			}
			target = "server/apps/" + opts.App + "/" + sub
		case strings.HasPrefix(rel, "server/"):
			target = rel
		default:
			return nil
		}
		render := strings.HasSuffix(target, ".gtmpl")
		if render {
			target = strings.TrimSuffix(target, ".gtmpl")
		} else if strings.HasSuffix(target, ".tmpl") {
			target = strings.TrimSuffix(target, ".tmpl")
		}

		raw, err := fs.ReadFile(templateFS, rel)
		if err != nil {
			return err
		}
		var content []byte
		if render {
			content, err = renderTemplate(rel, substitute(string(raw), data), data)
			if err != nil {
				return err
			}
		} else {
			content = []byte(substitute(string(raw), data))
		}
		return write(target, content)
	})
	if err != nil {
		return result, err
	}

	libs, err := libDirs(templateFS, opts)
	if err != nil {
		return result, err
	}

	var goWork strings.Builder
	goWork.WriteString("go 1.27.0\n\nuse (\n")
	fmt.Fprintf(&goWork, "\t./apps/%s\n", opts.App)
	for _, lib := range libs {
		fmt.Fprintf(&goWork, "\t./libs/%s\n", lib)
	}
	goWork.WriteString(")\n")
	if err := write("server/go.work", []byte(goWork.String())); err != nil {
		return result, err
	}

	sqlc := fmt.Sprintf("# One sqlc block per module, generated into\n# apps/%s/modules/<context>/<module>/internal/adapter/postgres/queries.\nversion: \"2\"\nsql: []\n", opts.App)
	if err := write("server/sqlc.yaml", []byte(sqlc)); err != nil {
		return result, err
	}

	for _, mod := range data.Modules {
		if err := writeModuleSkeleton(write, data, mod); err != nil {
			return result, err
		}
	}
	for _, ctx := range data.Contexts {
		if err := write("server/resources/migrations/"+ctx+"/.gitkeep", nil); err != nil {
			return result, err
		}
	}

	placeholders := []string{
		fmt.Sprintf("server/apps/%s/cmd/console/handlers/.gitkeep", opts.App),
		fmt.Sprintf("server/apps/%s/cmd/runtime/events/.gitkeep", opts.App),
		fmt.Sprintf("server/apps/%s/cmd/runtime/worker/.gitkeep", opts.App),
	}
	if opts.API {
		placeholders = append(placeholders, fmt.Sprintf("server/apps/%s/cmd/api/handlers/.gitkeep", opts.App))
	}
	if opts.MCP {
		placeholders = append(placeholders, fmt.Sprintf("server/apps/%s/cmd/mcp/handlers/.gitkeep", opts.App))
	}
	for _, rel := range placeholders {
		if err := write(rel, nil); err != nil {
			return result, err
		}
	}

	if !opts.SkipVerify {
		if err := verify(opts, libs, log); err != nil {
			return result, err
		}
	}
	return result, nil
}

func moduleViewFor(m Module) moduleView {
	field := title(m.Name)
	return moduleView{
		Context:  m.Context,
		Name:     m.Name,
		Field:    field,
		CfgAlias: m.Name + "config",
		ModAlias: m.Name + "module",
		Var:      lowerFirst(field) + "Module",
		EnvName:  strings.ToUpper(m.Name),
	}
}

var moduleSources = map[string]string{
	"module.go": `package {{.Module.Name}}

import (
	"{{.ModulePath}}/server/apps/{{.App}}/modules/{{.Module.Context}}/{{.Module.Name}}/config"
	"{{.ModulePath}}/server/libs/shared/module"
)

// Capabilities aggregates the service contracts published by this module.
type Capabilities struct{}

// Module wires this bounded-context module into the application bootstrap.
// Inject cross-module contracts with Connect* methods before Setup runs.
type Module struct {
	cfg *config.Config
}

func New(cfg *config.Config) *Module { return &Module{cfg: cfg} }

func (m *Module) Name() string { return "{{.Module.Name}}" }

func (m *Module) Capabilities() *Capabilities { return &Capabilities{} }

func (m *Module) Setup(ctx *module.Context) error { return nil }

var _ module.Module = (*Module)(nil)
`,
	"config/config.go": `// Package config holds the {{.Module.Name}} module configuration read from
// {{.EnvPrefix}}{{.Module.EnvName}}_* environment variables.
package config

// Config is the {{.Module.Name}} module configuration.
type Config struct{}
`,
}

func writeModuleSkeleton(write func(rel string, content []byte) error, data renderData, mod moduleView) error {
	base := fmt.Sprintf("server/apps/%s/modules/%s/%s", data.App, mod.Context, mod.Name)
	tmplData := moduleTemplateData{renderData: data, Module: mod}
	for _, name := range []string{"module.go", "config/config.go"} {
		content, err := renderTemplate(name, moduleSources[name], tmplData)
		if err != nil {
			return err
		}
		if err := write(base+"/"+name, content); err != nil {
			return err
		}
	}
	for _, dir := range []string{
		"contracts/dto", "contracts/events", "contracts/service",
		"internal/domain",
		"internal/application/dto", "internal/application/ports", "internal/application/usecase",
		"internal/adapter",
	} {
		if err := write(base+"/"+dir+"/.gitkeep", nil); err != nil {
			return err
		}
	}
	return write(fmt.Sprintf("server/resources/queries/%s/%s/.gitkeep", mod.Context, mod.Name), nil)
}

func libDirs(templateFS fs.FS, opts Options) ([]string, error) {
	entries, err := fs.ReadDir(templateFS, "server/libs")
	if err != nil {
		return nil, err
	}
	libs := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if e.Name() == "mcpx" && !opts.MCP {
			continue
		}
		libs = append(libs, e.Name())
	}
	slices.Sort(libs)
	return libs, nil
}

// writeExclusive creates path with O_EXCL so existing files are never
// overwritten, even if another process creates one after we start.
func writeExclusive(path string, content []byte) (bool, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return false, nil
		}
		return false, err
	}
	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return false, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return false, err
	}
	return true, nil
}

func goBinary(log io.Writer) (string, error) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		fmt.Fprintln(log, "warning: go not found; skipped verification")
		return "", err
	}
	return goBin, nil
}

func runGoChecks(goBin, dir string, standalone bool, log io.Writer) error {
	for _, args := range [][]string{{"build", "./..."}, {"test", "./..."}} {
		cmd := exec.Command(goBin, args...)
		cmd.Dir = dir
		cmd.Stdout = log
		cmd.Stderr = log
		if standalone {
			cmd.Env = append(os.Environ(), "GOWORK=off")
		}
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("go %s in %s: %w", strings.Join(args, " "), dir, err)
		}
	}
	return nil
}

func verify(opts Options, libs []string, log io.Writer) error {
	goBin, err := goBinary(log)
	if err != nil {
		return nil
	}
	dirs := []string{filepath.Join(opts.Dest, "server", "apps", opts.App)}
	for _, lib := range libs {
		dirs = append(dirs, filepath.Join(opts.Dest, "server", "libs", lib))
	}
	if opts.SDKGo {
		dirs = append(dirs, filepath.Join(opts.Dest, "sdk", "go"))
	}
	sdkDir := filepath.Join(opts.Dest, "sdk", "go")
	for _, dir := range dirs {
		if err := runGoChecks(goBin, dir, dir == sdkDir, log); err != nil {
			return err
		}
	}
	fmt.Fprintln(log, "verified: every module builds and all tests pass")
	return nil
}
