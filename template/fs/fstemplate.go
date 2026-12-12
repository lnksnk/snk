package fs

import (
	"io/fs"
	"path/filepath"
	"reflect"
	"sync"
	"time"

	snkfs "github.com/lnksnk/snk/fs"
	snkio "github.com/lnksnk/snk/io"
	"github.com/lnksnk/snk/shortning"
)

type Template[P any, M any] interface {
	Content() *snkio.BufferWriter
	Program() P
	Module() M
	snkfs.FileInfo
	Valid(fstat snkfs.StatFileSystem) (valid bool)
	Eval(evalcntnt EvalContentFunc, evalprgmormod EvalProgramModuleFunc[P, M]) (result any, err error)
	Close() error
	Sync() (exist bool, err error)
}

type CompileCodeFunc[P any, M any] func(cde snkio.BufferWriter, rootfi snkfs.FileInfo, dependensies map[string]time.Time) (prgm P, modrec M, err error)

type prgrmtmplt[P any, M any] struct {
	unmatched map[string]bool
	matched   map[string]time.Time
	cntnt     snkio.BufferWriter
	pgrm      P
	modrec    M
	snkfs.FileInfo
	dependants map[string]time.Time
	templates  snkio.Map[string, Template[P, M]]
	sncprgtmp  func() (exist bool, err error)
}

// Content implements [Template]
func (pt *prgrmtmplt[P, M]) Content() *snkio.BufferWriter {
	return &pt.cntnt
}

// Program implements [Template]
func (pt *prgrmtmplt[P, M]) Program() P {
	return pt.pgrm
}

// Module implements [Template]
func (pt *prgrmtmplt[P, M]) Module() M {
	return pt.modrec
}

// Sync implements [Template]
func (pt *prgrmtmplt[P, M]) Sync() (exist bool, err error) {
	if sncprgtmp := pt.sncprgtmp; sncprgtmp != nil {
		return sncprgtmp()
	}
	return
}

// Name implements [snkfs.FileInfo]
func (pt *prgrmtmplt[P, M]) Name() string {
	return pt.FileInfo.Name()
}

// Path implements [snkfs.FileInfo]
func (pt *prgrmtmplt[P, M]) Path() string {
	return pt.FileInfo.Path()
}

// Root implements [snkfs.FileInfo]
func (pt *prgrmtmplt[P, M]) Root() string {
	return pt.FileInfo.Root()
}

// Base implements [snkfs.FileInfo]
func (pt *prgrmtmplt[P, M]) Base() string {
	return pt.FileInfo.Base()
}

// IsDir implements [snkfs.FileInfo]
func (pt *prgrmtmplt[P, M]) IsDir() bool {
	return pt.FileInfo.IsDir()
}

// Mode implements [snkfs.FileInfo]
func (pt *prgrmtmplt[P, M]) Mode() fs.FileMode {
	return pt.FileInfo.Mode()
}

// Sys implements [snkfs.FileInfo]
func (pt *prgrmtmplt[P, M]) Sys() any {
	return pt.FileInfo.Sys()
}

// Size implements [snkfs.FileInfo]
func (pt *prgrmtmplt[P, M]) Size() int64 {
	return pt.FileInfo.Size()
}

func (pt *prgrmtmplt[P, M]) Valid(fstat snkfs.StatFileSystem) (valid bool) {
	if unmatched, matched, dependants, prfi := pt.unmatched, pt.matched, pt.dependants, pt.FileInfo; prfi != nil {
		if fi, err := fstat.Stat(prfi.Path()); err == nil {
			if valid = prfi.ModTime().Equal(fi.ModTime()); valid {
				for unpth := range unmatched {
					if unfi, _ := fstat.Stat(unpth); unfi == nil {
						continue
					}
					return false
				}
				for mpth, mmd := range matched {
					if fi, err = fstat.Stat(mpth); err == nil && fi.ModTime().Equal(mmd) {
						continue
					}
					return false
				}
				for deppth, depmd := range dependants {
					if fi, err = fstat.Stat(deppth); err == nil && fi.ModTime().Equal(depmd) {
						continue
					}
					return false
				}
			}
			return
		}
	}
	return
}

func isReflectNil(v reflect.Value) bool {
	// 1. Check if the reflect.Value itself is valid (handles untyped nil)
	if !v.IsValid() {
		return true
	}

	// 2. Ensure the type's Kind is actually capable of being nil
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}

	return false
}

