package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestProjectArchitecture(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	violations, err := checkProject(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range violations {
		t.Error(violation)
	}
}

func checkProject(root string) ([]string, error) {
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	var module string
	for line := range strings.SplitSeq(string(mod), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "module" {
			module = strings.Trim(fields[1], "\"")
			break
		}
	}
	if module == "" {
		return nil, fmt.Errorf("go.mod has no module directive")
	}
	var violations []string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == "vendor" || entry.Name() == "testdata" || path == filepath.Join(root, "cmd", "scaffold") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		found, err := checkSource(module, filepath.ToSlash(relative), source)
		violations = append(violations, found...)
		return err
	})
	return violations, err
}

func checkSource(module, path string, source []byte) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, source, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	http := strings.HasPrefix(path, "internal/httpapi/")
	platform := strings.HasPrefix(path, "internal/platform/")
	bootstrap := strings.HasPrefix(path, "internal/bootstrap/")
	base := filepath.Base(path)
	service := base == "service.go" || strings.HasSuffix(base, "_service.go")
	for _, declaration := range file.Decls {
		if fn, ok := declaration.(*ast.FuncDecl); ok && fn.Recv != nil {
			for _, receiver := range fn.Recv.List {
				if strings.HasSuffix(receiverName(receiver.Type), "Service") {
					service = true
				}
			}
		}
	}
	var violations []string
	report := func(pos token.Pos, message string) {
		violations = append(violations, fmt.Sprintf("%s: %s", fset.Position(pos), message))
	}
	imports := make(map[string]string)
	for _, imported := range file.Imports {
		dependency, err := strconv.Unquote(imported.Path.Value)
		if err != nil {
			return nil, err
		}
		alias := filepath.Base(dependency)
		if imported.Name != nil {
			alias = imported.Name.Name
		}
		imports[alias] = dependency
		if alias == "." && dependency == "context" {
			report(imported.Pos(), "context must not use a dot import")
		}
		if service && (dependency == "net/http" || packageWithin(dependency, "github.com/gin-gonic/gin") || packageWithin(dependency, module+"/internal/httpapi")) {
			report(imported.Pos(), "Service must not depend on HTTP APIs; use context.Context and business values")
		}
		if businessFile(path) {
			for _, layer := range []string{"bootstrap", "httpapi", "storage", "integration"} {
				if packageWithin(dependency, module+"/internal/"+layer) {
					report(imported.Pos(), "business packages must not depend on transport or assembly layers: "+dependency)
				}
			}
		}
		if (http || service) && databaseImport(module, dependency) {
			report(imported.Pos(), "HTTP/Service must use a Repository instead of importing "+dependency)
		}
		if platform && strings.HasPrefix(dependency, module+"/internal/") &&
			!strings.HasPrefix(dependency, module+"/internal/platform/") {
			report(imported.Pos(), "platform must not depend on application packages: "+dependency)
		}
	}
	ast.Inspect(file, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if selector.Sel.Name == "AutoMigrate" {
			report(selector.Pos(), "production code must use explicit migrations, not AutoMigrate")
		}
		qualifier, ok := selector.X.(*ast.Ident)
		if !ok || imports[qualifier.Name] != "context" || qualifier.Obj != nil {
			return true
		}
		if selector.Sel.Name == "TODO" {
			report(selector.Pos(), "context.TODO must not be used in production code")
		}
		if selector.Sel.Name == "Background" && !allowsBackground(file, fset, selector.Pos()) {
			report(selector.Pos(), "inherit the application context; a root or bounded shutdown context needs //arch:allow-background <reason> on the preceding line")
		}
		return true
	})
	if http || service {
		ast.Inspect(file, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if ok && slices.Contains([]string{"db", "sqldb", "orm", "conn", "connection", "sql"}, strings.ToLower(selector.Sel.Name)) {
				report(selector.Pos(), "HTTP/Service must not access persistence handle ."+selector.Sel.Name+"; add a Repository method")
			}
			return true
		})
	}
	if bootstrap {
		ast.Inspect(file, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if ok && slices.Contains([]string{
				"Exec", "ExecContext", "Query", "QueryContext", "QueryRow", "QueryRowContext",
				"Raw", "AutoMigrate", "Prepare", "PrepareContext", "PrepareBatch",
			}, selector.Sel.Name) {
				report(selector.Pos(), "bootstrap must assemble dependencies instead of executing SQL via ."+selector.Sel.Name)
			}
			return true
		})
	}
	return violations, nil
}

func receiverName(expr ast.Expr) string {
	switch expr := expr.(type) {
	case *ast.Ident:
		return expr.Name
	case *ast.StarExpr:
		return receiverName(expr.X)
	case *ast.IndexExpr:
		return receiverName(expr.X)
	case *ast.IndexListExpr:
		return receiverName(expr.X)
	}
	return ""
}

func databaseImport(module, dependency string) bool {
	for _, prefix := range []string{
		"database/sql", "gorm.io", "github.com/jackc/pgx", "github.com/lib/pq",
		"github.com/go-sql-driver/mysql", "github.com/ClickHouse", "github.com/taosdata",
		"github.com/mattn/go-sqlite3", "modernc.org/sqlite", "github.com/jmoiron/sqlx",
		"go.mongodb.org/mongo-driver",
		module + "/internal/platform/database", module + "/internal/platform/clickhouse",
		module + "/internal/platform/tdengine",
	} {
		if dependency == prefix || strings.HasPrefix(dependency, prefix+"/") {
			return true
		}
	}
	return false
}

func packageWithin(path, parent string) bool {
	return path == parent || strings.HasPrefix(path, parent+"/")
}

// Every new internal top-level package is business code unless explicitly listed.
func businessFile(path string) bool {
	relative, ok := strings.CutPrefix(path, "internal/")
	if !ok {
		return false
	}
	layer, _, _ := strings.Cut(relative, "/")
	return !slices.Contains([]string{"architecture", "bootstrap", "buildinfo", "config", "health", "httpapi", "integration", "platform", "requestid", "storage", "worker"}, layer)
}

func allowsBackground(file *ast.File, fset *token.FileSet, pos token.Pos) bool {
	line := fset.Position(pos).Line
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if fset.Position(comment.Pos()).Line != line-1 {
				continue
			}
			if reason, ok := strings.CutPrefix(comment.Text, "//arch:allow-background "); ok && strings.TrimSpace(reason) != "" {
				return true
			}
		}
	}
	return false
}
