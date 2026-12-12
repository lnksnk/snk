package gorilla

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	snkws "github.com/lnksnk/snk/websocket/ws"
)

var upgrader = Upgrader{
	ReadBufferSize:    1024,
	WriteBufferSize:   1024,
	CheckOrigin:       func(r *http.Request) bool { return true }, // Allow all connections
	EnableCompression: true,
	Error: func(w http.ResponseWriter, r *http.Request, status int, reason error) {

	},
}

func WSUpgrade(name string, w http.ResponseWriter, r *http.Request, responseHeader http.Header) (ws snkws.WSocketDriver, err error) {
	wscon, wserr := upgrader.Upgrade(w, r, nil)
	if wserr != nil {
		return nil, wserr
	}

	ws = &wssocket{wsconn: wscon}
	ws.SetPongHandler(ws.PongHandler())
	return
}

func WSDial(name string, url url.URL, requestheader http.Header) (ws snkws.WSocketDriver, rw *http.Response, err error) {
	var wsconn *Conn
	if wsconn, rw, err = DefaultDialer.Dial(url.String(), requestheader); err != nil {
		return
	}
	ws = &wssocket{wsconn: wsconn}
	ws.SetPingHandler(wsconn.PingHandler())
	return
}

func init() {
	snkws.RegisterWSUgrader("gorrilla", WSUpgrade)
	snkws.RegisterWSDialer("gorrilla", WSDial)
}

type wssocket struct {
	wsconn *Conn
}

// Readers implements [snkws.WSocketDriver].
func (w *wssocket) Readers() func(func(snkws.WSReader) bool) {
	panic("unimplemented")
}

// URL implements [snkws.WSocketDriver].
func (w *wssocket) URL() *url.URL {
	panic("unimplemented")
}

// Context implements [snkws.WSocketDriver].
func (w *wssocket) Context() context.Context {
	panic("unimplemented")
}

// RequestHeader implements [snkws.WSocketDriver].
func (w *wssocket) RequestHeader() (rqsthdr http.Header) {
	panic("unimplemented")
}

// Close implements [snkws.WSocketDriver].
func (w *wssocket) Close() error {
	wsconn := w.wsconn
	w.wsconn = nil
	if wsconn != nil {
		return wsconn.Close()
	}
	return nil
}

// CloseHandler implements [snkws.WSocketDriver].
func (w *wssocket) CloseHandler() func(code int, text string) error {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.CloseHandler()
	}
	return func(code int, text string) error {
		return nil
	}
}

// EnableWriteCompression implements [snkws.WSocketDriver].
func (w *wssocket) EnableWriteCompression(enable bool) {
	if wsconn := w.wsconn; wsconn != nil {
		wsconn.EnableWriteCompression(true)
	}
}

// LocalAddr implements [snkws.WSocketDriver].
func (w *wssocket) LocalAddr() net.Addr {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.LocalAddr()
	}
	return nil
}

// NetConn implements [snkws.WSocketDriver].
func (w *wssocket) NetConn() net.Conn {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.NetConn()
	}
	return nil
}

// NextReader implements [snkws.WSocketDriver].
func (w *wssocket) NextReader() (messageType int, r io.Reader, err error) {
	if wsconn := w.wsconn; wsconn != nil {
	rdnxt:
		if messageType, r, err = wsconn.NextReader(); err == nil {
			if messageType == snkws.PingMessage {
				var bts []byte
				if bts, err = io.ReadAll(r); err != nil {

				}
				if err = wsconn.PongHandler()(string(bts)); err != nil {
					goto rdnxt
				}
			}
			if messageType == snkws.PingMessage {
				var bts []byte
				if bts, err = io.ReadAll(r); err != nil {

				}
				if err = wsconn.PingHandler()(string(bts)); err != nil {
					goto rdnxt
				}
			}
		}
		return
	}
	return 0, nil, nil
}

// NextWriter implements [snkws.WSocketDriver].
func (w *wssocket) NextWriter(messageType int) (io.WriteCloser, error) {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.NextWriter(messageType)
	}
	return nil, nil
}

// PingHandler implements [snkws.WSocketDriver].
func (w *wssocket) PingHandler() func(appData string) error {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.PingHandler()
	}
	return func(appData string) error {
		return nil
	}
}

// PongHandler implements [snkws.WSocketDriver].
func (w *wssocket) PongHandler() func(appData string) error {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.PongHandler()
	}
	return func(appData string) error {
		return nil
	}
}

// ReadJSON implements [snkws.WSocketDriver].
func (w *wssocket) ReadJSON(v interface{}) error {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.ReadJSON(v)
	}
	return nil
}

// ReadMessage implements [snkws.WSocketDriver].
func (w *wssocket) ReadMessage() (messageType int, p []byte, err error) {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.ReadMessage()
	}
	return
}

// RemoteAddr implements [snkws.WSocketDriver].
func (w *wssocket) RemoteAddr() net.Addr {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.RemoteAddr()
	}
	return nil
}

// SetCloseHandler implements [snkws.WSocketDriver].
func (w *wssocket) SetCloseHandler(h func(code int, text string) error) {
	if wsconn := w.wsconn; wsconn != nil {
		wsconn.SetCloseHandler(h)
	}
}

// SetCompressionLevel implements [snkws.WSocketDriver].
func (w *wssocket) SetCompressionLevel(level int) error {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.SetCompressionLevel(level)
	}
	return nil
}

// SetPingHandler implements [snkws.WSocketDriver].
func (w *wssocket) SetPingHandler(h func(appData string) error) {
	if wsconn := w.wsconn; wsconn != nil {
		wsconn.SetPingHandler(h)
	}
}

// SetPongHandler implements [snkws.WSocketDriver].
func (w *wssocket) SetPongHandler(h func(appData string) error) {
	if wsconn := w.wsconn; wsconn != nil {
		wsconn.SetPongHandler(h)
	}
}

// SetReadDeadline implements [snkws.WSocketDriver].
func (w *wssocket) SetReadDeadline(t time.Time) error {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.SetReadDeadline(t)
	}
	return nil
}

// SetReadLimit implements [snkws.WSocketDriver].
func (w *wssocket) SetReadLimit(limit int64) {
	if wsconn := w.wsconn; wsconn != nil {
		wsconn.SetReadLimit(limit)
	}
}

// SetWriteDeadline implements [snkws.WSocketDriver].
func (w *wssocket) SetWriteDeadline(t time.Time) error {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.SetWriteDeadline(t)
	}
	return nil
}

// Subprotocol implements [snkws.WSocketDriver].
func (w *wssocket) Subprotocol() string {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.Subprotocol()
	}
	return ""
}

// UnderlyingConn implements [snkws.WSocketDriver].
func (w *wssocket) UnderlyingConn() net.Conn {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.UnderlyingConn()
	}
	return nil
}

// WriteControl implements [snkws.WSocketDriver].
func (w *wssocket) WriteControl(messageType int, data []byte, deadline time.Time) error {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.WriteControl(messageType, data, deadline)
	}
	return nil
}

// WriteJSON implements [snkws.WSocketDriver].
func (w *wssocket) WriteJSON(v interface{}) error {
	if wsconn := w.wsconn; wsconn != nil {
		return wsconn.WriteJSON(v)
	}
	return nil
}
