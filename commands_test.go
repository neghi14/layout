package main

import (
	"bytes"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neghi14/layout/internal/scaffold"
)

func buildTestProject(t *testing.T) string {
	t.Helper()
	dest := t.TempDir()
	_, err := scaffold.Run(templateRoot(), scaffold.Options{
		Dest:       dest,
		Name:       "Tucked",
		ModulePath: "github.com/neghi14/tucked",
		Modules:    []scaffold.Module{{Context: "core", Name: "core"}},
		SkipVerify: true,
	}, io.Discard)
	if err != nil {
		t.Fatalf("scaffold.Run: %v", err)
	}
	return dest
}

func assertGoParses(t *testing.T, path string) {
	t.Helper()
	if _, err := parser.ParseFile(token.NewFileSet(), path, nil, 0); err != nil {
		t.Fatalf("invalid Go in %s: %v", path, err)
	}
}

func TestAddModuleWiresProject(t *testing.T) {
	dest := buildTestProject(t)
	if _, err := scaffold.AddModule(dest, scaffold.Module{Context: "billing", Name: "invoice"}, true, io.Discard); err != nil {
		t.Fatalf("AddModule: %v", err)
	}
	for _, rel := range []string{
		"server/apps/tucked/modules/billing/invoice/module.go",
		"server/apps/tucked/modules/billing/invoice/config/config.go",
		"server/apps/tucked/modules/billing/invoice/internal/domain/.gitkeep",
		"server/resources/migrations/billing/.gitkeep",
		"server/resources/queries/billing/invoice/.gitkeep",
	} {
		if !exists(filepath.Join(dest, filepath.FromSlash(rel))) {
			t.Errorf("missing %s", rel)
		}
	}
	cfgPath := filepath.Join(dest, "server/apps/tucked/config/config.go")
	cfg := readFile(t, cfgPath)
	for _, want := range []string{
		`invoiceconfig "github.com/neghi14/tucked/server/apps/tucked/modules/billing/invoice/config"`,
		"invoiceconfig.Config",
	} {
		if !strings.Contains(cfg, want) {
			t.Errorf("config.go missing %q:\n%s", want, cfg)
		}
	}
	assertGoParses(t, cfgPath)
	bootPath := filepath.Join(dest, "server/apps/tucked/internal/bootstrap/bootstrap.go")
	boot := readFile(t, bootPath)
	for _, want := range []string{
		`invoicemodule "github.com/neghi14/tucked/server/apps/tucked/modules/billing/invoice"`,
		"Invoice *invoicemodule.Capabilities",
		"invoiceModule := invoicemodule.New(&cfg.Invoice)",
		"Invoice: invoiceModule.Capabilities()",
	} {
		if !strings.Contains(boot, want) {
			t.Errorf("bootstrap.go missing %q:\n%s", want, boot)
		}
	}
	assertGoParses(t, bootPath)
	if mapSrc := readFile(t, filepath.Join(dest, "docs/CONTEXT_MAP.MD")); !strings.Contains(mapSrc, "`billing/invoice` — module") {
		t.Errorf("CONTEXT_MAP not updated:\n%s", mapSrc)
	}
	if mise := readFile(t, filepath.Join(dest, "mise.toml")); !strings.Contains(mise, "migrations/billing") {
		t.Errorf("mise migrate task not updated:\n%s", mise)
	}
	if work := readFile(t, filepath.Join(dest, "server/go.work")); strings.Contains(work, "modules/") {
		t.Errorf("go.work must not list modules:\n%s", work)
	}
	if _, err := scaffold.AddModule(dest, scaffold.Module{Context: "billing", Name: "invoice"}, true, io.Discard); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected duplicate module error, got %v", err)
	}
	if _, err := scaffold.AddModule(dest, scaffold.Module{Context: "platform", Name: "invoice"}, true, io.Discard); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected duplicate name error across contexts, got %v", err)
	}
}

