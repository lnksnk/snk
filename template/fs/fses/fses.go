package fses

import (
	"fmt"
	"time"

	"github.com/lnksnk/snk/es"
	"github.com/lnksnk/snk/es/ast"
	"github.com/lnksnk/snk/es/parser"
	snkfs "github.com/lnksnk/snk/fs"
	snkio "github.com/lnksnk/snk/io"
	fst "github.com/lnksnk/snk/template/fs"
)

func ESHandler(fss snkfs.FileSystem, synced ...bool) fst.FSTHandler[*es.Runtime, *es.Program, es.CyclicModuleRecord, *es.Object] {
	return fst.FSTPooledHandler(len(synced) > 0 && synced[0], func() (r *es.Runtime) {
		r = es.New()
		return r
	}, func(r *es.Runtime) *es.Runtime {
		r.ClearInterrupt()
		var gblobj = r.GlobalObject()
		if gblobj != nil {
			if keys := gblobj.Keys(); gblobj.Get("require") == nil {
				for ki := range keys {
					gblobj.Set(keys[ki], nil)
				}
				return r
			}
			r = es.New()
		}
		return r
	}, func(f *fst.FSTHANDLER[*es.Runtime, *es.Program, es.CyclicModuleRecord, *es.Object]) {
		f.FSTCompileProgram = fst.FSTCompileProgramFunc[*es.Runtime, *es.Program, es.CyclicModuleRecord, *es.Object](func(cde snkio.BufferWriter, rootfi snkfs.FileInfo, dependensies map[string]time.Time) (prgm *es.Program, modrec es.CyclicModuleRecord, err error) {
			var prg *ast.Program
			if prg, err = es.Parse("", cde.String(), parser.IsModule); err != nil {
				return
			}
			if prgm, err = es.CompileAST(prg, false); err == nil {
				var rqstmods []string
				for _, imprt := range prg.ImportEntries {
					if _, err = f.ResolveHostModule(string(imprt.FromClause.ModuleSpecifier), func(deppath string, depmodtime time.Time) {
						dependensies[deppath] = depmodtime
					}, rootfi); err != nil {
						return
					}
					rqstmods = append(rqstmods, string(imprt.FromClause.ModuleSpecifier))
				}

				expl := len(prg.ExportEntries)
				if expl > 0 {
					if modrec, err = es.ModuleFromAST(prg, func(referencingScriptOrModule interface{}, specifier string) (md es.ModuleRecord, mderr error) {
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
		f.FSTExecProgram = fst.FSTExecProgramFunc[*es.Runtime, *es.Program, es.CyclicModuleRecord, *es.Object](func(vm *es.Runtime, pgrm *es.Program, rootfi snkfs.FileInfo, fsstat snkfs.StatFileSystem, fsopen snkfs.OpenFileSystem, canrequire bool) (result any, err error) {
			if vm != nil && pgrm != nil {
				if canrequire {
					vm.Set("require", func(specifier string) (o *es.Object, err error) {
						return fst.Require(f.ProgramModules(), vm, f.CompileProgram, f.ExecModule, specifier, rootfi, fsstat, fsopen)
					})
				}
				var resulta es.Value
				if resulta, err = vm.RunProgram(pgrm); err != nil {
					return
				}
				if resulta == nil || es.IsUndefined(resulta) || es.IsNull(resulta) {
					result = nil
					return
				}
				result = resulta.Export()
				if p, ok := result.(*es.Promise); ok {
					switch p.State() {
					case es.PromiseStateFulfilled:
						return p.Result().Export(), nil
					case es.PromiseStateRejected:
						// Convert JS Error or thrown string into a Go error
						if errObj, ok := p.Result().(*es.Object); ok {
							if msg := errObj.Get("message"); msg != nil && !es.IsUndefined(msg) {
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

func delProgMod(path string, progmod fst.Template[*es.Program, es.CyclicModuleRecord]) {

}

func execDependant(vm *es.Runtime, mr es.CyclicModuleRecord) (err error) {
	if vm != nil && mr != nil {
		promise := mr.Evaluate(vm)
		for promise.State() == es.PromiseStatePending {
			time.Sleep(time.Nanosecond * 1)
		}
		if promise.State() == es.PromiseStateFulfilled {
			var o = vm.NamespaceObjectFor(mr)
			mr.GetExportedNames(func(s []string) {
				for si := range s {
					vm.Set(s[si], o.Get(s[si]))
				}
			})

			return err
		}
		if promise.State() == es.PromiseStateRejected {
			err = promise.Result().Export().(error)
		}
	}
	return
}

func execModule(vm *es.Runtime, mr es.CyclicModuleRecord) (o *es.Object, err error) {
	if vm != nil && mr != nil {
		promise := mr.Evaluate(vm)
		for promise.State() == es.PromiseStatePending {
			time.Sleep(time.Nanosecond * 1)
		}
		if promise.State() == es.PromiseStateFulfilled {
			o = vm.NamespaceObjectFor(mr)
			return o, err
		}
		if promise.State() == es.PromiseStateRejected {
			err = promise.Result().Export().(error)
		}
	}
	return
}
