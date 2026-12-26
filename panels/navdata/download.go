package navdata

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/irai/fshub/gns/navdb"
)

// DownloadURL is where OurAirports publishes its files, made again every
// night (https://ourairports.com/data/). They are public domain.
const DownloadURL = "https://davidmegginson.github.io/ourairports-data/"

// maxFile stops a download that can't be one of Files (the largest is about
// 13 MB).
const maxFile = 100 << 20

// Download gets the OurAirports files from url into dir. They replace those
// in dir only when all have come and can be read, so a download that fails
// leaves dir as it was. progress, if not nil, is told how many bytes have
// come so far.
func Download(ctx context.Context, c *http.Client, url, dir string, progress func(n int64)) error {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	// beside dir, so that the files only have to be renamed
	tmp, err := os.MkdirTemp(parent, "navdata-download-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	var n int64
	for _, f := range Files {
		if err := download(ctx, c, url+f, filepath.Join(tmp, f), func(k int) {
			n += int64(k)
			if progress != nil {
				progress(n)
			}
		}); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
	}
	// a web page in place of a file, for example from a hotel's network
	db, err := navdb.LoadDir(tmp)
	if err != nil {
		return err
	}
	counts := db.Counts()
	if counts[navdb.KindSource{Kind: navdb.Airport, Source: navdb.SourceOpenData}] == 0 ||
		counts[navdb.KindSource{Kind: navdb.VOR, Source: navdb.SourceOpenData}] == 0 {
		return errors.New("the files have no airports or navaids in them")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// airports.csv is what says that dir has the data (Have): last
	for i := len(Files) - 1; i >= 0; i-- {
		if err := os.Rename(filepath.Join(tmp, Files[i]), filepath.Join(dir, Files[i])); err != nil {
			return err
		}
	}
	return nil
}

func download(ctx context.Context, c *http.Client, url, path string, got func(int)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "fshub")
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("the web site answered " + resp.Status)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.TeeReader(io.LimitReader(resp.Body, maxFile+1), counter(got)))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxFile {
		err = errors.New("the file is too large")
	}
	return err
}

// counter is a writer that only counts.
type counter func(int)

func (c counter) Write(p []byte) (int, error) { c(len(p)); return len(p), nil }
