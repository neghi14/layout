// Command layout scaffolds the standard project arrangement.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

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
	fmt.Fprint(w, `Usage: layout init [options]

Scaffolds the standard project arrangement into --dest:
  root files · docs/ stubs · server/ (apps/<app> with cmd/{console,runtime,specgen},
  optionally cmd/api, cmd/mcp and cmd/seedadmin, internal/bootstrap, config/ and
  modules/<context>/<module>/, plus libs/) · web/ mobile/ resources/ · optional sdk/

Options:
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

Example:
  layout init --dest ../tucked --name "Tucked" \
    --module-path github.com/neghi14/tucked \
    --modules platform/user,catalog/plans --mcp --sdk go,ts
`)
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
