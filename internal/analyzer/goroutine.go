package analyzer

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JAICHANGPARK/godori/internal/model"
	"golang.org/x/tools/go/packages"
)

// AnalyzeStatic inspects AST and type information across loaded packages to map
// goroutine spawns and detect static goroutine, memory, and resource leak risks.
func AnalyzeStatic(pkgs []*packages.Package, targetDir string, snippets *SnippetReader) ([]model.GoroutineSpawn, []model.Finding) {
	var spawns []model.GoroutineSpawn
	var findings []model.Finding
	seenFiles := make(map[string]struct{})

	for _, pkg := range pkgs {
		if pkg == nil || pkg.TypesInfo == nil || pkg.Fset == nil {
			continue
		}
		mapTracker := newPkgMapTracker(pkg)
		funcDecls := collectPkgFuncDecls(pkg)
		for _, file := range pkg.Syntax {
			if isGeneratedFile(file) {
				continue
			}
			absFile := filepath.Clean(pkg.Fset.Position(file.Package).Filename)
			if targetDir != "" && !isUnderDir(targetDir, absFile) {
				continue
			}
			if _, exists := seenFiles[absFile]; exists {
				continue
			}
			seenFiles[absFile] = struct{}{}

			fa := &fileAnalyzer{
				pkg:          pkg,
				file:         file,
				absFile:      absFile,
				relFile:      relPath(targetDir, absFile),
				snippets:     snippets,
				spawns:       &spawns,
				findings:     &findings,
				mapTracker:   mapTracker,
				pkgFuncDecls: funcDecls,
			}
			fa.analyzeFile()
		}
		mapTracker.emitFindings(&findings, snippets)
	}

	slices.SortFunc(spawns, func(a, b model.GoroutineSpawn) int {
		if c := cmp.Compare(a.RelFile, b.RelFile); c != 0 {
			return c
		}
		return cmp.Compare(a.Line, b.Line)
	})

	slices.SortFunc(findings, func(a, b model.Finding) int {
		if c := cmp.Compare(severityRank(a.Severity), severityRank(b.Severity)); c != 0 {
			return c
		}
		if c := cmp.Compare(a.RelFile, b.RelFile); c != 0 {
			return c
		}
		return cmp.Compare(a.Line, b.Line)
	})

	return spawns, findings
}

func severityRank(sev string) int {
	switch sev {
	case "high":
		return 0
	case "medium":
		return 1
	case "low":
		return 2
	default:
		return 3
	}
}

func isGeneratedFile(file *ast.File) bool {
	for _, cg := range file.Comments {
		for _, c := range cg.List {
			if strings.Contains(c.Text, "Code generated") && strings.Contains(c.Text, "DO NOT EDIT") {
				return true
			}
		}
	}
	return false
}

type fileAnalyzer struct {
	pkg              *packages.Package
	file             *ast.File
	absFile          string
	relFile          string
	snippets         *SnippetReader
	spawns           *[]model.GoroutineSpawn
	findings         *[]model.Finding
	boundedErrGroups map[types.Object]bool
	mapTracker       *pkgMapTracker
	pkgFuncDecls     map[*types.Func]*ast.FuncDecl
}

func (fa *fileAnalyzer) analyzeFile() {
	for _, decl := range fa.file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Body != nil {
				name := funcDeclName(d)
				fa.analyzeFuncBody(name, d.Body, d.Type)
			}
		case *ast.GenDecl:
			// Also inspect top-level func literals if any.
			ast.Inspect(d, func(n ast.Node) bool {
				if fn, ok := n.(*ast.FuncLit); ok && fn.Body != nil {
					fa.analyzeFuncBody("<init/var>", fn.Body, fn.Type)
					return false
				}
				return true
			})
		}
	}
}

func (fa *fileAnalyzer) analyzeFuncBody(caller string, body *ast.BlockStmt, funcType *ast.FuncType) {
	fa.boundedErrGroups = fa.findBoundedErrGroups(body)
	defer func() { fa.boundedErrGroups = nil }()

	// Track local variables for missing cancel, unclosed ticker, HTTP body, ReadAll, subslice retention, and slice append.
	fa.checkCancelAndTickerLeaks(body)
	fa.checkLoopSliceAppend(body)
	fa.checkUnboundedReadAll(body)
	fa.checkUnclosedHTTPBody(body)
	fa.checkSubsliceRetention(body, funcType)
	fa.checkDecompressionBomb(body)
	fa.checkUnclosedSQLRows(body)
	fa.checkHTTPNoTimeout(body)
	fa.checkSyncPoolOversizedPut(body)
	if fa.mapTracker != nil {
		fa.mapTracker.inspectFunc(body, fa.absFile, fa.relFile)
	}

	// Walk statements tracking loop nesting and goroutine spawns.
	fa.walkStmt(caller, body, 0, false)
}

func (fa *fileAnalyzer) walkStmt(caller string, node ast.Node, loopDepth int, loopHasLimiter bool) {
	if node == nil {
		return
	}

	switch n := node.(type) {
	case *ast.BlockStmt:
		for _, stmt := range n.List {
			fa.walkStmt(caller, stmt, loopDepth, loopHasLimiter)
		}
	case *ast.ForStmt:
		hasLim := loopHasLimiter || fa.blockHasLimiter(n.Body)
		fa.walkExpr(caller, n.Init, loopDepth+1, hasLim)
		fa.walkExpr(caller, n.Cond, loopDepth+1, hasLim)
		fa.walkExpr(caller, n.Post, loopDepth+1, hasLim)
		fa.walkStmt(caller, n.Body, loopDepth+1, hasLim)
	case *ast.RangeStmt:
		hasLim := loopHasLimiter || fa.blockHasLimiter(n.Body)
		fa.walkExpr(caller, n.X, loopDepth+1, hasLim)
		fa.walkStmt(caller, n.Body, loopDepth+1, hasLim)
	case *ast.IfStmt:
		fa.walkStmt(caller, n.Init, loopDepth, loopHasLimiter)
		fa.walkExpr(caller, n.Cond, loopDepth, loopHasLimiter)
		fa.walkStmt(caller, n.Body, loopDepth, loopHasLimiter)
		fa.walkStmt(caller, n.Else, loopDepth, loopHasLimiter)
	case *ast.SwitchStmt:
		fa.walkStmt(caller, n.Init, loopDepth, loopHasLimiter)
		fa.walkExpr(caller, n.Tag, loopDepth, loopHasLimiter)
		fa.walkStmt(caller, n.Body, loopDepth, loopHasLimiter)
	case *ast.TypeSwitchStmt:
		fa.walkStmt(caller, n.Init, loopDepth, loopHasLimiter)
		fa.walkStmt(caller, n.Assign, loopDepth, loopHasLimiter)
		fa.walkStmt(caller, n.Body, loopDepth, loopHasLimiter)
	case *ast.SelectStmt:
		fa.walkStmt(caller, n.Body, loopDepth, loopHasLimiter)
	case *ast.CaseClause:
		for _, e := range n.List {
			fa.walkExpr(caller, e, loopDepth, loopHasLimiter)
		}
		for _, stmt := range n.Body {
			fa.walkStmt(caller, stmt, loopDepth, loopHasLimiter)
		}
	case *ast.CommClause:
		fa.walkStmt(caller, n.Comm, loopDepth, loopHasLimiter)
		for _, stmt := range n.Body {
			fa.walkStmt(caller, stmt, loopDepth, loopHasLimiter)
		}
	case *ast.DeferStmt:
		if loopDepth > 0 {
			line := fa.lineOf(n.Pos())
			*fa.findings = append(*fa.findings, model.Finding{
				RuleID:     "MEMORY_DEFER_IN_LOOP",
				Severity:   "medium",
				Category:   "resource",
				Title:      "defer called inside a loop",
				Message:    "Deferred calls inside loops do not run until the enclosing function returns, retaining memory and open descriptors.",
				Suggestion: "Extract the loop body into a helper function or close/release the resource explicitly at the end of each iteration.",
				Package:    fa.pkg.PkgPath,
				File:       fa.absFile,
				RelFile:    fa.relFile,
				Line:       line,
				Snippet:    fa.snippets.Read(fa.absFile, line, 3),
			})
		}
		fa.walkExpr(caller, n.Call, loopDepth, loopHasLimiter)
	case *ast.GoStmt:
		fa.handleGoStmt(caller, n, loopDepth > 0, loopHasLimiter)
	case *ast.AssignStmt:
		if loopDepth > 0 && n.Tok == token.ADD_ASSIGN && len(n.Lhs) == 1 {
			if tv, ok := fa.pkg.TypesInfo.Types[n.Lhs[0]]; ok && isStringType(tv.Type) {
				line := fa.lineOf(n.Pos())
				*fa.findings = append(*fa.findings, model.Finding{
					RuleID:     "MEMORY_LOOP_STRING_CONCAT",
					Severity:   "low",
					Category:   "memory",
					Title:      "String concatenation (+=) inside loop",
					Message:    "Repeated string += in a loop allocates O(N^2) intermediate strings on the heap.",
					Suggestion: "Use strings.Builder (optionally calling Grow) instead of += inside loops.",
					Package:    fa.pkg.PkgPath,
					File:       fa.absFile,
					RelFile:    fa.relFile,
					Line:       line,
					Snippet:    fa.snippets.Read(fa.absFile, line, 3),
				})
			}
		}
		for _, rhs := range n.Rhs {
			fa.walkExpr(caller, rhs, loopDepth, loopHasLimiter)
		}
	case *ast.ExprStmt:
		fa.walkExpr(caller, n.X, loopDepth, loopHasLimiter)
	case *ast.ReturnStmt:
		for _, r := range n.Results {
			fa.walkExpr(caller, r, loopDepth, loopHasLimiter)
		}
	case *ast.SendStmt:
		fa.walkExpr(caller, n.Chan, loopDepth, loopHasLimiter)
		fa.walkExpr(caller, n.Value, loopDepth, loopHasLimiter)
	case *ast.DeclStmt:
		if gd, ok := n.Decl.(*ast.GenDecl); ok {
			for _, spec := range gd.Specs {
				if vs, ok := spec.(*ast.ValueSpec); ok {
					for _, v := range vs.Values {
						fa.walkExpr(caller, v, loopDepth, loopHasLimiter)
					}
				}
			}
		}
	}
}

