package output

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/zrthstr/torrent-swarm-health/internal/store"
)

type HistPoint struct {
	At        time.Time `json:"at"`
	Seeders   int       `json:"seeders"`
	Leechers  int       `json:"leechers"`
	Completed int       `json:"completed"`
	DHTPeers  int       `json:"dht_peers"`
}

type Row struct {
	store.Torrent
	History   []HistPoint `json:"history,omitempty"`
	Sparkline string      `json:"-"`
}

type view struct {
	Rows       []Row
	Generated  time.Time
	TotalCount int
}

func WriteJSON(path string, rows []Row) error {
	if err := ensureDir(path); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rows); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func WritePrometheus(path string, rows []Row) error {
	if err := ensureDir(path); err != nil {
		return err
	}

	type agg struct{ known, scraped, alive, seeders int }
	byColl := map[string]*agg{}
	for _, r := range rows {
		a := byColl[r.Collection]
		if a == nil {
			a = &agg{}
			byColl[r.Collection] = a
		}
		a.known++
		if !r.LastScraped.IsZero() {
			a.scraped++
		}
		if r.Seeders > 0 {
			a.alive++
		}
		a.seeders += r.Seeders
	}

	colls := make([]string, 0, len(byColl))
	for c := range byColl {
		colls = append(colls, c)
	}
	sort.Strings(colls)

	var b strings.Builder
	gauge := func(name, help string, val func(*agg) int) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name)
		for _, c := range colls {
			fmt.Fprintf(&b, "%s{collection=%s} %d\n", name, quoteLabel(c), val(byColl[c]))
		}
	}

	gauge("swarmhealth_torrents_known", "Torrents known, per collection.", func(a *agg) int { return a.known })
	gauge("swarmhealth_torrents_scraped", "Torrents scraped at least once, per collection.", func(a *agg) int { return a.scraped })
	gauge("swarmhealth_torrents_alive", "Torrents with seeders greater than zero, per collection.", func(a *agg) int { return a.alive })
	gauge("swarmhealth_seeders", "Sum of recorded max seeders, per collection.", func(a *agg) int { return a.seeders })

	fmt.Fprintf(&b, "# HELP swarmhealth_last_output_timestamp_seconds Unix time of the last output write.\n# TYPE swarmhealth_last_output_timestamp_seconds gauge\nswarmhealth_last_output_timestamp_seconds %d\n", time.Now().Unix())

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func quoteLabel(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return `"` + r.Replace(s) + `"`
}

func WriteHTML(path string, rows []Row) error {
	if err := ensureDir(path); err != nil {
		return err
	}
	tmpl, err := template.New("page").Parse(htmlTemplate)
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return tmpl.Execute(f, view{
		Rows:       rows,
		Generated:  time.Now().UTC(),
		TotalCount: len(rows),
	})
}

var sparkLevels = []rune("▁▂▃▄▅▆▇█")

func Sparkline(series []int) string {
	if len(series) == 0 {
		return ""
	}
	min, max := series[0], series[0]
	for _, v := range series {
		if v < min {
			min = v
		}
		if v > max {
			max = v
		}
	}
	out := make([]rune, len(series))
	span := max - min
	for i, v := range series {
		idx := 0
		if span > 0 {
			idx = (v - min) * (len(sparkLevels) - 1) / span
		}
		out[i] = sparkLevels[idx]
	}
	return string(out)
}

func ensureDir(path string) error {
	if dir := filepath.Dir(path); dir != "" {
		return os.MkdirAll(dir, 0o755)
	}
	return nil
}

const htmlTemplate = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Torrent Swarm Health</title>
<style>
body{font-family:system-ui,sans-serif;margin:2rem;background:#fff;color:#111}
h1{font-size:1.4rem}
.meta{color:#666;font-size:.85rem;margin-bottom:1rem}
table{border-collapse:collapse;width:100%;font-size:.85rem}
th,td{border:1px solid #ddd;padding:.3rem .5rem;text-align:left}
th{background:#f4f4f4}
td.num{text-align:right;font-variant-numeric:tabular-nums}
td.spark{font-family:ui-monospace,monospace;letter-spacing:1px;color:#2563eb}
</style>
</head>
<body>
<h1>Torrent Swarm Health</h1>
<div class="meta">{{.TotalCount}} torrents &middot; generated {{.Generated.Format "2006-01-02 15:04 UTC"}}</div>
<table>
<thead>
<tr><th>Collection</th><th>Name</th><th class="num">Size</th><th class="num">Seeders</th><th class="num">Leechers</th><th class="num">Completed</th><th class="num">DHT</th><th>Seeders trend</th><th>Last scraped</th></tr>
</thead>
<tbody>
{{range .Rows}}
<tr>
<td>{{.Collection}}</td>
<td>{{if .Name}}{{.Name}}{{else}}{{.FileName}}{{end}}</td>
<td class="num">{{.SizeBytes}}</td>
<td class="num">{{.Seeders}}</td>
<td class="num">{{.Leechers}}</td>
<td class="num">{{.Completed}}</td>
<td class="num">{{.DHTPeers}}</td>
<td class="spark">{{.Sparkline}}</td>
<td>{{if .LastScraped.IsZero}}&mdash;{{else}}{{.LastScraped.Format "2006-01-02 15:04"}}{{end}}</td>
</tr>
{{end}}
</tbody>
</table>
</body>
</html>
`