func (pt *prgrmtmplt[P, M]) Eval(evalcntnt EvalContentFunc, evalprgmormod EvalProgramModuleFunc[P, M]) (result any, err error) {
	cntnt, prgm, modrec, dependants := pt.cntnt, pt.pgrm, pt.modrec, pt.dependants
	var ispgrm, ismod = !isReflectNil(reflect.ValueOf(prgm)), !isReflectNil(reflect.ValueOf(modrec))
	if evalcntnt != nil && cntnt != nil && !cntnt.Empty() {
		if err = evalcntnt(cntnt); err == nil {
			if evalprgmormod != nil && (ispgrm || ismod) {
				return evalprgmormod(prgm, modrec, dependants)
			}
		}
		return
	}
	if evalprgmormod != nil && (ispgrm || ismod) {
		return evalprgmormod(prgm, modrec, dependants)
	}
	return
}

func (pt *prgrmtmplt[P, M]) Close() (err error) {
	pt.sncprgtmp = nil
	cntnt, tmplts := pt.cntnt, pt.templates
	pt.cntnt = nil
	pt.templates = nil
	if cntnt != nil {
		cntnt.Close()
	}
	if tmplts != nil {
		synctmpltpath(pt.Path(), tmplts)
	}
	return
}

func synctmpltpath[P any, M any](path string, tmplts snkio.Map[string, Template[P, M]]) {
	var ppt *prgrmtmplt[P, M]
	wg := &sync.WaitGroup{}
	tmplts.Range(func(key string, value Template[P, M]) bool {
		if ppt, _ = value.(*prgrmtmplt[P, M]); ppt != nil {
			if mtchd := ppt.matched; len(mtchd) > 0 {
				if _, ok := mtchd[path]; ok {
					wg.Go(func() { value.Sync() })
				}
			}
		}
		return true
	})
	wg.Wait()
}

type EvalContentFunc func(cntnt snkio.BufferWriter) (wrterr error)
type EvalProgramModuleFunc[P any, M any] func(prgm P, modrec M, dependants map[string]time.Time) (runresult any, runerr error)

func EvalTemplate[P any, M any](
	templates snkio.Map[string, Template[P, M]],
	compile CompileCodeFunc[P, M], rtfi snkfs.FileInfo, dfltext string, fstat snkfs.StatFileSystem, fsopen snkfs.OpenFileSystem, evalcntnt EvalContentFunc, evalprgmormod EvalProgramModuleFunc[P, M], a ...any) (result any, err error) {
	al := len(a)
	var cancache = true
	var f snkfs.File
	if al > 0 {
		var rtfid snkfs.FileInfo
		if s, sk := a[0].(string); sk {
			if rtfid, _ = fstat.Stat(s); rtfid != nil {
				a = a[1:]
				if al--; al > 0 {
					cancache = false
					if f, err = fsopen.Open(rtfid.Path()); f == nil {
						return
					}
				}
				rtfi = rtfid
			}
		}
		if rtfid == nil {
			if rtfid, _ = a[0].(snkfs.FileInfo); rtfid != nil {
				a = a[1:]
				if al--; al > 0 {
					cancache = false
					if f, err = fsopen.Open(rtfid.Path()); f == nil {
						return
					}
				}
				rtfi = rtfid
			}
		}
		if rtfid == nil {
			cancache = false
			if dfltext = filepath.Ext(dfltext); dfltext == "" {
				return
			}
			if !rtfi.IsDir() {
				var rtext = filepath.Ext(rtfi.Path())
				if rtext == "" {
					rtext = dfltext
				}
				var chkpth = rtfi.Root() + shortning.Encode(time.Now().UnixNano()) + rtext
				rtfi = snkfs.GenFileInfo(chkpth, rtfi.Base(), 0, rtfi.IsDir(), time.Now())
				/*ai := 0
				var bfa []any
				for ai < al {
					if _, argsk := a[ai].(map[string]any); !argsk {
						bfa = append(bfa, a[ai])
						a = append(a[:ai], a[ai+1:]...)
						al--
						continue
					}
					ai++
				}
				var bfw snkio.BufferWriter
				if bfw, err = snkio.WriterBuffer(bfa...); err != nil {
					return
				}
				var bfr, _ = bfw.Reader()
				f = snkfs.NewFile(snkfs.StatFileFunc(func() (snkfs.FileInfo, error) {
					return rtfi, nil
				}), bfr, bfr, snkio.CloseFunc(func() error {
					bfw.Close()
					bfr.Close()
					return nil
				}))*/
			}
		}
	}

	var tmplsrc, tmpltk = Template[P, M](nil), false

	if cancache {
		tmplsrc, tmpltk = templates.Load(rtfi.Path())
		if tmpltk && al == 0 {
			if tmplsrc.Valid(fstat) {
				return tmplsrc.Eval(evalcntnt, evalprgmormod)
			}
			templates.Delete(rtfi.Path())
		}
		if cancache {
			if f, err = fsopen.Open(rtfi.Path()); f == nil {
				return
			}
		}
	}
	if f != nil {
		defer f.Close()
		if al >= 0 {
			a = append([]any{f}, a...)
		}
	}
	if rtfi != nil {
		if tmplsrc, err = LoadTempate(templates, cancache, compile, rtfi, fstat, fsopen, a...); err == nil {
			if !cancache {
				result, err = tmplsrc.Eval(evalcntnt, evalprgmormod)
				tmplsrc.Close()
				return
			}
			return tmplsrc.Eval(evalcntnt, evalprgmormod)
		}
	}
	return
}

