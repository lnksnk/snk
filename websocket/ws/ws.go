package ws

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	snkio "github.com/lnksnk/snk/io"
)

// The message types are defined in RFC 6455, section 11.8.
const (
	// TextMessage denotes a text data message. The text message payload is
	// interpreted as UTF-8 encoded text data.
	TextMessage = 1

	// BinaryMessage denotes a binary data message.
	BinaryMessage = 2

	// CloseMessage denotes a close control message. The optional message
	// payload contains a numeric code and text. Use the FormatCloseMessage
	// function to format a close message payload.
	CloseMessage = 8

	// PingMessage denotes a ping control message. The optional message payload
	// is UTF-8 encoded text.
	PingMessage = 9

	// PongMessage denotes a pong control message. The optional message payload
	// is UTF-8 encoded text.
	PongMessage = 10
)

type WSocket interface {
	WSocketConn
	WSPrinter
}

type WSocketConn interface {
	URL() *url.URL
	Context() context.Context
	RequestHeader() http.Header
	Close() error
	CloseHandler() func(code int, text string) error
	EnableWriteCompression(enable bool)
	LocalAddr() net.Addr
	NetConn() net.Conn
	NextReader() (messageType int, r io.Reader, err error)
	NextWriter(messageType int) (io.WriteCloser, error)
	Readers() func(func(WSReader) bool)
	PingHandler() func(appData string) error
	PongHandler() func(appData string) error
	ReadJSON(v interface{}) error
	ReadMessage() (messageType int, p []byte, err error)
	RemoteAddr() net.Addr
	SetCloseHandler(h func(code int, text string) error)
	SetCompressionLevel(level int) error
	SetPingHandler(h func(appData string) error)
	SetPongHandler(h func(appData string) error)
	SetReadDeadline(t time.Time) error
	SetReadLimit(limit int64)
	SetWriteDeadline(t time.Time) error
	Subprotocol() string
	UnderlyingConn() net.Conn
	WriteControl(messageType int, data []byte, deadline time.Time) error
	WriteJSON(v any) error
}

type WSPrinter interface {
	Print(a ...any) (err error)
	Println(a ...any) (err error)
	BPrint(a ...any) (err error)
}

func WSDial(url url.URL, requestHeaders http.Header) (wsocket WSocket, rw *http.Response, err error) {
	var lasterr error
	var ws WSocketConn
	if requestHeaders == nil {
		requestHeaders = http.Header{}
	}
	if requestHeaders.Get("User-Agent") == "" {
		requestHeaders.Set("User-Agent", "Mozilla/5.0")
	}
	for wn, wsdial := range wsdialeurls {
		ws, rw, err = wsdial(wn, url, requestHeaders)
		if err == nil {
			wsocket = &wssocket{ctx: context.Background(), ws: ws, rqsthdr: requestHeaders}
			wsocket.SetCloseHandler(func(code int, text string) error {
				return WSCloseHandler(ws, code, text)
			})
			wsocket.SetPingHandler(func(appData string) error {
				return WSPingHandler(ws, appData)
			})
			wsocket.SetPongHandler(func(appData string) error {
				return WSPongHandler(ws, appData)
			})
			return
		}
		lasterr = err
	}
	err = lasterr
	return
}

func WSUpgrade(w http.ResponseWriter, r *http.Request, responseHeader http.Header) (wsocket WSocket, err error) {
	if r.Method == "GET" {
		if conn, upgrd := responseHeader.Get("Connection"), responseHeader.Get("Upgrade"); strings.Contains(conn, "Upgrade") && strings.Contains(upgrd, "websocket") {
			var lasterr error
			var ws WSocketConn
			for wn, wsupgrd := range wspgrades {
				ws, err = wsupgrd(wn, w, r, responseHeader)
				if err == nil && ws != nil {
					var ctx = r.Context()
					if ctx == nil {
						ctx = context.Background()
					}
					wsocket = &wssocket{url: r.URL, ctx: ctx, ws: ws}
					wsocket.SetCloseHandler(func(code int, text string) error {
						return WSCloseHandler(ws, code, text)
					})
					wsocket.SetPingHandler(func(appData string) error {
						return WSPingHandler(ws, appData)
					})
					wsocket.SetPongHandler(func(appData string) error {
						return WSPongHandler(ws, appData)
					})
					return
				}
				lasterr = err
			}
			return wsocket, lasterr
		}
		return nil, nil
	}
	return nil, nil
}