func TestAddModulePreflightsWiring(t *testing.T) {
	dest := buildTestProject(t)
	bootstrapPath := filepath.Join(dest, "server/apps/tucked/internal/bootstrap/bootstrap.go")
	orig := readFile(t, bootstrapPath)
	broken := strings.Replace(orig, "type Capabilities struct {", "type Capabilities struct{", 1)
	if broken == orig {
		t.Fatal("failed to alter bootstrap anchor")
	}
	if err := os.WriteFile(bootstrapPath, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dest, "server/apps/tucked/config/config.go")
	cfgBefore := readFile(t, cfgPath)
	if _, err := scaffold.AddModule(dest, scaffold.Module{Context: "billing", Name: "invoice"}, true, io.Discard); err == nil {
		t.Fatal("expected wiring preflight failure")
	}
	if exists(filepath.Join(dest, "server/apps/tucked/modules/billing/invoice")) {
		t.Error("module directory was created despite failed wiring preflight")
	}
	if cfgAfter := readFile(t, cfgPath); cfgAfter != cfgBefore {
		t.Errorf("config.go was modified despite failed wiring preflight")
	}
}

func TestModuleArtifacts(t *testing.T) {
	dest := buildTestProject(t)
	res, err := scaffold.AddDomain(dest, "core/core", scaffold.DomainSpec{
		Aggregate: "Invoice",
		Entity:    "InvoiceLine",
		VO:        "Money",
		Error:     "InvoiceNotFound",
		ErrorKind: "not_found",
	}, io.Discard)
	if err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if len(res.Written) != 7 {
		t.Fatalf("AddDomain wrote %d files: %v", len(res.Written), res.Written)
	}
	for _, rel := range []string{
		"server/apps/tucked/modules/core/core/internal/domain/aggregate_invoice.go",
		"server/apps/tucked/modules/core/core/internal/domain/entity_invoice.go",
		"server/apps/tucked/modules/core/core/internal/domain/error_invoice.go",
		"server/apps/tucked/modules/core/core/internal/domain/event_invoice.go",
		"server/apps/tucked/modules/core/core/internal/domain/entity_invoice_line.go",
		"server/apps/tucked/modules/core/core/internal/domain/vo_money.go",
		"server/apps/tucked/modules/core/core/internal/domain/error_invoice_not_found.go",
	} {
		full := filepath.Join(dest, filepath.FromSlash(rel))
		if !exists(full) {
			t.Errorf("missing %s", rel)
			continue
		}
		assertGoParses(t, full)
	}
	errSrc := readFile(t, filepath.Join(dest, "server/apps/tucked/modules/core/core/internal/domain/error_invoice_not_found.go"))
	if !strings.Contains(errSrc, "ErrInvoiceNotFound") || !strings.Contains(errSrc, `"invoice_not_found"`) || !strings.Contains(errSrc, "kernel.ErrorKindNotFound") {
		t.Errorf("unexpected error artifact:\n%s", errSrc)
	}
	aggErrPath := filepath.Join(dest, "server/apps/tucked/modules/core/core/internal/domain/error_invoice.go")
	aggErrSrc := readFile(t, aggErrPath)
	if !strings.Contains(aggErrSrc, "ErrInvoice") || !strings.Contains(aggErrSrc, "kernel.ErrorKindNotFound") {
		t.Errorf("unexpected aggregate error artifact:\n%s", aggErrSrc)
	}
	if _, err := scaffold.AddDomain(dest, "core/core", scaffold.DomainSpec{Error: "Invoice"}, io.Discard); err != nil {
		t.Fatalf("AddDomain existing error: %v", err)
	}
	if got := readFile(t, aggErrPath); got != aggErrSrc {
		t.Errorf("existing error_invoice.go was rewritten:\n%s", got)
	}
	if _, err := scaffold.AddDomain(dest, "core/core", scaffold.DomainSpec{Error: "Bad", ErrorKind: "bogus"}, io.Discard); err == nil {
		t.Errorf("expected invalid kind error")
	}
	if _, err := scaffold.AddDomain(dest, "core/core", scaffold.DomainSpec{VO: "Email", ErrorKind: "conflict"}, io.Discard); err == nil {
		t.Errorf("expected --kind without error/aggregate to fail")
	}

	entitySrc := readFile(t, filepath.Join(dest, "server/apps/tucked/modules/core/core/internal/domain/entity_invoice_line.go"))
	if !strings.Contains(entitySrc, "type InvoiceLineEntity struct") {
		t.Errorf("explicit entity should create <Name>Entity:\n%s", entitySrc)
	}
	if _, err := scaffold.AddDomain(dest, "core/core", scaffold.DomainSpec{Entity: "Invoice"}, io.Discard); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("expected existing aggregate entity to fail, got %v", err)
	}
	if _, err := scaffold.AddDomain(dest, "core/core", scaffold.DomainSpec{Entity: "InvoiceLine"}, io.Discard); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("expected existing explicit entity to fail, got %v", err)
	}
	if _, err := scaffold.AddDomain(dest, "core/core", scaffold.DomainSpec{VO: "Invoice"}, io.Discard); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Errorf("expected VO/aggregate identifier conflict, got %v", err)
	}
	if exists(filepath.Join(dest, "server/apps/tucked/modules/core/core/internal/domain/vo_invoice.go")) {
		t.Error("conflicting vo_invoice.go should not be written")
	}
	if _, err := scaffold.AddDomain(dest, "core/core", scaffold.DomainSpec{Aggregate: "Order", Entity: "Order"}, io.Discard); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("expected aggregate+entity conflict before writes, got %v", err)
	}
	for _, name := range []string{"aggregate_order.go", "entity_order.go", "error_order.go", "event_order.go"} {
		if exists(filepath.Join(dest, "server/apps/tucked/modules/core/core/internal/domain", name)) {
			t.Errorf("%s should not be written after failed preflight", name)
		}
	}

	usecaseRes, err := scaffold.AddUsecase(dest, "core/core", "IssueInvoice", io.Discard)
	if err != nil || len(usecaseRes.Written) != 1 {
		t.Fatalf("AddUsecase: %v %v", usecaseRes, err)
	}
	assertGoParses(t, filepath.Join(dest, "server/apps/tucked/modules/core/core/internal/application/usecase/issue_invoice.go"))
	if _, err := scaffold.AddPort(dest, "core/core", "InvoiceRepository", io.Discard); err != nil {
		t.Fatalf("AddPort: %v", err)
	}
	assertGoParses(t, filepath.Join(dest, "server/apps/tucked/modules/core/core/internal/application/ports/invoice_repository.go"))
	if _, err := scaffold.AddPortACL(dest, "core/core", "PaymentGateway", io.Discard); err != nil {
		t.Fatalf("AddPortACL: %v", err)
	}
	aclPath := filepath.Join(dest, "server/apps/tucked/modules/core/core/internal/application/ports/acl.go")
	assertGoParses(t, aclPath)
	if aclSrc := readFile(t, aclPath); !strings.Contains(aclSrc, "type PaymentGateway interface{}") {
		t.Errorf("unexpected acl port:\n%s", aclSrc)
	}
	if _, err := scaffold.AddPortACL(dest, "core/core", "OtherGateway", io.Discard); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("expected existing acl.go to fail, got %v", err)
	}
	if _, err := scaffold.AddDTO(dest, "core/core", "InvoiceSummary", io.Discard); err != nil {
		t.Fatalf("AddDTO: %v", err)
	}
	assertGoParses(t, filepath.Join(dest, "server/apps/tucked/modules/core/core/internal/application/dto/invoice_summary.go"))

	contracts := []struct {
		rel  string
		add  func(string, string, string, io.Writer) (*scaffold.Result, error)
		name string
	}{
		{"contracts/service/invoice_service.go", scaffold.AddContractService, "InvoiceService"},
		{"contracts/dto/invoice_summary.go", scaffold.AddContractDTO, "InvoiceSummary"},
		{"contracts/events/invoice_issued.go", scaffold.AddContractEvent, "InvoiceIssued"},
	}
	for _, c := range contracts {
		res, err := c.add(dest, "core/core", c.name, io.Discard)
		if err != nil || len(res.Written) != 1 {
			t.Fatalf("add %s: %v %v", c.rel, res, err)
		}
		full := filepath.Join(dest, "server/apps/tucked/modules/core/core", filepath.FromSlash(c.rel))
		if !exists(full) {
			t.Errorf("missing %s", c.rel)
			continue
		}
		assertGoParses(t, full)
	}
	eventSrc := readFile(t, filepath.Join(dest, "server/apps/tucked/modules/core/core/contracts/events/invoice_issued.go"))
	if !strings.Contains(eventSrc, "Payload() map[string]any") || !strings.Contains(eventSrc, `"invoice_issued"`) {
		t.Errorf("unexpected contract event:\n%s", eventSrc)
	}

	skipRes, err := scaffold.AddDomain(dest, "core/core", scaffold.DomainSpec{Aggregate: "Invoice"}, io.Discard)
	if err != nil || len(skipRes.Written) != 0 || len(skipRes.Skipped) != 4 {
		t.Fatalf("expected existing artifact skipped, got %v %v", skipRes, err)
	}
	if _, err := scaffold.AddDomain(dest, "core/core", scaffold.DomainSpec{}, io.Discard); err == nil {
		t.Fatalf("expected error with no domain kind selected")
	}
	if _, err := scaffold.AddDTO(dest, "missing/module", "X", io.Discard); err == nil {
		t.Fatalf("expected missing module error")
	}
}

