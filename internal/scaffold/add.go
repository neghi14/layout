package scaffold

import (
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// AddModule creates a new context/module in an existing project and wires it
// into the app config and bootstrap.
func AddModule(dest string, mod Module, skipVerify bool, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	p, err := DetectProject(dest)
	if err != nil {
		return nil, err
	}
	if !nameRE.MatchString(mod.Context) {
		return nil, fmt.Errorf("invalid context name %q (lowercase letters, digits, underscores; start with a letter)", mod.Context)
	}
	if !nameRE.MatchString(mod.Name) {
		return nil, fmt.Errorf("invalid module name %q (lowercase letters, digits, underscores; start with a letter)", mod.Name)
	}
	reserved := map[string]bool{"Addr": true, "APIAddr": true, "MCPAddr": true, "DatabaseURL": true, "Env": true}
	if reserved[title(mod.Name)] {
		return nil, fmt.Errorf("module name %q conflicts with a config field; rename it", mod.Name)
	}
	existing, err := existingModules(filepath.Join(p.Dest, "server", "apps", p.App))
	if err != nil {
		return nil, err
	}
	for _, m := range existing {
		if m.Name == mod.Name {
			return nil, fmt.Errorf("module %q already exists at %s/%s", mod.Name, m.Context, m.Name)
		}
	}
	view := moduleViewFor(mod)
	data := p.renderData()
	res := p.newResult()
	write := p.newWriter(func(format string, args ...any) { fmt.Fprintf(log, format, args...) }, res)

	appDir := filepath.Join(p.Dest, "server", "apps", p.App)
	configPath := filepath.Join(appDir, "config", "config.go")
	bootstrapPath := filepath.Join(appDir, "internal", "bootstrap", "bootstrap.go")
	configSrc, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}
	configOut, err := patchConfig(string(configSrc), configPath, data, view)
	if err != nil {
		return nil, err
	}
	bootstrapSrc, err := os.ReadFile(bootstrapPath)
	if err != nil {
		return nil, err
	}
	bootstrapOut, err := patchBootstrap(string(bootstrapSrc), bootstrapPath, data, view)
	if err != nil {
		return nil, err
	}

	if err := writeModuleSkeleton(write, data, view); err != nil {
		return res, err
	}
	if err := write("server/resources/migrations/"+mod.Context+"/.gitkeep", nil); err != nil {
		return res, err
	}
	if err := os.WriteFile(configPath, configOut, 0o644); err != nil {
		return res, err
	}
	if err := os.WriteFile(bootstrapPath, bootstrapOut, 0o644); err != nil {
		return res, err
	}
	if !updateContextMap(filepath.Join(p.Dest, "docs", "CONTEXT_MAP.MD"), mod.Context, mod.Name) {
		fmt.Fprintf(log, "warning: could not update docs/CONTEXT_MAP.MD for module %s/%s\n", mod.Context, mod.Name)
	}
	if !addMigrateContext(filepath.Join(p.Dest, "mise.toml"), mod.Context, p.EnvPrefix) {
		fmt.Fprintf(log, "warning: could not update mise.toml migrate task for context %s; add it manually\n", mod.Context)
	}

	if !skipVerify {
		if err := verifyDir(appDir, false, log); err != nil {
			return res, err
		}
	}
	return res, nil
}

