package serversent

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strconv"

	snkio "github.com/lnksnk/snk/io"
)

func readEvent(r io.Reader, evtEvent EventFunc) (err error) {
	if r != nil {
		var id, event string
		var dtaw snkio.BufferWriter
		var dtar snkio.BufferReader
		var bfr *bufio.Reader
		var retryms int

		defer func() {
			if dtar != nil {
				dtar.Close()
			}
			if dtaw != nil {
				dtaw.Close()
			}
		}()

		if bfr, _ = r.(*bufio.Reader); bfr == nil {
			bfr = bufio.NewReader(r)
		}
		for {
			if line, lnerr := bfr.ReadBytes('\n'); lnerr != nil {
				if lnerr == io.EOF && len(line) != 0 {
					err = fmt.Errorf("mail formed event stream")
					return
				}
				err = lnerr
				return
			} else {
				if ln := len(line); ln > 1 {
					line = line[:ln-1]
					parts := bytes.SplitN(line, []byte(":"), 2)
					if len(parts) == 1 {
						parts = append(parts, nil)
					}
					if len(parts[1]) > 0 && parts[1][0] == ' ' {
						parts[1] = parts[1][1:]
					}
					switch string(parts[0]) {
					case "retry":
						retryms, err = strconv.Atoi(string(parts[1]))
						if err != nil {
							err = nil
							continue
						}
					case "id":
						id = string(parts[1])
					case "event":
						event = string(parts[1])
					case "data":
						if dtaw != nil {
							dtaw.Write(parts[1])
						}
						dtaw, _ = snkio.WriterBuffer(parts[1])
					default:
					}
					continue
				}
				if dtaw != nil {
					dtar, _ = dtaw.Reader()
					dtaw.Reset()
					if evtEvent != nil {
						if err = evtEvent(id, event, retryms, dtar); err != nil {
							return
						}
					}
				}
				retryms = 0
				return
			}
		}
	}
	return
}
