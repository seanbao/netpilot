package appservice

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestProfileRenameAndDeleteHaveNoDirectProductionEntryPoint(t *testing.T) {
	serviceType := reflect.TypeOf((*Service)(nil))
	for _, methodName := range []string{"RenameProfile", "DeleteProfile"} {
		if _, exposed := serviceType.MethodByName(methodName); exposed {
			t.Errorf(
				"Service.%s is exposed; profile rename/delete must execute through ExecuteCoreMutation",
				methodName,
			)
		}
	}

	repositoryRoot := filepath.Clean(filepath.Join("..", ".."))
	sourceRoots := []string{"cmd", "internal", "mobile"}
	for _, sourceRoot := range sourceRoots {
		root := filepath.Join(repositoryRoot, sourceRoot)
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			fileSet := token.NewFileSet()
			file, err := parser.ParseFile(fileSet, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if !ok ||
					(selector.Sel.Name != "RenameProfile" &&
						selector.Sel.Name != "DeleteProfile") {
					return true
				}
				position := fileSet.Position(call.Pos())
				t.Errorf(
					"%s:%d calls %s directly; route profile rename/delete through ExecuteCoreMutation",
					filepath.ToSlash(path),
					position.Line,
					selector.Sel.Name,
				)
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatalf("scan production Go source under %s: %v", sourceRoot, err)
		}
	}
}