func WSPongHandler(ws WSocketConn, appData string) (err error) {
	if ws != nil {
		if pingh := ws.PingHandler(); pingh != nil {
			err = pingh(appData)
		}
	}
	return
}

func WSPingHandler(ws WSocketConn, appData string) (err error) {
	if ws != nil {
		if pongh := ws.PongHandler(); pongh != nil {
			err = pongh(appData)
		}
	}
	return
}

func WSCloseHandler(ws WSocketConn, code int, text string) (err error) {
	if ws != nil {
		if clsh := ws.CloseHandler(); clsh != nil {
			err = clsh(code, text)
		}
	}
	return
}

type WSUpgradeFunc func(string, http.ResponseWriter, *http.Request, http.Header) (WSocketConn, error)

var wspgrades map[string]WSUpgradeFunc = map[string]WSUpgradeFunc{}

var wsdialeurls map[string]WSDialUrlFunc = map[string]WSDialUrlFunc{}

func RegisterUgrader(name string, wsupgrade WSUpgradeFunc) {
	if name != "" && wsupgrade != nil {
		if _, ok := wspgrades[name]; !ok {
			wspgrades[name] = wsupgrade
		}
	}
}

type WSDialUrlFunc func(string, url.URL, http.Header) (WSocketConn, *http.Response, error)

func RegisterDialer(name string, wsdialurl WSDialUrlFunc) {
	if name != "" && wsdialeurls != nil {
		if _, ok := wsdialeurls[name]; !ok {
			wsdialeurls[name] = wsdialurl
		}
	}
}

type wssocket struct {
	url     *url.URL
	ctx     context.Context
	rqsthdr http.Header
	ws      WSocketConn
}

// Readers implements [WSSocket].
func (w *wssocket) Readers() func(func(WSReader) bool) {
	if ws := w.ws; ws != nil {
		return func(f func(WSReader) bool) {
			var wsrdr WSReader

			var err error
			for ws != nil && err == nil {
				if wsrdr, err = NextWSReader(ws); err == nil {
					switch wsrdr.MSGType() {
					case PingMessage:

						if pngh := wsrdr.WS().PongHandler(); pngh != nil {
							if err = pngh("pong"); err != nil {
								return
							}
							continue
						}
					case CloseMessage:

						ws.Close()
						w.ws = nil
						return
					case TextMessage, BinaryMessage:
						if !f(wsrdr) {
							return
						}
					default:
						fmt.Println(wsrdr.MSGType())
					}
				}
				ws = w.ws
			}
		}
	}
	return EmptyReaders
}

var EmptyReaders = func(func(WSReader) bool) {

}

// Context implements [WSSocket].
func (w *wssocket) Context() context.Context {
	if ctx := w.ctx; ctx != nil {
		return ctx
	}
	return context.TODO()
}

// URL implements [WSSocket].
func (w *wssocket) URL() *url.URL {
	return w.url
}

// RequestHeader implements [WSSocket].
func (w *wssocket) RequestHeader() (rqsthdr http.Header) {
	if ws := w.ws; ws != nil {
		if rqsthdr = w.rqsthdr; rqsthdr != nil {
			return
		}
		return emptyhdrs
	}
	return emptyhdrs
}

var emptyhdrs = http.Header{}

// BPrint implements [WSSocket].
func (w *wssocket) BPrint(a ...any) (err error) {
	if ws := w.ws; ws != nil {
		wtr, wtrerr := w.NextWriter(BinaryMessage)
		if wtrerr != nil {
			return wtrerr
		}
		wg := &sync.WaitGroup{}
		go func(wtr io.WriteCloser) {
			defer wg.Done()
			_, err = snkio.Fprintln(wtr, a...)
		}(wtr)
		wg.Wait()
	}
	return
}

// Close implements [WSSocket].
func (w *wssocket) Close() (err error) {
	ws := w.ws
	w.ws = nil
	if ws != nil {
		err = ws.Close()
	}
	return
}