func (fa *fileAnalyzer) walkExpr(caller string, expr ast.Node, loopDepth int, loopHasLimiter bool) {
	if expr == nil {
		return
	}
	ast.Inspect(expr, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			if loopDepth > 0 && fa.isStdCall(call, "time", "After") {
				line := fa.lineOf(call.Pos())
				*fa.findings = append(*fa.findings, model.Finding{
					RuleID:     "MEMORY_TIME_AFTER_IN_LOOP",
					Severity:   "high",
					Category:   "memory",
					Title:      "time.After() called inside a loop",
					Message:    "time.After inside a loop allocates a new timer every iteration that is not freed until it fires.",
					Suggestion: "Create a single timer with time.NewTimer before the loop and Reset it (with Stop/drain), or use time.NewTicker.",
					Package:    fa.pkg.PkgPath,
					File:       fa.absFile,
					RelFile:    fa.relFile,
					Line:       line,
					Snippet:    fa.snippets.Read(fa.absFile, line, 3),
				})
			}
			fa.checkModernGoSpawnCall(caller, call, loopDepth > 0, loopHasLimiter)
			fa.checkRegexpCompile(call, loopDepth > 0)
		}
		return true
	})
}

func (fa *fileAnalyzer) checkModernGoSpawnCall(caller string, call *ast.CallExpr, inLoop, loopHasLimiter bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Go" || len(call.Args) == 0 {
		return
	}
	tv, ok := fa.pkg.TypesInfo.Types[sel.X]
	if !ok || tv.Type == nil {
		return
	}
	typeStr := tv.Type.String()
	isWG := strings.Contains(typeStr, "sync.WaitGroup")
	isEG := strings.Contains(typeStr, "errgroup.Group")
	if !isWG && !isEG {
		return
	}

	line := fa.lineOf(call.Pos())
	argDesc := exprSummary(call.Args[0])
	target := "wg.Go(" + argDesc + ")"
	if isEG {
		target = "errgroup.Go(" + argDesc + ")"
	}
	hasCtx := fa.subtreeHasCancellation(call)
	hasLimiter := loopHasLimiter
	if isEG {
		if id, ok := sel.X.(*ast.Ident); ok {
			if obj := fa.pkg.TypesInfo.Uses[id]; obj != nil && fa.boundedErrGroups[obj] {
				hasLimiter = true
			}
		}
	}

	*fa.spawns = append(*fa.spawns, model.GoroutineSpawn{
		Package:      fa.pkg.PkgPath,
		Caller:       caller,
		Target:       target,
		File:         fa.absFile,
		RelFile:      fa.relFile,
		Line:         line,
		InLoop:       inLoop,
		HasContext:   hasCtx,
		HasWaitGroup: isWG,
		HasLimiter:   hasLimiter,
		Snippet:      fa.snippets.Read(fa.absFile, line, 3),
	})

	if inLoop && !hasLimiter {
		*fa.findings = append(*fa.findings, model.Finding{
			RuleID:     "GOROUTINE_UNBOUNDED_LOOP",
			Severity:   "high",
			Category:   "goroutine",
			Title:      "Unbounded goroutine spawn inside loop",
			Message:    "Spawning goroutines inside a loop without a semaphore, worker pool, or errgroup.SetLimit can exhaust memory and scheduler capacity.",
			Suggestion: "Bound concurrency with a buffered semaphore channel, a fixed worker pool, or errgroup.Group.SetLimit.",
			Package:    fa.pkg.PkgPath,
			File:       fa.absFile,
			RelFile:    fa.relFile,
			Line:       line,
			Snippet:    fa.snippets.Read(fa.absFile, line, 3),
		})
	}

	if fnLit, ok := call.Args[0].(*ast.FuncLit); ok && fnLit.Body != nil {
		if fa.hasInfiniteLoopOrBlockingRecv(fnLit.Body) && !hasCtx {
			*fa.findings = append(*fa.findings, model.Finding{
				RuleID:     "GOROUTINE_NO_CANCEL",
				Severity:   "high",
				Category:   "goroutine",
				Title:      "Goroutine has no cancellation signal",
				Message:    "Goroutine contains an infinite loop or blocking channel operation without referencing context.Context or a done/stop channel.",
				Suggestion: "Pass context.Context (or a done channel) and select on <-ctx.Done() so the goroutine can exit cleanly.",
				Package:    fa.pkg.PkgPath,
				File:       fa.absFile,
				RelFile:    fa.relFile,
				Line:       line,
				Snippet:    fa.snippets.Read(fa.absFile, line, 3),
			})
		}
	}
}