func TestAddLibAndSDK(t *testing.T) {
	dest := buildTestProject(t)
	res, err := scaffold.AddLib(templateRoot(), dest, "mcpx", true, io.Discard)
	if err != nil {
		t.Fatalf("AddLib: %v", err)
	}
	if len(res.Written) == 0 || !exists(filepath.Join(dest, "server/libs/mcpx/mcpx.go")) {
		t.Fatalf("mcpx not copied: %v", res.Written)
	}
	if work := readFile(t, filepath.Join(dest, "server/go.work")); !strings.Contains(work, "./libs/mcpx") {
		t.Errorf("go.work missing mcpx:\n%s", work)
	}
	if _, err := scaffold.AddLib(templateRoot(), dest, "nope", true, io.Discard); err == nil {
		t.Fatalf("expected unknown lib error")
	}

	if _, err := scaffold.AddSDK(templateRoot(), dest, true, true, true, io.Discard); err != nil {
		t.Fatalf("AddSDK: %v", err)
	}
	for _, rel := range []string{
		"sdk/README.md", "sdk/go/go.mod", "sdk/go/client.go",
		"sdk/ts/package.json", "sdk/ts/tsconfig.json", "sdk/ts/src/index.ts",
	} {
		if !exists(filepath.Join(dest, filepath.FromSlash(rel))) {
			t.Errorf("missing %s", rel)
		}
	}
	mise := readFile(t, filepath.Join(dest, "mise.toml"))
	for _, want := range []string{`[tasks."sdk:go"]`, `[tasks."sdk:ts"]`} {
		if !strings.Contains(mise, want) {
			t.Errorf("mise missing %s:\n%s", want, mise)
		}
	}
	assertNoTokens(t, dest)
}

