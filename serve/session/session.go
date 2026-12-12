package session

import (
	snkfs "github.com/lnksnk/snk/fs"
	snkio "github.com/lnksnk/snk/io"
	"github.com/lnksnk/snk/mime"
	"github.com/lnksnk/snk/parameters"
	"github.com/lnksnk/snk/serversent"
	snksse "github.com/lnksnk/snk/serversent"
	snksql "github.com/lnksnk/snk/sql"
	"github.com/lnksnk/snk/useragent"
	snkws "github.com/lnksnk/snk/websocket/ws"
)

type Session interface {
	SessionID(...string) string
	DB() snksql.SQLHandler
	PARAMS() parameters.Parameters
	Close() error
	Print(...any) error
	Println(...any) error
	FS() snkfs.FileSystem
	WS() snkws.WSocket
	SSE() snksse.Session
	UA() useragent.UserAgent
	Mimetype(string) mime.MimeInfo
}

func InvokeSession(sessionid string, a ...any) Session {
	var print snkio.PrintFunc
	var println snkio.PrintlnFunc
	var db snksql.SQLHandler
	var params parameters.Parameters
	var fs snkfs.FileSystem
	var ua useragent.UserAgent
	var ws snkws.WSocket
	var ssesn serversent.Session
	for _, d := range a {
		if printd, printdk := d.(snkio.PrintFunc); printdk {
			if print == nil {
				print = printd
			}
			continue
		}
		if printlnd, printlndk := d.(snkio.PrintlnFunc); printlndk {
			if println == nil {
				println = printlnd
			}
			continue
		}
		if dbd, dbdk := d.(snksql.SQLHandler); dbdk {
			if db == nil {
				db = dbd
			}
			continue
		}
		if paramsd, paramsdk := d.(parameters.Parameters); paramsdk {
			if params == nil {
				params = paramsd
			}
			continue
		}
		if fsd, fsk := d.(snkfs.FileSystem); fsk {
			if fs == nil {
				fs = fsd
			}
			continue
		}
		if uad, uak := d.(useragent.UserAgent); uak {
			ua = uad
			continue
		}
		if wsd, wsk := d.(snkws.WSocket); wsk {
			if ws == nil {
				ws = wsd
			}
			continue
		}
		if ssend, ssenk := d.(serversent.Session); ssenk {
			if ssesn == nil {
				ssesn = ssend
			}
		}
	}

	return &session{
		ssnid:   sessionid,
		ws:      ws,
		print:   print,
		println: println,
		db:      db,
		params:  params,
		fs:      fs,
		sse:     ssesn,
		ua:      ua,
	}
}

func DisposeSession(session Session) {
	if session != nil {
		session.Close()
	}
}

type session struct {
	ssnid   string
	print   snkio.PrintFunc
	println snkio.PrintlnFunc
	db      snksql.SQLHandler
	params  parameters.Parameters
	fs      snkfs.FileSystem
	ws      snkws.WSocket
	sse     serversent.Session
	ua      useragent.UserAgent
}

// SessionID implements [Session].
func (s *session) SessionID(ssnid ...string) string {
	if len(ssnid) == 1 && ssnid[0] != "" {
		s.ssnid = ssnid[0]
	}
	return s.ssnid
}

// Sse implements [Session].
func (s *session) SSE() serversent.Session {
	return s.sse
}

// Mimetype implements [Session].
func (s *session) Mimetype(ext string) (mimetype mime.MimeInfo) {
	if mtpes := mime.ExtMimeInfo(ext); len(mtpes) == 4 {
		mimetype = mtpes
	}
	return
}

// Ws implements [Session].
func (s *session) WS() snkws.WSocket {
	return s.ws
}

// Close implements [Session].
func (s *session) Close() (err error) {
	if s == nil {
		return
	}
	s.params, s.db, s.print, s.println, s.sse = nil, nil, nil, nil, nil
	return
}

// Db implements [Session].
func (s *session) DB() snksql.SQLHandler {
	if db := s.db; db != nil {
		return db
	}
	return snksql.EmptySQLHandler
}

// Fs implements [Session].
func (s *session) FS() snkfs.FileSystem {
	if fs := s.fs; fs != nil {
		return fs
	}
	return snkfs.EmptyFileSystem
}

// Params implements [Session].
func (s *session) PARAMS() parameters.Parameters {
	if params := s.params; params != nil {
		return params
	}
	return parameters.EmptyParameters
}

// Print implements [Session].
func (s *session) Print(a ...any) error {
	if print := s.print; print != nil {
		return print(a...)
	}
	return nil
}

// Println implements [Session].
func (s *session) Println(a ...any) error {
	if println := s.println; println != nil {
		return println(a...)
	}
	return nil
}

func (s *session) UA() useragent.UserAgent {
	return s.ua
}
