// Package httpapi は、テストのための、ハンドラーの見本である。
package httpapi

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"

	"github.com/coder/websocket"

	"example.com/server/internal/inport"
)

// clientHeader は、固定のヘッダーの名前。
const clientHeader = "X-Client"

// sessionCookie は、Cookie の名前。
const sessionCookie = "session"

// maxBodyBytes は、本体の上限。
const maxBodyBytes = 100

// sentAtLayout は、日時の形。
const sentAtLayout = "2006-01-02"

// statusEnded は、終わりの符号(AUTH-26)。
const statusEnded websocket.StatusCode = 4001

type Config struct {
	Rename    inport.Rename
	Search    inport.Search
	Subscribe inport.Subscribe
}

type Handler struct{ cfg Config }

func New(cfg Config) http.Handler {
	h := &Handler{cfg: cfg}
	mux := http.NewServeMux()
	mux.Handle("PUT /api/names/{nameId}", h.api(h.rename))
	mux.Handle("GET /api/names", h.api(h.search))
	mux.Handle("GET /api/stream", h.sameOriginOnly(h.stream))
	mux.Handle("/api/", h.api(h.unknownPath))
	mux.Handle("/", http.NotFoundHandler())
	return mux
}

func (h *Handler) api(next http.HandlerFunc) http.Handler {
	return h.sameOriginOnly(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Header[clientHeader]; !ok {
			h.reject(w, inport.ReasonCrossOrigin)
			return
		}
		next(w, r)
	})
}

func (h *Handler) sameOriginOnly(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			h.reject(w, inport.ReasonCrossOrigin)
			return
		}
		next(w, r)
	})
}

// renameJSON は、改名の本体。
type renameJSON struct {
	// Name は、新しい名前。a|b を含む。
	Name  *string        `json:"name"`
	Extra jsontext.Value `json:"extra"`
}

// listJSON は、検索の応答。
type listJSON struct {
	Items []itemJSON `json:"items"`
	Next  *string    `json:"next"`
}

// itemJSON は、1件。
type itemJSON struct {
	Name  string    `json:"name"`
	Count int64     `json:"count"`
	Pair  [2]string `json:"pair"`
	Last  bool      `json:"last"`
}

// errorJSON は、エラーの応答。
type errorJSON struct {
	Error  string      `json:"error"`
	Fields *fieldsJSON `json:"fields,omitzero"`
}

type fieldsJSON struct {
	Name string `json:"name,omitzero"`
}

// rename は、改名を受ける(AUTH-01)。
//
// 2つ目の段落は、載せない。
func (h *Handler) rename(w http.ResponseWriter, r *http.Request) {
	const operation = "改名"
	in, ok := readJSON[renameJSON](r)
	if !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	if _, err := h.cfg.Rename.Execute(r.Context(), inport.RenameInput{Name: in.Name}); err != nil {
		h.writePortError(w, operation, err)
		return
	}
	setSessionCookie(w, "")
	h.writeJSON(w, r, operation, itemJSON{})
}

// search は、検索を受ける(CNV-02)。
func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	const operation = "検索"
	query := r.URL.Query()
	in := inport.SearchInput{Word: query.Get("word")}
	if query.Has("after") {
		after := query.Get("after")
		in.After = &after
	}
	if _, err := h.cfg.Search.Execute(r.Context(), in); err != nil {
		h.writePortError(w, operation, err)
		return
	}
	h.writeJSON(w, r, operation, listJSON{})
}

// stream は、接続を受ける(MSG-13)。
func (h *Handler) stream(w http.ResponseWriter, r *http.Request) {
	const operation = "接続"
	if err := h.cfg.Subscribe.Execute(r.Context(), inport.Caller{}); err != nil {
		h.writePortError(w, operation, err)
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	data, _ := json.Marshal(itemJSON{})
	_ = conn.Write(data)
	_ = conn.Close(statusEnded, "")
}

func (h *Handler) unknownPath(w http.ResponseWriter, _ *http.Request) {
	writeErrorCode(w, http.StatusNotFound, "not_found")
}

func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token})
}

func readBody(r *http.Request) ([]byte, bool) {
	data, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
	return data, err == nil
}

func readJSON[T any](r *http.Request) (in T, ok bool) {
	data, ok := readBody(r)
	return in, ok && json.Unmarshal(data, &in) == nil
}

func rejectionResponse(reason inport.Reason) (status int, code string, ok bool) {
	switch reason {
	case inport.ReasonCrossOrigin:
		return http.StatusForbidden, "forbidden", true
	case inport.ReasonUnreadable:
		return http.StatusBadRequest, "unreadable", true
	case inport.ReasonLoginRequired:
		return http.StatusUnauthorized, "login_required", true
	case inport.ReasonNameTaken:
		return http.StatusConflict, "name_taken", true
	case inport.ReasonNotFound:
		return http.StatusNotFound, "not_found", true
	default:
		return 0, "", false
	}
}

func fieldCode(reason inport.FieldReason) string {
	switch reason {
	case inport.FieldTooShort:
		return "too_short"
	default:
		return ""
	}
}

func (h *Handler) reject(w http.ResponseWriter, reason inport.Reason) {
	status, code, _ := rejectionResponse(reason)
	writeErrorJSON(w, status, errorJSON{Error: code})
}

func (h *Handler) writePortError(w http.ResponseWriter, _ string, err error) {
	var rejection inport.Rejection
	if !errors.As(err, &rejection) {
		writeErrorCode(w, http.StatusInternalServerError, "internal")
		return
	}
	h.reject(w, rejection.Reason)
}

func writeErrorCode(w http.ResponseWriter, status int, code string) {
	writeErrorJSON(w, status, errorJSON{Error: code})
}

func writeErrorJSON(w http.ResponseWriter, status int, out errorJSON) {
	data, _ := json.Marshal(out)
	writeBody(w, status, data)
}

func (h *Handler) writeJSON(w http.ResponseWriter, _ *http.Request, _ string, v any) {
	data, _ := json.Marshal(v)
	writeBody(w, http.StatusOK, data)
}

func writeBody(w http.ResponseWriter, status int, data []byte) {
	w.WriteHeader(status)
	_, _ = w.Write(data)
}
