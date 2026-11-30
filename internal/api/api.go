// Package api exposes the deal service and demo state over REST. The merchant
// console, the MCP adapter and any custom chat frontend all use this API.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"unloq/internal/model"
	"unloq/internal/service"
	"unloq/internal/store"
)

// HeaderUser carries the buyer identity a channel knows (e.g. the Unloq
// account id configured in the Claude extension).
const HeaderUser = "X-Unloq-User"

// HeaderSource names the channel when the body doesn't.
const HeaderSource = "X-Unloq-Source"

const maxBody = 1 << 20

type API struct {
	svc *service.DealService
	st  *store.Store
}

func New(svc *service.DealService) *API {
	return &API{svc: svc, st: svc.Store}
}

// Routes registers all API routes on mux.
func (a *API) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Deals
	mux.HandleFunc("POST /api/v1/buy-intents", a.createIntent)
	mux.HandleFunc("POST /api/v1/buy-intents/{id}/rerun", a.rerunIntent)
	mux.HandleFunc("GET /api/v1/feed", a.feed)

	// Merchant
	mux.HandleFunc("GET /api/v1/brands", a.listBrands)
	mux.HandleFunc("GET /api/v1/brands/{id}", a.getBrand)
	mux.HandleFunc("PUT /api/v1/brands/{id}/policy", a.updatePolicy)
	mux.HandleFunc("PATCH /api/v1/brands/{id}/policy", a.updatePolicy)
	mux.HandleFunc("GET /api/v1/config/weights", a.getWeights)
	mux.HandleFunc("PUT /api/v1/config/weights", a.updateWeights)
	mux.HandleFunc("PATCH /api/v1/config/weights", a.updateWeights)

	// Catalogue
	mux.HandleFunc("GET /api/v1/categories", a.listCategories)
	mux.HandleFunc("POST /api/v1/categories", a.addCategory)
	mux.HandleFunc("GET /api/v1/products", a.listProducts)
	mux.HandleFunc("POST /api/v1/products", a.addProduct)

	// Personas (simulated Unloq buyer data)
	mux.HandleFunc("GET /api/v1/personas", a.listPersonas)
	mux.HandleFunc("GET /api/v1/personas/{id}", a.getPersona)
	mux.HandleFunc("PUT /api/v1/personas/{id}", a.updatePersona)
	mux.HandleFunc("PATCH /api/v1/personas/{id}", a.updatePersona)

	// Demo controls (not part of the product)
	mux.HandleFunc("GET /api/v1/demo/state", a.demoState)
	mux.HandleFunc("GET /api/v1/demo/active-persona", a.getActive)
	mux.HandleFunc("PUT /api/v1/demo/active-persona", a.setActive)
	mux.HandleFunc("DELETE /api/v1/demo/active-persona", a.clearActive)
	mux.HandleFunc("POST /api/v1/demo/reset", a.reset)
}

// Handler returns the API with CORS and request logging applied.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	a.Routes(mux)
	return WithCORS(WithLogging(mux))
}

// ---------- deals ----------

func (a *API) createIntent(w http.ResponseWriter, r *http.Request) {
	var in model.BuyIntent
	if !decode(w, r, &in) {
		return
	}
	if in.Source == "" {
		in.Source = r.Header.Get(HeaderSource)
	}
	res, err := a.svc.Generate(in, r.Header.Get(HeaderUser))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *API) rerunIntent(w http.ResponseWriter, r *http.Request) {
	before, after, err := a.svc.Rerun(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"before": before, "after": after})
}

func (a *API) feed(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 20
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": a.st.Feed(limit)})
}

// ---------- merchant ----------

func (a *API) listBrands(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"brands": a.st.Brands()})
}

func (a *API) getBrand(w http.ResponseWriter, r *http.Request) {
	b, err := a.st.Brand(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

// updatePolicy accepts a full or partial policy; omitted fields keep their value.
func (a *API) updatePolicy(w http.ResponseWriter, r *http.Request) {
	b, err := a.st.Brand(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	pol, ok := mergeBody(w, r, b.Policy, true)
	if !ok {
		return
	}
	out, err := a.st.UpdatePolicy(b.ID, pol)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) getWeights(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.st.Weights())
}

func (a *API) updateWeights(w http.ResponseWriter, r *http.Request) {
	wts, ok := mergeBody(w, r, a.st.Weights(), true)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, a.st.SetWeights(wts))
}

// ---------- catalogue ----------

func (a *API) listCategories(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"categories": a.st.Categories()})
}

