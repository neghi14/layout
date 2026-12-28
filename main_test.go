package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neghi14/layout/internal/scaffold"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestScaffoldDefaults(t *testing.T) {
	dest := t.TempDir()
	result, err := scaffold.Run(templateRoot(), scaffold.Options{
		Dest:       dest,
		Name:       "Tucked",
		ModulePath: "github.com/neghi14/tucked",
		Modules: []scaffold.Module{
			{Context: "platform", Name: "user"},
			{Context: "catalog", Name: "plans"},
		},
		SkipVerify: true,
	}, io.Discard)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.App != "tucked" || result.EnvPrefix != "TUCKED_" {
		t.Fatalf("unexpected app/prefix: %q %q", result.App, result.EnvPrefix)
	}

	mustExist := []string{
		"mise.toml",
		"README.md",
		".env.example",
		"docs/CONTEXT_MAP.MD",
		"docs/TECHNICAL_DOC.MD",
		"docs/PRODUCT_SPEC.MD",
		"docs/DESIGN_SYSTEM.MD",
		"resources/openapi/.gitkeep",
		"server/go.work",
		"server/sqlc.yaml",
		"server/libs/database/go.mod",
		"server/libs/httpx/go.mod",
		"server/libs/session/go.mod",
		"server/libs/shared/module/module.go",
		"server/libs/utils/go.mod",
		"server/apps/tucked/doc.go",
		"server/apps/tucked/config/config.go",
		"server/apps/tucked/internal/bootstrap/bootstrap.go",
		"server/apps/tucked/cmd/console/main.go",
		"server/apps/tucked/cmd/runtime/main.go",
		"server/apps/tucked/cmd/specgen/main.go",
		"server/apps/tucked/modules/platform/user/module.go",
		"server/apps/tucked/modules/platform/user/config/config.go",
		"server/apps/tucked/modules/platform/user/internal/application/ports/.gitkeep",
		"server/apps/tucked/modules/catalog/plans/contracts/service/.gitkeep",
		"server/resources/migrations/platform/.gitkeep",
		"server/resources/migrations/catalog/.gitkeep",
		"server/resources/queries/catalog/plans/.gitkeep",
		".agents/skills/layout/SKILL.md",
		"web/.gitkeep",
		"mobile/.gitkeep",
	}
	for _, rel := range mustExist {
		if !exists(filepath.Join(dest, filepath.FromSlash(rel))) {
			t.Errorf("missing %s", rel)
		}
	}

	mustNotExist := []string{
		"server/apps/tucked/cmd/api",
		"server/apps/tucked/cmd/seedadmin",
		"server/apps/tucked/cmd/mcp",
		"server/libs/mcpx",
		"server/apps/tucked/modules/platform/user/go.mod",
		"sdk",
	}
	for _, rel := range mustNotExist {
		if exists(filepath.Join(dest, filepath.FromSlash(rel))) {
			t.Errorf("unexpected %s", rel)
		}
	}

	goWork := readFile(t, filepath.Join(dest, "server/go.work"))
	if !strings.Contains(goWork, "./apps/tucked") || !strings.Contains(goWork, "./libs/database") {
		t.Errorf("go.work missing app/libs:\n%s", goWork)
	}
	if strings.Contains(goWork, "modules/") || strings.Contains(goWork, "libs/mcpx") {
		t.Errorf("go.work must not list modules or mcpx by default:\n%s", goWork)
	}

	env := readFile(t, filepath.Join(dest, ".env.example"))
	if !strings.Contains(env, "TUCKED_ADDR=:8080") || strings.Contains(env, "API_ADDR") {
		t.Errorf("unexpected .env.example:\n%s", env)
	}

	cfg := readFile(t, filepath.Join(dest, "server/apps/tucked/config/config.go"))
	if !strings.Contains(cfg, `env:"TUCKED_ADDR"`) || strings.Contains(cfg, "APIAddr") {
		t.Errorf("unexpected config:\n%s", cfg)
	}
	mise := readFile(t, filepath.Join(dest, "mise.toml"))
	if strings.Contains(mise, "[tasks.api]") {
		t.Errorf("mise must not include api task by default:\n%s", mise)
	}
	skill := readFile(t, filepath.Join(dest, ".agents/skills/layout/SKILL.md"))
	for _, want := range []string{
		"layout add module", "layout module add http", "layout module add worker",
		"App folder: `server/apps/tucked/`", "Environment prefix: `TUCKED_`",
	} {
		if !strings.Contains(skill, want) {
			t.Errorf("layout skill missing %q", want)
		}
	}
	if strings.Contains(readFile(t, filepath.Join(dest, "docs/CONTEXT_MAP.MD")), "`platform/user`") == false {
		t.Errorf("CONTEXT_MAP missing module list")
	}

	assertNoTokens(t, dest)
}

