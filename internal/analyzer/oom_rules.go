package analyzer

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/JAICHANGPARK/godori/internal/model"
)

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

// isNamedType reports whether t (unwrapping a single pointer if present)
// resolves to pkgPath.name.
func isNamedType(t types.Type, pkgPath, name string) bool {
	if t == nil {
		return false
	}
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := t.(*types.Named)
	return ok && named.Obj() != nil && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == pkgPath && named.Obj().Name() == name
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
	return isNamedType(fa.pkg.TypesInfo.TypeOf(sel.X), "archive/zip", "File")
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
	if _, ok := t.(*types.Pointer); !ok {
		return false
	}
	return isNamedType(t, "database/sql", "Rows")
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
			if isNamedType(t, "net/http", "Client") && !compLitHasField(node, "Timeout") {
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
			} else if isNamedType(t, "net/http", "Server") && !compLitHasField(node, "ReadTimeout", "ReadHeaderTimeout", "WriteTimeout", "IdleTimeout") {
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
	if _, ok := t.(*types.Pointer); !ok {
		return false
	}
	return isNamedType(t, "bytes", "Buffer") || isNamedType(t, "strings", "Builder")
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
		if !isNamedType(fa.pkg.TypesInfo.TypeOf(sel.X), "sync", "Pool") {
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
