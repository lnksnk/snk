package serversent

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

type Session interface {
	Context() context.Context
	SessionID() string
	Trigger(id string, event string, a ...any) error
	Print(id string, event string, a ...any) error
	Silent(id string, a ...any) error
	Close() error
	ProcessEvents() error
}

func unwrapResponseWriter(w http.ResponseWriter) (flush ssecon, dl interface {
	SetWriteDeadline(t time.Time) error
}) {
	currentWriter := w
	var fslhr http.Flusher
	for currentWriter != nil {
		// Check for http.Flusher
		if f, ok := currentWriter.(http.Flusher); ok {
			fslhr = f // Found a Flusher, should be overwritten by a deeper one
		}

		// Check for writeDeadliner
		if d, ok := currentWriter.(interface {
			SetWriteDeadline(t time.Time) error
		}); ok {
			dl = d // Found a Deadliner, should be overwritten by a deeper one
		}

		// Attempt to unwrap further
		unwrapper, ok := currentWriter.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			// Not an unwrapper, so this is as deep as we can go
			break
		}

		nextWriter := unwrapper.Unwrap()

		// If Unwrap() returns the same writer, break to prevent an infinite loop.
		// If nextWriter is nil, the loop condition (currentWriter != nil)
		// will handle termination when currentWriter is updated.
		if nextWriter == currentWriter {
			break
		}
		currentWriter = nextWriter
	}
	if fslhr != nil {
		flush, _ = currentWriter.(ssecon)
	}
	return flush, dl
}

var ErrSSEEnvShutdown = fmt.Errorf("serversent event shutdown")

func (s *session) ProcessEvents() (err error) {
	if ssnctx, bckctx := s.ssnctx, s.backgrndctx; ssnctx != nil && bckctx != nil {
		s.Trigger("", "", ssnctx.lstssnid)
		var t = time.Now().Add(15 * time.Second)
		var didevt = false
		for s.sscn != nil {
			select {
			case <-bckctx.Done():
				if err = bckctx.Err(); err == context.Canceled {
					err = ErrSSEEnvShutdown
				}
				return
			default:
				for se := range ssnctx.NextEvents {
					if err = s.sendevt(se); err != nil {
						return
					}
					if !didevt {
						didevt = true
					}
				}
				if tn := time.Now(); didevt || t.Before(tn) {
					if didevt {
						didevt = false
						t = tn.Add(15 * time.Second)
						continue
					}
					if err = s.Silent("", "ping"); err != nil {
						return
					}
					t = tn.Add(15 * time.Second)
					continue
				}
				time.Sleep(time.Millisecond * 20)
			}
		}
		return
	}
	return
}

func (s *session) sendevt(se *sendEvent) (err error) {
	if buf := se.buf; buf != nil && !buf.Empty() {
		err = s.Print(se.id, se.event, buf)
		se.Close()
		return
	}
	err = s.Print(se.id, se.event)
	se.Close()
	return
}

type session struct {
	backgrndctx context.Context
	ctx         context.Context
	sscn        ssecon
	sseid       string
	ssnctx      *SSEContext
}

// Silent implements [Session].
func (s *session) Silent(id string, a ...any) (err error) {
	if sscn, ssnctx := s.sscn, s.ssnctx; sscn != nil && ssnctx != nil {
		if id == "" {
			id, _ = ssnctx.NextEventID()
		}
		if err = SseFSilent(sscn, id, a...); err == nil {
			sscn.Flush()
			return
		}
		return
	}
	return fmt.Errorf("invalid session %s", s.sseid)
}

// Trigger implements [Session].
func (s *session) Trigger(id string, event string, a ...any) error {
	if ssnctx := s.ssnctx; ssnctx != nil {
		return ssnctx.Enqueue(id, event, a...)
	}
	return nil
}

const maxdatalen int = 65536

// Print implements [Session].
func (s *session) Print(id string, event string, d ...any) (err error) {
	if sscn, ssnctx := s.sscn, s.ssnctx; sscn != nil && ssnctx != nil {
		if id == "" {
			id, _ = ssnctx.NextEventID()
		}
		if err = SseFPrint(sscn, id, event, d...); err == nil {
			sscn.Flush()
			return
		}
		return
	}
	return fmt.Errorf("invalid session %s", s.sseid)
}

// Context implements [Session].
func (s *session) Context() context.Context {
	if ctx := s.ctx; ctx != nil {
		return ctx
	}
	return context.Background()
}

// Close implements [Session].
func (s *session) Close() (err error) {
	ssnctx := s.ssnctx
	s.sscn, s.ssnctx, s.backgrndctx = nil, nil, nil
	if ssnctx != nil {
		//ssnctx.accessedat = time.Now()
		if sseid := ssnctx.lstssnid; sseid != "" {
			GlobalSSContext.CompareAndDelete(sseid, ssnctx)
		}
	}
	return
}

// SessionID implements [Session].
func (s *session) SessionID() string {
	return s.sseid
}