func TestScaffoldOptionalAndSDKs(t *testing.T) {
	dest := t.TempDir()
	_, err := scaffold.Run(templateRoot(), scaffold.Options{
		Dest:       dest,
		Name:       "Tucked",
		ModulePath: "github.com/neghi14/tucked",
		App:        "tucked",
		Modules:    []scaffold.Module{{Context: "core", Name: "core"}},
		API:        true,
		MCP:        true,
		SeedAdmin:  true,
		SDKGo:      true,
		SDKTS:      true,
		SkipVerify: true,
	}, io.Discard)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	for _, rel := range []string{
		"server/apps/tucked/cmd/api/main.go",
		"server/apps/tucked/cmd/api/router/router.go",
		"server/apps/tucked/cmd/mcp/main.go",
		"server/apps/tucked/cmd/mcp/middleware/middleware.go",
		"server/apps/tucked/cmd/mcp/router/router.go",
		"server/libs/mcpx/mcpx.go",
		"server/libs/mcpx/go.mod",
		"server/apps/tucked/cmd/seedadmin/main.go",
		"sdk/README.md",
		"sdk/go/go.mod",
		"sdk/go/client.go",
		"sdk/ts/package.json",
		"sdk/ts/tsconfig.json",
		"sdk/ts/src/index.ts",
	} {
		if !exists(filepath.Join(dest, filepath.FromSlash(rel))) {
			t.Errorf("missing optional file %s", rel)
		}
	}
	goWork := readFile(t, filepath.Join(dest, "server/go.work"))
	if !strings.Contains(goWork, "./libs/mcpx") {
		t.Errorf("go.work missing mcpx:\n%s", goWork)
	}
	env := readFile(t, filepath.Join(dest, ".env.example"))
	for _, want := range []string{"TUCKED_API_ADDR=:8082", "TUCKED_MCP_ADDR=:8081"} {
		if !strings.Contains(env, want) {
			t.Errorf(".env.example missing %s:\n%s", want, env)
		}
	}
	cfg := readFile(t, filepath.Join(dest, "server/apps/tucked/config/config.go"))
	if !strings.Contains(cfg, `env:"TUCKED_MCP_ADDR"`) {
		t.Errorf("config missing MCPAddr:\n%s", cfg)
	}
	mise := readFile(t, filepath.Join(dest, "mise.toml"))
	for _, want := range []string{"[tasks.api]", "[tasks.mcp]", `[tasks."sdk:go"]`, `[tasks."sdk:ts"]`} {
		if !strings.Contains(mise, want) {
			t.Errorf("mise missing %s:\n%s", want, mise)
		}
	}
	if !strings.Contains(mise, "::: mcp") {
		t.Errorf("mise dev task missing mcp:\n%s", mise)
	}
	appGoMod := readFile(t, filepath.Join(dest, "server/apps/tucked/go.mod"))
	if !strings.Contains(appGoMod, "server/libs/mcpx v0.0.0") || !strings.Contains(appGoMod, "go-sdk") {
		t.Errorf("app go.mod missing mcpx/MCP SDK:\n%s", appGoMod)
	}
	specgen := readFile(t, filepath.Join(dest, "server/apps/tucked/cmd/specgen/main.go"))
	if !strings.Contains(specgen, "apirouter") || !strings.Contains(specgen, "apiOut") {
		t.Errorf("specgen missing api generation:\n%s", specgen)
	}
	assertNoTokens(t, dest)
}

func TestScaffoldSkipsExistingFiles(t *testing.T) {
	dest := t.TempDir()
	readme := filepath.Join(dest, "README.md")
	if err := os.WriteFile(readme, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := scaffold.Run(templateRoot(), scaffold.Options{
		Dest:       dest,
		Name:       "Tucked",
		ModulePath: "github.com/neghi14/tucked",
		SkipVerify: true,
	}, io.Discard)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := readFile(t, readme); got != "keep me" {
		t.Fatalf("existing file overwritten: %q", got)
	}
	found := false
	for _, rel := range result.Skipped {
		if rel == "README.md" {
			found = true
		}
	}
	if !found {
		t.Fatalf("README.md not reported as skipped: %v", result.Skipped)
	}
	defaultModule := filepath.Join(dest, "server/apps/tucked/modules/core/core/module.go")
	if !exists(defaultModule) {
		t.Fatalf("default core/core module missing")
	}
}

func TestParseModulesAndSDKs(t *testing.T) {
	mods, err := scaffold.ParseModules("platform/user, catalog/plans")
	if err != nil || len(mods) != 2 || mods[1].Context != "catalog" || mods[1].Name != "plans" {
		t.Fatalf("ParseModules: %v %v", mods, err)
	}
	for _, bad := range []string{"", "user", "platform/", "/user", "Platform/user", "platform/user/extra", "platform/user,"} {
		if _, err := scaffold.ParseModules(bad); err == nil {
			t.Errorf("ParseModules(%q) should fail", bad)
		}
	}
	if goSDK, tsSDK, err := scaffold.ParseSDKs("none"); err != nil || goSDK || tsSDK {
		t.Errorf("ParseSDKs(none): %v %v %v", goSDK, tsSDK, err)
	}
	if goSDK, tsSDK, err := scaffold.ParseSDKs("go,ts"); err != nil || !goSDK || !tsSDK {
		t.Errorf("ParseSDKs(go,ts): %v %v %v", goSDK, tsSDK, err)
	}
	if _, _, err := scaffold.ParseSDKs("python"); err == nil {
		t.Errorf("ParseSDKs(python) should fail")
	}
}

func TestScaffoldRejectsDuplicateModules(t *testing.T) {
	_, err := scaffold.Run(templateRoot(), scaffold.Options{
		Dest:       t.TempDir(),
		Name:       "Tucked",
		ModulePath: "github.com/neghi14/tucked",
		Modules: []scaffold.Module{
			{Context: "platform", Name: "user"},
			{Context: "catalog", Name: "user"},
		},
		SkipVerify: true,
	}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "duplicate module") {
		t.Fatalf("expected duplicate module error, got %v", err)
	}
}

func assertNoTokens(t *testing.T, root string) {
	t.Helper()
	tokens := []string{"__MODULE_PATH__", "__PROJECT_NAME__", "__APP__", "__ENV_PREFIX__"}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasSuffix(path, "go.sum") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, token := range tokens {
			if strings.Contains(string(b), token) {
				t.Errorf("%s contains unresolved token %s", path, token)
			}
		}
		if strings.HasSuffix(path, ".tmpl") || strings.HasSuffix(path, ".gtmpl") {
			t.Errorf("unexpected template file %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