func (fa *fileAnalyzer) handleGoStmt(caller string, gs *ast.GoStmt, inLoop bool, loopHasLimiter bool) {
	line := fa.lineOf(gs.Pos())
	target := exprSummary(gs.Call.Fun)
	hasCtx := fa.subtreeHasCancellation(gs.Call)
	hasWG := fa.subtreeHasWaitGroupDone(gs.Call)

	*fa.spawns = append(*fa.spawns, model.GoroutineSpawn{
		Package:      fa.pkg.PkgPath,
		Caller:       caller,
		Target:       target,
		File:         fa.absFile,
		RelFile:      fa.relFile,
		Line:         line,
		InLoop:       inLoop,
		HasContext:   hasCtx,
		HasWaitGroup: hasWG,
		HasLimiter:   loopHasLimiter,
		Snippet:      fa.snippets.Read(fa.absFile, line, 3),
	})

	if inLoop && !loopHasLimiter {
		*fa.findings = append(*fa.findings, model.Finding{
			RuleID:     "GOROUTINE_UNBOUNDED_LOOP",
			Severity:   "high",
			Category:   "goroutine",
			Title:      "Unbounded goroutine spawn inside loop",
			Message:    "Spawning goroutines inside a loop without a semaphore, worker pool, or errgroup.SetLimit can exhaust memory and scheduler capacity.",
			Suggestion: "Bound concurrency with a buffered semaphore channel, a fixed worker pool, or errgroup.Group.SetLimit.",
			Package:    fa.pkg.PkgPath,
			File:       fa.absFile,
			RelFile:    fa.relFile,
			Line:       line,
			Snippet:    fa.snippets.Read(fa.absFile, line, 3),
		})
	}

	if fnLit, ok := gs.Call.Fun.(*ast.FuncLit); ok && fnLit.Body != nil {
		if fa.hasInfiniteLoopOrBlockingRecv(fnLit.Body) && !hasCtx {
			*fa.findings = append(*fa.findings, model.Finding{
				RuleID:     "GOROUTINE_NO_CANCEL",
				Severity:   "high",
				Category:   "goroutine",
				Title:      "Goroutine has no cancellation signal",
				Message:    "Goroutine contains an infinite loop or blocking channel operation without referencing context.Context or a done/stop channel.",
				Suggestion: "Pass context.Context (or a done channel) and select on <-ctx.Done() so the goroutine can exit cleanly.",
				Package:    fa.pkg.PkgPath,
				File:       fa.absFile,
				RelFile:    fa.relFile,
				Line:       line,
				Snippet:    fa.snippets.Read(fa.absFile, line, 3),
			})
		}

		if wgLine, found := fa.findWaitGroupAddInNode(fnLit.Body); found {
			*fa.findings = append(*fa.findings, model.Finding{
				RuleID:     "GOROUTINE_WG_ADD_IN_GO",
				Severity:   "high",
				Category:   "goroutine",
				Title:      "sync.WaitGroup.Add called inside goroutine",
				Message:    "Calling wg.Add inside the spawned goroutine races with wg.Wait(), causing Wait() to return prematurely.",
				Suggestion: "Call wg.Add(1) before `go func()`, or use Go 1.25+ `wg.Go(func() { ... })`.",
				Package:    fa.pkg.PkgPath,
				File:       fa.absFile,
				RelFile:    fa.relFile,
				Line:       wgLine,
				Snippet:    fa.snippets.Read(fa.absFile, wgLine, 3),
			})
		}
	} else if calleeDecl := fa.resolveCalleeFuncDecl(gs.Call.Fun); calleeDecl != nil && calleeDecl.Body != nil {
		calleeHasCtx := hasCtx || fa.subtreeHasCancellation(calleeDecl.Type.Params) || fa.subtreeHasCancellation(calleeDecl.Body)
		if fa.hasInfiniteLoopOrBlockingRecv(calleeDecl.Body) && !calleeHasCtx {
			*fa.findings = append(*fa.findings, model.Finding{
				RuleID:     "GOROUTINE_NO_CANCEL",
				Severity:   "high",
				Category:   "goroutine",
				Title:      "Goroutine has no cancellation signal",
				Message:    "Spawned function contains an infinite loop or blocking channel operation without referencing context.Context or a done/stop channel.",
				Suggestion: "Pass context.Context (or a done channel) to the worker function and select on <-ctx.Done() so the goroutine can exit cleanly.",
				Package:    fa.pkg.PkgPath,
				File:       fa.absFile,
				RelFile:    fa.relFile,
				Line:       line,
				Snippet:    fa.snippets.Read(fa.absFile, line, 3),
			})
		}
	}
}

func (fa *fileAnalyzer) checkCancelAndTickerLeaks(body *ast.BlockStmt) {
	type tickerVar struct {
		obj  types.Object
		line int
	}
	type cancelVar struct {
		obj  types.Object
		line int
	}

	var tickers []tickerVar
	var cancels []cancelVar
	stoppedTickers := make(map[types.Object]bool)
	usedCancels := make(map[types.Object]bool)
	returnedObjs := make(map[types.Object]bool)

	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			if len(node.Rhs) == 1 {
				if call, ok := node.Rhs[0].(*ast.CallExpr); ok {
					// context.WithCancel / WithTimeout / WithDeadline (+ Cause variants)
					if fa.isContextCancelCreator(call) && len(node.Lhs) >= 2 {
						cancelExpr := node.Lhs[1]
						if ident, ok := cancelExpr.(*ast.Ident); ok {
							if ident.Name == "_" {
								line := fa.lineOf(call.Pos())
								*fa.findings = append(*fa.findings, model.Finding{
									RuleID:     "GOROUTINE_MISSING_CANCEL",
									Severity:   "high",
									Category:   "goroutine",
									Title:      "context cancel function discarded",
									Message:    "Discarding the cancel function from context.WithCancel/WithTimeout/WithDeadline leaks internal timer/goroutine resources until the parent context ends.",
									Suggestion: "Capture `cancel` and call `defer cancel()` immediately.",
									Package:    fa.pkg.PkgPath,
									File:       fa.absFile,
									RelFile:    fa.relFile,
									Line:       line,
									Snippet:    fa.snippets.Read(fa.absFile, line, 3),
								})
							} else if obj := fa.pkg.TypesInfo.Defs[ident]; obj != nil {
								cancels = append(cancels, cancelVar{obj: obj, line: fa.lineOf(call.Pos())})
							}
						}
					}

					// time.NewTicker
					if fa.isStdCall(call, "time", "NewTicker") && len(node.Lhs) >= 1 {
						if ident, ok := node.Lhs[0].(*ast.Ident); ok && ident.Name != "_" {
							if obj := fa.pkg.TypesInfo.Defs[ident]; obj != nil {
								tickers = append(tickers, tickerVar{obj: obj, line: fa.lineOf(call.Pos())})
							}
						}
					}
				}
			}
		case *ast.CallExpr:
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Stop" {
				if id, ok := sel.X.(*ast.Ident); ok {
					if obj := fa.pkg.TypesInfo.Uses[id]; obj != nil {
						stoppedTickers[obj] = true
					}
				}
			}
			if id, ok := node.Fun.(*ast.Ident); ok {
				if obj := fa.pkg.TypesInfo.Uses[id]; obj != nil {
					usedCancels[obj] = true
				}
			}
			for _, arg := range node.Args {
				if id, ok := arg.(*ast.Ident); ok {
					if obj := fa.pkg.TypesInfo.Uses[id]; obj != nil {
						usedCancels[obj] = true
					}
				}
			}
		case *ast.ReturnStmt:
			for _, res := range node.Results {
				if id, ok := res.(*ast.Ident); ok {
					if obj := fa.pkg.TypesInfo.Uses[id]; obj != nil {
						returnedObjs[obj] = true
					}
				}
			}
		}
		return true
	})

	for _, c := range cancels {
		if !usedCancels[c.obj] && !returnedObjs[c.obj] {
			*fa.findings = append(*fa.findings, model.Finding{
				RuleID:     "GOROUTINE_MISSING_CANCEL",
				Severity:   "high",
				Category:   "goroutine",
				Title:      "context cancel function never called",
				Message:    "Cancel function is assigned but never invoked or returned, leaking context timers and child state.",
				Suggestion: "Add `defer cancel()` right after creating the cancellable context.",
				Package:    fa.pkg.PkgPath,
				File:       fa.absFile,
				RelFile:    fa.relFile,
				Line:       c.line,
				Snippet:    fa.snippets.Read(fa.absFile, c.line, 3),
			})
		}
	}

	for _, tk := range tickers {
		if !stoppedTickers[tk.obj] && !returnedObjs[tk.obj] {
			*fa.findings = append(*fa.findings, model.Finding{
				RuleID:     "RESOURCE_UNCLOSED_TICKER",
				Severity:   "medium",
				Category:   "resource",
				Title:      "time.Ticker created without Stop()",
				Message:    "A time.Ticker that is never stopped keeps a runtime timer active.",
				Suggestion: "Call `defer ticker.Stop()` immediately after `time.NewTicker(...)`.",
				Package:    fa.pkg.PkgPath,
				File:       fa.absFile,
				RelFile:    fa.relFile,
				Line:       tk.line,
				Snippet:    fa.snippets.Read(fa.absFile, tk.line, 3),
			})
		}
	}
}

