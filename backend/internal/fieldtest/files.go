package fieldtest

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Layout under the output folder (T-4b): <out>/<date>/<slug>.json (Result), <slug>.report.json (full report, when the
// scan finished) and <slug>.review.json (filled in by hand, T-4c; never overwritten).

func resultPath(out, date, slug string) string { return filepath.Join(out, date, slug+".json") }

// ScannedOn reports whether the shop already has a result for that day (max 1 scan per shop per day, T-4b).
func ScannedOn(out, date, shopURL string) bool {
	_, err := os.Stat(resultPath(out, date, Slug(shopURL)))
	return err == nil
}

// Write stores the result, the report (may be nil) and an empty review unless one exists.
func Write(out string, r Result, report []byte) error {
	slug := Slug(r.Shop.URL)
	dir := filepath.Join(out, r.Date)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writeJSON(resultPath(out, r.Date, slug), r); err != nil {
		return err
	}
	if report != nil {
		if err := os.WriteFile(filepath.Join(dir, slug+".report.json"), report, 0o644); err != nil {
			return err
		}
	}
	rv := filepath.Join(dir, slug+".review.json")
	if _, err := os.Stat(rv); errors.Is(err, fs.ErrNotExist) {
		return writeJSON(rv, NewReview(r))
	}
	return nil
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// Load reads every result under out with its review. A review is used only when it has at least one answer;
// invalid reviews are an error so typos do not silently skew the metrics.
func Load(out string) ([]Pair, error) {
	var paths []string
	err := filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		n := d.Name()
		if !d.IsDir() && strings.HasSuffix(n, ".json") && !strings.HasSuffix(n, ".report.json") && !strings.HasSuffix(n, ".review.json") {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var pairs []Pair
	for _, p := range paths {
		var r Result
		if err := readJSON(p, &r); err != nil {
			return nil, err
		}
		if r.Format != "fieldtest-result" {
			continue
		}
		pair := Pair{Result: r}
		var rv Review
		rp := strings.TrimSuffix(p, ".json") + ".review.json"
		if err := readJSON(rp, &rv); err == nil {
			if err := rv.Validate(); err != nil {
				return nil, fmt.Errorf("%s: %w", rp, err)
			}
			if rv.Reviewer != "" {
				pair.Review = &rv
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		pairs = append(pairs, pair)
	}
	return pairs, nil
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
