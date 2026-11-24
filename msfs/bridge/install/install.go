// Package install puts the fshub-bridge package into the MSFS 2024
// Community folder, so EFB flight plan sync works without the user copying
// files. fshub runs it at startup: it finds every MSFS 2024 install (Store
// and Steam) from UserCfg.opt and installs the embedded package where it is
// missing or older. It only ever writes the fshub-bridge folder.
//
// MSFS reads Community packages when it starts, so a package installed
// while the sim runs loads at its next start.
package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/irai/fshub/msfs/bridge/wasm"
)

// Creator is the manifest "creator" of our package. A folder with another
// creator is someone else's and is never replaced.
const Creator = "fshub"

// Action is what Install did.
type Action int

const (
	Current   Action = iota // the same or a newer version is installed
	Installed               // was missing
	Updated                 // replaced an older version
	Skipped                 // the folder belongs to another package
)

func (a Action) String() string {
	return [...]string{"current", "installed", "updated", "skipped"}[a]
}

// Result describes one Community folder.
type Result struct {
	Community string
	Action    Action
	Version   string // ours
	Old       string // the version found, if any
}

// Message is a one-line description for the log and the cockpit page.
func (r Result) Message() string {
	switch r.Action {
	case Installed:
		return "Installed the fshub bridge " + r.Version + " for MSFS 2024. If MSFS is running, restart it to load the bridge."
	case Updated:
		return "Updated the fshub bridge from " + r.Old + " to " + r.Version + ". If MSFS is running, restart it to load the new version."
	case Skipped:
		return "Did not install the fshub bridge: " + filepath.Join(r.Community, wasm.PackageName) + " belongs to another package."
	}
	return "The fshub bridge " + r.Old + " is installed for MSFS 2024."
}

type manifest struct {
	Creator        string `json:"creator"`
	PackageVersion string `json:"package_version"`
}

func readManifest(fsys fs.FS, name string) (manifest, error) {
	var m manifest
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(b, &m)
	return m, err
}

// newer reports whether version a is newer than b ("0.2.0" > "0.1.10").
// Missing or non-numeric parts count as 0.
func newer(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// Install installs pkg (the package's root, holding manifest.json) into the
// Community folder community. It copies to a folder beside Community first
// (MSFS would load a second copy inside it), then swaps it in, so a failed
// copy never leaves a half-written package.
func Install(pkg fs.FS, community string) (Result, error) {
	ours, err := readManifest(pkg, "manifest.json")
	if err != nil {
		return Result{}, fmt.Errorf("install: embedded manifest: %w", err)
	}
	r := Result{Community: community, Version: ours.PackageVersion}
	dest := filepath.Join(community, wasm.PackageName)
	have, err := readManifest(os.DirFS(dest), "manifest.json")
	switch {
	case err == nil && have.Creator != Creator:
		r.Action, r.Old = Skipped, have.PackageVersion
		return r, nil
	case err == nil:
		r.Old = have.PackageVersion
		if !newer(ours.PackageVersion, have.PackageVersion) {
			r.Action = Current
			return r, nil
		}
		r.Action = Updated
	case errors.Is(err, fs.ErrNotExist):
		if _, serr := os.Stat(dest); serr == nil {
			// a folder with no manifest: not a package MSFS loads, and not
			// one we can tell is ours
			r.Action = Skipped
			return r, nil
		}
		r.Action = Installed
	default:
		return r, fmt.Errorf("install: reading %s: %w", dest, err)
	}

	parent := filepath.Dir(community)
	tmp := filepath.Join(parent, "."+wasm.PackageName+"-new")
	old := filepath.Join(parent, "."+wasm.PackageName+"-old")
	os.RemoveAll(tmp)
	os.RemoveAll(old)
	if err := copyFS(tmp, pkg); err != nil {
		os.RemoveAll(tmp)
		return r, fmt.Errorf("install: copying the package: %w", err)
	}
	if r.Action == Updated {
		if err := os.Rename(dest, old); err != nil {
			os.RemoveAll(tmp)
			return r, fmt.Errorf("install: replacing %s (close MSFS and start fshub again): %w", dest, err)
		}
	}
	if err := os.Rename(tmp, dest); err != nil {
		if r.Action == Updated {
			os.Rename(old, dest) // put the old version back
		}
		os.RemoveAll(tmp)
		return r, fmt.Errorf("install: %w", err)
	}
	os.RemoveAll(old)
	return r, nil
}

// copyFS writes every file of src under dir.
func copyFS(dir string, src fs.FS) error {
	return fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dir, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := src.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

// userCfgPaths are where MSFS 2024 keeps UserCfg.opt: the Microsoft Store
// and Steam versions.
func userCfgPaths(getenv func(string) string) []string {
	var out []string
	if d := getenv("LOCALAPPDATA"); d != "" {
		out = append(out, filepath.Join(d, "Packages", "Microsoft.Limitless_8wekyb3d8bbwe", "LocalCache", "UserCfg.opt"))
	}
	if d := getenv("APPDATA"); d != "" {
		out = append(out, filepath.Join(d, "Microsoft Flight Simulator 2024", "UserCfg.opt"))
	}
	return out
}

// installedPackagesPath returns the InstalledPackagesPath line's value.
func installedPackagesPath(cfg string) string {
	for _, line := range strings.Split(cfg, "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "InstalledPackagesPath"); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`)
		}
	}
	return ""
}

// CommunityDirs returns the Community folder of every MSFS 2024 install
// found, without duplicates.
func CommunityDirs(getenv func(string) string) []string {
	var out []string
	seen := map[string]bool{}
	for _, cfg := range userCfgPaths(getenv) {
		b, err := os.ReadFile(cfg)
		if err != nil {
			continue
		}
		root := installedPackagesPath(string(b))
		if root == "" {
			continue
		}
		c := filepath.Join(root, "Community")
		if st, err := os.Stat(c); err != nil || !st.IsDir() || seen[strings.ToLower(c)] {
			continue
		}
		seen[strings.ToLower(c)] = true
		out = append(out, c)
	}
	return out
}

// Ensure installs the embedded package into every MSFS 2024 Community
// folder found. It does nothing when fshub was built without a bridge
// package (none committed yet) or MSFS 2024 is not installed.
func Ensure() ([]Result, []error) {
	pkg, ok := wasm.Package()
	if !ok {
		return nil, nil
	}
	var res []Result
	var errs []error
	for _, c := range CommunityDirs(os.Getenv) {
		r, err := Install(pkg, c)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		res = append(res, r)
	}
	return res, errs
}