func swap[T any](a, b *T) {
	*a, *b = *b, *a
}

func LoadTempate[P any, M any](templates snkio.Map[string, Template[P, M]], storetemplate bool, compile CompileCodeFunc[P, M], rtfi snkfs.FileInfo, fstat snkfs.StatFileSystem, fsopen snkfs.OpenFileSystem, a ...any) (tmpltsrc Template[P, M], err error) {
	var rscntnt, _ = snkio.WriterBuffer()
	defer rscntnt.Close()
	var unmatched = map[string]bool{}
	var matched = map[string]time.Time{}
	if err = FParseFS(rscntnt, unmatched, matched, rtfi, fstat, a...); err != nil {
		return
	}
	var cntnt, _ = snkio.WriterBuffer()
	var cde, _ = snkio.WriterBuffer()
	defer cde.Close()
	if err = FParseCbaseFS(cntnt, cde, rtfi, rscntnt); err == nil {
		var prgm P
		var modrec M
		var pt *prgrmtmplt[P, M]
		var sncprgtmp = func() (exits bool, err error) {
			var ptpth = pt.Path()
			if ptpth != "" {
				if rtfi, err = fstat.Stat(ptpth); err != nil {
					templates.Delete(ptpth)
					return
				}
				if tmpltsrc, err = LoadTempate(templates, storetemplate, compile, rtfi, fstat, fsopen); err != nil {
					ptswp, _ := tmpltsrc.(*prgrmtmplt[P, M])
					swap(pt, ptswp)
					exits = true
				}
				return
			}
			return
		}
		if !cde.Empty() {
			var dependants = map[string]time.Time{}
			if prgm, modrec, err = compile(cde, rtfi, dependants); err == nil {
				pt = &prgrmtmplt[P, M]{templates: templates, sncprgtmp: sncprgtmp, unmatched: unmatched, matched: matched, dependants: dependants, cntnt: cntnt, pgrm: prgm, modrec: modrec, FileInfo: snkfs.GenFileInfo(rtfi.Path(), rtfi.Base(), rtfi.Size(), rtfi.IsDir(), rtfi.ModTime())}
				tmpltsrc = pt
				if storetemplate {
					templates.Store(rtfi.Path(), tmpltsrc)
				}
				return
			}
			cntnt.Close()
			return
		}
		pt = &prgrmtmplt[P, M]{templates: templates, sncprgtmp: sncprgtmp, unmatched: unmatched, matched: matched, dependants: nil, cntnt: cntnt, pgrm: prgm, modrec: modrec, FileInfo: snkfs.GenFileInfo(rtfi.Path(), rtfi.Base(), rtfi.Size(), rtfi.IsDir(), rtfi.ModTime())}
		tmpltsrc = pt
		if storetemplate {
			templates.Store(rtfi.Path(), tmpltsrc)
		}
		return
	}
	cntnt.Close()
	return
}

type ResolveTemplateModule[P any, M any] func(specifier string, fndspecifierpath func(string, time.Time), compile CompileCodeFunc[P, M], rootfi fs.FileInfo, fsstat snkfs.StatFileSystem, fsopen snkfs.OpenFileSystem) (md M, mderr error)
