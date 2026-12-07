package serversent

import (
	"time"

	snkio "github.com/lnksnk/snk/io"
)

type Event interface {
	Id() string
	Event() string
	Data() snkio.BufferReader
	Err() error
}

type EventID interface {
	Id() string
}

type EventIdFunc func() string

func (evtidf EventIdFunc) Id() string {
	return evtidf()
}

type EventEvent interface {
	Event() string
}

type EventEventFunc func() string

func (evtevtf EventEventFunc) Event() string {
	return evtevtf()
}

type EventData interface {
	Data() snkio.BufferReader
}

type EventDataFunc func() snkio.BufferReader

func (evtdtaf EventDataFunc) Data() snkio.BufferReader {
	return evtdtaf()
}

type EventError interface {
	Err() error
}

type EventErrorFunc func() error

func (evterrf EventErrorFunc) Err() error {
	return evterrf()
}

type EventFunc func(id, event string, retryms int, data snkio.BufferReader) error

type sendEvent struct {
	event    string
	buf      snkio.BufferWriter
	id       string
	createat time.Time
	retry    int
}

func (se *sendEvent) Close() (err error) {
	buf := se.buf
	se.buf = nil
	if buf != nil {
		buf.Close()
	}
	return
}

func nextEvent(id string, event string, a ...any) (se *sendEvent, err error) {
	var buf snkio.BufferWriter
	if len(a) > 0 {
		if buf, err = snkio.WriterBuffer(a...); err != nil {
			return
		}
		se = &sendEvent{event: event, id: id, buf: buf, createat: time.Now()}
		return
	}
	buf, _ = snkio.WriterBuffer()
	se = &sendEvent{event: event, buf: buf, createat: time.Now()}
	return
}
