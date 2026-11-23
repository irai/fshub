package codec

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// tinyGoSafe lists the imports allowed in packages that Pico firmware
// builds with TinyGo. CI also runs `tinygo build -target=pico`; this test
// catches the common mistakes without TinyGo installed.
var tinyGoSafe = map[string]bool{
	"encoding/binary":                  true,
	"errors":                           true,
	"math":                             true,
	"github.com/irai/fshub/bus/codec":  true,
	"github.com/irai/fshub/bus/labels": true,
}

// CheckTinyGoImports fails t if a non-test file in dir imports something
// outside the allow-list.
func CheckTinyGoImports(t *testing.T, dir string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		af, err := parser.ParseFile(token.NewFileSet(), f, src, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range af.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if !tinyGoSafe[p] {
				t.Errorf("%s imports %q, which is not allowed in TinyGo firmware packages", f, p)
			}
		}
	}
}

func TestTinyGoImports(t *testing.T) {
	CheckTinyGoImports(t, ".")
	CheckTinyGoImports(t, "../labels")
	CheckTinyGoImports(t, "../../firmware/fsbuspico")
}
