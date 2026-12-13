package analyzer

import (
	"cmp"
	"go/ast"
	"go/types"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/JAICHANGPARK/godori/internal/model"
	"golang.org/x/tools/go/packages"
)

// AnalyzePadding inspects all named struct types in the loaded packages and reports
// structs whose memory footprint can be reduced by reordering fields.
func AnalyzePadding(pkgs []*packages.Package, targetDir string, snippets *SnippetReader) []model.PaddingIssue {
	_, issues := AnalyzeStructLayouts(pkgs, targetDir, snippets)
	return issues
}

// AnalyzeStructLayouts inspects all named struct types in the loaded packages and returns
// both every evaluated struct layout (including optimal ones) and the subset with padding savings.
func AnalyzeStructLayouts(pkgs []*packages.Package, targetDir string, snippets *SnippetReader) (allLayouts []model.PaddingIssue, issues []model.PaddingIssue) {
	sizes := types.SizesFor("gc", runtime.GOARCH)
	if sizes == nil {
		sizes = types.SizesFor("gc", "amd64")
	}

	seen := make(map[string]struct{})

	for _, pkg := range pkgs {
		if pkg == nil || pkg.TypesInfo == nil || pkg.Fset == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			if isGeneratedFile(file) {
				continue
			}
			pos := pkg.Fset.Position(file.Package)
			absFile := filepath.Clean(pos.Filename)
			if targetDir != "" && !isUnderDir(targetDir, absFile) {
				continue
			}

			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok {
					continue
				}
				for _, spec := range gen.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					if _, isStructSyntax := ts.Type.(*ast.StructType); !isStructSyntax {
						continue
					}
					obj := pkg.TypesInfo.Defs[ts.Name]
					if obj == nil {
						continue
					}
					st, ok := obj.Type().Underlying().(*types.Struct)
					if !ok || st.NumFields() < 1 {
						continue
					}

					line := pkg.Fset.Position(ts.Pos()).Line
					dedupKey := absFile + ":" + ts.Name.Name
					if _, exists := seen[dedupKey]; exists {
						continue
					}
					seen[dedupKey] = struct{}{}

					layout, ok := evaluateStructLayout(pkg.PkgPath, ts.Name.Name, absFile, targetDir, line, st, sizes, snippets)
					if !ok {
						continue
					}
					allLayouts = append(allLayouts, layout)
					if layout.SavedBytes > 0 {
						issues = append(issues, layout)
					}
				}
			}
		}
	}

	sortLayouts := func(list []model.PaddingIssue) {
		slices.SortFunc(list, func(a, b model.PaddingIssue) int {
			if c := cmp.Compare(b.SavedBytes, a.SavedBytes); c != 0 {
				return c
			}
			if c := cmp.Compare(b.CurrentSize, a.CurrentSize); c != 0 {
				return c
			}
			if c := cmp.Compare(a.RelFile, b.RelFile); c != 0 {
				return c
			}
			return cmp.Compare(a.StructName, b.StructName)
		})
	}
	sortLayouts(allLayouts)
	sortLayouts(issues)

	return allLayouts, issues
}

type fieldMetric struct {
	index int
	name  string
	typ   string
	size  int64
	align int64
}

