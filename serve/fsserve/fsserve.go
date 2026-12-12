package fsserve

import (
	"io"
	"os"

	"github.com/lnksnk/snk/fs"
	snkio "github.com/lnksnk/snk/io"
)

type FSServer struct {
	bfw          snkio.BufferWriter
	UTF8Exts     map[string]bool
	utf8exts     []string
	pathnotfound func(string)
	fsstat       fs.StatFileSystem
	fsopen       fs.OpenFileSystem
	fslist       fs.ListFileSystem
	fsset        fs.SetFileSystem
	fsappend     fs.AppendFileSystem
}

// Flush implements an anonymous interface.
func (f *FSServer) Flush() error {
	panic("unimplemented")
}

// Print implements an anonymous interface.
func (f *FSServer) Print(a ...any) error {
	panic("unimplemented")
}

// Println implements an anonymous interface.
func (f *FSServer) Println(a ...any) error {
	panic("unimplemented")
}

// ReadRunes implements an anonymous interface.
func (f *FSServer) ReadRunes() func(rune, error) bool {
	panic("unimplemented")
}

// Serve implements an anonymous interface.
func (f *FSServer) Serve(path string, w io.Writer, r io.Reader, a ...any) (err error) {
	if path == "" {
		path = "/"
	}
	if path[0] != '/' {
		path = "/" + path
	}
	return
}

// ServeStd implements an anonymous interface.
func (f *FSServer) ServeStd(stdout *os.File, stdin *os.File, stderr *os.File, a ...any) {
	if err := f.Serve("", stdout, stdin); err != nil {
		if stderr != nil {
			stderr.WriteString(err.Error())
		}
	}
}

func ServeFS(fsstat fs.StatFileSystem, fsopen fs.OpenFileSystem, pathnotfound func(string), a ...any) (hndlr interface {
	Print(a ...any) error
	Println(a ...any) error
	Flush() error
	ReadRunes() func(rune, error) bool
	Serve(path string, w io.Writer, r io.Reader, a ...any) error
	ServeStd(stdout *os.File, stdin *os.File, stderr *os.File, a ...any)
}, err error) {
	return &FSServer{}, nil
}