func (fa *fileAnalyzer) checkLoopSliceAppend(body *ast.BlockStmt) {
	// Identify local slice vars declared with `var s []T` or `s := make([]T, 0)` (no cap arg).
	zeroCapSlices := make(map[types.Object]bool)
	reported := make(map[types.Object]bool)

	var inspectLoop func(node ast.Node, inLoop bool)
	inspectLoop = func(node ast.Node, inLoop bool) {
		if node == nil {
			return
		}
		switch n := node.(type) {
		case *ast.BlockStmt:
			for _, st := range n.List {
				inspectLoop(st, inLoop)
			}
		case *ast.DeclStmt:
			if !inLoop {
				if gd, ok := n.Decl.(*ast.GenDecl); ok {
					for _, sp := range gd.Specs {
						if vs, ok := sp.(*ast.ValueSpec); ok && len(vs.Values) == 0 {
							for _, name := range vs.Names {
								if obj := fa.pkg.TypesInfo.Defs[name]; obj != nil {
									if _, isSlice := obj.Type().Underlying().(*types.Slice); isSlice {
										zeroCapSlices[obj] = true
									}
								}
							}
						}
					}
				}
			}
		case *ast.AssignStmt:
			if !inLoop && n.Tok == token.DEFINE && len(n.Lhs) == 1 && len(n.Rhs) == 1 {
				if id, ok := n.Lhs[0].(*ast.Ident); ok {
					if call, ok := n.Rhs[0].(*ast.CallExpr); ok && isZeroCapMake(call) {
						if obj := fa.pkg.TypesInfo.Defs[id]; obj != nil {
							zeroCapSlices[obj] = true
						}
					}
				}
			}
			if inLoop && len(n.Lhs) == 1 && len(n.Rhs) == 1 {
				if id, ok := n.Lhs[0].(*ast.Ident); ok {
					if obj := fa.pkg.TypesInfo.Uses[id]; obj != nil && zeroCapSlices[obj] && !reported[obj] {
						if call, ok := n.Rhs[0].(*ast.CallExpr); ok && isBuiltinCall(call, "append") {
							reported[obj] = true
							line := fa.lineOf(n.Pos())
							*fa.findings = append(*fa.findings, model.Finding{
								RuleID:     "MEMORY_LOOP_SLICE_APPEND_NO_CAP",
								Severity:   "low",
								Category:   "memory",
								Title:      "Slice appended in loop without preallocated capacity",
								Message:    "Appending to a zero-capacity slice inside a loop triggers repeated backing-array reallocations and copies.",
								Suggestion: "Preallocate capacity with `make([]T, 0, expectedLen)` when the size is known or estimable.",
								Package:    fa.pkg.PkgPath,
								File:       fa.absFile,
								RelFile:    fa.relFile,
								Line:       line,
								Snippet:    fa.snippets.Read(fa.absFile, line, 3),
							})
						}
					}
				}
			}
		case *ast.ForStmt:
			inspectLoop(n.Body, true)
		case *ast.RangeStmt:
			inspectLoop(n.Body, true)
		case *ast.IfStmt:
			inspectLoop(n.Body, inLoop)
			inspectLoop(n.Else, inLoop)
		}
	}

	inspectLoop(body, false)
}

func (fa *fileAnalyzer) blockHasLimiter(body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		switch node := n.(type) {
		case *ast.SendStmt:
			if fa.isSemaphoreChan(node.Chan) {
				found = true
				return false
			}
		case *ast.CallExpr:
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
				switch sel.Sel.Name {
				case "Acquire", "TryAcquire", "SetLimit":
					found = true
					return false
				}
			}
		}
		return true
	})
	return found
}

func (fa *fileAnalyzer) isSemaphoreChan(chExpr ast.Expr) bool {
	if tv, ok := fa.pkg.TypesInfo.Types[chExpr]; ok && tv.Type != nil {
		if ch, ok := tv.Type.Underlying().(*types.Chan); ok {
			if st, ok := ch.Elem().Underlying().(*types.Struct); ok && st.NumFields() == 0 {
				return true
			}
		}
	}
	name := strings.ToLower(exprSummary(chExpr))
	for _, kw := range []string{"sem", "limit", "slot", "token", "guard", "pool", "gate"} {
		if strings.Contains(name, kw) {
			return true
		}
	}
	return false
}

func (fa *fileAnalyzer) findBoundedErrGroups(body *ast.BlockStmt) map[types.Object]bool {
	bounded := make(map[types.Object]bool)
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "SetLimit" {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		if obj := fa.pkg.TypesInfo.Uses[id]; obj != nil {
			bounded[obj] = true
		}
		return true
	})
	return bounded
}

func (fa *fileAnalyzer) subtreeHasCancellation(node ast.Node) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		switch x := n.(type) {
		case *ast.Ident:
			if tv, ok := fa.pkg.TypesInfo.Types[x]; ok && tv.Type != nil {
				if strings.Contains(tv.Type.String(), "context.Context") {
					found = true
					return false
				}
			}
			lower := strings.ToLower(x.Name)
			if lower == "done" || lower == "stop" || lower == "quit" || lower == "cancel" || lower == "ctx" {
				found = true
				return false
			}
		case *ast.SelectorExpr:
			if x.Sel.Name == "Done" || x.Sel.Name == "Context" {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func (fa *fileAnalyzer) subtreeHasWaitGroupDone(node ast.Node) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Done" {
			if tv, ok := fa.pkg.TypesInfo.Types[sel.X]; ok && strings.Contains(tv.Type.String(), "sync.WaitGroup") {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func (fa *fileAnalyzer) hasInfiniteLoopOrBlockingRecv(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		switch x := n.(type) {
		case *ast.ForStmt:
			if x.Cond == nil {
				found = true
				return false
			}
		case *ast.UnaryExpr:
			if x.Op == token.ARROW {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func (fa *fileAnalyzer) findWaitGroupAddInNode(node ast.Node) (int, bool) {
	var line int
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Add" {
				if tv, ok := fa.pkg.TypesInfo.Types[sel.X]; ok && strings.Contains(tv.Type.String(), "sync.WaitGroup") {
					line = fa.lineOf(call.Pos())
					found = true
					return false
				}
			}
		}
		return true
	})
	return line, found
}

func (fa *fileAnalyzer) isStdCall(call *ast.CallExpr, pkgName, funcName string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != funcName {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	if obj := fa.pkg.TypesInfo.Uses[id]; obj != nil {
		if pkgObj, ok := obj.(*types.PkgName); ok {
			return pkgObj.Imported().Path() == pkgName
		}
	}
	return id.Name == pkgName
}

func (fa *fileAnalyzer) isContextCancelCreator(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch sel.Sel.Name {
	case "WithCancel", "WithCancelCause", "WithTimeout", "WithTimeoutCause", "WithDeadline", "WithDeadlineCause":
	default:
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	if obj := fa.pkg.TypesInfo.Uses[id]; obj != nil {
		if pkgObj, ok := obj.(*types.PkgName); ok {
			return pkgObj.Imported().Path() == "context"
		}
	}
	return id.Name == "context"
}

func (fa *fileAnalyzer) lineOf(pos token.Pos) int {
	return fa.pkg.Fset.Position(pos).Line
}

func funcDeclName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	recvType := exprSummary(fn.Recv.List[0].Type)
	return "(" + recvType + ")." + fn.Name.Name
}

func exprSummary(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return "*" + exprSummary(e.X)
	case *ast.SelectorExpr:
		return exprSummary(e.X) + "." + e.Sel.Name
	case *ast.FuncLit:
		return "func literal"
	case *ast.IndexExpr:
		return exprSummary(e.X) + "[...]"
	default:
		return "expr"
	}
}

func isStringType(t types.Type) bool {
	if t == nil {
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.String
}

func isBuiltinCall(call *ast.CallExpr, name string) bool {
	id, ok := call.Fun.(*ast.Ident)
	return ok && id.Name == name
}

func isZeroCapMake(call *ast.CallExpr) bool {
	if !isBuiltinCall(call, "make") || len(call.Args) != 2 {
		return false
	}
	_, isSlice := call.Args[0].(*ast.ArrayType)
	if !isSlice {
		return false
	}
	lit, ok := call.Args[1].(*ast.BasicLit)
	return ok && lit.Kind == token.INT && lit.Value == "0"
}

func (fa *fileAnalyzer) checkUnboundedReadAll(body *ast.BlockStmt) {
	limitedVars := make(map[types.Object]bool)

	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Rhs) != 1 || len(assign.Lhs) < 1 {
			return true
		}
		if call, ok := assign.Rhs[0].(*ast.CallExpr); ok && fa.isLimitReaderCall(call) {
			if id, ok := assign.Lhs[0].(*ast.Ident); ok {
				if obj := fa.pkg.TypesInfo.Defs[id]; obj != nil {
					limitedVars[obj] = true
				} else if obj := fa.pkg.TypesInfo.Uses[id]; obj != nil {
					limitedVars[obj] = true
				}
			}
		}
		return true
	})

	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		if !fa.isStdCall(call, "io", "ReadAll") && !fa.isStdCall(call, "io/ioutil", "ReadAll") {
			return true
		}

		arg := call.Args[0]
		if innerCall, ok := arg.(*ast.CallExpr); ok && fa.isLimitReaderCall(innerCall) {
			return true
		}
		if id, ok := arg.(*ast.Ident); ok {
			if obj := fa.pkg.TypesInfo.Uses[id]; obj != nil && limitedVars[obj] {
				return true
			}
		}
		if tv, ok := fa.pkg.TypesInfo.Types[arg]; ok && tv.Type != nil {
			typeStr := tv.Type.String()
			if isBoundedReaderType(typeStr) {
				return true
			}
		}

		line := fa.lineOf(call.Pos())
		*fa.findings = append(*fa.findings, model.Finding{
			RuleID:     "MEMORY_UNBOUNDED_READALL",
			Severity:   "high",
			Category:   "memory",
			Title:      "Unbounded io.ReadAll can cause OOM",
			Message:    "Reading an entire stream into memory with io.ReadAll without a size limit can exhaust RAM and trigger an OOM kill on large payloads.",
			Suggestion: "Wrap the reader with io.LimitReader or http.MaxBytesReader, or stream with io.Copy / json.NewDecoder.",
			Package:    fa.pkg.PkgPath,
			File:       fa.absFile,
			RelFile:    fa.relFile,
			Line:       line,
			Snippet:    fa.snippets.Read(fa.absFile, line, 3),
		})
		return true
	})
}

