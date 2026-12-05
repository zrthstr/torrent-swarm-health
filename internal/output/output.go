package output

import (
	"encoding/json"
	"html/template"
	"os"
	"path/filepath"
	"time"

	"github.com/zrthstr/torrent-swarm-health/internal/store"
)

type view struct {
	Torrents   []store.Torrent
	Generated  time.Time
	TotalCount int
}

func WriteJSON(path string, torrents []store.Torrent) error {
	if err := ensureDir(path); err != nil {
		return err
	}
	b, err := json.MarshalIndent(torrents, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func WriteHTML(path string, torrents []store.Torrent) error {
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
		Torrents:   torrents,
		Generated:  time.Now().UTC(),
		TotalCount: len(torrents),
	})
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
</style>
</head>
<body>
<h1>Torrent Swarm Health</h1>
<div class="meta">{{.TotalCount}} torrents &middot; generated {{.Generated.Format "2006-01-02 15:04 UTC"}}</div>
<table>
<thead>
<tr><th>Collection</th><th>Name</th><th class="num">Size</th><th class="num">Seeders</th><th class="num">Leechers</th><th class="num">Completed</th><th class="num">DHT</th><th>Last scraped</th></tr>
</thead>
<tbody>
{{range .Torrents}}
<tr>
<td>{{.Collection}}</td>
<td>{{if .Name}}{{.Name}}{{else}}{{.FileName}}{{end}}</td>
<td class="num">{{.SizeBytes}}</td>
<td class="num">{{.Seeders}}</td>
<td class="num">{{.Leechers}}</td>
<td class="num">{{.Completed}}</td>
<td class="num">{{.DHTPeers}}</td>
<td>{{if .LastScraped.IsZero}}&mdash;{{else}}{{.LastScraped.Format "2006-01-02 15:04"}}{{end}}</td>
</tr>
{{end}}
</tbody>
</table>
</body>
</html>
`
