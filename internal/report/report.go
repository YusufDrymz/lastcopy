// Package report writes a finished check to files people can keep.
package report

import (
	_ "embed"
	"encoding/csv"
	"fmt"
	"html/template"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/YusufDrymz/lastcopy/internal/check"
)

// CSV lists every file with its fate, files at risk first.
func CSV(w io.Writer, res *check.Result) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"status", "file", "size", "modified", "copy_in", "copy_path", "similar_path", "detail"}); err != nil {
		return err
	}
	for _, i := range byRisk(res) {
		f := &res.Files[i]
		var in, at, similar string
		if f.Copy != nil {
			in, at = res.Places[f.Copy.Place].Name, full(*f.Copy)
		}
		if f.Similar != nil {
			similar = full(f.Similar.Copy)
		}
		if err := cw.Write([]string{
			string(f.Status), cell(f.Rel), strconv.FormatInt(f.Size, 10), f.ModTime.Format(time.RFC3339),
			cell(in), cell(at), cell(similar), f.Detail,
		}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// cell stops a file called "=HYPERLINK(...)" from running in a spreadsheet.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func full(c check.Copy) string {
	if c.Inner != "" {
		return c.Path + " > " + c.Inner
	}
	return c.Path
}

var risk = []check.Status{check.OnlyHere, check.Unverified, check.LikelyCopy, check.OfflineCopy, check.Copied, check.Empty}

func byRisk(res *check.Result) []int {
	order := make([]int, len(res.Files))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return slices.Index(risk, res.Files[a].Status) - slices.Index(risk, res.Files[b].Status)
	})
	return order
}

//go:embed report.html
var page string

var tmpl = template.Must(template.New("report").Funcs(template.FuncMap{
	"bytes": Bytes,
	"date":  func(t time.Time) string { return t.Format("2006-01-02 15:04") },
}).Parse(page))

// maxRows keeps the page openable. The CSV always has everything.
const maxRows = 5000

type view struct {
	*check.Result
	T        map[string]string
	Lang     string
	Headline string
	Reasons  []string
	Rows     []check.File
	More     int
	Version  string
}

// HTML writes a single self-contained page meant for printing or archiving.
func HTML(w io.Writer, res *check.Result, lang, version string) error {
	t, ok := texts[lang]
	if !ok {
		lang, t = "en", texts["en"]
	}
	v := view{Result: res, T: t, Lang: lang, Version: version, Headline: headline(res, t), Reasons: Reasons(res, lang)}
	for _, i := range byRisk(res) {
		if s := res.Files[i].Status; s != check.OnlyHere && s != check.Unverified {
			break
		}
		if len(v.Rows) == maxRows {
			v.More++
			continue
		}
		v.Rows = append(v.Rows, res.Files[i])
	}
	return tmpl.Execute(w, v)
}

// Reasons spells out the verdict, one sentence per reason.
func Reasons(res *check.Result, lang string) []string {
	t := texts[lang]
	var out []string
	for _, r := range res.Reasons {
		text := t["reason."+r.Code]
		if one, many, ok := strings.Cut(text, "|"); ok {
			if text = many; r.Files == 1 {
				text = one
			}
		}
		out = append(out, strings.NewReplacer(
			"{n}", Number(r.Files, lang), "{size}", Bytes(r.Bytes), "{name}", strings.Join(r.Names, ", "),
		).Replace(text))
	}
	return out
}

func headline(res *check.Result, t map[string]string) string {
	if res.Verdict == check.Safe && !res.Target.Whole {
		return t["verdict.safe.folder"]
	}
	return t["verdict."+string(res.Verdict)]
}

func Bytes(n int64) string {
	const unit = 1000
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	v, i := float64(n)/unit, 0
	for v >= unit && i < 4 {
		v /= unit
		i++
	}
	if v < 10 {
		return fmt.Sprintf("%.1f %cB", v, "kMGTP"[i])
	}
	return fmt.Sprintf("%.0f %cB", v, "kMGTP"[i])
}

func Number(n int, lang string) string {
	sep := ","
	if lang == "tr" {
		sep = "."
	}
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + sep + s[i:]
	}
	return s
}