func (fa *fileAnalyzer) isLimitReaderCall(call *ast.CallExpr) bool {
	return fa.isStdCall(call, "io", "LimitReader") || fa.isStdCall(call, "net/http", "MaxBytesReader")
}

func isBoundedReaderType(typeStr string) bool {
	return strings.HasSuffix(typeStr, "bytes.Reader") ||
		strings.HasSuffix(typeStr, "bytes.Buffer") ||
		strings.HasSuffix(typeStr, "strings.Reader") ||
		strings.HasSuffix(typeStr, "io.LimitedReader")
}

func (fa *fileAnalyzer) checkUnclosedHTTPBody(body *ast.BlockStmt) {
	type respVar struct {
		obj  types.Object
		line int
	}

	var resps []respVar
	respSet := make(map[types.Object]bool)
	bodyAliasToResp := make(map[types.Object]types.Object)
	handled := make(map[types.Object]bool)

	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			if len(node.Rhs) == 1 && len(node.Lhs) >= 1 {
				if call, ok := node.Rhs[0].(*ast.CallExpr); ok && fa.isHTTPResponseCall(call) {
					if id, ok := node.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
						if obj := fa.pkg.TypesInfo.Defs[id]; obj != nil {
							resps = append(resps, respVar{obj: obj, line: fa.lineOf(call.Pos())})
							respSet[obj] = true
						}
					}
				}
				if sel, ok := node.Rhs[0].(*ast.SelectorExpr); ok && sel.Sel.Name == "Body" {
					if rObj := fa.identObj(sel.X); rObj != nil && respSet[rObj] {
						if id, ok := node.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
							if bObj := fa.pkg.TypesInfo.Defs[id]; bObj != nil {
								bodyAliasToResp[bObj] = rObj
							}
						}
					}
				}
			}
		case *ast.CallExpr:
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Close" {
				// resp.Body.Close()
				if innerSel, ok := sel.X.(*ast.SelectorExpr); ok && innerSel.Sel.Name == "Body" {
					if rObj := fa.identObj(innerSel.X); rObj != nil && respSet[rObj] {
						handled[rObj] = true
					}
				}
				// bodyAlias.Close()
				if bObj := fa.identObj(sel.X); bObj != nil {
					if rObj, ok := bodyAliasToResp[bObj]; ok {
						handled[rObj] = true
					}
				}
			}
			calleeDecl := fa.resolveCalleeFuncDecl(node.Fun)
			for argIdx, arg := range node.Args {
				var rObj types.Object
				if obj := fa.identObj(arg); obj != nil && respSet[obj] {
					rObj = obj
				} else if sel, ok := arg.(*ast.SelectorExpr); ok && sel.Sel.Name == "Body" {
					if obj := fa.identObj(sel.X); obj != nil && respSet[obj] {
						rObj = obj
					}
				}
				if rObj == nil {
					continue
				}
				if calleeDecl != nil {
					if fa.calleeParamClosesBody(calleeDecl, argIdx) {
						handled[rObj] = true
					}
				} else {
					handled[rObj] = true
				}
			}
		case *ast.ReturnStmt:
			for _, res := range node.Results {
				if rObj := fa.identObj(res); rObj != nil && respSet[rObj] {
					handled[rObj] = true
				}
			}
		}
		return true
	})

	for _, r := range resps {
		if !handled[r.obj] {
			*fa.findings = append(*fa.findings, model.Finding{
				RuleID:     "RESOURCE_UNCLOSED_HTTP_BODY",
				Severity:   "high",
				Category:   "resource",
				Title:      "http.Response.Body never closed",
				Message:    "Leaving an HTTP response body unclosed leaks the underlying TCP connection, read buffers, and transport goroutines.",
				Suggestion: "Call `defer resp.Body.Close()` immediately after checking the request error.",
				Package:    fa.pkg.PkgPath,
				File:       fa.absFile,
				RelFile:    fa.relFile,
				Line:       r.line,
				Snippet:    fa.snippets.Read(fa.absFile, r.line, 3),
			})
		}
	}
}

func (fa *fileAnalyzer) isHTTPResponseCall(call *ast.CallExpr) bool {
	if tv, ok := fa.pkg.TypesInfo.Types[call]; ok && tv.Type != nil {
		if tup, ok := tv.Type.(*types.Tuple); ok && tup.Len() >= 1 {
			if strings.HasSuffix(tup.At(0).Type().String(), "net/http.Response") {
				return true
			}
		}
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch sel.Sel.Name {
	case "Get", "Post", "PostForm", "Head":
		if fa.isStdCall(call, "net/http", sel.Sel.Name) {
			return true
		}
		if tv, ok := fa.pkg.TypesInfo.Types[sel.X]; ok && tv.Type != nil {
			return strings.HasSuffix(tv.Type.String(), "net/http.Client")
		}
	case "Do":
		if tv, ok := fa.pkg.TypesInfo.Types[sel.X]; ok && tv.Type != nil {
			return strings.HasSuffix(tv.Type.String(), "net/http.Client")
		}
	}
	return false
}

func (fa *fileAnalyzer) identObj(expr ast.Expr) types.Object {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return nil
	}
	return fa.pkg.TypesInfo.Uses[id]
}

func (fa *fileAnalyzer) checkSubsliceRetention(body *ast.BlockStmt, funcType *ast.FuncType) {
	sourceSlices := make(map[types.Object]bool)
	if funcType != nil && funcType.Params != nil {
		for _, field := range funcType.Params.List {
			for _, name := range field.Names {
				if obj := fa.pkg.TypesInfo.Defs[name]; obj != nil {
					if _, isSlice := obj.Type().Underlying().(*types.Slice); isSlice {
						sourceSlices[obj] = true
					}
				}
			}
		}
	}

	subsliceVars := make(map[types.Object]bool)
	reportedLines := make(map[int]bool)

	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			if len(node.Rhs) == 1 && len(node.Lhs) >= 1 {
				if id, ok := node.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
					obj := fa.pkg.TypesInfo.Defs[id]
					if obj == nil {
						obj = fa.pkg.TypesInfo.Uses[id]
					}
					if obj != nil {
						if call, ok := node.Rhs[0].(*ast.CallExpr); ok && fa.isLargeSliceAlloc(call) {
							sourceSlices[obj] = true
						}
						if se, ok := node.Rhs[0].(*ast.SliceExpr); ok && isPartialSliceExpr(se) {
							if baseObj := fa.identObj(se.X); baseObj != nil && sourceSlices[baseObj] {
								subsliceVars[obj] = true
							}
						}
					}
				}
			}
		case *ast.ReturnStmt:
			for _, res := range node.Results {
				if se, ok := res.(*ast.SliceExpr); ok && isPartialSliceExpr(se) {
					if baseObj := fa.identObj(se.X); baseObj != nil && sourceSlices[baseObj] {
						line := fa.lineOf(node.Pos())
						if !reportedLines[line] {
							reportedLines[line] = true
							fa.emitSubsliceFinding(line)
						}
					}
				} else if id, ok := res.(*ast.Ident); ok {
					if obj := fa.pkg.TypesInfo.Uses[id]; obj != nil && subsliceVars[obj] {
						line := fa.lineOf(node.Pos())
						if !reportedLines[line] {
							reportedLines[line] = true
							fa.emitSubsliceFinding(line)
						}
					}
				}
			}
		}
		return true
	})
}

func (fa *fileAnalyzer) isLargeSliceAlloc(call *ast.CallExpr) bool {
	if fa.isStdCall(call, "io", "ReadAll") ||
		fa.isStdCall(call, "io/ioutil", "ReadAll") ||
		fa.isStdCall(call, "os", "ReadFile") ||
		fa.isStdCall(call, "io/ioutil", "ReadFile") {
		return true
	}
	if isBuiltinCall(call, "make") && len(call.Args) >= 2 {
		if tv, ok := fa.pkg.TypesInfo.Types[call]; ok && tv.Type != nil {
			_, isSlice := tv.Type.Underlying().(*types.Slice)
			return isSlice
		}
	}
	return false
}