func TestAddSDKIgnoresParentGoWork(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.work"), []byte("go 1.27.0\n\nuse (\n\t./missing\n)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "proj")
	_, err := scaffold.Run(templateRoot(), scaffold.Options{
		Dest:       dest,
		Name:       "Tucked",
		ModulePath: "github.com/neghi14/tucked",
		Modules:    []scaffold.Module{{Context: "core", Name: "core"}},
		SkipVerify: true,
	}, io.Discard)
	if err != nil {
		t.Fatalf("scaffold.Run: %v", err)
	}
	if _, err := scaffold.AddSDK(templateRoot(), dest, true, false, false, io.Discard); err != nil {
		t.Fatalf("AddSDK under parent go.work: %v", err)
	}
}

func TestDoctorAndList(t *testing.T) {
	dest := buildTestProject(t)
	issues, err := scaffold.Doctor(dest)
	if err != nil || len(issues) != 0 {
		t.Fatalf("fresh project should be healthy: %v %v", issues, err)
	}
	if err := os.Remove(filepath.Join(dest, "server/apps/tucked/modules/core/core/module.go")); err != nil {
		t.Fatal(err)
	}
	issues, err = scaffold.Doctor(dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) == 0 || !strings.Contains(strings.Join(issues, "\n"), "missing module file") {
		t.Fatalf("expected missing module issue, got %v", issues)
	}

	var buf bytes.Buffer
	if err := runList([]string{"libs"}, &buf); err != nil {
		t.Fatalf("list libs: %v", err)
	}
	if !strings.Contains(buf.String(), "mcpx") || !strings.Contains(buf.String(), "httpx") {
		t.Errorf("unexpected list output:\n%s", buf.String())
	}
	buf.Reset()
	if err := runList(nil, &buf); err != nil {
		t.Fatalf("list all: %v", err)
	}
	for _, want := range []string{"commands:", "libs:", "sdks:", "artifacts:"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("list all missing %s:\n%s", want, buf.String())
		}
	}
}

