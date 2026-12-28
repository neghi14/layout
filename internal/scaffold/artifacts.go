package scaffold

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// DomainSpec lists domain artifacts to generate inside one module.
type DomainSpec struct {
	Aggregate string
	Entity    string
	VO        string
	Error     string
	ErrorKind string
}

var errorKinds = map[string]string{
	"invalid":           "ErrorKindInvalid",
	"unauthorized":      "ErrorKindUnauthorized",
	"forbidden":         "ErrorKindForbidden",
	"not_found":         "ErrorKindNotFound",
	"conflict":          "ErrorKindConflict",
	"rate_limited":      "ErrorKindRateLimited",
	"payload_too_large": "ErrorKindPayloadTooLarge",
}

var goNameRE = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)

func snakeCase(s string) string {
	runes := []rune(s)
	var b strings.Builder
	for i, r := range runes {
		if unicode.IsUpper(r) {
			if i > 0 && (unicode.IsLower(runes[i-1]) || (i+1 < len(runes) && unicode.IsLower(runes[i+1]))) {
				b.WriteByte('_')
			}
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func resolveModule(dest, spec string) (Project, moduleView, error) {
	mods, err := ParseModules(spec)
	if err != nil {
		return Project{}, moduleView{}, err
	}
	if len(mods) != 1 {
		return Project{}, moduleView{}, fmt.Errorf("module %q must be one context/module pair", spec)
	}
	p, err := DetectProject(dest)
	if err != nil {
		return Project{}, moduleView{}, err
	}
	dir := filepath.Join(p.Dest, "server", "apps", p.App, "modules", mods[0].Context, mods[0].Name)
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return Project{}, moduleView{}, fmt.Errorf("module %s/%s not found in project (run `layout add module %s/%s` first)", mods[0].Context, mods[0].Name, mods[0].Context, mods[0].Name)
	}
	return p, moduleViewFor(mods[0]), nil
}

func artifactWriter(p Project, res *Result, log io.Writer) func(rel, content string) error {
	w := p.newWriter(func(format string, args ...any) { fmt.Fprintf(log, format, args...) }, res)
	return func(rel, content string) error { return w(rel, []byte(content)) }
}

func validateName(kind, name string) error {
	if !goNameRE.MatchString(name) {
		return fmt.Errorf("invalid %s name %q (use an exported Go identifier, e.g. Order)", kind, name)
	}
	return nil
}

func declaredNames(src []byte) []string {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, 0)
	if err != nil {
		return nil
	}
	var names []string
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					names = append(names, s.Name.Name)
				case *ast.ValueSpec:
					for _, n := range s.Names {
						names = append(names, n.Name)
					}
				}
			}
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name != nil {
				names = append(names, d.Name.Name)
			}
		}
	}
	return names
}

func existingDeclaredNames(dir string) (map[string]string, error) {
	names := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return names, nil
		}
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		for _, name := range declaredNames(src) {
			names[name] = e.Name()
		}
	}
	return names, nil
}