func existingModules(appDir string) ([]Module, error) {
	modulesDir := filepath.Join(appDir, "modules")
	contexts, err := os.ReadDir(modulesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Module
	for _, c := range contexts {
		if !c.IsDir() {
			continue
		}
		mods, err := os.ReadDir(filepath.Join(modulesDir, c.Name()))
		if err != nil {
			return nil, err
		}
		for _, m := range mods {
			if m.IsDir() {
				out = append(out, Module{Context: c.Name(), Name: m.Name()})
			}
		}
	}
	return out, nil
}

func patchConfig(src, path string, data renderData, mod moduleView) ([]byte, error) {
	s := src
	importLine := fmt.Sprintf("\t%s \"%s/server/apps/%s/modules/%s/%s/config\"", mod.CfgAlias, data.ModulePath, data.App, mod.Context, mod.Name)
	if !strings.Contains(s, importLine) {
		start := strings.Index(s, "import (")
		if start < 0 {
			return nil, fmt.Errorf("%s: import block not found", path)
		}
		rel := strings.Index(s[start:], "\n)")
		if rel < 0 {
			return nil, fmt.Errorf("%s: import block is not closed", path)
		}
		pos := start + rel
		s = s[:pos] + "\n" + importLine + s[pos:]
	}
	fieldLine := fmt.Sprintf("\t%s %s.Config", mod.Field, mod.CfgAlias)
	if !strings.Contains(s, fieldLine) {
		anchor := fmt.Sprintf("env:\"%sENV\"", data.EnvPrefix)
		idx := strings.Index(s, anchor)
		if idx < 0 {
			return nil, fmt.Errorf("%s: Env field anchor not found", path)
		}
		rel := strings.Index(s[idx:], "\n")
		if rel < 0 {
			return nil, fmt.Errorf("%s: Env field line is not terminated", path)
		}
		pos := idx + rel + 1
		s = s[:pos] + fieldLine + "\n" + s[pos:]
	}
	out, err := format.Source([]byte(s))
	if err != nil {
		return nil, fmt.Errorf("format %s: %w", path, err)
	}
	return out, nil
}

func patchBootstrap(src, path string, data renderData, mod moduleView) ([]byte, error) {
	s := src
	importLine := fmt.Sprintf("\t%s \"%s/server/apps/%s/modules/%s/%s\"", mod.ModAlias, data.ModulePath, data.App, mod.Context, mod.Name)
	if !strings.Contains(s, importLine) {
		start := strings.Index(s, "import (")
		if start < 0 {
			return nil, fmt.Errorf("%s: import block not found", path)
		}
		rel := strings.Index(s[start:], "\n)")
		if rel < 0 {
			return nil, fmt.Errorf("%s: import block is not closed", path)
		}
		pos := start + rel
		s = s[:pos] + "\n" + importLine + s[pos:]
	}
	capLine := fmt.Sprintf("\t%s *%s.Capabilities", mod.Field, mod.ModAlias)
	if !strings.Contains(s, capLine) {
		anchor := "type Capabilities struct {\n"
		idx := strings.Index(s, anchor)
		if idx < 0 {
			return nil, fmt.Errorf("%s: Capabilities struct not found", path)
		}
		pos := idx + len(anchor)
		s = s[:pos] + capLine + "\n" + s[pos:]
	}
	ctorLine := fmt.Sprintf("\t%s := %s.New(&cfg.%s)", mod.Var, mod.ModAlias, mod.Field)
	if !strings.Contains(s, ctorLine) {
		anchor := "\tmodules := []module.Module{\n"
		idx := strings.Index(s, anchor)
		if idx < 0 {
			return nil, fmt.Errorf("%s: modules slice not found", path)
		}
		s = s[:idx] + ctorLine + "\n" + s[idx:]
	}
	sliceItem := fmt.Sprintf("\t\t%s,", mod.Var)
	if !strings.Contains(s, sliceItem) {
		idx := strings.Index(s, "\tmodules := []module.Module{\n")
		if idx < 0 {
			return nil, fmt.Errorf("%s: modules slice not found", path)
		}
		rel := strings.Index(s[idx:], "\n\t}\n")
		if rel < 0 {
			return nil, fmt.Errorf("%s: modules slice is not closed", path)
		}
		pos := idx + rel
		s = s[:pos] + "\n" + sliceItem + s[pos:]
	}
	capsEntry := fmt.Sprintf("\t\t%s: %s.Capabilities(),", mod.Field, mod.Var)
	if !strings.Contains(s, capsEntry) {
		idx := strings.Index(s, "\tb.caps = &Capabilities{\n")
		if idx < 0 {
			return nil, fmt.Errorf("%s: capabilities assignment not found", path)
		}
		rel := strings.Index(s[idx:], "\n\t}\n")
		if rel < 0 {
			return nil, fmt.Errorf("%s: capabilities assignment is not closed", path)
		}
		pos := idx + rel
		s = s[:pos] + "\n" + capsEntry + s[pos:]
	}
	out, err := format.Source([]byte(s))
	if err != nil {
		return nil, fmt.Errorf("format %s: %w", path, err)
	}
	return out, nil
}

func updateContextMap(path, ctx, mod string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	lines := strings.Split(string(b), "\n")
	entry := fmt.Sprintf("  - `%s/%s` — module", ctx, mod)
	for _, l := range lines {
		if l == entry {
			return true
		}
	}
	heading := fmt.Sprintf("- **%s**", ctx)
	for i, l := range lines {
		if l == heading {
			j := i + 1
			for j < len(lines) && strings.HasPrefix(lines[j], "  - ") {
				j++
			}
			lines = append(lines[:j], append([]string{entry}, lines[j:]...)...)
			return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644) == nil
		}
	}
	start := -1
	for i, l := range lines {
		if l == "## Contexts and modules" {
			start = i
			break
		}
	}
	if start < 0 {
		return false
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			end = i
			break
		}
	}
	insert := end
	for insert > start+1 && strings.TrimSpace(lines[insert-1]) == "" {
		insert--
	}
	newLines := append([]string{}, lines[:insert]...)
	newLines = append(newLines, heading, entry)
	if insert < len(lines) && strings.TrimSpace(lines[insert]) != "" {
		newLines = append(newLines, "")
	}
	newLines = append(newLines, lines[insert:]...)
	return os.WriteFile(path, []byte(strings.Join(newLines, "\n")), 0o644) == nil
}

