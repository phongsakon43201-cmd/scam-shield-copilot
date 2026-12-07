package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestRuntimeEnvParity verifies that every os.Getenv("...") variable read in
// cmd/server/main.go is declared in both compose.yaml (backend-go.environment)
// and .env.example so container runtime config cannot silently drift.
func TestRuntimeEnvParity(t *testing.T) {
	t.Helper()

	mainEnvVars := extractMainGetenvVars(t, "main.go")
	if len(mainEnvVars) == 0 {
		t.Fatal("expected at least one os.Getenv call in main.go")
	}

	composePath := filepath.Join("..", "..", "..", "compose.yaml")
	composeEnvVars := extractComposeBackendGoEnvVars(t, composePath)

	envExamplePath := filepath.Join("..", "..", "..", ".env.example")
	envExampleVars := extractDotEnvKeys(t, envExamplePath)

	for _, envName := range mainEnvVars {
		if !composeEnvVars[envName] {
			t.Errorf("env var %q read in cmd/server/main.go is missing from compose.yaml backend-go.environment", envName)
		}
		if !envExampleVars[envName] {
			t.Errorf("env var %q read in cmd/server/main.go is missing from .env.example", envName)
		}
	}
}

func extractMainGetenvVars(t *testing.T, path string) []string {
	t.Helper()

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}

	seen := make(map[string]bool)
	var vars []string
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pkgIdent, ok := sel.X.(*ast.Ident)
		if !ok || pkgIdent.Name != "os" || sel.Sel.Name != "Getenv" {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		name, err := strconv.Unquote(lit.Value)
		if err != nil || name == "" {
			return true
		}
		if !seen[name] {
			seen[name] = true
			vars = append(vars, name)
		}
		return true
	})
	return vars
}

func extractComposeBackendGoEnvVars(t *testing.T, path string) map[string]bool {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	vars := make(map[string]bool)
	lines := strings.Split(string(raw), "\n")
	inBackendGo := false
	inEnvironment := false
	keyRe := regexp.MustCompile(`^\s{6}([A-Z0-9_]+)\s*:`)

	for _, line := range lines {
		trimmed := strings.TrimRight(line, "\r")
		if strings.HasPrefix(trimmed, "  backend-go:") {
			inBackendGo = true
			inEnvironment = false
			continue
		}
		if inBackendGo && len(trimmed) > 2 && !strings.HasPrefix(trimmed, "   ") && strings.HasSuffix(strings.TrimSpace(trimmed), ":") {
			break
		}
		if inBackendGo && strings.HasPrefix(trimmed, "    environment:") {
			inEnvironment = true
			continue
		}
		if inEnvironment {
			if len(trimmed) > 0 && !strings.HasPrefix(trimmed, "      ") && strings.TrimSpace(trimmed) != "" {
				inEnvironment = false
				continue
			}
			if m := keyRe.FindStringSubmatch(trimmed); len(m) == 2 {
				vars[m[1]] = true
			}
		}
	}
	return vars
}

func extractDotEnvKeys(t *testing.T, path string) map[string]bool {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	vars := make(map[string]bool)
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(strings.TrimRight(line, "\r"))
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if idx := strings.IndexByte(trimmed, '='); idx > 0 {
			vars[strings.TrimSpace(trimmed[:idx])] = true
		}
	}
	return vars
}