func isPartialSliceExpr(se *ast.SliceExpr) bool {
	// Exclude full slice s[:] where both Low and High are nil.
	return se.Low != nil || se.High != nil
}

func (fa *fileAnalyzer) emitSubsliceFinding(line int) {
	*fa.findings = append(*fa.findings, model.Finding{
		RuleID:     "MEMORY_SUBSLICE_RETENTION",
		Severity:   "medium",
		Category:   "memory",
		Title:      "Subslice retains entire backing array",
		Message:    "Returning a subslice of a larger slice keeps the entire backing array pinned in memory, preventing GC from reclaiming the unused portion.",
		Suggestion: "Copy only the needed slice range using `bytes.Clone`, `slices.Clone`, or `copy` into a newly allocated slice.",
		Package:    fa.pkg.PkgPath,
		File:       fa.absFile,
		RelFile:    fa.relFile,
		Line:       line,
		Snippet:    fa.snippets.Read(fa.absFile, line, 3),
	})
}

type mapWriteLoc struct {
	file    string
	relFile string
	line    int
}

type pkgMapTracker struct {
	pkg     *packages.Package
	writes  map[types.Object]mapWriteLoc
	order   []types.Object
	bounded map[types.Object]bool
}

func newPkgMapTracker(pkg *packages.Package) *pkgMapTracker {
	return &pkgMapTracker{
		pkg:     pkg,
		writes:  make(map[types.Object]mapWriteLoc),
		bounded: make(map[types.Object]bool),
	}
}

func (mt *pkgMapTracker) inspectFunc(body *ast.BlockStmt, absFile, relFile string) {
	lenChecked := make(map[types.Object]bool)

	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CallExpr:
			if isBuiltinCall(node, "len") && len(node.Args) == 1 {
				if obj := mt.persistentMapObj(node.Args[0]); obj != nil {
					lenChecked[obj] = true
				}
			}
			if (isBuiltinCall(node, "delete") || isBuiltinCall(node, "clear")) && len(node.Args) >= 1 {
				if obj := mt.persistentMapObj(node.Args[0]); obj != nil {
					mt.bounded[obj] = true
				}
			}
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "DeleteFunc" && len(node.Args) >= 1 {
				if obj := mt.persistentMapObj(node.Args[0]); obj != nil {
					mt.bounded[obj] = true
				}
			}
		case *ast.AssignStmt:
			for i, lhs := range node.Lhs {
				if idx, ok := lhs.(*ast.IndexExpr); ok {
					if obj := mt.persistentMapObj(idx.X); obj != nil {
						if _, exists := mt.writes[obj]; !exists {
							line := mt.pkg.Fset.Position(idx.Pos()).Line
							mt.writes[obj] = mapWriteLoc{file: absFile, relFile: relFile, line: line}
							mt.order = append(mt.order, obj)
						}
						if lenChecked[obj] {
							mt.bounded[obj] = true
						}
					}
					continue
				}
				// Re-initializing map (m = make(...) or m = nil) acts as a reset.
				if i < len(node.Rhs) {
					if obj := mt.persistentMapObj(lhs); obj != nil {
						if isMakeOrNil(node.Rhs[i]) {
							mt.bounded[obj] = true
						}
					}
				}
			}
		}
		return true
	})

	for obj := range lenChecked {
		if _, wrote := mt.writes[obj]; wrote {
			mt.bounded[obj] = true
		}
	}
}

func (mt *pkgMapTracker) persistentMapObj(expr ast.Expr) types.Object {
	var obj types.Object
	switch e := expr.(type) {
	case *ast.Ident:
		obj = mt.pkg.TypesInfo.Uses[e]
	case *ast.SelectorExpr:
		if sel, ok := mt.pkg.TypesInfo.Selections[e]; ok {
			obj = sel.Obj()
		} else {
			obj = mt.pkg.TypesInfo.Uses[e.Sel]
		}
	}
	v, ok := obj.(*types.Var)
	if !ok {
		return nil
	}
	if _, isMap := v.Type().Underlying().(*types.Map); !isMap {
		return nil
	}
	if v.IsField() || (mt.pkg.Types != nil && v.Parent() == mt.pkg.Types.Scope()) {
		return v
	}
	return nil
}

func (mt *pkgMapTracker) emitFindings(findings *[]model.Finding, snippets *SnippetReader) {
	for _, obj := range mt.order {
		if mt.bounded[obj] {
			continue
		}
		loc := mt.writes[obj]
		*findings = append(*findings, model.Finding{
			RuleID:     "MEMORY_UNBOUNDED_MAP_GROWTH",
			Severity:   "medium",
			Category:   "memory",
			Title:      "Persistent map grows without eviction or size bound",
			Message:    "Map receives writes without any delete, clear, reset, or len()-based cap, which can grow unboundedly until OOM.",
			Suggestion: "Add a max-size/LRU eviction policy, TTL cleanup with delete/clear, or periodic map replacement.",
			Package:    mt.pkg.PkgPath,
			File:       loc.file,
			RelFile:    loc.relFile,
			Line:       loc.line,
			Snippet:    snippets.Read(loc.file, loc.line, 3),
		})
	}
}

func isMakeOrNil(expr ast.Expr) bool {
	if id, ok := expr.(*ast.Ident); ok && id.Name == "nil" {
		return true
	}
	if call, ok := expr.(*ast.CallExpr); ok && isBuiltinCall(call, "make") {
		return true
	}
	return false
}

func collectPkgFuncDecls(pkg *packages.Package) map[*types.Func]*ast.FuncDecl {
	decls := make(map[*types.Func]*ast.FuncDecl)
	for _, file := range pkg.Syntax {
		if isGeneratedFile(file) {
			continue
		}
		for _, decl := range file.Decls {
			fnDecl, ok := decl.(*ast.FuncDecl)
			if !ok || fnDecl.Body == nil || fnDecl.Name == nil {
				continue
			}
			if obj, ok := pkg.TypesInfo.Defs[fnDecl.Name].(*types.Func); ok {
				decls[obj] = fnDecl
			}
		}
	}
	return decls
}

func (fa *fileAnalyzer) resolveCalleeFuncDecl(fun ast.Expr) *ast.FuncDecl {
	if len(fa.pkgFuncDecls) == 0 || fun == nil {
		return nil
	}
	var obj types.Object
	switch f := fun.(type) {
	case *ast.Ident:
		obj = fa.pkg.TypesInfo.Uses[f]
	case *ast.SelectorExpr:
		if sel, ok := fa.pkg.TypesInfo.Selections[f]; ok {
			obj = sel.Obj()
		} else {
			obj = fa.pkg.TypesInfo.Uses[f.Sel]
		}
	}
	fn, ok := obj.(*types.Func)
	if !ok {
		return nil
	}
	return fa.pkgFuncDecls[fn]
}

func (fa *fileAnalyzer) calleeParamClosesBody(decl *ast.FuncDecl, argIdx int) bool {
	if decl == nil || decl.Body == nil || decl.Type == nil || decl.Type.Params == nil {
		return false
	}
	var paramObj types.Object
	idx := 0
	for _, field := range decl.Type.Params.List {
		if len(field.Names) == 0 {
			if idx == argIdx {
				return false
			}
			idx++
			continue
		}
		for _, name := range field.Names {
			if idx == argIdx {
				paramObj = fa.pkg.TypesInfo.Defs[name]
				break
			}
			idx++
		}
		if paramObj != nil {
			break
		}
	}
	if paramObj == nil {
		return false
	}

	closed := false
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		if closed {
			return false
		}
		switch node := n.(type) {
		case *ast.CallExpr:
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Close" {
				if fa.identObj(sel.X) == paramObj {
					closed = true
					return false
				}
				if innerSel, ok := sel.X.(*ast.SelectorExpr); ok && innerSel.Sel.Name == "Body" && fa.identObj(innerSel.X) == paramObj {
					closed = true
					return false
				}
			}
		case *ast.ReturnStmt:
			for _, res := range node.Results {
				if fa.identObj(res) == paramObj {
					closed = true
					return false
				}
			}
		}
		return true
	})
	return closed
}

func (fa *fileAnalyzer) defOrUseObj(expr ast.Expr) types.Object {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return nil
	}
	if obj := fa.pkg.TypesInfo.Defs[id]; obj != nil {
		return obj
	}
	return fa.pkg.TypesInfo.Uses[id]
}

