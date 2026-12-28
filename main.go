// Command layout scaffolds the standard project arrangement.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/neghi14/layout/internal/scaffold"
)

var version = "dev"

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		usage(os.Stderr)
		os.Exit(2)
	}
	switch args[0] {
	case "init":
		if err := runInit(args[1:], os.Stdout, os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, "layout:", err)
			os.Exit(1)
		}
	case "add":
		if err := runAdd(args[1:], os.Stdout, os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, "layout:", err)
			os.Exit(1)
		}
	case "module":
		if err := runModule(args[1:], os.Stdout, os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, "layout:", err)
			os.Exit(1)
		}
	case "doctor":
		if err := runDoctor(args[1:], os.Stdout, os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, "layout:", err)
			os.Exit(1)
		}
	case "list":
		if err := runList(args[1:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "layout:", err)
			os.Exit(1)
		}
	case "version", "--version", "-version":
		fmt.Println("layout", version)
	case "help", "--help", "-h":
		usage(os.Stdout)
	default:
		if strings.HasPrefix(args[0], "-") {
			if err := runInit(args, os.Stdout, os.Stderr); err != nil {
				fmt.Fprintln(os.Stderr, "layout:", err)
				os.Exit(1)
			}
			return
		}
		fmt.Fprintf(os.Stderr, "layout: unknown command %q\n", args[0])
		usage(os.Stderr)
		os.Exit(2)
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, `Usage:
  layout init [options]
  layout add module [--dest DIR] [--skip-verify] <context/module>
  layout add lib [--dest DIR] [--skip-verify] <name>
  layout add sdk [--dest DIR] [--skip-verify] <go|ts|go,ts>
  layout module add domain [--dest DIR] --module <context/module>
        [--aggregate Name] [--entity Name] [--vo Name] [--error Name]
        [--kind invalid|unauthorized|forbidden|not_found|conflict|rate_limited|payload_too_large]
  layout module add usecase [--dest DIR] --module <context/module> --name <Name>
  layout module add port [--dest DIR] --module <context/module> --name <Name>
  layout module add port --acl [--dest DIR] --module <context/module> [--name <Name>]
  layout module add dto [--dest DIR] --module <context/module> --name <Name>
  layout module add contract-service [--dest DIR] --module <context/module> --name <Name>
  layout module add contract-dto [--dest DIR] --module <context/module> --name <Name>
  layout module add contract-event [--dest DIR] --module <context/module> --name <Name>
  layout module add http [--dest DIR] --module <context/module> --name <Name>
        [--transport console|api] [--method POST] --path /path
  layout module add mcp [--dest DIR] --module <context/module> --name <Name>
  layout module add event [--dest DIR] --module <context/module> --name <EventName>
  layout module add worker [--dest DIR] --module <context/module> --name <Name> [--interval 1m]
  layout doctor [--dest DIR]
  layout list [libs|sdks|artifacts|commands]
  layout version

Scaffolds the standard project arrangement into --dest:
  root files · docs/ stubs · server/ (apps/<app> with cmd/{console,runtime,specgen},
  optionally cmd/api, cmd/mcp and cmd/seedadmin, internal/bootstrap, config/ and
  modules/<context>/<module>/, plus libs/) · web/ mobile/ resources/ · optional sdk/

Init options:
  --dest DIR           Target directory, created if missing. Default: .
  --name NAME          Project display name used in docs and comments.
                       Default: basename of --dest.
  --module-path PATH   Go module path, e.g. github.com/org/repo. Required.
  --app NAME           Application folder under server/apps/. Default: project
                       slug derived from the display name (e.g. "tucked").
                       Environment variables use the uppercase app prefix
                       (e.g. TUCKED_*).
  --modules LIST       Comma-separated context/module pairs to scaffold under
                       apps/<app>/modules/. Default: core/core.
  --api                Add the optional public API entrypoint (cmd/api).
  --mcp                Add the optional MCP transport (cmd/mcp) and libs/mcpx.
  --seedadmin          Add the optional first-admin seed command (cmd/seedadmin).
  --sdk LIST           Optional SDK skeletons: none, go, ts, or go,ts. Default: none.
  --skip-verify        Skip the go build/go test check after scaffolding.
  -h, --help           Show this help.

Examples:
  layout init --dest ../tucked --name "Tucked" \
    --module-path github.com/neghi14/tucked \
    --modules platform/user,catalog/plans --mcp --sdk go,ts
  layout add module --dest ../tucked billing/invoice
  layout module add domain --dest ../tucked --module billing/invoice \
    --aggregate Invoice
  layout module add usecase --dest ../tucked --module billing/invoice --name IssueInvoice
`)
}

func parseFlaggedArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		if eq := strings.Index(name, "="); eq >= 0 {
			name = name[:eq]
		}
		f := fs.Lookup(name)
		if f == nil || strings.Contains(a, "=") || i+1 >= len(args) {
			continue
		}
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			continue
		}
		i++
		flags = append(flags, args[i])
	}
	if err := fs.Parse(flags); err != nil {
		return nil, err
	}
	return pos, nil
}

func printAddResult(stdout io.Writer, r *scaffold.Result) {
	fmt.Fprintf(stdout, "wrote %d file(s), skipped %d existing in %s\n", len(r.Written), len(r.Skipped), r.Dest)
}

func runAdd(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: layout add <module|lib|sdk> ...")
	}
	switch args[0] {
	case "module":
		fs := flag.NewFlagSet("add module", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dest := fs.String("dest", ".", "target directory")
		skipVerify := fs.Bool("skip-verify", false, "skip go build/test verification")
		pos, err := parseFlaggedArgs(fs, args[1:])
		if err != nil {
			return err
		}
		if len(pos) != 1 {
			return fmt.Errorf("usage: layout add module [--dest DIR] <context/module>")
		}
		mods, err := scaffold.ParseModules(pos[0])
		if err != nil {
			return err
		}
		if len(mods) != 1 {
			return fmt.Errorf("add module takes exactly one context/module pair")
		}
		result, err := scaffold.AddModule(*dest, mods[0], *skipVerify, stderr)
		if err != nil {
			return err
		}
		printAddResult(stdout, result)
		return nil
	case "lib":
		fs := flag.NewFlagSet("add lib", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dest := fs.String("dest", ".", "target directory")
		skipVerify := fs.Bool("skip-verify", false, "skip go build/test verification")
		pos, err := parseFlaggedArgs(fs, args[1:])
		if err != nil {
			return err
		}
		if len(pos) != 1 {
			return fmt.Errorf("usage: layout add lib [--dest DIR] <name>")
		}
		result, err := scaffold.AddLib(templateRoot(), *dest, pos[0], *skipVerify, stderr)
		if err != nil {
			return err
		}
		printAddResult(stdout, result)
		return nil
	case "sdk":
		fs := flag.NewFlagSet("add sdk", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dest := fs.String("dest", ".", "target directory")
		skipVerify := fs.Bool("skip-verify", false, "skip go build/test verification")
		pos, err := parseFlaggedArgs(fs, args[1:])
		if err != nil {
			return err
		}
		if len(pos) != 1 {
			return fmt.Errorf("usage: layout add sdk [--dest DIR] <go|ts|go,ts>")
		}
		goSDK, tsSDK, err := scaffold.ParseSDKs(pos[0])
		if err != nil {
			return err
		}
		if !goSDK && !tsSDK {
			return fmt.Errorf("choose at least one SDK target (go, ts or go,ts)")
		}
		result, err := scaffold.AddSDK(templateRoot(), *dest, goSDK, tsSDK, *skipVerify, stderr)
		if err != nil {
			return err
		}
		printAddResult(stdout, result)
		return nil
	default:
		return fmt.Errorf("unknown add target %q (use module, lib or sdk)", args[0])
	}
}

func runModule(args []string, stdout, stderr io.Writer) error {
	if len(args) < 2 || args[0] != "add" {
		return fmt.Errorf("usage: layout module add <domain|usecase|port|dto|contract-service|contract-dto|contract-event|http|mcp|event|worker> ...")
	}
	kind := args[1]
	switch kind {
	case "domain":
		fs := flag.NewFlagSet("module add domain", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dest := fs.String("dest", ".", "target directory")
		module := fs.String("module", "", "module as context/module")
		spec := scaffold.DomainSpec{}
		fs.StringVar(&spec.Aggregate, "aggregate", "", "aggregate name (also generates <Name>Entity, Err<Name> and <Name>Event)")
		fs.StringVar(&spec.Entity, "entity", "", "entity name")
		fs.StringVar(&spec.VO, "vo", "", "value object name")
		fs.StringVar(&spec.Error, "error", "", "domain error name")
		fs.StringVar(&spec.ErrorKind, "kind", "", "domain error kind: invalid, unauthorized, forbidden, not_found, conflict, rate_limited, payload_too_large (default invalid)")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		if fs.NArg() > 0 {
			return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
		}
		if strings.TrimSpace(*module) == "" {
			return fmt.Errorf("--module is required (context/module)")
		}
		result, err := scaffold.AddDomain(*dest, *module, spec, stderr)
		if err != nil {
			return err
		}
		printAddResult(stdout, result)
		return nil
	case "port":
		fs := flag.NewFlagSet("module add port", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dest := fs.String("dest", ".", "target directory")
		module := fs.String("module", "", "module as context/module")
		name := fs.String("name", "", "port interface name (optional with --acl)")
		acl := fs.Bool("acl", false, "write internal/application/ports/acl.go")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		if fs.NArg() > 0 {
			return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
		}
		if strings.TrimSpace(*module) == "" {
			return fmt.Errorf("--module is required (context/module)")
		}
		var result *scaffold.Result
		var err error
		if *acl {
			result, err = scaffold.AddPortACL(*dest, *module, *name, stderr)
		} else {
			if strings.TrimSpace(*name) == "" {
				return fmt.Errorf("--name is required (or use --acl)")
			}
			result, err = scaffold.AddPort(*dest, *module, *name, stderr)
		}
		if err != nil {
			return err
		}
		printAddResult(stdout, result)
		return nil
	case "http":
		fs := flag.NewFlagSet("module add http", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dest := fs.String("dest", ".", "target directory")
		module := fs.String("module", "", "module as context/module")
		name := fs.String("name", "", "handler name")
		transport := fs.String("transport", "console", "transport: console or api")
		method := fs.String("method", "POST", "HTTP method")
		path := fs.String("path", "", "route path, e.g. /invoices/issue")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		if fs.NArg() > 0 {
			return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
		}
		if strings.TrimSpace(*module) == "" {
			return fmt.Errorf("--module is required (context/module)")
		}
		if strings.TrimSpace(*name) == "" {
			return fmt.Errorf("--name is required")
		}
		if strings.TrimSpace(*path) == "" {
			return fmt.Errorf("--path is required")
		}
		result, err := scaffold.AddHTTPHandler(*dest, *module, *name, *transport, *method, *path, stderr)
		if err != nil {
			return err
		}
		printAddResult(stdout, result)
		return nil
	case "mcp":
		fs := flag.NewFlagSet("module add mcp", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dest := fs.String("dest", ".", "target directory")
		module := fs.String("module", "", "module as context/module")
		name := fs.String("name", "", "handler name")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		if fs.NArg() > 0 {
			return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
		}
		if strings.TrimSpace(*module) == "" {
			return fmt.Errorf("--module is required (context/module)")
		}
		if strings.TrimSpace(*name) == "" {
			return fmt.Errorf("--name is required")
		}
		result, err := scaffold.AddMCPHandler(*dest, *module, *name, stderr)
		if err != nil {
			return err
		}
		printAddResult(stdout, result)
		return nil
	case "event":
		fs := flag.NewFlagSet("module add event", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dest := fs.String("dest", ".", "target directory")
		module := fs.String("module", "", "module as context/module")
		name := fs.String("name", "", "contract event type name, e.g. InvoiceIssued")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		if fs.NArg() > 0 {
			return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
		}
		if strings.TrimSpace(*module) == "" {
			return fmt.Errorf("--module is required (context/module)")
		}
		if strings.TrimSpace(*name) == "" {
			return fmt.Errorf("--name is required")
		}
		result, err := scaffold.AddEventHandler(*dest, *module, *name, stderr)
		if err != nil {
			return err
		}
		printAddResult(stdout, result)
		return nil
	case "worker":
		fs := flag.NewFlagSet("module add worker", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dest := fs.String("dest", ".", "target directory")
		module := fs.String("module", "", "module as context/module")
		name := fs.String("name", "", "worker name")
		interval := fs.String("interval", "1m", "worker interval (Go duration)")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		if fs.NArg() > 0 {
			return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
		}
		if strings.TrimSpace(*module) == "" {
			return fmt.Errorf("--module is required (context/module)")
		}
		if strings.TrimSpace(*name) == "" {
			return fmt.Errorf("--name is required")
		}
		every, err := time.ParseDuration(*interval)
		if err != nil || every <= 0 {
			return fmt.Errorf("invalid --interval %q (use a positive Go duration, e.g. 1m)", *interval)
		}
		result, err := scaffold.AddWorker(*dest, *module, *name, every, stderr)
		if err != nil {
			return err
		}
		printAddResult(stdout, result)
		return nil
	case "usecase", "dto", "contract-service", "contract-dto", "contract-event":
		fs := flag.NewFlagSet("module add "+kind, flag.ContinueOnError)
		fs.SetOutput(stderr)
		dest := fs.String("dest", ".", "target directory")
		module := fs.String("module", "", "module as context/module")
		name := fs.String("name", "", kind+" name")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		if fs.NArg() > 0 {
			return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
		}
		if strings.TrimSpace(*module) == "" {
			return fmt.Errorf("--module is required (context/module)")
		}
		if strings.TrimSpace(*name) == "" {
			return fmt.Errorf("--name is required")
		}
		var result *scaffold.Result
		var err error
		switch kind {
		case "usecase":
			result, err = scaffold.AddUsecase(*dest, *module, *name, stderr)
		case "dto":
			result, err = scaffold.AddDTO(*dest, *module, *name, stderr)
		case "contract-service":
			result, err = scaffold.AddContractService(*dest, *module, *name, stderr)
		case "contract-dto":
			result, err = scaffold.AddContractDTO(*dest, *module, *name, stderr)
		case "contract-event":
			result, err = scaffold.AddContractEvent(*dest, *module, *name, stderr)
		}
		if err != nil {
			return err
		}
		printAddResult(stdout, result)
		return nil
	default:
		return fmt.Errorf("unknown module artifact %q (use domain, usecase, port, dto, contract-service, contract-dto, contract-event, http, mcp, event or worker)", kind)
	}
}

func runDoctor(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dest := fs.String("dest", ".", "project directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	issues, err := scaffold.Doctor(*dest)
	if err != nil {
		return err
	}
	if len(issues) == 0 {
		fmt.Fprintln(stdout, "ok: project looks healthy")
		return nil
	}
	for _, issue := range issues {
		fmt.Fprintln(stdout, "issue:", issue)
	}
	return fmt.Errorf("%d issue(s) found", len(issues))
}

func runList(args []string, stdout io.Writer) error {
	filter := "all"
	if len(args) > 0 {
		filter = args[0]
	}
	if len(args) > 1 {
		return fmt.Errorf("usage: layout list [libs|sdks|artifacts|commands]")
	}
	switch filter {
	case "all":
		for i, target := range []string{"commands", "libs", "sdks", "artifacts"} {
			if i > 0 {
				fmt.Fprintln(stdout)
			}
			if err := listTarget(stdout, target); err != nil {
				return err
			}
		}
		return nil
	case "commands", "libs", "sdks", "artifacts":
		return listTarget(stdout, filter)
	default:
		return fmt.Errorf("unknown list target %q (use libs, sdks, artifacts or commands)", filter)
	}
}

func listTarget(w io.Writer, target string) error {
	if target == "commands" {
		return listCommands(w)
	}
	return listFilter(w, target)
}

func listCommands(w io.Writer) error {
	fmt.Fprintln(w, "commands:")
	for _, c := range []string{
		"init", "add module", "add lib", "add sdk",
		"module add domain", "module add usecase", "module add port", "module add dto",
		"module add contract-service", "module add contract-dto", "module add contract-event",
		"module add http", "module add mcp", "module add event", "module add worker",
		"doctor", "list", "version",
	} {
		fmt.Fprintln(w, "  "+c)
	}
	return nil
}

func listFilter(w io.Writer, filter string) error {
	switch filter {
	case "libs":
		libs, err := scaffold.AvailableLibs(templateRoot())
		if err != nil {
			return err
		}
		fmt.Fprintln(w, "libs:")
		for _, lib := range libs {
			fmt.Fprintln(w, "  "+lib)
		}
	case "sdks":
		fmt.Fprintln(w, "sdks:")
		fmt.Fprintln(w, "  go")
		fmt.Fprintln(w, "  ts")
	case "artifacts":
		fmt.Fprintln(w, "artifacts:")
		fmt.Fprintln(w, "  domain --aggregate|--entity|--vo|--error <Name> [--kind <error-kind>]")
		fmt.Fprintln(w, "  usecase --name <Name>")
		fmt.Fprintln(w, "  port --name <Name> | port --acl [--name <Name>]")
		fmt.Fprintln(w, "  dto --name <Name>")
		fmt.Fprintln(w, "  contract-service --name <Name>")
		fmt.Fprintln(w, "  contract-dto --name <Name>")
		fmt.Fprintln(w, "  contract-event --name <Name>")
		fmt.Fprintln(w, "  http --name <Name> --method <METHOD> --path /path [--transport console|api]")
		fmt.Fprintln(w, "  mcp --name <Name>")
		fmt.Fprintln(w, "  event --name <EventName>")
		fmt.Fprintln(w, "  worker --name <Name> [--interval 1m]")
	}
	return nil
}

func runInit(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dest := fs.String("dest", ".", "target directory")
	name := fs.String("name", "", "project display name")
	modulePath := fs.String("module-path", "", "Go module path")
	app := fs.String("app", "", "app folder name")
	modules := fs.String("modules", "core/core", "context/module pairs")
	api := fs.Bool("api", false, "add cmd/api")
	mcpFlag := fs.Bool("mcp", false, "add cmd/mcp and libs/mcpx")
	seedAdmin := fs.Bool("seedadmin", false, "add cmd/seedadmin")
	sdk := fs.String("sdk", "none", "SDK targets: none, go, ts, go,ts")
	skipVerify := fs.Bool("skip-verify", false, "skip go build/test verification")
	fs.Usage = func() { usage(stderr) }
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if strings.TrimSpace(*modulePath) == "" {
		return fmt.Errorf("--module-path is required (see --help)")
	}
	parsedModules, err := scaffold.ParseModules(*modules)
	if err != nil {
		return err
	}
	sdkGo, sdkTS, err := scaffold.ParseSDKs(*sdk)
	if err != nil {
		return err
	}
	opts := scaffold.Options{
		Dest:       *dest,
		Name:       *name,
		ModulePath: *modulePath,
		App:        *app,
		Modules:    parsedModules,
		API:        *api,
		MCP:        *mcpFlag,
		SeedAdmin:  *seedAdmin,
		SDKGo:      sdkGo,
		SDKTS:      sdkTS,
		SkipVerify: *skipVerify,
	}
	result, err := scaffold.Run(templateRoot(), opts, stderr)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "\nscaffolded %s in %s (app: apps/%s, env prefix: %s)\n", result.Name, result.Dest, result.App, result.EnvPrefix)
	fmt.Fprintln(stdout, "next: run $bootstrapper for docs/, $domain-modeling for CONTEXT.md, then build the first module")
	return nil
}
