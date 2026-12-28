package scaffold

import (
	"fmt"
	"go/format"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	subscriptionsMarker = "\t\t// layout:subscriptions\n"
	workersMarker       = "\t\t// layout:workers\n"
)

// AddEventHandler adds an integration-event handler to cmd/runtime/events and
// registers its subscription in cmd/runtime/wire.go.
func AddEventHandler(dest, module, name string, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if err := validateName("event handler", name); err != nil {
		return nil, err
	}
	p, view, err := resolveModule(dest, module)
	if err != nil {
		return nil, err
	}
	contractsDir := filepath.Join(p.Dest, "server", "apps", p.App, "modules", view.Context, view.Name, "contracts", "events")
	events, err := existingDeclaredNames(contractsDir)
	if err != nil {
		return nil, err
	}
	if _, ok := events[name]; !ok {
		return nil, fmt.Errorf("event type %s not found in %s/contracts/events (run `layout module add contract-event --module %s/%s --name %s` first)", name, module, view.Context, view.Name, name)
	}
	wireRel := fmt.Sprintf("server/apps/%s/cmd/runtime/wire.go", p.App)
	wirePath := filepath.Join(p.Dest, filepath.FromSlash(wireRel))
	wireSrc, err := os.ReadFile(wirePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("runtime wiring not found in project (missing %s)", wireRel)
		}
		return nil, err
	}
	handlerRel := fmt.Sprintf("server/apps/%s/cmd/runtime/events/%s.go", p.App, snakeCase(name))
	handlerPath := filepath.Join(p.Dest, filepath.FromSlash(handlerRel))
	if _, err := os.Stat(handlerPath); err == nil {
		return nil, fmt.Errorf("event handler %s already exists in %s", name, handlerRel)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	importPath := fmt.Sprintf("%s/server/apps/%s/cmd/runtime/events", p.ModulePath, p.App)
	importLine := fmt.Sprintf("\truntimeevents %q", importPath)
	entry := fmt.Sprintf("\t\truntimeevents.New%sHandler(b.Capabilities()).Subscription(),\n", name)
	wireOut, err := patchWire(string(wireSrc), wirePath, importLine, subscriptionsMarker, entry)
	if err != nil {
		return nil, err
	}
	content := eventHandlerSource(p, view, name)
	res := p.newResult()
	write := p.newWriter(func(format string, args ...any) { fmt.Fprintf(log, format, args...) }, res)
	if err := write(handlerRel, []byte(content)); err != nil {
		return res, err
	}
	if err := os.WriteFile(wirePath, wireOut, 0o644); err != nil {
		return res, err
	}
	return res, nil
}

// AddWorker adds a periodic worker to cmd/runtime/worker and registers it in
// cmd/runtime/wire.go.
func AddWorker(dest, module, name string, interval time.Duration, log io.Writer) (*Result, error) {
	if log == nil {
		log = io.Discard
	}
	if err := validateName("worker", name); err != nil {
		return nil, err
	}
	if interval <= 0 {
		return nil, fmt.Errorf("worker interval must be positive")
	}
	p, view, err := resolveModule(dest, module)
	if err != nil {
		return nil, err
	}
	wireRel := fmt.Sprintf("server/apps/%s/cmd/runtime/wire.go", p.App)
	wirePath := filepath.Join(p.Dest, filepath.FromSlash(wireRel))
	wireSrc, err := os.ReadFile(wirePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("runtime wiring not found in project (missing %s)", wireRel)
		}
		return nil, err
	}
	workerRel := fmt.Sprintf("server/apps/%s/cmd/runtime/worker/%s.go", p.App, snakeCase(name))
	workerPath := filepath.Join(p.Dest, filepath.FromSlash(workerRel))
	if _, err := os.Stat(workerPath); err == nil {
		return nil, fmt.Errorf("worker %s already exists in %s", name, workerRel)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	importPath := fmt.Sprintf("%s/server/apps/%s/cmd/runtime/worker", p.ModulePath, p.App)
	importLine := fmt.Sprintf("\truntimeworker %q", importPath)
	entry := fmt.Sprintf("\t\truntimeworker.New%s(b.Capabilities()),\n", name)
	wireOut, err := patchWire(string(wireSrc), wirePath, importLine, workersMarker, entry)
	if err != nil {
		return nil, err
	}
	content := workerSource(p, view, name, interval)
	res := p.newResult()
	write := p.newWriter(func(format string, args ...any) { fmt.Fprintf(log, format, args...) }, res)
	if err := write(workerRel, []byte(content)); err != nil {
		return res, err
	}
	if err := os.WriteFile(wirePath, wireOut, 0o644); err != nil {
		return res, err
	}
	return res, nil
}

