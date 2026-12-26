// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"maps"
	"slices"
	"sort"

	"github.com/mattn/go-runewidth"

	"scampi.dev/scampi/internal/capability"
	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/target"
)

type Engine struct {
	ctl    controller.Controller
	tgt    target.Target
	cfg    spec.Config
	store  *diagnostic.InputStore
	deploy event.DeployRef // lane identity for events this engine emits
}

func New(ctx diagnostic.Ctx, ctl controller.Controller, cfg spec.Config) (*Engine, error) {
	tgt, err := cfg.Target.Type.Create(ctx, ctl, cfg.Target)
	if err != nil {
		if impact, ok := emitEngineDiagnostic(ctx, cfg.Path, err); ok {
			if impact.ShouldAbort() {
				return nil, AbortError{Causes: []error{err}}
			}
		}
		return nil, err
	}

	noteDigestFallback(ctx, tgt, cfg.TargetName)

	return &Engine{
		ctl: ctl,
		tgt: tgt,
		cfg: cfg,
	}, nil
}

// NewWithTarget creates an engine with a pre-created target.
// Use this for testing when you need to provide a specific target instance.
func NewWithTarget(
	_ diagnostic.Ctx,
	ctl controller.Controller,
	cfg spec.Config,
	tgt target.Target,
) (*Engine, error) {
	return &Engine{
		ctl: ctl,
		tgt: tgt,
		cfg: cfg,
	}, nil
}

func (e *Engine) Close() {
	if closer, ok := e.tgt.(target.Closer); ok {
		closer.Close()
	}
}

// storeInputFiles reads the input files each step declares via SourcePaths
// (template sources, copy sources) and registers them in the InputStore so
// the renderer can quote lines from them in diagnostics.
func (e *Engine) storeInputFiles(ctx diagnostic.Ctx, p spec.Plan) {
	if e.store == nil {
		return
	}
	for _, act := range p.Deploy.Steps {
		sr, ok := act.(spec.StepInputs)
		if !ok {
			continue
		}
		for _, path := range sr.Inputs() {
			if data, err := e.ctl.ReadFile(ctx, path); err == nil {
				e.store.AddFile(path, data)
			}
		}
	}
}

// forEachResolvedOffline is like forEachResolved but skips target creation.
// Used by plan and inspect (list mode) which never touch the target.
func forEachResolvedOffline(
	ctx diagnostic.Ctx,
	cfgPath string,
	store *diagnostic.InputStore,
	opts spec.ResolveOptions,
	run func(ctx diagnostic.Ctx, e *Engine) error,
) error {
	ctl := controller.WithRoot(cfgPath, controller.Posix{})
	cfg, err := LoadConfig(ctx, cfgPath, store, ctl)
	if err != nil {
		return err
	}

	resolved, err := ResolveMultiple(cfg, opts)
	if err != nil {
		if impact, ok := emitEngineDiagnostic(ctx, cfgPath, err); ok {
			if impact.ShouldAbort() {
				return AbortError{Causes: []error{err}}
			}
		}
		return err
	}

	allCaps := capabilityTarget{caps: capability.All}
	return runPlansConcurrent(ctx, resolved, func(ctx diagnostic.Ctx, dr event.DeployRef, res spec.Config) error {
		e, err := NewWithTarget(ctx, ctl, res, allCaps)
		if err != nil {
			return err
		}
		defer e.Close()
		e.store = store
		e.deploy = dr
		return run(ctx, e)
	})
}

func forEachResolved(
	ctx diagnostic.Ctx,
	cfgPath string,
	store *diagnostic.InputStore,
	opts spec.ResolveOptions,
	run func(ctx diagnostic.Ctx, e *Engine) error,
) error {
	ctl := controller.WithRoot(cfgPath, controller.Posix{})
	cfg, err := LoadConfig(ctx, cfgPath, store, ctl)
	if err != nil {
		return err
	}

	resolved, err := ResolveMultiple(cfg, opts)
	if err != nil {
		if impact, ok := emitEngineDiagnostic(ctx, cfgPath, err); ok {
			if impact.ShouldAbort() {
				return AbortError{Causes: []error{err}}
			}
		}
		return err
	}

	return runPlansConcurrent(ctx, resolved, func(ctx diagnostic.Ctx, dr event.DeployRef, res spec.Config) error {
		e, err := New(ctx, ctl, res)
		if err != nil {
			return err
		}
		defer e.Close()
		e.store = store
		e.deploy = dr
		return run(ctx, e)
	})
}

