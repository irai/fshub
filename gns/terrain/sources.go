package terrain

import (
	"context"
	"errors"
	"fmt"
	"net/http"
)

// ErrNoTile is returned by a Source that has no tile for an area.
var ErrNoTile = errors.New("terrain: no tile for this area")

// Source is a public terrain data set that tiles are downloaded from.
//
// Each source keeps its own cache folder, so switching sources never mixes
// data sets. To add one, append it to sources with a new ID and the
// credits its licence asks for.
type Source struct {
	// ID is saved in settings and names the cache folder. It never changes
	// meaning and is never reused for different data.
	ID    string
	Title string
	About string // one line for the settings page
	// Credits are shown on the cockpit page, one line per data provider.
	Credits []string
	// Fetch returns the samples of the 1°x1° tile named like "S34E151" as
	// .hgt bytes (a square of big-endian int16 metres, row 0 north), or
	// ErrNoTile when the source has none for that area.
	Fetch func(ctx context.Context, c *http.Client, name string) ([]byte, error)
}

// DefaultSource is the ID of the source used when none is chosen.
const DefaultSource = "aws-terrain-tiles"

// awsTerrainURL is the "skadi" layout of the AWS Open Data Terrain Tiles:
// 1" .hgt.gz tiles for the whole world, public, no account. Tests point it
// at a local server.
var awsTerrainURL = "https://s3.amazonaws.com/elevation-tiles-prod/skadi"

var sources = []Source{
	{
		ID:    DefaultSource,
		Title: "Terrain Tiles (AWS Open Data)",
		About: "Worldwide, land and sea floor, merged from public data sets. About 2 MB a tile once cached.",
		Credits: []string{
			"Terrain Tiles on the AWS Registry of Open Data, built with Tilezen Joerd.",
			"3DEP (formerly NED), GMTED2010 and SRTM terrain data courtesy of the U.S. Geological Survey.",
			"ETOPO1 terrain data: U.S. National Oceanic and Atmospheric Administration. Not to be used for navigation.",
			"ArcticDEM terrain data: Polar Geospatial Center, University of Minnesota.",
			"Australia terrain data © Geoscience Australia, CC BY 4.0.",
			"Austria terrain data © data.gv.at (DGM Österreich), CC BY 3.0 AT.",
			"Canada terrain data contains information licensed under the Open Government Licence – Canada.",
			"Europe terrain data: EU-DEM, produced using Copernicus data and information funded by the European Union.",
			"Mexico terrain data: INEGI (Instituto Nacional de Estadística y Geografía).",
			"New Zealand terrain data © LINZ (Land Information New Zealand), CC BY 3.0 NZ.",
			"Norway terrain data © Kartverket, CC BY 4.0.",
			"United Kingdom terrain data contains public sector information licensed under the Open Government Licence v3.0.",
		},
		Fetch: func(ctx context.Context, c *http.Client, name string) ([]byte, error) {
			return getGz(ctx, c, awsTerrainURL+"/"+name[:3]+"/"+name+".hgt.gz")
		},
	},
}

// Sources lists the sources tiles can be downloaded from.
func Sources() []Source { return append([]Source(nil), sources...) }

// SourceByID returns the source with this ID.
func SourceByID(id string) (Source, bool) {
	for _, s := range sources {
		if s.ID == id {
			return s, true
		}
	}
	return Source{}, false
}

// getGz downloads a gzipped file. 403 and 404 mean no tile: S3 answers 403
// for a missing key.
func getGz(ctx context.Context, c *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "fshub")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusForbidden:
		return nil, ErrNoTile
	default:
		return nil, fmt.Errorf("terrain: %s: %s", url, resp.Status)
	}
	return gunzip(resp.Body)
}