// AddDomain generates domain artifacts inside an existing module. An aggregate
// expands to its aggregate root, <Name>Entity, Err<Name> and <Name>Event.
// All artifacts are validated for conflicts before any file is written.
func AddDomain(dest, module string, spec DomainSpec, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if spec.Aggregate == "" && spec.Entity == "" && spec.VO == "" && spec.Error == "" {
		return nil, fmt.Errorf("choose at least one of --aggregate, --entity, --vo or --error")
	}
	if spec.ErrorKind != "" && spec.Aggregate == "" && spec.Error == "" {
		return nil, fmt.Errorf("--kind requires --error or --aggregate")
	}
	kind := spec.ErrorKind
	if kind == "" {
		kind = "invalid"
	}
	kindConst, ok := errorKinds[kind]
	if !ok {
		return nil, fmt.Errorf("invalid --kind %q (use invalid, unauthorized, forbidden, not_found, conflict, rate_limited or payload_too_large)", kind)
	}
	p, view, err := resolveModule(dest, module)
	if err != nil {
		return nil, err
	}
	res := p.newResult()
	write := artifactWriter(p, res, log)
	base := fmt.Sprintf("server/apps/%s/modules/%s/%s/internal/domain/", p.App, view.Context, view.Name)
	domainDir := filepath.Join(p.Dest, filepath.FromSlash(base))

	type artifact struct {
		file    string
		content string
		kind    string
		name    string
	}
	var planned []artifact
	plannedFiles := map[string]bool{}
	plan := func(file, content, kind, name string) {
		if plannedFiles[file] {
			return
		}
		plannedFiles[file] = true
		planned = append(planned, artifact{file: file, content: content, kind: kind, name: name})
	}

	writeAggregate := func(name string) error {
		if err := validateName("aggregate", name); err != nil {
			return err
		}
		content := fmt.Sprintf(`package domain

// %[1]s is an aggregate root in the %[2]s/%[3]s module.
type %[1]s struct {
	ID string
}

// New%[1]s creates a new %[1]s aggregate.
func New%[1]s(id string) *%[1]s {
	return &%[1]s{ID: id}
}
`, name, view.Context, view.Name)
		plan("aggregate_"+snakeCase(name)+".go", content, "aggregate", name)
		return nil
	}
	writeEntity := func(name string, failIfExists bool) error {
		baseName := strings.TrimSuffix(name, "Entity")
		if err := validateName("entity", baseName); err != nil {
			return err
		}
		entityName := baseName + "Entity"
		file := "entity_" + snakeCase(baseName) + ".go"
		if failIfExists {
			if plannedFiles[file] {
				return fmt.Errorf("entity %s already exists in %s", entityName, file)
			}
			if _, err := os.Stat(filepath.Join(domainDir, file)); err == nil {
				return fmt.Errorf("entity %s already exists in %s", entityName, file)
			} else if !os.IsNotExist(err) {
				return err
			}
		}
		content := fmt.Sprintf(`package domain

// %[1]s is an entity in the %[2]s/%[3]s module.
type %[1]s struct {
	ID string
}

// New%[1]s creates a new %[1]s.
func New%[1]s(id string) *%[1]s {
	return &%[1]s{ID: id}
}
`, entityName, view.Context, view.Name)
		plan(file, content, "entity", entityName)
		return nil
	}
	writeVO := func(name string) error {
		if err := validateName("vo", name); err != nil {
			return err
		}
		content := fmt.Sprintf(`package domain

// %[1]s is a value object in the %[2]s/%[3]s module.
type %[1]s struct {
	value string
}

// New%[1]s creates a %[1]s from its raw value.
func New%[1]s(value string) %[1]s {
	return %[1]s{value: value}
}

// Value returns the wrapped value.
func (v %[1]s) Value() string { return v.value }
`, name, view.Context, view.Name)
		plan("vo_"+snakeCase(name)+".go", content, "vo", name)
		return nil
	}
	writeError := func(name string) error {
		if err := validateName("error", name); err != nil {
			return err
		}
		baseName := strings.TrimPrefix(name, "Err")
		errName := "Err" + baseName
		code := snakeCase(baseName)
		message := strings.ReplaceAll(code, "_", " ")
		content := fmt.Sprintf(`package domain

import "%s/server/libs/shared/kernel"

// %s is a domain error in the %s/%s module.
var %s = kernel.DomainError{
	Code:    "%s",
	Kind:    kernel.%s,
	Message: "%s",
}
`, p.ModulePath, errName, view.Context, view.Name, errName, code, kindConst, message)
		plan("error_"+snakeCase(baseName)+".go", content, "error", name)
		return nil
	}
	writeEvent := func(name, stem string) error {
		if err := validateName("event", name); err != nil {
			return err
		}
		eventName := snakeCase(name)
		content := fmt.Sprintf(`package domain

// %[1]s is a domain event in the %[2]s/%[3]s module.
type %[1]s struct{}

// Name returns the event name.
func (%[1]s) Name() string { return "%[4]s" }
`, name, view.Context, view.Name, eventName)
		plan("event_"+snakeCase(stem)+".go", content, "event", name)
		return nil
	}

	if spec.Aggregate != "" {
		name := spec.Aggregate
		if err := writeAggregate(name); err != nil {
			return res, err
		}
		if err := writeEntity(name, false); err != nil {
			return res, err
		}
		if err := writeError("Err" + name); err != nil {
			return res, err
		}
		if err := writeEvent(name+"Event", name); err != nil {
			return res, err
		}
	}
	if spec.Entity != "" {
		if err := writeEntity(spec.Entity, true); err != nil {
			return res, err
		}
	}
	if spec.VO != "" {
		if err := writeVO(spec.VO); err != nil {
			return res, err
		}
	}
	if spec.Error != "" {
		if err := writeError(spec.Error); err != nil {
			return res, err
		}
	}

	existing, err := existingDeclaredNames(domainDir)
	if err != nil {
		return nil, err
	}
	newNames := map[string]string{}
	for _, a := range planned {
		full := filepath.Join(domainDir, filepath.FromSlash(a.file))
		if _, err := os.Stat(full); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		for _, ident := range declaredNames([]byte(a.content)) {
			if other, ok := existing[ident]; ok {
				return nil, fmt.Errorf("%s %s conflicts with existing declaration in %s", a.kind, ident, other)
			}
			if other, ok := newNames[ident]; ok {
				return nil, fmt.Errorf("%s %s conflicts with declaration in %s", a.kind, ident, other)
			}
			newNames[ident] = a.file
		}
	}
	for _, a := range planned {
		if err := write(base+a.file, a.content); err != nil {
			return res, err
		}
	}
	return res, nil
}