// runPlansConcurrent runs resolved plans level-by-level according to
// the cross-deploy resource graph: nodes within a level run in
// parallel, level boundaries enforce ordering. A failure in one plan
// does not cancel siblings within the level, but downstream levels
// inherit the failure (their producers couldn't satisfy them, so they
// abort). ctx cancellation (e.g. SIGINT) propagates to all in-flight
// plans. See #275.
//
// Concurrency within a level is unbounded - see #236 for the
// rationale and follow-ups for a tunable cap if real configs hit
// shared-infra limits.
func runPlansConcurrent(
	ctx diagnostic.Ctx,
	resolved []spec.Config,
	work func(ctx diagnostic.Ctx, dr event.DeployRef, res spec.Config) error,
) error {
	if len(resolved) == 1 {
		// Single lane: empty Name keeps the output untagged; the step total still
		// drives the live-region progress footer.
		return work(ctx, event.DeployRef{RunTotalSteps: len(resolved[0].Steps)}, resolved[0])
	}

	graph, err := buildDeployGraph(resolved)
	if err != nil {
		return err
	}

	// Assign lane ordinals level-major, declaration order within a level, so
	// every deploy has a stable identity for the render Sequencer's per-deploy
	// cursor and for tagging. nameW is the widest lane name, so the renderer can
	// pad tags and keep the step indexes aligned across lanes.
	ordOf := make(map[*deployNode]int)
	ord, nameW, totalSteps := 0, 0, 0
	for _, level := range graph.levels {
		nodes := append([]*deployNode(nil), level...)
		sort.Slice(nodes, func(i, j int) bool { return nodes[i].idx < nodes[j].idx })
		for _, n := range nodes {
			ordOf[n] = ord
			ord++
			totalSteps += len(n.res.Steps)
			// Display columns, not bytes: the renderer pads tags against this
			// with the same measure (see cli.deployTag).
			if w := runewidth.StringWidth(n.res.DeployName); w > nameW {
				nameW = w
			}
		}
	}

	causes := runDeployDAG(ctx, graph, ordOf, nameW, totalSteps, work)

	if len(causes) == 1 {
		return causes[0]
	}
	if len(causes) > 0 {
		return AbortError{Causes: causes}
	}
	return nil
}

// runDeployDAG fires each deploy the moment its own upstream deps settle,
// rather than when its whole level does: a slow independent deploy in an
// early tier no longer stalls dependents that never touch it (#436).
//
// Bookkeeping lives in this one goroutine and workers only report back, so
// there are no locks and no error-triggered cancellation. That last part is
// deliberate and load-bearing: a failing deploy must NOT cancel the ones
// running beside it, because they target independent systems. Only the
// parent ctx (e.g. SIGINT) reaches the workers.
//
// Failure propagates per edge, not per level (#275): a node whose producer
// failed is skipped rather than raced into ops that need resources the
// producer never created, and the skip passes to its own dependents. Deploys
// that never depended on the failure run to completion.
func runDeployDAG(
	ctx diagnostic.Ctx,
	graph *deployGraph,
	ordOf map[*deployNode]int,
	nameW int,
	totalSteps int,
	work func(ctx diagnostic.Ctx, dr event.DeployRef, res spec.Config) error,
) []error {
	type outcome struct {
		node    *deployNode
		err     error
		skipped bool
	}

	pending := make(map[*deployNode]int, len(graph.nodes))
	dependents := make(map[*deployNode][]*deployNode, len(graph.nodes))
	for _, n := range graph.nodes {
		pending[n] = len(n.deps)
		for _, d := range n.deps {
			dependents[d] = append(dependents[d], n)
		}
	}

	doomed := make(map[*deployNode]bool, len(graph.nodes))
	done := make(chan outcome)

	var ready []*deployNode
	for _, n := range graph.nodes {
		if pending[n] == 0 {
			ready = append(ready, n)
		}
	}

	launch := func(n *deployNode) {
		if doomed[n] {
			// Its producer failed, so the resources it requires were never
			// created. Report nothing extra - the producer's own error is
			// the diagnosis - and let its dependents inherit the skip.
			go func() { done <- outcome{node: n, skipped: true} }()
			return
		}
		dr := event.DeployRef{
			Name:          n.res.DeployName,
			Ordinal:       ordOf[n],
			MaxNameWidth:  nameW,
			RunTotalSteps: totalSteps,
		}
		go func() { done <- outcome{node: n, err: work(ctx, dr, n.res)} }()
	}

	// Causes are keyed by lane ordinal and sorted at the end: completion
	// order is a race, and a run's error list must not depend on which host
	// answered first.
	byOrdinal := make(map[int]error)

	// Terminates because every node is launched exactly once and reports
	// exactly once; a graph that could stall here would have to contain a
	// cycle, which buildDeployGraph rejects.
	for remaining := len(graph.nodes); remaining > 0; remaining-- {
		for _, n := range ready {
			launch(n)
		}
		ready = ready[:0]

		o := <-done
		if o.err != nil {
			byOrdinal[ordOf[o.node]] = o.err
		}
		blocked := o.err != nil || o.skipped
		for _, d := range dependents[o.node] {
			if blocked {
				doomed[d] = true
			}
			pending[d]--
			if pending[d] == 0 {
				ready = append(ready, d)
			}
		}
	}

	ordinals := slices.Sorted(maps.Keys(byOrdinal))
	causes := make([]error, 0, len(ordinals))
	for _, o := range ordinals {
		causes = append(causes, byOrdinal[o])
	}
	return causes
}
