package serversent

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"

	snkio "github.com/lnksnk/snk/io"
)

func ReceiveServeContext(ctx context.Context, path string, lasteventid string, httpc *http.Client, evtEvent EventFunc) (err error) {
	if req, reqerr := http.NewRequestWithContext(ctx, http.MethodGet, path, http.NoBody); reqerr != nil {
		return reqerr
	} else {
		req.Header.Set("Cache-Control", "no-cache")
		req.Header.Set("Accept", "text/event-stream")
		if lasteventid != "" {
			req.Header.Set("Last-Event-Id", lasteventid)
		}
		if httpc == nil {
			httpc = http.DefaultClient
		}
		if resp, resperr := httpc.Do(req); resperr != nil {
			return resperr
		} else {
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				// trigger a reconnect and output an error.
				return fmt.Errorf("bad response status code: %d", resp.StatusCode)
			}

			r := bufio.NewReader(resp.Body)
			var nxtevt = EventFunc(func(id, event string, retryms int, data snkio.BufferReader) error {
				if evtEvent != nil {
					return evtEvent(id, event, retryms, data)
				}
				return nil
			})
			for err == nil {
				if err = readEvent(r, nxtevt); err != nil {
					return
				}
				continue
			}
		}
	}
	return
}

func ReceiveServerEventsContext(ctx context.Context, path string, httpc *http.Client) func(func(Event) bool) {
	return func(f func(Event) bool) {
		var evt struct {
			id    string
			event string
			err   error
			dta   snkio.BufferReader
			EventIdFunc
			EventDataFunc
			EventEventFunc
			EventErrorFunc
		}
		evt.EventIdFunc = func() string {
			return evt.id
		}
		evt.EventEventFunc = func() string {
			return evt.event
		}
		evt.EventDataFunc = func() snkio.BufferReader {
			return evt.dta
		}
		evt.EventErrorFunc = func() error {
			return evt.err
		}
		ReceiveServeContext(ctx, path, "", nil, func(id, event string, retryms int, data snkio.BufferReader) error {
			evt.id, evt.event, evt.dta = id, event, data
			if !f(evt) {
				return io.EOF
			}
			return nil
		})
	}
}
