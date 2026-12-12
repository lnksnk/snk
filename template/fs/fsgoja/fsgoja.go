package fsgoja

import (
	"fmt"
	"time"

	"github.com/dop251/goja"
	"github.com/dop251/goja/ast"
	snkfs "github.com/lnksnk/snk/fs"
	snkio "github.com/lnksnk/snk/io"
	js "github.com/lnksnk/snk/js"
	fst "github.com/lnksnk/snk/template/fs"
)

func GojaHandler(fss snkfs.FileSystem, synced ...bool) fst.FSTHandler[*goja.Runtime, *goja.Program, ModuleRecord, *goja.Object] {
	return fst.FSTPooledHandler(len(synced) > 0 && synced[0], func() (r *goja.Runtime) {
		r = goja.New()
		return r
	}, func(r *goja.Runtime) *goja.Runtime {
		r.ClearInterrupt()
		var gblobj = r.GlobalObject()
		if gblobj != nil {
			if keys := gblobj.Keys(); gblobj.Get("require") == nil {
				for ki := range keys {
					gblobj.Set(keys[ki], nil)
				}
				return r
			}
			r = goja.New()
		}
		return r
	}, func(f *fst.FSTHANDLER[*goja.Runtime, *goja.Program, ModuleRecord, *goja.Object]) {
		f.FSTCompileProgram = fst.FSTCompileProgramFunc[*goja.Runtime, *goja.Program, ModuleRecord, *goja.Object](func(cde snkio.BufferWriter, rootfi snkfs.FileInfo, dependensies map[string]time.Time) (prgm *goja.Program, modrec ModuleRecord, err error) {
			var prg *ast.Program
			var importentries []*js.ImportSection
			var exportentries []*js.ExportsSection

			var code = js.ConvertImportExports(cde.String(), func(js *js.ImportSection) {
				importentries = append(importentries, js)
			}, func(js *js.ExportsSection) {
				exportentries = append(exportentries, js)
			})
			if len(exportentries) > 0 {
				code = "(function(exports,require,module){" + code + "})"
			}
			if prg, err = goja.Parse("", code); err != nil {
				return
			}
			if prgm, err = goja.CompileAST(prg, false); err == nil {
				var rqstmods []string
				for _, imprt := range importentries {
					if _, err = f.ResolveHostModule(imprt.Source, func(deppath string, depmodtime time.Time) {
						dependensies[deppath] = depmodtime
					}, rootfi); err != nil {
						return
					}
					rqstmods = append(rqstmods, string(imprt.Source))
				}

				expl := len(exportentries)
				if expl > 0 {
					if modrec, err = ModuleFrom(rootfi.Path(), prgm, importentries, fss, exportentries, func(referencingScriptOrModule interface{}, specifier string) (md ModuleRecord, mderr error) {
						return f.ResolveHostModule(specifier, nil, rootfi)
					}); err != nil {
						return
					}
					if err = modrec.Link(); err == nil {
						if err = modrec.InitializeEnvironment(); err == nil {
							return nil, modrec, err
						}
						return
					}
					return
				}
				return
			}
			return
		})
		f.FSTExecProgram = fst.FSTExecProgramFunc[*goja.Runtime, *goja.Program, ModuleRecord, *goja.Object](func(vm *goja.Runtime, pgrm *goja.Program, rootfi snkfs.FileInfo, fsstat snkfs.StatFileSystem, fsopen snkfs.OpenFileSystem, canrequire bool) (result any, err error) {
			if vm != nil && pgrm != nil {
				if canrequire {
					vm.Set("require", func(specifier string) (o *goja.Object, err error) {
						return fst.Require(f.ProgramModules(), vm, f.CompileProgram, f.ExecModule, specifier, rootfi, fsstat, fsopen)
					})
				}
				var resulta goja.Value
				if resulta, err = vm.RunProgram(pgrm); err != nil {
					return
				}
				if resulta == nil || goja.IsUndefined(resulta) || goja.IsNull(resulta) {
					result = nil
					return
				}
				result = resulta.Export()
				if p, ok := result.(*goja.Promise); ok {
					switch p.State() {
					case goja.PromiseStateFulfilled:
						return p.Result().Export(), nil
					case goja.PromiseStateRejected:
						// Convert JS Error or thrown string into a Go error
						if errObj, ok := p.Result().(*goja.Object); ok {
							if msg := errObj.Get("message"); msg != nil && !goja.IsUndefined(msg) {
								return nil, fmt.Errorf("js rejection: %s", msg.String())
							}
						}
						return nil, fmt.Errorf("js rejection: %v", p.Result().Export())
					default:
						return nil, fmt.Errorf("promise remained pending (an event loop would be required)")
					}
				}
				return
			}
			return
		})
	}, fss, execModule, execDependant, delProgMod)

}

func delProgMod(path string, progmod fst.Template[*goja.Program, ModuleRecord]) {

}

func execDependant(vm *goja.Runtime, mr ModuleRecord) (err error) {
	if vm != nil && mr != nil {
		promise := mr.Evaluate(vm)
		for promise.State() == goja.PromiseStatePending {
			time.Sleep(time.Nanosecond * 1)
		}
		if promise.State() == goja.PromiseStateFulfilled {
			var o = NamespaceObjectFor(vm, mr)
			mr.GetExportedNames(func(s []string) {
				for si := range s {
					vm.Set(s[si], o.Get(s[si]))
				}
			})

			return err
		}
		if promise.State() == goja.PromiseStateRejected {
			err = promise.Result().Export().(error)
		}
	}
	return
}

func execModule(vm *goja.Runtime, mr ModuleRecord) (o *goja.Object, err error) {
	if vm != nil && mr != nil {
		promise := mr.Evaluate(vm)
		for promise.State() == goja.PromiseStatePending {
			time.Sleep(time.Nanosecond * 1)
		}
		if promise.State() == goja.PromiseStateFulfilled {
			o = NamespaceObjectFor(vm, mr)
			return o, err
		}
		if promise.State() == goja.PromiseStateRejected {
			err = promise.Result().Export().(error)
		}
	}
	return
}
