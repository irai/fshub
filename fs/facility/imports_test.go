package facility

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// connectors are the packages that talk to a simulator. Only the sim panel
// (panels/sim) may import them: everything else gets simulator data from
// the bus, in simulator-neutral records, so it works the same with MSFS and
// X-Plane. msfs/bridge is not on the list: it is the EFB bridge's protocol
// (pure data), and the EFB route types it holds are MSFS's own feature.
var connectors = map[string]bool{
	"github.com/irai/fshub/msfs":       true,
	"github.com/irai/fshub/xplane":     true,
	"github.com/irai/fshub/simconnect": true,
}

func TestNoConnectorImports(t *testing.T) {
	// cmd: a command that connects to a simulator would work beside the
	// gateway, not through it (the stand-alone unit commands did)
	for _, root := range []string{"../../gns", "../../gtn", "../../panels", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			slash := filepath.ToSlash(path)
			if d.IsDir() {
				if strings.HasSuffix(slash, "panels/sim") {
					return filepath.SkipDir // the sim panel connects to the simulator
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, imp := range f.Imports {
				p, _ := strconv.Unquote(imp.Path.Value)
				if connectors[p] {
					t.Errorf("%s imports %s: only panels/sim may", slash, p)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
