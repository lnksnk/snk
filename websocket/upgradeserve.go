package websocket

import (
	"context"
	"net/http"
	"strings"

	"github.com/lnksnk/snk/websocket/ws"
)

type Session interface {
	Print(a ...any) (err error)
	BPrint(a ...any) (err error)
	Read(b []byte) (n int, err error)
	BRead(b []byte) (n int, err error)
	ReadRune() (r rune, size int, err error)
}

type ServeWSContextFunc func(ctx context.Context, w http.ResponseWriter, r *http.Request, ws ws.WSSocket) error

func UpgradeAndServeContext(ctx context.Context, w http.ResponseWriter, r *http.Request, servews ServeWSContextFunc) (served bool, err error) {
	if served = strings.Contains(r.Header.Get("Connection"), "Upgrade") && strings.Contains(r.Header.Get("Upgrade"), "websocket"); served {
		var webs ws.WSSocket
		if webs, err = ws.WSUpgrade(w, r, nil); err != nil {
			return
		}
		defer webs.Close()
		if servews != nil {
			err = servews(ctx, w, r, webs)
		}
		return
	}
	return
}
