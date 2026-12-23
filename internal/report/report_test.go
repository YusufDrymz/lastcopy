package report

import (
	"bytes"
	"encoding/csv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/YusufDrymz/lastcopy/internal/check"
)

func sample() *check.Result {
	res := &check.Result{
		Target: check.Target{Name: "Old <drive>", Path: "/Volumes/Old"},
		Places: []check.Place{{Name: "Mac", Path: "/Users/me"}},
		Files: []check.File{
			{Rel: "b.txt", Size: 5, Status: check.Copied, Copy: &check.Copy{Path: "/Users/me/t.zip", Inner: "x/b.txt"}},
			{Rel: "=cmd()", Size: 1500, Status: check.OnlyHere, ModTime: time.Unix(0, 0)},
		},
		FinishedAt: time.Now(),
	}
	res.Judge()
	return res
}

func TestCSVPutsRiskFirstAndDefusesFormulas(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, CSV(&buf, sample()))
	rows, err := csv.NewReader(&buf).ReadAll()
	require.NoError(t, err)
	require.Len(t, rows, 3)
	require.Equal(t, []string{"only_here", "'=cmd()"}, rows[1][:2])
	require.Equal(t, "/Users/me/t.zip > x/b.txt", rows[2][5])
}

func TestHTMLEscapesAndTranslates(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, HTML(&buf, sample(), "tr", "dev"))
	html := buf.String()
	require.Contains(t, html, "Henüz silme")
	require.Contains(t, html, "1 dosya (1.5 kB) başka hiçbir yerde yok.")
	require.Contains(t, html, "Old &lt;drive&gt;")
	require.NotContains(t, html, "<drive>")

	buf.Reset()
	require.NoError(t, HTML(&buf, sample(), "xx", "dev"))
	require.Contains(t, buf.String(), "Do not erase yet")
	require.Contains(t, buf.String(), "1 file (1.5 kB) exists nowhere else.")
}

func TestTextsCoverBothLanguages(t *testing.T) {
	for key := range texts["en"] {
		require.NotEmpty(t, texts["tr"][key], key)
	}
	require.Len(t, texts["tr"], len(texts["en"]))
}

func TestFormatting(t *testing.T) {
	require.Equal(t, "999 B", Bytes(999))
	require.Equal(t, "1.0 kB", Bytes(1000))
	require.Equal(t, "42 GB", Bytes(42_000_000_000))
	require.Equal(t, "1.234.567", Number(1234567, "tr"))
	require.Equal(t, "999", Number(999, "en"))
}