func evaluateStructLayout(
	pkgPath string,
	structName string,
	absFile string,
	targetDir string,
	line int,
	st *types.Struct,
	sizes types.Sizes,
	snippets *SnippetReader,
) (model.PaddingIssue, bool) {
	n := st.NumFields()
	vars := make([]*types.Var, n)
	metrics := make([]fieldMetric, n)
	for i := range n {
		f := st.Field(i)
		vars[i] = f
		name := f.Name()
		if f.Anonymous() && name == "" {
			name = f.Type().String()
		}
		sz := sizes.Sizeof(f.Type())
		al := sizes.Alignof(f.Type())
		if al <= 0 {
			al = 1
		}
		metrics[i] = fieldMetric{
			index: i,
			name:  name,
			typ:   types.TypeString(f.Type(), relativeQualifier(pkgPath)),
			size:  sz,
			align: al,
		}
	}

	currentSize := sizes.Sizeof(st)
	if currentSize <= 0 {
		return model.PaddingIssue{}, false
	}

	offsets := sizes.Offsetsof(vars)
	currentFields := make([]model.FieldLayout, n)
	for i := range n {
		currentFields[i] = model.FieldLayout{
			Name:   metrics[i].name,
			Type:   metrics[i].typ,
			Size:   metrics[i].size,
			Align:  metrics[i].align,
			Offset: offsets[i],
		}
	}

	optimalSize, optimalFields := computeOptimalStructLayout(metrics)
	if optimalSize > currentSize {
		optimalSize = currentSize
		optimalFields = currentFields
	}

	saved := currentSize - optimalSize
	savedPct := 0.0
	if currentSize > 0 && saved > 0 {
		savedPct = float64(saved) * 100.0 / float64(currentSize)
	}

	suggested := make([]string, len(optimalFields))
	for i, f := range optimalFields {
		suggested[i] = f.Name + " " + f.Type
	}

	currentBlocks := BuildMemoryBlocks(currentFields, currentSize)
	var optimalBlocks []model.MemoryBlock
	if saved > 0 {
		optimalBlocks = BuildMemoryBlocks(optimalFields, optimalSize)
	}

	return model.PaddingIssue{
		Package:        pkgPath,
		StructName:     structName,
		File:           absFile,
		RelFile:        relPath(targetDir, absFile),
		Line:           line,
		CurrentSize:    currentSize,
		OptimalSize:    optimalSize,
		SavedBytes:     saved,
		SavedPercent:   savedPct,
		CurrentFields:  currentFields,
		OptimalFields:  optimalFields,
		CurrentBlocks:  currentBlocks,
		OptimalBlocks:  optimalBlocks,
		SuggestedOrder: suggested,
		Snippet:        snippets.Read(absFile, line, 4),
	}, true
}

// BuildMemoryBlocks converts field layouts and total struct size into contiguous
// field and padding MemoryBlock spans ordered by offset.
func BuildMemoryBlocks(fields []model.FieldLayout, totalSize int64) []model.MemoryBlock {
	var blocks []model.MemoryBlock
	var cursor int64
	for _, f := range fields {
		if f.Offset > cursor {
			blocks = append(blocks, model.MemoryBlock{
				Offset: cursor,
				Size:   f.Offset - cursor,
				Kind:   "padding",
				Label:  "pad",
			})
			cursor = f.Offset
		}
		if f.Size > 0 {
			blocks = append(blocks, model.MemoryBlock{
				Offset: f.Offset,
				Size:   f.Size,
				Kind:   "field",
				Label:  f.Name,
				Type:   f.Type,
			})
			cursor = f.Offset + f.Size
		}
	}
	if totalSize > cursor {
		blocks = append(blocks, model.MemoryBlock{
			Offset: cursor,
			Size:   totalSize - cursor,
			Kind:   "padding",
			Label:  "tail pad",
		})
	}
	return blocks
}

func computeOptimalStructLayout(fields []fieldMetric) (int64, []model.FieldLayout) {
	// Place zero-sized fields first so they do not trigger Go's trailing zero-sized padding byte.
	var zeroSized []fieldMetric
	var nonZero []fieldMetric
	for _, f := range fields {
		if f.size == 0 {
			zeroSized = append(zeroSized, f)
		} else {
			nonZero = append(nonZero, f)
		}
	}

	slices.SortFunc(nonZero, func(a, b fieldMetric) int {
		if c := cmp.Compare(b.align, a.align); c != 0 {
			return c
		}
		if c := cmp.Compare(b.size, a.size); c != 0 {
			return c
		}
		return cmp.Compare(a.index, b.index)
	})

	ordered := make([]fieldMetric, 0, len(fields))
	ordered = append(ordered, zeroSized...)
	ordered = append(ordered, nonZero...)

	layouts := make([]model.FieldLayout, len(ordered))
	var offset int64
	var maxAlign int64 = 1
	for i, f := range ordered {
		al := max(int64(1), f.align)
		if al > maxAlign {
			maxAlign = al
		}
		offset = alignUp(offset, al)
		layouts[i] = model.FieldLayout{
			Name:   f.name,
			Type:   f.typ,
			Size:   f.size,
			Align:  f.align,
			Offset: offset,
		}
		offset += f.size
	}
	if len(ordered) > 0 && ordered[len(ordered)-1].size == 0 && offset > 0 {
		// Go pads a trailing zero-sized field if struct size > 0.
		offset++
	}
	totalSize := alignUp(offset, maxAlign)
	return totalSize, layouts
}

func alignUp(v, align int64) int64 {
	if align <= 1 {
		return v
	}
	rem := v % align
	if rem == 0 {
		return v
	}
	return v + (align - rem)
}

func relativeQualifier(currentPkg string) types.Qualifier {
	return func(other *types.Package) string {
		if other == nil || other.Path() == currentPkg {
			return ""
		}
		return other.Name()
	}
}
