// Package scanner walks Go service source trees with go/ast and reports
// references to deprecated Go 1.24 standard library symbols from the catalog.
package scanner

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"sdkdep/internal/model"
)

type rule struct {
	Item     model.DeprecatedItem
	Selector string
}

// Scanner holds the deprecated symbol rules keyed by import path.
type Scanner struct {
	byPackage map[string][]rule
}

func New(catalog []model.DeprecatedItem) *Scanner {
	s := &Scanner{byPackage: map[string][]rule{}}
	for _, item := range catalog {
		selector := selectorFor(item.Symbol)
		// An empty selector means package-level deprecation: every selector
		// expression using that import path is a usage point.
		s.byPackage[item.Package] = append(s.byPackage[item.Package], rule{
			Item:     item,
			Selector: selector,
		})
	}
	return s
}

// selectorFor extracts the identifier the scanner should match. Package-level
// deprecations (e.g. io/ioutil) match every identifier imported from the
// package and therefore return an empty selector.
func selectorFor(symbol string) string {
	if idx := strings.LastIndex(symbol, "."); idx >= 0 {
		tail := symbol[idx+1:]
		tail = strings.TrimSpace(strings.Split(tail, " ")[0])
		tail = strings.TrimSuffix(tail, ")")
		tail = strings.TrimSuffix(tail, ",")
		return tail
	}
	return ""
}

// ScanProject parses every .go file under project.RootPath and returns the
// deprecated usage points found there. root is the workspace root used to
// resolve the project's relative path.
func (s *Scanner) ScanProject(root string, project model.Project) ([]model.UsagePoint, error) {
	dir := filepath.Join(root, project.RootPath)
	var points []model.UsagePoint

	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}

		found, parseErr := s.scanFile(root, project.ID, path)
		if parseErr != nil {
			return parseErr
		}
		points = append(points, found...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return points, nil
}

func (s *Scanner) scanFile(root, projectID, path string) ([]model.UsagePoint, error) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, path, nil, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	imports := map[string]string{}
	for _, spec := range file.Imports {
		importPath := strings.Trim(spec.Path.Value, `"`)
		name := filepath.Base(importPath)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[name] = importPath
	}

	relPath, _ := filepath.Rel(root, path)
	var points []model.UsagePoint

	ast.Inspect(file, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := selector.X.(*ast.Ident)
		if !ok {
			return true
		}

		importPath, ok := imports[ident.Name]
		if !ok {
			return true
		}
		rules, ok := s.byPackage[importPath]
		if !ok {
			return true
		}

		for _, rule := range rules {
			if rule.Selector != "" && rule.Selector != selector.Sel.Name {
				continue
			}
			points = append(points, model.UsagePoint{
				ProjectID: projectID,
				File:      relPath,
				Line:      fileSet.Position(selector.Pos()).Line,
				Package:   importPath,
				Symbol:    rule.Item.Symbol,
				Selector:  selector.Sel.Name,
			})
		}
		return true
	})

	return points, nil
}
