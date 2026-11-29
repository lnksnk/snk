package serversent

import (
	"fmt"
	"io"

	snkio "github.com/lnksnk/snk/io"
)

func SseFSilent(ssew io.Writer, id string, a ...any) (err error) {
	var hasid, hasslnt, didprnt = id != "", len(a) > 0, false
	if hasid {
		if err = writesseid(ssew, []byte(id)...); err != nil {
			return
		}
		didprnt = true
	}
	if hasslnt {
		var sb []byte
		var si = 0
		var ssewtr = snkio.WriteFunc(func(p []byte) (n int, swerr error) {
			for pi := range len(p) {
				if p[pi] == '\n' {
					if swerr = writessesilent(ssew, sb...); swerr == nil {
						sb = nil
						si = 0
						continue
					}
					return
				}
				n++
				sb = append(sb, p[pi])
				if si++; si == maxdatalen {
					if swerr = writessesilent(ssew, sb...); swerr == nil {
						sb = nil
						si = 0
						continue
					}
					return
				}
			}
			return
		})
		if _, err = snkio.Fprint(ssewtr, a...); err != nil {
			return
		}
		if si > 0 {
			if err = writessesilent(ssew, sb...); err != nil {
				return
			}
			sb = nil
			si = 0
		}
		didprnt = true
	}
	if err == nil {
		if didprnt {
			err = writessenl(ssew)
			return
		}
		return fmt.Errorf("No id or data")
	}
	return
}

func SseFPrint(ssew io.Writer, id, event string, a ...any) (err error) {
	var hasid, hasevt, hasdata, didprnt = id != "", event != "", len(a) > 0, false
	if hasid {
		if err = writesseid(ssew, []byte(id)...); err != nil {
			return
		}
		didprnt = true
	}
	if err == nil && hasevt {
		if err = writesseevent(ssew, []byte(event)...); err != nil {
			return
		}
		didprnt = true
	}
	if hasdata {
		var sb []byte
		var si = 0
		var ssewtr = snkio.WriteFunc(func(p []byte) (n int, swerr error) {
			for pi := range len(p) {
				if p[pi] == '\n' {
					if swerr = writessedata(ssew, sb...); swerr == nil {
						sb = nil
						si = 0
						continue
					}
					return
				}
				n++
				sb = append(sb, p[pi])
				if si++; si == maxdatalen {
					if swerr = writessedata(ssew, sb...); swerr == nil {
						sb = nil
						si = 0
						continue
					}
					return
				}
			}
			return
		})
		if _, err = snkio.Fprint(ssewtr, a...); err != nil {
			return
		}
		if si > 0 {
			if err = writessedata(ssew, sb...); err != nil {
				return
			}
			sb = nil
			si = 0
		}
		didprnt = true
	}
	if err == nil {
		if didprnt {
			err = writessenl(ssew)
			return
		}
		return fmt.Errorf("No id, event or data")
	}
	return
}

var sseid = []byte("id: ")
var sseevent = []byte("event: ")
var ssedata = []byte("data: ")
var sseslnt = []byte(": ")
var ssenl = []byte{'\n'}

func writessenl(sscn io.Writer) (dtaerr error) {
	_, dtaerr = sscn.Write(ssenl)
	return
}

func writesseid(sscn io.Writer, b ...byte) (dtaerr error) {
	if _, dtaerr = sscn.Write(sseid); dtaerr == nil {
		return writesse(sscn, b...)
	}
	return
}

func writesseevent(sscn io.Writer, b ...byte) (dtaerr error) {
	if _, dtaerr = sscn.Write(sseevent); dtaerr == nil {
		return writesse(sscn, b...)
	}
	return
}

func writessedata(sscn io.Writer, b ...byte) (dtaerr error) {
	if _, dtaerr = sscn.Write(ssedata); dtaerr == nil {
		return writesse(sscn, b...)
	}
	return
}

func writessesilent(sscn io.Writer, b ...byte) (dtaerr error) {
	if _, dtaerr = sscn.Write(sseslnt); dtaerr == nil {
		return writesse(sscn, b...)
	}
	return
}

func writesse(sscn io.Writer, b ...byte) (err error) {
	if _, err = sscn.Write(b); err == nil {
		return writessenl(sscn)
	}
	return
}