// isDecompressionReaderCall reports whether call constructs a decompression/archive reader
// whose output size can expand unboundedly from small compressed input (CWE-409 / CWE-400).
func (fa *fileAnalyzer) isDecompressionReaderCall(call *ast.CallExpr) bool {
	if call == nil {
		return false
	}
	if fa.isStdCall(call, "compress/gzip", "NewReader") ||
		fa.isStdCall(call, "compress/zlib", "NewReader") ||
		fa.isStdCall(call, "compress/zlib", "NewReaderDict") ||
		fa.isStdCall(call, "compress/flate", "NewReader") ||
		fa.isStdCall(call, "compress/flate", "NewReaderDict") ||
		fa.isStdCall(call, "compress/bzip2", "NewReader") ||
		fa.isStdCall(call, "archive/tar", "NewReader") {
		return true
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Open" {
		return false
	}
	t := fa.pkg.TypesInfo.TypeOf(sel.X)
	if t == nil {
		return false
	}
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := t.(*types.Named)
	return ok && named.Obj() != nil && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == "archive/zip" && named.Obj().Name() == "File"
}

func (fa *fileAnalyzer) checkDecompressionBomb(body *ast.BlockStmt) {
	decompVars := make(map[types.Object]bool)

	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			if len(node.Rhs) == 1 {
				if call, ok := node.Rhs[0].(*ast.CallExpr); ok && fa.isDecompressionReaderCall(call) {
					if len(node.Lhs) >= 1 {
						if id, ok := node.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
							if obj := fa.defOrUseObj(id); obj != nil {
								decompVars[obj] = true
							}
						}
					}
				}
			}
		case *ast.CallExpr:
			if !(fa.isStdCall(node, "io", "Copy") || fa.isStdCall(node, "io", "CopyBuffer")) || len(node.Args) < 2 {
				return true
			}
			src := node.Args[1]
			isDecompSrc := false
			if call, ok := src.(*ast.CallExpr); ok && fa.isDecompressionReaderCall(call) {
				isDecompSrc = true
			} else if obj := fa.identObj(src); obj != nil && decompVars[obj] {
				isDecompSrc = true
			}
			if !isDecompSrc {
				return true
			}
			line := fa.lineOf(node.Pos())
			*fa.findings = append(*fa.findings, model.Finding{
				RuleID:     "OOM_DECOMPRESSION_BOMB",
				Severity:   "high",
				Category:   "memory",
				Title:      "Unbounded decompression stream passed to io.Copy",
				Message:    "Copying from a gzip/zlib/flate/bzip2/tar/zip decompression reader without io.LimitReader allows a tiny compressed payload (decompression bomb, CWE-409) to exhaust memory or disk.",
				Suggestion: "Wrap the decompressed reader with io.LimitReader(zr, maxBytes) before io.Copy, or use io.CopyN.",
				Package:    fa.pkg.PkgPath,
				File:       fa.absFile,
				RelFile:    fa.relFile,
				Line:       line,
				Snippet:    fa.snippets.Read(fa.absFile, line, 3),
			})
		}
		return true
	})
}

func isSQLRowsType(t types.Type) bool {
	if t == nil {
		return false
	}
	if tuple, ok := t.(*types.Tuple); ok && tuple.Len() > 0 {
		t = tuple.At(0).Type()
	}
	ptr, ok := t.(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := ptr.Elem().(*types.Named)
	return ok && named.Obj() != nil && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == "database/sql" && named.Obj().Name() == "Rows"
}

func (fa *fileAnalyzer) checkUnclosedSQLRows(body *ast.BlockStmt) {
	type rowsDecl struct {
		obj  types.Object
		line int
	}
	var tracked []rowsDecl
	closed := make(map[types.Object]bool)

	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			if len(node.Rhs) == 1 && len(node.Lhs) >= 1 {
				if call, ok := node.Rhs[0].(*ast.CallExpr); ok && isSQLRowsType(fa.pkg.TypesInfo.TypeOf(call)) {
					if id, ok := node.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
						if obj := fa.defOrUseObj(id); obj != nil {
							tracked = append(tracked, rowsDecl{obj: obj, line: fa.lineOf(call.Pos())})
						}
					}
				}
			}
		case *ast.CallExpr:
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Close" {
				if obj := fa.identObj(sel.X); obj != nil {
					closed[obj] = true
				}
			}
			for argIdx, arg := range node.Args {
				if obj := fa.identObj(arg); obj != nil {
					if decl := fa.resolveCalleeFuncDecl(node.Fun); decl != nil && fa.calleeParamClosesBody(decl, argIdx) {
						closed[obj] = true
					}
				}
			}
		case *ast.ReturnStmt:
			for _, res := range node.Results {
				if obj := fa.identObj(res); obj != nil {
					closed[obj] = true
				}
			}
		}
		return true
	})

	for _, r := range tracked {
		if closed[r.obj] {
			continue
		}
		*fa.findings = append(*fa.findings, model.Finding{
			RuleID:     "RESOURCE_UNCLOSED_SQL_ROWS",
			Severity:   "high",
			Category:   "resource",
			Title:      "database/sql Rows may not be closed",
			Message:    "*sql.Rows holds an active DB connection and cursor buffers until Close() or full iteration completes; early return or error leaks connections and memory (CWE-400).",
			Suggestion: "Call `defer rows.Close()` immediately after checking the query error.",
			Package:    fa.pkg.PkgPath,
			File:       fa.absFile,
			RelFile:    fa.relFile,
			Line:       r.line,
			Snippet:    fa.snippets.Read(fa.absFile, r.line, 3),
		})
	}
}

func isNetHTTPType(t types.Type, name string) bool {
	if t == nil {
		return false
	}
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := t.(*types.Named)
	return ok && named.Obj() != nil && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == "net/http" && named.Obj().Name() == name
}

func compLitHasField(lit *ast.CompositeLit, fields ...string) bool {
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		for _, f := range fields {
			if id.Name == f {
				return true
			}
		}
	}
	return false
}

