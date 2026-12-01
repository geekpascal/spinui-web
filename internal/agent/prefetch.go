package agent

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"

	"spinui/internal/tools"
)

// prefetchWorkers caps how many warm-up reads run at once so cache warming never
// opens an unbounded number of files or saturates the sandbox.
const prefetchWorkers = 4

// projectType is the detected stack for a project, surfaced on the "prefetch"
// event so the UI can show what the warm-up found.
type projectType string

const (
	projUnknown projectType = "unknown"
	projGo      projectType = "go"
	projNode    projectType = "node"
	projPython  projectType = "python"
	projStatic  projectType = "static"
)

// prefetchItem is a single read-only tool invocation to warm into the cache.
type prefetchItem struct {
	name string
	args string // JSON args
}

// fileProbe lets project-type detection read a file without depending on the
// full Registry (kept small so it can be unit-tested with a fake).
type fileProbe interface {
	ReadFile(path string) (string, bool)
}

// Prefetcher warms the intra-turn tool cache in the background while the model
// streams. It is deliberately read-only and never starts long-running processes,
// so it cannot hang the browser or trigger an unresponsive-window warning.
type Prefetcher struct {
	workers int
	running atomic.Bool
}

// NewPrefetcher returns a Prefetcher with a sane default worker count.
func NewPrefetcher() *Prefetcher {
	return &Prefetcher{workers: prefetchWorkers}
}

// Warm runs the read-only warm-up list concurrently and populates the shared
// intra-turn cache.
func (p *Prefetcher) Warm(reg *tools.Registry) {
	p.WarmContext(context.Background(), reg)
}

// WarmContext runs the read-only warm-up list concurrently while respecting ctx
// cancellation and skipping overlapping runs so fast steps never pile up.
func (p *Prefetcher) WarmContext(ctx context.Context, reg *tools.Registry) {
	if reg == nil || ctx.Err() != nil {
		return
	}
	if !p.running.CompareAndSwap(false, true) {
		return
	}
	defer p.running.Store(false)

	project := reg.ActiveProjectName()
	items := warmList(project)
	if len(items) == 0 {
		return
	}

	sem := make(chan struct{}, p.workers)
	var wg sync.WaitGroup
	for _, it := range items {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Done()
			wg.Wait()
			return
		}
		go func(it prefetchItem) {
			defer wg.Done()
			defer func() { <-sem }()
			if ctx.Err() != nil {
				return
			}
			// runToolCachedCtx caches successful read-only results; errors (e.g. a
			// missing .spinui/plan.md) are simply skipped and never cached.
			runToolCachedCtx(ctx, reg, it.name, it.args)
		}(it)
	}
	wg.Wait()
}

// warmList returns the cheap, high-frequency read-only calls the agent is most
// likely to make next for the given active project (or workspace root).
func warmList(project string) []prefetchItem {
	items := make([]prefetchItem, 0, 8)
	if project != "" {
		items = append(items,
			prefetchItem{name: "list_dir", args: jsonArgs(map[string]string{"path": project})},
			prefetchItem{name: "read_file", args: jsonArgs(map[string]string{"path": project + "/.spinui/plan.md"})},
			prefetchItem{name: "read_file", args: jsonArgs(map[string]string{"path": project + "/.spinui/design.md"})},
			prefetchItem{name: "read_file", args: jsonArgs(map[string]string{"path": project + "/.spinui/arch.md"})},
			prefetchItem{name: "read_file", args: jsonArgs(map[string]string{"path": project + "/package.json"})},
			prefetchItem{name: "read_file", args: jsonArgs(map[string]string{"path": project + "/go.mod"})},
			prefetchItem{name: "read_file", args: jsonArgs(map[string]string{"path": project + "/requirements.txt"})},
			prefetchItem{name: "git_history", args: jsonArgs(map[string]string{"project": project})},
		)
		return items
	}
	return []prefetchItem{
		{name: "list_dir", args: "{}"},
		{name: "list_projects", args: "{}"},
	}
}

// detectProjectType inspects marker files to guess the project stack. It is
// cheap (a handful of file probes) and is emitted on the "prefetch" event.
func detectProjectType(probe fileProbe, project string) projectType {
	if project == "" {
		return projUnknown
	}
	if _, ok := probe.ReadFile(project + "/go.mod"); ok {
		return projGo
	}
	if _, ok := probe.ReadFile(project + "/package.json"); ok {
		return projNode
	}
	if _, ok := probe.ReadFile(project + "/requirements.txt"); ok {
		return projPython
	}
	if _, ok := probe.ReadFile(project + "/pyproject.toml"); ok {
		return projPython
	}
	if _, ok := probe.ReadFile(project + "/index.html"); ok {
		return projStatic
	}
	return projUnknown
}

func jsonArgs(m map[string]string) string {
	b, _ := json.Marshal(m)
	return string(b)
}