func TestCLIAddAndModuleCommands(t *testing.T) {
	dest := buildTestProject(t)
	var out, errBuf bytes.Buffer
	if err := runAdd([]string{"module", "billing/invoice", "--dest", dest, "--skip-verify"}, &out, &errBuf); err != nil {
		t.Fatalf("runAdd module: %v\n%s", err, errBuf.String())
	}
	if !exists(filepath.Join(dest, "server/apps/tucked/modules/billing/invoice/module.go")) {
		t.Fatalf("module not created")
	}
	out.Reset()
	if err := runModule([]string{"add", "domain", "--dest", dest, "--module", "billing/invoice", "--aggregate", "Order", "--kind", "conflict"}, &out, &errBuf); err != nil {
		t.Fatalf("runModule domain: %v", err)
	}
	for _, name := range []string{"aggregate_order.go", "entity_order.go", "error_order.go", "event_order.go"} {
		if !exists(filepath.Join(dest, "server/apps/tucked/modules/billing/invoice/internal/domain", name)) {
			t.Fatalf("domain artifact %s not created", name)
		}
	}
	if errSrc := readFile(t, filepath.Join(dest, "server/apps/tucked/modules/billing/invoice/internal/domain/error_order.go")); !strings.Contains(errSrc, "kernel.ErrorKindConflict") {
		t.Errorf("aggregate error kind not applied:\n%s", errSrc)
	}
	if err := runModule([]string{"add", "domain", "--dest", dest, "--module", "billing/invoice", "--event", "OrderPlaced"}, &out, &errBuf); err == nil {
		t.Errorf("standalone --event flag should be rejected")
	}
	if err := runModule([]string{"add", "domain", "--dest", dest, "--module", "billing/invoice", "--entity", "Order"}, &out, &errBuf); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("expected --entity Order to fail when entity_order.go exists, got %v", err)
	}
	out.Reset()
	if err := runModule([]string{"add", "port", "--acl", "--dest", dest, "--module", "billing/invoice"}, &out, &errBuf); err != nil {
		t.Fatalf("runModule port --acl: %v", err)
	}
	aclPath := filepath.Join(dest, "server/apps/tucked/modules/billing/invoice/internal/application/ports/acl.go")
	assertGoParses(t, aclPath)
	if aclSrc := readFile(t, aclPath); strings.TrimSpace(aclSrc) != "package ports" {
		t.Errorf("empty acl port should contain only package declaration:\n%s", aclSrc)
	}
	out.Reset()
	if err := runDoctor([]string{"--dest", dest}, &out, &errBuf); err != nil {
		t.Fatalf("runDoctor: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "healthy") {
		t.Errorf("unexpected doctor output: %s", out.String())
	}
}