// AddUsecase generates an application usecase inside an existing module.
func AddUsecase(dest, module, name string, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if err := validateName("usecase", name); err != nil {
		return nil, err
	}
	p, view, err := resolveModule(dest, module)
	if err != nil {
		return nil, err
	}
	res := p.newResult()
	write := artifactWriter(p, res, log)
	content := fmt.Sprintf(`package usecase

import "context"

// %[1]sInput is the input for the %[1]s usecase.
type %[1]sInput struct{}

// %[1]sOutput is the output for the %[1]s usecase.
type %[1]sOutput struct{}

// %[1]s is an application usecase in the %[2]s/%[3]s module.
type %[1]s struct{}

// New%[1]s constructs the %[1]s usecase.
func New%[1]s() *%[1]s {
	return &%[1]s{}
}

// Execute runs the %[1]s usecase.
func (u *%[1]s) Execute(ctx context.Context, input %[1]sInput) (%[1]sOutput, error) {
	return %[1]sOutput{}, nil
}
`, name, view.Context, view.Name)
	rel := fmt.Sprintf("server/apps/%s/modules/%s/%s/internal/application/usecase/%s.go", p.App, view.Context, view.Name, snakeCase(name))
	if err := write(rel, content); err != nil {
		return res, err
	}
	return res, nil
}

// AddPort generates an application port inside an existing module.
func AddPort(dest, module, name string, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if err := validateName("port", name); err != nil {
		return nil, err
	}
	p, view, err := resolveModule(dest, module)
	if err != nil {
		return nil, err
	}
	res := p.newResult()
	write := artifactWriter(p, res, log)
	content := fmt.Sprintf(`package ports

// %[1]s is an application port in the %[2]s/%[3]s module.
// Adapters implement this interface and are injected in module Setup.
type %[1]s interface{}
`, name, view.Context, view.Name)
	rel := fmt.Sprintf("server/apps/%s/modules/%s/%s/internal/application/ports/%s.go", p.App, view.Context, view.Name, snakeCase(name))
	if err := write(rel, content); err != nil {
		return res, err
	}
	return res, nil
}