// CloseHandler implements [WSSocket].
func (w *wssocket) CloseHandler() func(code int, text string) (err error) {
	if ws := w.ws; ws != nil {
		return ws.CloseHandler()
	}
	return func(code int, text string) (err error) {
		return nil
	}
}

// EnableWriteCompression implements [WSSocket].
func (w *wssocket) EnableWriteCompression(enable bool) {
	if ws := w.ws; ws != nil {
		ws.EnableWriteCompression(enable)
	}
}

// LocalAddr implements [WSSocket].
func (w *wssocket) LocalAddr() net.Addr {
	if ws := w.ws; ws != nil {
		return ws.LocalAddr()
	}
	return nil
}

// NetConn implements [WSSocket].
func (w *wssocket) NetConn() net.Conn {
	if ws := w.ws; ws != nil {
		return ws.NetConn()
	}
	return nil
}

// NextReader implements [WSSocket].
func (w *wssocket) NextReader() (messageType int, r io.Reader, err error) {
	if ws := w.ws; ws != nil {
		return ws.NextReader()
	}
	return
}

// NextWriter implements [WSSocket].
func (w *wssocket) NextWriter(messageType int) (io.WriteCloser, error) {
	if ws := w.ws; ws != nil {
		return ws.NextWriter(messageType)
	}
	return nil, nil
}

// PingHandler implements [WSSocket].
func (w *wssocket) PingHandler() func(appData string) error {
	if ws := w.ws; ws != nil {
		return ws.PingHandler()
	}
	return func(appData string) error {
		return nil
	}
}

// PongHandler implements [WSSocket].
func (w *wssocket) PongHandler() func(appData string) error {
	if ws := w.ws; ws != nil {
		return ws.PongHandler()
	}
	return func(appData string) error {
		return nil
	}
}

// Print implements [WSSocket].
func (w *wssocket) Print(a ...any) (err error) {
	if ws := w.ws; ws != nil {
		wtr, wtrerr := w.NextWriter(TextMessage)

		if wtrerr != nil {
			return wtrerr
		}
		wg := &sync.WaitGroup{}
		go func(wtr io.WriteCloser) {
			defer wg.Done()
			_, err = snkio.Fprint(wtr, a...)
		}(wtr)
		wg.Wait()
	}
	return
}

// Println implements [WSSocket].
func (w *wssocket) Println(a ...any) (err error) {
	if ws := w.ws; ws != nil {
		wtr, wtrerr := w.NextWriter(TextMessage)

		if wtrerr != nil {
			return wtrerr
		}
		wg := &sync.WaitGroup{}
		go func(wtr io.WriteCloser) {
			defer wg.Done()
			_, err = snkio.Fprintln(wtr, a...)
		}(wtr)
		wg.Wait()
	}
	return
}

// ReadJSON implements [WSSocket].
func (w *wssocket) ReadJSON(v interface{}) error {
	if ws := w.ws; ws != nil {
		return ws.ReadJSON(v)
	}
	return nil
}

// ReadMessage implements [WSSocket].
func (w *wssocket) ReadMessage() (messageType int, p []byte, err error) {
	if ws := w.ws; ws != nil {
		return ws.ReadMessage()
	}
	return
}

// RemoteAddr implements [WSSocket].
func (w *wssocket) RemoteAddr() net.Addr {
	if ws := w.ws; ws != nil {
		return ws.RemoteAddr()
	}
	return nil
}

// SetCloseHandler implements [WSSocket].
func (w *wssocket) SetCloseHandler(h func(code int, text string) error) {
	if ws := w.ws; ws != nil {
		ws.SetCloseHandler(h)
	}
}

// SetCompressionLevel implements [WSSocket].
func (w *wssocket) SetCompressionLevel(level int) error {
	if ws := w.ws; ws != nil {
		return ws.SetCompressionLevel(level)
	}
	return nil
}

// SetPingHandler implements [WSSocket].
func (w *wssocket) SetPingHandler(h func(appData string) error) {
	if ws := w.ws; ws != nil {
		ws.SetPingHandler(h)
	}
}

// SetPongHandler implements [WSSocket].
func (w *wssocket) SetPongHandler(h func(appData string) error) {
	if ws := w.ws; ws != nil {
		ws.SetPongHandler(h)
	}
}