func (fa *fileAnalyzer) checkHTTPNoTimeout(body *ast.BlockStmt) {
	// Collect variables whose Timeout / ReadTimeout / ReadHeaderTimeout / WriteTimeout / IdleTimeout
	// is assigned later in the same function body.
	assignedTimeoutVars := make(map[types.Object]bool)
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for _, lhs := range assign.Lhs {
			sel, ok := lhs.(*ast.SelectorExpr)
			if !ok {
				continue
			}
			switch sel.Sel.Name {
			case "Timeout", "ReadTimeout", "ReadHeaderTimeout", "WriteTimeout", "IdleTimeout":
				if obj := fa.identObj(sel.X); obj != nil {
					assignedTimeoutVars[obj] = true
				}
			}
		}
		return true
	})

	// Track composite literals assigned to variables so we can skip if timeout is assigned later.
	varForLit := make(map[*ast.CompositeLit]types.Object)
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
			return true
		}
		id, ok := assign.Lhs[0].(*ast.Ident)
		if !ok {
			return true
		}
		obj := fa.defOrUseObj(id)
		if obj == nil {
			return true
		}
		switch rhs := assign.Rhs[0].(type) {
		case *ast.CompositeLit:
			varForLit[rhs] = obj
		case *ast.UnaryExpr:
			if rhs.Op == token.AND {
				if lit, ok := rhs.X.(*ast.CompositeLit); ok {
					varForLit[lit] = obj
				}
			}
		}
		return true
	})

	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CallExpr:
			if fa.isStdCall(node, "net/http", "Get") ||
				fa.isStdCall(node, "net/http", "Post") ||
				fa.isStdCall(node, "net/http", "PostForm") ||
				fa.isStdCall(node, "net/http", "Head") ||
				fa.isStdCall(node, "net/http", "ListenAndServe") ||
				fa.isStdCall(node, "net/http", "ListenAndServeTLS") ||
				fa.isStdCall(node, "net/http", "Serve") ||
				fa.isStdCall(node, "net/http", "ServeTLS") {
				line := fa.lineOf(node.Pos())
				*fa.findings = append(*fa.findings, model.Finding{
					RuleID:     "OOM_HTTP_NO_TIMEOUT",
					Severity:   "high",
					Category:   "goroutine",
					Title:      "net/http default helper used without timeout",
					Message:    "net/http package-level client/server helpers use zero timeouts, allowing slow peers or Slowloris connections to pin goroutines and buffers indefinitely (CWE-400).",
					Suggestion: "Use an explicit &http.Client{Timeout: 10 * time.Second} or &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}.",
					Package:    fa.pkg.PkgPath,
					File:       fa.absFile,
					RelFile:    fa.relFile,
					Line:       line,
					Snippet:    fa.snippets.Read(fa.absFile, line, 3),
				})
				return true
			}
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
				if innerSel, ok := sel.X.(*ast.SelectorExpr); ok && innerSel.Sel.Name == "DefaultClient" {
					if id, ok := innerSel.X.(*ast.Ident); ok {
						if pkgName, ok := fa.pkg.TypesInfo.Uses[id].(*types.PkgName); ok && pkgName.Imported().Path() == "net/http" {
							line := fa.lineOf(node.Pos())
							*fa.findings = append(*fa.findings, model.Finding{
								RuleID:     "OOM_HTTP_NO_TIMEOUT",
								Severity:   "high",
								Category:   "goroutine",
								Title:      "http.DefaultClient used without timeout",
								Message:    "http.DefaultClient has Timeout == 0, which can hang goroutines and retain request/response buffers indefinitely (CWE-400).",
								Suggestion: "Construct a dedicated &http.Client{Timeout: 10 * time.Second} instead of http.DefaultClient.",
								Package:    fa.pkg.PkgPath,
								File:       fa.absFile,
								RelFile:    fa.relFile,
								Line:       line,
								Snippet:    fa.snippets.Read(fa.absFile, line, 3),
							})
						}
					}
				}
			}
		case *ast.CompositeLit:
			if obj := varForLit[node]; obj != nil && assignedTimeoutVars[obj] {
				return true
			}
			t := fa.pkg.TypesInfo.TypeOf(node)
			if isNetHTTPType(t, "Client") && !compLitHasField(node, "Timeout") {
				line := fa.lineOf(node.Pos())
				*fa.findings = append(*fa.findings, model.Finding{
					RuleID:     "OOM_HTTP_NO_TIMEOUT",
					Severity:   "high",
					Category:   "goroutine",
					Title:      "http.Client initialized without Timeout",
					Message:    "An http.Client without Timeout (default 0) can hang goroutines and retain buffers forever on stalled peers (CWE-400).",
					Suggestion: "Set `Timeout: 10 * time.Second` (or appropriate bound) on http.Client.",
					Package:    fa.pkg.PkgPath,
					File:       fa.absFile,
					RelFile:    fa.relFile,
					Line:       line,
					Snippet:    fa.snippets.Read(fa.absFile, line, 3),
				})
			} else if isNetHTTPType(t, "Server") && !compLitHasField(node, "ReadTimeout", "ReadHeaderTimeout", "WriteTimeout", "IdleTimeout") {
				line := fa.lineOf(node.Pos())
				*fa.findings = append(*fa.findings, model.Finding{
					RuleID:     "OOM_HTTP_NO_TIMEOUT",
					Severity:   "high",
					Category:   "goroutine",
					Title:      "http.Server initialized without timeouts",
					Message:    "An http.Server without ReadHeaderTimeout/ReadTimeout/WriteTimeout/IdleTimeout is vulnerable to Slowloris connection and goroutine exhaustion (CWE-400).",
					Suggestion: "Set ReadHeaderTimeout, ReadTimeout, WriteTimeout, and IdleTimeout on http.Server.",
					Package:    fa.pkg.PkgPath,
					File:       fa.absFile,
					RelFile:    fa.relFile,
					Line:       line,
					Snippet:    fa.snippets.Read(fa.absFile, line, 3),
				})
			}
		}
		return true
	})
}

func isPoolableBufferType(t types.Type) bool {
	if t == nil {
		return false
	}
	if slice, ok := t.(*types.Slice); ok {
		if basic, ok := slice.Elem().(*types.Basic); ok && basic.Kind() == types.Byte {
			return true
		}
	}
	if ptr, ok := t.(*types.Pointer); ok {
		if named, ok := ptr.Elem().(*types.Named); ok && named.Obj() != nil && named.Obj().Pkg() != nil {
			pkgPath := named.Obj().Pkg().Path()
			name := named.Obj().Name()
			if (pkgPath == "bytes" && name == "Buffer") || (pkgPath == "strings" && name == "Builder") {
				return true
			}
		}
	}
	return false
}

func isSyncPoolType(t types.Type) bool {
	if t == nil {
		return false
	}
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := t.(*types.Named)
	return ok && named.Obj() != nil && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == "sync" && named.Obj().Name() == "Pool"
}

func (fa *fileAnalyzer) hasCapacityGuard(body *ast.BlockStmt, targetObj types.Object) bool {
	guarded := false
	ast.Inspect(body, func(n ast.Node) bool {
		if guarded {
			return false
		}
		ifStmt, ok := n.(*ast.IfStmt)
		if !ok || ifStmt.Cond == nil {
			return true
		}
		hasTarget := false
		hasCapCheck := false
		ast.Inspect(ifStmt.Cond, func(cn ast.Node) bool {
			switch c := cn.(type) {
			case *ast.Ident:
				if fa.identObj(c) == targetObj {
					hasTarget = true
				}
			case *ast.CallExpr:
				if id, ok := c.Fun.(*ast.Ident); ok && (id.Name == "cap" || id.Name == "len") {
					hasCapCheck = true
				}
				if sel, ok := c.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Cap" || sel.Sel.Name == "Len") {
					hasCapCheck = true
				}
			}
			return true
		})
		if hasTarget && hasCapCheck {
			guarded = true
			return false
		}
		return true
	})
	return guarded
}

func (fa *fileAnalyzer) checkSyncPoolOversizedPut(body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Put" {
			return true
		}
		if !isSyncPoolType(fa.pkg.TypesInfo.TypeOf(sel.X)) {
			return true
		}
		arg := call.Args[0]
		if !isPoolableBufferType(fa.pkg.TypesInfo.TypeOf(arg)) {
			return true
		}
		if obj := fa.identObj(arg); obj != nil && fa.hasCapacityGuard(body, obj) {
			return true
		}
		line := fa.lineOf(call.Pos())
		*fa.findings = append(*fa.findings, model.Finding{
			RuleID:     "MEMORY_SYNC_POOL_OVERSIZED_PUT",
			Severity:   "medium",
			Category:   "memory",
			Title:      "sync.Pool.Put called with buffer without capacity guard",
			Message:    "Returning an oversized *bytes.Buffer, *strings.Builder, or []byte to sync.Pool without checking Cap()/cap() pins multi-megabyte backing arrays in the pool across GC cycles (Go #23199, CWE-770).",
			Suggestion: "Guard pool.Put(buf) with `if buf.Cap() <= maxPooledCap` (e.g., 64 KiB) after `buf.Reset()`, and discard oversized buffers.",
			Package:    fa.pkg.PkgPath,
			File:       fa.absFile,
			RelFile:    fa.relFile,
			Line:       line,
			Snippet:    fa.snippets.Read(fa.absFile, line, 3),
		})
		return true
	})
}

func (fa *fileAnalyzer) checkRegexpCompile(call *ast.CallExpr, inLoop bool) {
	if !(fa.isStdCall(call, "regexp", "Compile") ||
		fa.isStdCall(call, "regexp", "MustCompile") ||
		fa.isStdCall(call, "regexp", "CompilePOSIX") ||
		fa.isStdCall(call, "regexp", "MustCompilePOSIX")) {
		return
	}
	isDynamic := false
	if len(call.Args) > 0 {
		tv := fa.pkg.TypesInfo.Types[call.Args[0]]
		if tv.Value == nil {
			isDynamic = true
		}
	}
	if !inLoop && !isDynamic {
		return
	}
	line := fa.lineOf(call.Pos())
	msg := "Compiling a regular expression dynamically from non-constant input can trigger massive NFA state-table allocations and CPU/memory DoS (CVE-2022-24921, CWE-400)."
	if inLoop && !isDynamic {
		msg = "Calling regexp.Compile/MustCompile inside a loop recompiles the pattern and allocates a new *regexp.Regexp on every iteration."
	}
	*fa.findings = append(*fa.findings, model.Finding{
		RuleID:     "OOM_REGEXP_COMPILE_DYNAMIC",
		Severity:   "high",
		Category:   "memory",
		Title:      "Dynamic or per-iteration regexp compilation",
		Message:    msg,
		Suggestion: "Precompile static patterns at package level (var re = regexp.MustCompile(...)), or validate/bound length and cache with an LRU before regexp.Compile.",
		Package:    fa.pkg.PkgPath,
		File:       fa.absFile,
		RelFile:    fa.relFile,
		Line:       line,
		Snippet:    fa.snippets.Read(fa.absFile, line, 3),
	})
}
