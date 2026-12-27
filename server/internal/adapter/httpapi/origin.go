package httpapi

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// 別の出所の判定(CMN-03)。要求の方式(状態を変えるかどうか)に依らず、口を呼ぶ前に行う。
// どの拒否も、理由は、inport.ReasonCrossOrigin である。

// allowedHostOnly は、要求が宛てた名前(Host)から、ポートを除いたものが、受け付ける名前と一致する要求だけを、next へ渡す。
// 端末の配布物を含む、すべてに当てる。第三者のドメインの名前解決を、サーバーのアドレスへ向け直す攻撃を、拒むためである。
func (h *Handler) allowedHostOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(hostName(r.Host), h.cfg.AllowedHost) {
			h.reject(w, inport.ReasonCrossOrigin)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// api は、ブラウザが付ける、送信元の情報が、別の出所を示していない要求だけを、next へ渡す。/api/ の経路に当てる。
func (h *Handler) api(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !fromSameOrigin(r) {
			h.reject(w, inport.ReasonCrossOrigin)
			return
		}
		next(w, r)
	})
}

// hostName は、Host から、ポートを除いた名前を返す。
func hostName(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		return name
	}
	// ポートのない、IPv6 のアドレス([::1])は、括弧を除く。
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		return host[1 : len(host)-1]
	}
	return host
}

// fromSameOrigin は、送信元の情報が、別の出所を示していないかを返す。
//
//   - Sec-Fetch-Site があれば、same-origin か none だけを通す。none は、利用者が、自分で開いた要求である。
//   - Sec-Fetch-Site がなく、Origin があれば、名前とポートが、Host と一致するものだけを通す。
//   - どちらもない要求(ブラウザでないものからの要求)は、通す。
func fromSameOrigin(r *http.Request) bool {
	if sites, present := r.Header["Sec-Fetch-Site"]; present {
		for _, site := range sites {
			if site != "same-origin" && site != "none" {
				return false
			}
		}
		return true
	}
	for _, origin := range r.Header["Origin"] {
		u, err := url.Parse(origin)
		if err != nil || u.Host == "" || !strings.EqualFold(u.Host, r.Host) {
			return false
		}
	}
	return true
}