// SetReadDeadline implements [WSSocket].
func (w *wssocket) SetReadDeadline(t time.Time) error {
	if ws := w.ws; ws != nil {
		return ws.SetReadDeadline(t)
	}
	return nil
}

// SetReadLimit implements [WSSocket].
func (w *wssocket) SetReadLimit(limit int64) {
	if ws := w.ws; ws != nil {
		ws.SetReadLimit(limit)
	}
}

// SetWriteDeadline implements [WSSocket].
func (w *wssocket) SetWriteDeadline(t time.Time) error {
	if ws := w.ws; ws != nil {
		return ws.SetWriteDeadline(t)
	}
	return nil
}

// Subprotocol implements [WSSocket].
func (w *wssocket) Subprotocol() string {
	if ws := w.ws; ws != nil {
		return ws.Subprotocol()
	}
	return ""
}

// UnderlyingConn implements [WSSocket].
func (w *wssocket) UnderlyingConn() net.Conn {
	if ws := w.ws; ws != nil {
		return ws.UnderlyingConn()
	}
	return nil
}

// WriteControl implements [WSSocket].
func (w *wssocket) WriteControl(messageType int, data []byte, deadline time.Time) error {
	if ws := w.ws; ws != nil {
		return ws.WriteControl(messageType, data, deadline)
	}
	return nil
}

// WriteJSON implements [WSSocket].
func (w *wssocket) WriteJSON(v interface{}) error {
	if ws := w.ws; ws != nil {
		return ws.WriteJSON(v)
	}
	return nil
}

type WSWriter interface {
	MSGType() int
	Write(p []byte) (n int, err error)
	WriteRune(r rune) (err error)
	WriteRunes(rns ...rune) (err error)
	Print(a ...any) (err error)
	Println(a ...any) (err error)
	BPrint(a ...any) (err error)
	WS() WSocketConn
	Close() error
}

type WSReader interface {
	MSGType() int
	Read(p []byte) (n int, err error)
	ReadRune() (r rune, size int, err error)
	WS() WSocketConn
	Close() error
}

type wswriter struct {
	ws     WSocketConn
	wtr    io.Writer
	bufw   *bufio.Writer
	msgtpe int
}

// BPrint implements [WSWriter].
func (w *wswriter) BPrint(a ...any) (err error) {
	if len(a) == 0 {
		return
	}
	if msgtpe, wtr, bufw := w.msgtpe, w.wtr, w.bufw; msgtpe == BinaryMessage && wtr != nil {
	bprint:
		if bufw != nil {
			if _, err = snkio.Fprint(bufw, a...); err == nil {
				err = bufw.Flush()
			}
			return
		}
		bufw = bufio.NewWriterSize(w, 1)
		w.bufw = bufw
		goto bprint
	}
	return
}

// Close implements [WSWriter].
func (w *wswriter) Close() (err error) {
	w.msgtpe = 0
	wtr, bufw := w.wtr, w.bufw
	w.wtr = nil
	w.bufw = nil
	if bufw != nil {
		bufw.Reset(nil)
	}
	if wtr != nil {
		if clsw, clswk := wtr.(io.Closer); clswk {
			err = clsw.Close()
		}
	}
	return
}

// MSGType implements [WSWriter].
func (w *wswriter) MSGType() int {
	return w.msgtpe
}

// Print implements [WSWriter].
func (w *wswriter) Print(a ...any) (err error) {
	if len(a) == 0 {
		return
	}
	if msgtpe, wtr, bufw := w.msgtpe, w.wtr, w.bufw; msgtpe == TextMessage && wtr != nil {
	print:
		if bufw != nil {
			if _, err = snkio.Fprint(bufw, a...); err == nil {
				err = bufw.Flush()
			}
			return
		}
		bufw = bufio.NewWriterSize(w, 1)
		w.bufw = bufw
		goto print
	}
	return
}

// Println implements [WSWriter].
func (w *wswriter) Println(a ...any) (err error) {
	if len(a) == 0 {
		return
	}
	if msgtpe, wtr, bufw := w.msgtpe, w.wtr, w.bufw; msgtpe == TextMessage && wtr != nil {
	println:
		if bufw != nil {
			if _, err = snkio.Fprintln(bufw, a...); err == nil {
				err = bufw.Flush()
			}
			return
		}
		bufw = bufio.NewWriterSize(w, 1)
		w.bufw = bufw
		goto println
	}
	return
}