func addMigrateContext(path, ctx, envPrefix string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	s := string(b)
	if strings.Contains(s, "migrations/"+ctx) {
		return true
	}
	taskIdx := strings.Index(s, "[tasks.migrate]")
	if taskIdx < 0 {
		return false
	}
	relRun := strings.Index(s[taskIdx:], "\nrun = \"")
	if relRun < 0 {
		return false
	}
	lineStart := taskIdx + relRun + len("\nrun = \"")
	relEnd := strings.Index(s[lineStart:], "\"\n")
	if relEnd < 0 {
		return false
	}
	end := lineStart + relEnd
	addition := fmt.Sprintf(" && goose -dir server/resources/migrations/%s -table %s_migrations postgres \\\"$%sDATABASE_URL\\\" up", ctx, ctx, envPrefix)
	s = s[:end] + addition + s[end:]
	return os.WriteFile(path, []byte(s), 0o644) == nil
}

// AddLib copies one shared library from the template into an existing project
// and registers it in server/go.work.
func AddLib(templateFS fs.FS, dest, name string, skipVerify bool, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if !nameRE.MatchString(name) {
		return nil, fmt.Errorf("invalid library name %q", name)
	}
	libs, err := AvailableLibs(templateFS)
	if err != nil {
		return nil, err
	}
	if !contains(libs, name) {
		return nil, fmt.Errorf("unknown library %q (available: %s)", name, strings.Join(libs, ", "))
	}
	p, err := DetectProject(dest)
	if err != nil {
		return nil, err
	}
	res := p.newResult()
	write := p.newWriter(func(format string, args ...any) { fmt.Fprintf(log, format, args...) }, res)
	if err := copyTemplateSubtree(templateFS, "server/libs/"+name, write, p.renderData()); err != nil {
		return res, err
	}
	added, err := addToGoWork(p.Dest, "./libs/"+name)
	if err != nil {
		return res, err
	}
	if added {
		fmt.Fprintf(log, "updated: server/go.work (+./libs/%s)\n", name)
	}
	if !skipVerify {
		if err := verifyDir(filepath.Join(p.Dest, "server", "libs", name), false, log); err != nil {
			return res, err
		}
	}
	return res, nil
}

// AddSDK copies the requested SDK skeletons into an existing project and adds
// matching mise tasks.
func AddSDK(templateFS fs.FS, dest string, goSDK, tsSDK bool, skipVerify bool, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if !goSDK && !tsSDK {
		return nil, fmt.Errorf("no SDK targets selected (use go, ts or go,ts)")
	}
	p, err := DetectProject(dest)
	if err != nil {
		return nil, err
	}
	res := p.newResult()
	write := p.newWriter(func(format string, args ...any) { fmt.Fprintf(log, format, args...) }, res)
	data := p.renderData()

	readme, err := fs.ReadFile(templateFS, "sdk/README.md")
	if err != nil {
		return res, err
	}
	if err := write("sdk/README.md", []byte(substitute(string(readme), data))); err != nil {
		return res, err
	}
	if goSDK {
		if err := copyTemplateSubtree(templateFS, "sdk/go", write, data); err != nil {
			return res, err
		}
	}
	if tsSDK {
		if err := copyTemplateSubtree(templateFS, "sdk/ts", write, data); err != nil {
			return res, err
		}
	}
	misePath := filepath.Join(p.Dest, "mise.toml")
	if b, err := os.ReadFile(misePath); err != nil {
		fmt.Fprintln(log, "warning: mise.toml not found; skipped SDK tasks")
	} else {
		s := string(b)
		if goSDK && !strings.Contains(s, `[tasks."sdk:go"]`) {
			if err := appendToFile(misePath, "[tasks.\"sdk:go\"]\ndescription = \"Build the Go SDK skeleton\"\nrun = \"cd sdk/go && go build ./...\""); err != nil {
				return res, err
			}
		}
		if tsSDK && !strings.Contains(s, `[tasks."sdk:ts"]`) {
			if err := appendToFile(misePath, "[tasks.\"sdk:ts\"]\ndescription = \"Type-check the TypeScript SDK skeleton\"\nrun = \"cd sdk/ts && pnpm install && pnpm typecheck\""); err != nil {
				return res, err
			}
		}
	}
	if !skipVerify && goSDK {
		if err := verifyDir(filepath.Join(p.Dest, "sdk", "go"), true, log); err != nil {
			return res, err
		}
	}
	return res, nil
}

func copyTemplateSubtree(templateFS fs.FS, sub string, write func(string, []byte) error, data renderData) error {
	return fs.WalkDir(templateFS, sub, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		target := p
		raw, err := fs.ReadFile(templateFS, p)
		if err != nil {
			return err
		}
		var content []byte
		switch {
		case strings.HasSuffix(p, ".gtmpl"):
			target = strings.TrimSuffix(p, ".gtmpl")
			content, err = renderTemplate(p, substitute(string(raw), data), data)
			if err != nil {
				return err
			}
		case strings.HasSuffix(p, ".tmpl"):
			target = strings.TrimSuffix(p, ".tmpl")
			content = []byte(substitute(string(raw), data))
		default:
			content = []byte(substitute(string(raw), data))
		}
		return write(target, content)
	})
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func verifyDir(dir string, standalone bool, log io.Writer) error {
	goBin, err := goBinary(log)
	if err != nil {
		return nil
	}
	return runGoChecks(goBin, dir, standalone, log)
}
