package cli

import (
	"go/parser"
	"go/token"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func TestCoreCommandsDoNotImportTeamFlows(t *testing.T) {
	for _, name := range []string{"analyze", "batch", "fix", "workflow", "inspect", "report", "list"} {
		file, err := parser.ParseFile(token.NewFileSet(), "cmd_"+name+".go", nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range file.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if path == "faultline/internal/teams" || strings.HasPrefix(path, "faultline/internal/app/team") {
				t.Fatalf("core %s imports Team code: %s", name, path)
			}
		}
	}
	// The complete Core service dependency graph must remain Team-free, not
	// merely the direct imports in command source files.
	out, err := exec.Command("go", "list", "-deps", "faultline/internal/app").CombinedOutput()
	if err != nil {
		t.Fatalf("dependency graph: %v %s", err, out)
	}
	for _, path := range strings.Fields(string(out)) {
		if path == "faultline/internal/teams" || strings.HasPrefix(path, "faultline/internal/app/team") {
			t.Fatalf("Core application depends on %s", path)
		}
	}
}