// WS implements [WSWriter].
func (w *wswriter) WS() WSocketConn {
	return w.ws
}

// Write implements [WSWriter].
func (w *wswriter) Write(p []byte) (n int, err error) {
	if wtr := w.wtr; wtr != nil {
		n, err = wtr.Write(p)
		return
	}
	return 0, nil
}

// WriteRune implements [WSWriter].
func (w *wswriter) WriteRune(r rune) (err error) {
	if msgtpe, wtr, bufw := w.msgtpe, w.wtr, w.bufw; msgtpe == TextMessage && wtr != nil {
	wrtrne:
		if bufw != nil {
			size, werr := bufw.WriteRune(r)
			if werr != nil {
				err = werr
			}
			if size > 0 {
				err = bufw.Flush()
			}
			return
		}
		bufw = bufio.NewWriterSize(w, 1)
		w.bufw = bufw
		goto wrtrne
	}
	return
}

// WriteRunes implements [WSWriter].
func (w *wswriter) WriteRunes(rns ...rune) (err error) {
	if msgtpe, wtr, bufw := w.msgtpe, w.wtr, w.bufw; len(rns) > 0 && msgtpe == TextMessage && wtr != nil {
	wrtrne:
		if bufw != nil {
			if _, err = bufw.Write(snkio.RunesToUTF8(rns...)); err == nil {
				err = bufw.Flush()
			}
			return
		}
		bufw = bufio.NewWriterSize(w, 1)
		w.bufw = bufw
		goto wrtrne
	}
	return
}

func NextWSWriter(ws WSocketConn, msgtype int) (wsr WSWriter, err error) {
	if ws != nil {
		wtr, wtrerr := ws.NextWriter(msgtype)
		if err = wtrerr; err != nil {
			return
		}
		return &wswriter{ws: ws, wtr: wtr, msgtpe: msgtype}, nil
	}
	return
}

func WSBinaryWriter(ws WSocketConn) (wsr WSWriter, err error) {
	return NextWSWriter(ws, BinaryMessage)
}

func WSTextWriter(ws WSocketConn) (wsr WSWriter, err error) {
	return NextWSWriter(ws, TextMessage)
}

type wsreader struct {
	ws     WSocketConn
	rdr    io.Reader
	bufr   *bufio.Reader
	msgtpe int
}

// MSGType implements [WSReader].
func (w *wsreader) MSGType() int {
	return w.msgtpe
}

// Read implements [WSReader].
func (w *wsreader) Read(p []byte) (n int, err error) {
	if rdr := w.rdr; rdr != nil {
		n, err = rdr.Read(p)
		return
	}
	return 0, io.EOF
}

// ReadRune implements [WSReader].
func (w *wsreader) ReadRune() (r rune, size int, err error) {
	bufr, rdr := w.bufr, w.rdr
	if bufr != nil {
		r, size, err = bufr.ReadRune()
		return
	}
	if rdr != nil {
		w.bufr = bufio.NewReaderSize(w, 1)
		r, size, err = w.bufr.ReadRune()
		return
	}
	return 0, 0, io.EOF
}

// WS implements [WSReader].
func (w *wsreader) WS() WSocketConn {
	return w.ws
}

// Close() implements [WSReader].
func (w *wsreader) Close() (err error) {
	w.msgtpe = 0
	rdr := w.rdr
	w.rdr = nil
	bufr := w.bufr
	w.bufr = nil
	if bufr != nil {
		bufr.Reset(nil)
		bufr = nil
	}
	if rdr != nil {
		if clsr, clsrk := rdr.(io.Closer); clsrk {
			err = clsr.Close()
		}
	}
	return
}

func NextWSReader(ws WSocketConn) (wsr WSReader, err error) {
	if ws != nil {
		msgtpe, rdr, rdrerr := ws.NextReader()
		if err = rdrerr; err != nil {
			return
		}
		return &wsreader{ws: ws, rdr: rdr, msgtpe: msgtpe}, nil
	}
	return
}