func eventHandlerSource(p Project, view moduleView, name string) string {
	return fmt.Sprintf(`package events

import (
	"context"

	"%[1]s/server/apps/%[2]s/internal/bootstrap"
	moduleevents "%[1]s/server/apps/%[2]s/modules/%[3]s/%[4]s/contracts/events"
	sharedevents "%[1]s/server/libs/shared/events"
)

// %[5]sHandler handles %[5]s integration events for the %[3]s/%[4]s module.
type %[5]sHandler struct {
	caps *bootstrap.Capabilities
}

// New%[5]sHandler constructs the %[5]sHandler.
func New%[5]sHandler(caps *bootstrap.Capabilities) *%[5]sHandler {
	return &%[5]sHandler{caps: caps}
}

// Subscription binds the handler to %[5]s integration events.
func (h *%[5]sHandler) Subscription() sharedevents.Subscription {
	return sharedevents.Subscription{
		Event:   moduleevents.%[5]s{},
		Handler: h.Handle,
	}
}

// Handle processes one %[5]s event envelope.
func (h *%[5]sHandler) Handle(ctx context.Context, envelope sharedevents.EventEnvelope) error {
	return nil
}
`, p.ModulePath, p.App, view.Context, view.Name, name)
}

func workerSource(p Project, view moduleView, name string, interval time.Duration) string {
	return fmt.Sprintf(`package worker

import (
	"context"
	"time"

	"%[1]s/server/apps/%[2]s/internal/bootstrap"
)

// %[3]s is a periodic worker for the %[4]s/%[5]s module.
type %[3]s struct {
	caps *bootstrap.Capabilities
}

// New%[3]s constructs the %[3]s worker.
func New%[3]s(caps *bootstrap.Capabilities) *%[3]s {
	return &%[3]s{caps: caps}
}

// Name identifies the worker in logs.
func (w *%[3]s) Name() string { return "%[6]s" }

// Interval is the delay between executions.
func (w *%[3]s) Interval() time.Duration { return %[7]s }

// Work executes one unit of background work.
func (w *%[3]s) Work(ctx context.Context) error {
	return nil
}
`, p.ModulePath, p.App, name, view.Context, view.Name, snakeCase(name), durationExpr(interval))
}

func durationExpr(d time.Duration) string {
	switch {
	case d%time.Hour == 0:
		return fmt.Sprintf("%d * time.Hour", d/time.Hour)
	case d%time.Minute == 0:
		return fmt.Sprintf("%d * time.Minute", d/time.Minute)
	case d%time.Second == 0:
		return fmt.Sprintf("%d * time.Second", d/time.Second)
	case d%time.Millisecond == 0:
		return fmt.Sprintf("%d * time.Millisecond", d/time.Millisecond)
	default:
		return fmt.Sprintf("time.Duration(%d)", int64(d))
	}
}

func patchWire(src, path, importLine, marker, entry string) ([]byte, error) {
	s := src
	if !strings.Contains(s, strings.TrimSpace(importLine)) {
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
	idx := strings.Index(s, marker)
	if idx < 0 {
		return nil, fmt.Errorf("%s: registration marker %q not found", path, strings.TrimSpace(marker))
	}
	if !strings.Contains(s, entry) {
		s = s[:idx] + entry + s[idx:]
	}
	out, err := format.Source([]byte(s))
	if err != nil {
		return nil, fmt.Errorf("format %s: %w", path, err)
	}
	return out, nil
}
