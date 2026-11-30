// Package web embeds the front-end assets: the MCP App deal cards, the shared
// card renderer, and (later) the merchant console.
package web

import (
	"embed"
	"net/http"
	"strings"
)

//go:embed cards/deals.html shared/deal-cards.js shared/deal-cards.css console/index.html
var FS embed.FS

// DealCardsHTML returns the MCP App page with the shared renderer inlined, so
// it runs under the host's default CSP (no external scripts).
func DealCardsHTML() string {
	page, _ := FS.ReadFile("cards/deals.html")
	js, _ := FS.ReadFile("shared/deal-cards.js")
	css, _ := FS.ReadFile("shared/deal-cards.css")
	out := strings.Replace(string(page), "/*__DEAL_CARDS_CSS__*/", string(css), 1)
	return strings.Replace(out, "/*__DEAL_CARDS_JS__*/", string(js), 1)
}

// Handler serves the console and the shared assets.
func Handler() http.Handler {
	mux := http.NewServeMux()
	serve := func(path, ctype string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			b, err := FS.ReadFile(path)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", ctype)
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(b)
		}
	}
	mux.HandleFunc("GET /console", serve("console/index.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /shared/deal-cards.js", serve("shared/deal-cards.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /shared/deal-cards.css", serve("shared/deal-cards.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /cards/deals.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(DealCardsHTML()))
	})
	return mux
}
