// Package web embeds the front-end assets: the MCP App deal cards, the shared
// card renderer, product photos, and the merchant console.
package web

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"
)

//go:embed cards/deals.html shared/deal-cards.js shared/deal-cards.css console/index.html img/products/*.jpg
var FS embed.FS

var (
	imagesOnce sync.Once
	imagesJS   string
)

// ProductImagesJS returns `window.UNLOQ_IMAGES = {key: dataURI, ...}` for the
// embedded product photos. Products reference them as image_url "img:<key>".
// Inlining keeps the MCP App self-contained under the host's default CSP.
func ProductImagesJS() string {
	imagesOnce.Do(func() {
		entries, _ := FS.ReadDir("img/products")
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".jpg") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		m := map[string]string{}
		for _, n := range names {
			b, _ := FS.ReadFile("img/products/" + n)
			m[strings.TrimSuffix(n, path.Ext(n))] = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)
		}
		j, _ := json.Marshal(m)
		imagesJS = "window.UNLOQ_IMAGES = " + string(j) + ";"
	})
	return imagesJS
}

// DealCardsHTML returns the MCP App page with the renderer, styles and photos
// inlined, so it runs under the host's default CSP (no external scripts).
func DealCardsHTML() string {
	page, _ := FS.ReadFile("cards/deals.html")
	js, _ := FS.ReadFile("shared/deal-cards.js")
	css, _ := FS.ReadFile("shared/deal-cards.css")
	out := strings.Replace(string(page), "/*__DEAL_CARDS_CSS__*/", string(css), 1)
	out = strings.Replace(out, "/*__PRODUCT_IMAGES__*/", ProductImagesJS(), 1)
	return strings.Replace(out, "/*__DEAL_CARDS_JS__*/", string(js), 1)
}

// Handler serves the console and the shared assets.
func Handler() http.Handler {
	mux := http.NewServeMux()
	serve := func(p, ctype string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			b, err := FS.ReadFile(p)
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
	mux.HandleFunc("GET /shared/product-images.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "max-age=300")
		_, _ = w.Write([]byte(ProductImagesJS()))
	})
	mux.HandleFunc("GET /cards/deals.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(DealCardsHTML()))
	})
	return mux
}
