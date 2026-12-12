package fsgoja

import (
	"fmt"

	"github.com/dop251/goja"
	"github.com/lnksnk/snk/fs"
	snkio "github.com/lnksnk/snk/io"
	js "github.com/lnksnk/snk/js"
)

type ModuleRecord interface {
	Evaluate(vm *goja.Runtime) *goja.Promise
	GetExportedNames(f func(names []string))
	Link() error
	InitializeEnvironment() error
}

func NamespaceObjectFor(r *goja.Runtime, md ModuleRecord) (o *goja.Object) {
	var gjmods, _ = r.Get("gojamods").Export().(snkio.Map[string, ModuleInstance])
	if gjmods != nil {
		if m, _ := md.(*modulesource); m != nil {
			if mi, _ := gjmods.Load(m.name); mi != nil {

			}
		}
	}
	return
}

type modulesource struct {
	name           string
	dependants     []string
	exports        []*js.ExportsSection
	pgrm           *goja.Program
	hostmodresolve func(referencingScriptOrModule interface{}, specifier string) (md ModuleRecord, mderr error)
}

// Evaluate implements [ModuleRecord].
func (m *modulesource) Evaluate(vm *goja.Runtime) (p *goja.Promise) {
	var resolve func(reason interface{}) error
	var reject func(reason interface{}) error
	var gjmods snkio.Map[string, ModuleInstance]
	//var mdo = vm.NewObject()
	//var exports = vm.NewObject()

	var mdf, err = vm.RunProgram(m.pgrm)
	if err != nil {
		fmt.Println(err.Error())
		p, resolve, reject = vm.NewPromise()
		reject(err)
		return
	}

	if call, ok := goja.AssertFunction(mdf); ok {
		jsModule := vm.NewObject()
		jsExports := vm.NewObject()
		jsModule.Set("exports", jsExports)
		_, err = call(jsExports, jsExports, vm.Get("require"), jsModule)
		if err != nil {
			fmt.Println(err.Error())
			p, resolve, reject = vm.NewPromise()
			reject(err)
			return
		}
	}
	jsmodsv := vm.Get("gojamods")
	if jsmodsv == nil {
		gjmods = snkio.NewMap[string, ModuleInstance]()
		vm.Set("gojamods", gjmods)
	}
	if jsmodsv != nil {
		if gjmods, _ = jsmodsv.Export().(snkio.Map[string, ModuleInstance]); gjmods == nil {
			gjmods = snkio.NewMap[string, ModuleInstance]()
			vm.Set("gojamods", gjmods)
		}
	}
	modinst, isntok := gjmods.Load(m.name)
	if !isntok {
		modinst = &modinstance{}
	}
	p, resolve, reject = vm.NewPromise()
	modinst.ExecuteRuntime(resolve, reject)
	return
}

// GetExportedNames implements [ModuleRecord].
func (m *modulesource) GetExportedNames(f func(names []string)) {
	for _, ep := range m.exports {
		if ep.Type != "" {

		}
	}
}

// InitializeEnvironment implements [ModuleRecord].
func (m *modulesource) InitializeEnvironment() (err error) {
	if hstmodresolve := m.hostmodresolve; hstmodresolve != nil {
		var dependants = m.dependants
		for dpndti := range dependants {
			if _, err = hstmodresolve(m, dependants[dpndti]); err != nil {
				return
			}
		}
	}
	return
}

// Link implements [ModuleRecord].
func (m *modulesource) Link() (err error) {

	return
}

func ModuleFrom(name string, pgrm *goja.Program, imports []*js.ImportSection, fsstat fs.StatFileSystem, exports []*js.ExportsSection, hostModResolve func(referencingScriptOrModule interface{}, specifier string) (md ModuleRecord, mderr error)) (mod ModuleRecord, err error) {
	var depentants []string
	for impi := range imports {
		depentants = append(depentants, imports[impi].Source)
	}
	return &modulesource{pgrm: pgrm, dependants: depentants, exports: exports, name: name}, nil
}

type ModuleInstance interface {
	ExecuteRuntime(resolve func(reason interface{}) error, reject func(reason interface{}) error)
}

type modinstance struct {
	vm *goja.Runtime
}

// ExecuteRuntime implements [ModuleInstance].
func (m *modinstance) ExecuteRuntime(resolve func(reason interface{}) error, reject func(reason interface{}) error) {
	resolve(m)
}
