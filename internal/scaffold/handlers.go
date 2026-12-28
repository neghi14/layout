package scaffold

import (
	"fmt"
	"go/format"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var routePathRE = regexp.MustCompile(`^/[A-Za-z0-9._\-/:{}*]*$`)

var httpMethods = map[string]bool{
	"GET":     true,
	"POST":    true,
	"PUT":     true,
	"PATCH":   true,
	"DELETE":  true,
	"HEAD":    true,
	"OPTIONS": true,
}

const mcpPingAnchor = "\tmcpx.NewTool[pingInput, pingOutput](\"ping\", \"Check that the MCP server is reachable\", ping).Register(server)\n"

// AddHTTPHandler adds a handler to the console or api transport and registers
// it on that transport's router.
func AddHTTPHandler(dest, module, name, transport, method, routePath string, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if err := validateName("http handler", name); err != nil {
		return nil, err
	}
	transport = strings.ToLower(strings.TrimSpace(transport))
	if transport != "console" && transport != "api" {
		return nil, fmt.Errorf("invalid --transport %q (use console or api)", transport)
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	if !httpMethods[method] {
		return nil, fmt.Errorf("invalid --method %q (use GET, POST, PUT, PATCH, DELETE, HEAD or OPTIONS)", method)
	}
	if !routePathRE.MatchString(routePath) {
		return nil, fmt.Errorf("invalid --path %q (must start with / and contain only path characters)", routePath)
	}
	p, view, err := resolveModule(dest, module)
	if err != nil {
		return nil, err
	}
	routerRel := fmt.Sprintf("server/apps/%s/cmd/%s/router/router.go", p.App, transport)
	routerPath := filepath.Join(p.Dest, filepath.FromSlash(routerRel))
	routerSrc, err := os.ReadFile(routerPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%s transport not found in project (missing %s)", transport, routerRel)
		}
		return nil, err
	}
	handlerRel := fmt.Sprintf("server/apps/%s/cmd/%s/handlers/%s.go", p.App, transport, snakeCase(name))
	handlerPath := filepath.Join(p.Dest, filepath.FromSlash(handlerRel))
	if _, err := os.Stat(handlerPath); err == nil {
		return nil, fmt.Errorf("http handler %s already exists in %s", name, handlerRel)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	importPath := fmt.Sprintf("%s/server/apps/%s/cmd/%s/handlers", p.ModulePath, p.App, transport)
	routerOut, err := patchRouter(
		string(routerSrc), routerPath, importPath,
		"\tHealth(r, p)\n",
		fmt.Sprintf("\thandlers.Register%s(r, caps)", name),
	)
	if err != nil {
		return nil, err
	}
	content := httpHandlerSource(p, view, name, transport, method, routePath)
	res := p.newResult()
	write := p.newWriter(func(format string, args ...any) { fmt.Fprintf(log, format, args...) }, res)
	if err := write(handlerRel, []byte(content)); err != nil {
		return res, err
	}
	if err := os.WriteFile(routerPath, routerOut, 0o644); err != nil {
		return res, err
	}
	return res, nil
}

// AddMCPHandler adds a typed MCP tool handler and registers it on the MCP server.
func AddMCPHandler(dest, module, name string, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if err := validateName("mcp handler", name); err != nil {
		return nil, err
	}
	p, _, err := resolveModule(dest, module)
	if err != nil {
		return nil, err
	}
	routerRel := fmt.Sprintf("server/apps/%s/cmd/mcp/router/router.go", p.App)
	routerPath := filepath.Join(p.Dest, filepath.FromSlash(routerRel))
	routerSrc, err := os.ReadFile(routerPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("mcp transport not found in project (missing %s)", routerRel)
		}
		return nil, err
	}
	handlerRel := fmt.Sprintf("server/apps/%s/cmd/mcp/handlers/%s.go", p.App, snakeCase(name))
	handlerPath := filepath.Join(p.Dest, filepath.FromSlash(handlerRel))
	if _, err := os.Stat(handlerPath); err == nil {
		return nil, fmt.Errorf("mcp handler %s already exists in %s", name, handlerRel)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	importPath := fmt.Sprintf("%s/server/apps/%s/cmd/mcp/handlers", p.ModulePath, p.App)
	routerOut, err := patchRouter(
		string(routerSrc), routerPath, importPath,
		mcpPingAnchor,
		fmt.Sprintf("\thandlers.Register%s(server, caps)", name),
	)
	if err != nil {
		return nil, err
	}
	content := mcpHandlerSource(p, name)
	res := p.newResult()
	write := p.newWriter(func(format string, args ...any) { fmt.Fprintf(log, format, args...) }, res)
	if err := write(handlerRel, []byte(content)); err != nil {
		return res, err
	}
	if err := os.WriteFile(routerPath, routerOut, 0o644); err != nil {
		return res, err
	}
	return res, nil
}

func httpHandlerSource(p Project, view moduleView, name, transport, method, routePath string) string {
	bodyMethod := method == "POST" || method == "PUT" || method == "PATCH"
	parseBlock := ""
	requestLine := ""
	if bodyMethod {
		parseBlock = fmt.Sprintf("\n\t\t\tvar input %sInput\n\t\t\tif err := c.Parse(&input); err != nil {\n\t\t\t\treturn err\n\t\t\t}", name)
		requestLine = fmt.Sprintf("\t\tRequest:  new(%sInput),\n", name)
	}
	return fmt.Sprintf(`package handlers

import (
	"net/http"

	"github.com/oaswrap/spec/adapter/chiopenapi"

	"%[1]s/server/apps/%[2]s/internal/bootstrap"
	"%[1]s/server/libs/httpx"
)

// %[3]sInput is the input for %[3]s.
type %[3]sInput struct{}

// %[3]sOutput is the output for %[3]s.
type %[3]sOutput struct{}

// Register%[3]s registers %[4]s %[5]s on the %[6]s router.
func Register%[3]s(r chiopenapi.Router, caps *bootstrap.Capabilities) {
	op := httpx.Operation{
		Handler: func(c *httpx.Context) error {%[8]s
			return c.JSON(http.StatusOK, %[3]sOutput{})
		},
		Summary:  "%[3]s",
		Tags:     []string{"%[7]s"},
%[9]s		Status:   http.StatusOK,
		Response: new(httpx.SuccessEnvelope[%[3]sOutput]),
	}
	r.Method("%[4]s", "%[5]s", httpx.Wrap(op.Handler)).With(httpx.OperationOptions(op)...)
}
`, p.ModulePath, p.App, name, method, routePath, transport, title(view.Name), parseBlock, requestLine)
}

func mcpHandlerSource(p Project, name string) string {
	return fmt.Sprintf(`package handlers

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"%[1]s/server/apps/%[2]s/internal/bootstrap"
	"%[1]s/server/libs/mcpx"
)

// %[3]sInput is the input for the %[4]s MCP tool.
type %[3]sInput struct{}

// %[3]sOutput is the output for the %[4]s MCP tool.
type %[3]sOutput struct{}

// Register%[3]s registers the %[4]s tool.
func Register%[3]s(server *mcp.Server, caps *bootstrap.Capabilities) {
	mcpx.NewTool[%[3]sInput, %[3]sOutput]("%[4]s", "%[3]s", handle%[3]s).Register(server)
}

func handle%[3]s(_ context.Context, _ *mcp.CallToolRequest, _ %[3]sInput) (*mcp.CallToolResult, %[3]sOutput, error) {
	return nil, %[3]sOutput{}, nil
}
`, p.ModulePath, p.App, name, snakeCase(name))
}

func patchRouter(src, path, importPath, anchor, callLine string) ([]byte, error) {
	s := src
	importLine := fmt.Sprintf("\t%q", importPath)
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
	idx := strings.Index(s, anchor)
	if idx < 0 {
		return nil, fmt.Errorf("%s: router registration anchor not found", path)
	}
	if !strings.Contains(s, callLine) {
		pos := idx + len(anchor)
		s = s[:pos] + callLine + "\n" + s[pos:]
	}
	out, err := format.Source([]byte(s))
	if err != nil {
		return nil, fmt.Errorf("format %s: %w", path, err)
	}
	return out, nil
}