// AddPortACL generates the module's ACL port file. When name is empty, the file
// contains only the package declaration.
func AddPortACL(dest, module, name string, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if name != "" {
		if err := validateName("acl port", name); err != nil {
			return nil, err
		}
	}
	p, view, err := resolveModule(dest, module)
	if err != nil {
		return nil, err
	}
	rel := fmt.Sprintf("server/apps/%s/modules/%s/%s/internal/application/ports/acl.go", p.App, view.Context, view.Name)
	if _, err := os.Stat(filepath.Join(p.Dest, filepath.FromSlash(rel))); err == nil {
		return nil, fmt.Errorf("acl port already exists in %s", rel)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	res := p.newResult()
	write := artifactWriter(p, res, log)
	content := "package ports\n"
	if name != "" {
		content = fmt.Sprintf(`package ports

// %[1]s is an ACL port in the %[2]s/%[3]s module.
type %[1]s interface{}
`, name, view.Context, view.Name)
	}
	if err := write(rel, content); err != nil {
		return res, err
	}
	return res, nil
}

// AddContractService generates an exported service contract inside an existing module.
func AddContractService(dest, module, name string, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if err := validateName("contract service", name); err != nil {
		return nil, err
	}
	p, view, err := resolveModule(dest, module)
	if err != nil {
		return nil, err
	}
	res := p.newResult()
	write := artifactWriter(p, res, log)
	content := fmt.Sprintf(`package service

// %[1]s is the service contract exported by the %[2]s/%[3]s module.
type %[1]s interface{}
`, name, view.Context, view.Name)
	rel := fmt.Sprintf("server/apps/%s/modules/%s/%s/contracts/service/%s.go", p.App, view.Context, view.Name, snakeCase(name))
	if err := write(rel, content); err != nil {
		return res, err
	}
	return res, nil
}

// AddContractDTO generates an exported contract DTO inside an existing module.
func AddContractDTO(dest, module, name string, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if err := validateName("contract dto", name); err != nil {
		return nil, err
	}
	p, view, err := resolveModule(dest, module)
	if err != nil {
		return nil, err
	}
	res := p.newResult()
	write := artifactWriter(p, res, log)
	content := fmt.Sprintf(`package dto

// %[1]s is a contract data transfer object exported by the %[2]s/%[3]s module.
type %[1]s struct{}
`, name, view.Context, view.Name)
	rel := fmt.Sprintf("server/apps/%s/modules/%s/%s/contracts/dto/%s.go", p.App, view.Context, view.Name, snakeCase(name))
	if err := write(rel, content); err != nil {
		return res, err
	}
	return res, nil
}

// AddContractEvent generates an integration event contract inside an existing module.
func AddContractEvent(dest, module, name string, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if err := validateName("contract event", name); err != nil {
		return nil, err
	}
	p, view, err := resolveModule(dest, module)
	if err != nil {
		return nil, err
	}
	res := p.newResult()
	write := artifactWriter(p, res, log)
	content := fmt.Sprintf(`package events

// %[1]s is an integration event published by the %[2]s/%[3]s module.
type %[1]s struct{}

// Name returns the integration event name.
func (%[1]s) Name() string { return "%[4]s" }

// Payload returns the integration event payload.
func (%[1]s) Payload() map[string]any { return map[string]any{} }
`, name, view.Context, view.Name, snakeCase(name))
	rel := fmt.Sprintf("server/apps/%s/modules/%s/%s/contracts/events/%s.go", p.App, view.Context, view.Name, snakeCase(name))
	if err := write(rel, content); err != nil {
		return res, err
	}
	return res, nil
}

// AddDTO generates an application DTO inside an existing module.
func AddDTO(dest, module, name string, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if err := validateName("dto", name); err != nil {
		return nil, err
	}
	p, view, err := resolveModule(dest, module)
	if err != nil {
		return nil, err
	}
	res := p.newResult()
	write := artifactWriter(p, res, log)
	content := fmt.Sprintf(`package dto

// %[1]s is an application data transfer object in the %[2]s/%[3]s module.
type %[1]s struct{}
`, name, view.Context, view.Name)
	rel := fmt.Sprintf("server/apps/%s/modules/%s/%s/internal/application/dto/%s.go", p.App, view.Context, view.Name, snakeCase(name))
	if err := write(rel, content); err != nil {
		return res, err
	}
	return res, nil
}