func (a *API) addCategory(w http.ResponseWriter, r *http.Request) {
	var c model.Category
	if !decode(w, r, &c) {
		return
	}
	out, err := a.st.AddCategory(c)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (a *API) listProducts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"products": a.st.Products(r.URL.Query().Get("category"))})
}

func (a *API) addProduct(w http.ResponseWriter, r *http.Request) {
	var p model.Product
	if !decode(w, r, &p) {
		return
	}
	out, err := a.st.AddProduct(p)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// ---------- personas ----------

func (a *API) listPersonas(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"personas": a.st.Personas()})
}

func (a *API) getPersona(w http.ResponseWriter, r *http.Request) {
	p, err := a.st.FindPersona(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// updatePersona replaces only the top-level fields present in the body, so
// sending brand_history replaces the whole history (allowing removals).
func (a *API) updatePersona(w http.ResponseWriter, r *http.Request) {
	cur, err := a.st.FindPersona(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	p, ok := mergeBody(w, r, cur, false)
	if !ok {
		return
	}
	out, err := a.st.UpdatePersona(cur.ID, p)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- demo controls ----------

type activeBody struct {
	PersonaID string `json:"persona_id"`
}

func (a *API) activeView() map[string]any {
	id := a.st.ActivePersona()
	return map[string]any{"persona_id": id, "override": id != ""}
}

func (a *API) getActive(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.activeView())
}

func (a *API) setActive(w http.ResponseWriter, r *http.Request) {
	var b activeBody
	if !decode(w, r, &b) {
		return
	}
	if err := a.st.SetActivePersona(b.PersonaID); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.activeView())
}

func (a *API) clearActive(w http.ResponseWriter, r *http.Request) {
	_ = a.st.SetActivePersona("")
	writeJSON(w, http.StatusOK, a.activeView())
}

func (a *API) reset(w http.ResponseWriter, r *http.Request) {
	if err := a.st.Reset(); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset"})
}

// demoState returns everything the console needs in one call.
func (a *API) demoState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"active_persona": a.st.ActivePersona(),
		"personas":       a.st.Personas(),
		"brands":         a.st.Brands(),
		"weights":        a.st.Weights(),
		"categories":     a.st.Categories(),
		"server_time":    time.Now(),
	})
}

// ---------- helpers ----------

type apiError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeErrStatus(w http.ResponseWriter, status int, code, msg string) {
	var e apiError
	e.Error.Code, e.Error.Message = code, msg
	writeJSON(w, status, e)
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErrStatus(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, store.ErrInvalid):
		writeErrStatus(w, http.StatusBadRequest, "invalid_request", err.Error())
	default:
		log.Printf("internal error: %v", err)
		writeErrStatus(w, http.StatusInternalServerError, "internal", "internal error")
	}
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		writeErrStatus(w, http.StatusBadRequest, "invalid_body", "could not read body")
		return nil, false
	}
	return b, true
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	b, ok := readBody(w, r)
	if !ok {
		return false
	}
	if err := json.Unmarshal(b, v); err != nil {
		writeErrStatus(w, http.StatusBadRequest, "invalid_json", err.Error())
		return false
	}
	return true
}

// mergeBody overlays the request JSON onto cur. With deep=true nested objects
// are merged key by key; otherwise top-level fields are replaced wholesale.
func mergeBody[T any](w http.ResponseWriter, r *http.Request, cur T, deep bool) (T, bool) {
	body, ok := readBody(w, r)
	if !ok {
		return cur, false
	}
	var patch map[string]any
	if err := json.Unmarshal(body, &patch); err != nil {
		writeErrStatus(w, http.StatusBadRequest, "invalid_json", "body must be a JSON object: "+err.Error())
		return cur, false
	}
	baseJSON, _ := json.Marshal(cur)
	var base map[string]any
	_ = json.Unmarshal(baseJSON, &base)
	merged, _ := json.Marshal(mergeMaps(base, patch, deep))
	var out T
	if err := json.Unmarshal(merged, &out); err != nil {
		writeErrStatus(w, http.StatusBadRequest, "invalid_json", fmt.Sprintf("invalid field value: %v", err))
		return cur, false
	}
	return out, true
}

func mergeMaps(base, patch map[string]any, deep bool) map[string]any {
	for k, v := range patch {
		if deep {
			if pm, ok := v.(map[string]any); ok {
				if bm, ok := base[k].(map[string]any); ok {
					base[k] = mergeMaps(bm, pm, true)
					continue
				}
			}
		}
		base[k] = v
	}
	return base
}

// ---------- middleware ----------

func WithCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Content-Type, "+HeaderUser+", "+HeaderSource)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func WithLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if r.URL.Path != "/api/v1/feed" { // the console polls this; keep logs readable
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Microsecond))
		}
	})
}
