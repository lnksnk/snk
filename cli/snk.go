package main

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"uuid"

	"github.com/lnksnk/snk/fs"
	"github.com/lnksnk/snk/htmx"
	snkio "github.com/lnksnk/snk/io"
	"github.com/lnksnk/snk/mime"
	"github.com/lnksnk/snk/parameters"
	"github.com/lnksnk/snk/serve/fsserve"
	"github.com/lnksnk/snk/serve/session"
	"github.com/lnksnk/snk/serversent"
	snksql "github.com/lnksnk/snk/sql"
	_ "github.com/lnksnk/snk/sql/driver/mssql"
	_ "github.com/lnksnk/snk/sql/driver/mysql"
	_ "github.com/lnksnk/snk/sql/driver/ora"
	_ "github.com/lnksnk/snk/sql/driver/postgres"
	_ "github.com/lnksnk/snk/sql/driver/sqlite"
	snksqlfs "github.com/lnksnk/snk/sql/fs"
	fst "github.com/lnksnk/snk/template/fs"
	"github.com/lnksnk/snk/template/fs/fses"
	"github.com/lnksnk/snk/ui"
	"github.com/lnksnk/snk/ui/db"
	"github.com/lnksnk/snk/w3css"

	"strings"
	"syscall"

	snknet "github.com/lnksnk/snk/net"
	"github.com/lnksnk/snk/useragent"
)

var fsys = fs.FSys()
var sbkh = fses.ESHandler(fsys)

func VmSetupRequestContext(ctx context.Context, sql snksql.SQLHandler, fs fs.FileSystem, vmr fst.RApi, params parameters.Parameters, ua useragent.UserAgent) {
	vmr.Set("escape", map[string]any{"url": map[string]any{"path": url.PathEscape, "query": url.QueryEscape}, "html": html.EscapeString})
	vmr.Set("unescape", map[string]any{"url": map[string]any{"path": url.PathUnescape, "query": url.QueryUnescape}, "html": html.UnescapeString})
	vmr.Set("DB", sql)
	vmr.Set("FS", fs)
	vmr.Set("UA", ua)
	vmr.Set("uuid", func() string { return uuid.NewV7().String() })
	vmr.Set("uuid4", func() string { return uuid.NewV4().String() })
	vmr.Set("uuid7", func() string { return uuid.NewV7().String() })
	vmr.Set("params", params)
	vmr.Set("SSE", func(url string) func(func(serversent.Event) bool) {
		return serversent.ReceiveServeEventsContext(ctx, url, nil)
	})
}

func main() {
	var apppath = strings.ReplaceAll(os.Args[0], "\\", "/")
	var appname = apppath[strings.LastIndex(apppath, "/")+1:]
	apppath = apppath[:strings.LastIndex(apppath, "/")+1]
	if appext := filepath.Ext(appname); appext != "" {
		appname = appname[:len(appname)-len(appext)]
	}
	if strings.HasPrefix(appname, "__debug_bin") {
		appname = "__debug_bin"
	}
	var appconfpath = apppath
	var osappconfpath = ""
	var sourcepath = ""
	var serveaddr = ""
	for _, osarg := range os.Args[:] {
		if strings.HasPrefix(osarg, "conf-path=") {
			if osarg = strings.ReplaceAll(osarg[len("-conf-path="):], "\\", "/"); osarg != "" && osarg[len(osarg)-1] == '/' {
				if fi, _ := os.Stat(osarg); fi != nil && fi.IsDir() {
					appconfpath = osarg
				}
			}
			continue
		}
		if strings.HasPrefix(osarg, "serve-addr=") {
			if osarg = osarg[len("serve-addr="):]; osarg != "" {
				if serveaddr == "" {
					serveaddr = osarg
				}
			}
			continue
		}
		if strings.HasPrefix(osarg, "source-path=") {
			if osarg = strings.ReplaceAll(osarg[len("source-path="):], "\\", "/"); osarg != "" && osarg[len(osarg)-1] == '/' {
				if fi, _ := os.Stat(osarg); fi != nil && fi.IsDir() {
					sourcepath = osarg
				}
			}
			continue
		}
	}
	var defaultlocalpath = "./"
	if sourcepath != "" {
		if osappconfpath == "" {
			osappconfpath = sourcepath
		}
		defaultlocalpath = sourcepath
	}
	w3css.LoadW3("/w3css/", fsys.Map, fsys.Set)
	ui.LoadUi("/snk/", fsys.Map, fsys.Set)
	db.LoadQry("/snk/db/", fsys.Map, fsys.Set)
	htmx.LoadHTMX("/htmx/", fsys.Map, fsys.Set)

	var lastconpath = appconfpath + appname + "-conf.json"
	var f, _ = os.Open(appconfpath + appname + "-conf.json")
	if f == nil {
		if f, _ = os.Open(osappconfpath + appname + "-conf.json"); f == nil && sourcepath != "" {
			f, _ = os.Open(sourcepath + appname + "-conf.json")
		}
	}
	if f != nil {
		fmt.Println("loading config file", f.Name())
	} else {
		fmt.Println("no " + appname + "-config.json config file found")
		fmt.Println("Example " + appname + "-config.json layout:")
		fmt.Println(sampleconfig)

		fmt.Println()
		fmt.Println("create " + lastconpath)
		if osfi, _ := os.Create(lastconpath); osfi != nil {
			snkio.Fprint(osfi, sampleconfig)
			osfi.Close()
			f, _ = os.Open(lastconpath)
		}

	}
	var confbfw snkio.BufferWriter
	var lstnrs []net.Listener
	if f != nil {
		confbfw, _ = snkio.WriterBuffer(f)
		defer f.Close()
	}
	if confbfw != nil {
		var confrdr, _ = confbfw.Reader()
		var conf = &Config{Listen: []ConfigListener{}, SqlConns: []ConfigSqlConn{}, Resources: []ConfigResource{}}
		json.UnmarshalRead(confrdr, conf)
		if serveaddr != "" {
			conf.Listen = append(conf.Listen, ConfigListener{Network: "tcp", Addr: serveaddr})
		}
		for _, rc := range conf.Resources {
			if rc.Path == "/" {
				defaultlocalpath = ""
			}
		}
		if defaultlocalpath != "" {
			conf.Resources = append(conf.Resources, ConfigResource{Path: "/", LocalRoot: defaultlocalpath})
		}
		conf.Load(func(cl ConfigListener) {
			if ln, lnerr := net.Listen(cl.Network, cl.Addr); ln != nil {
				lstnrs = append(lstnrs, ln)
			} else if lnerr != nil {
				fmt.Println(lnerr.Error())
			}

		}, func(cr ConfigResource) {
			fs.FSMap(cr.Path, cr.LocalRoot)
		}, func(csc ConfigSqlConn) {
			snksql.DefineConn(csc.Name, csc.Datasource)
		})
	}

	snksql.GlobalFormatQuery = snksql.FormatQueryFunc(func(out io.Writer, name, driver, query string, a ...any) (err error) {
		var sqlfi fs.FileInfo
		if sqlfi, err = snksqlfs.FSStat(name, driver, query, func(unmtchdpth string) {
			go sbkh.DelProgMod(unmtchdpth)
		}, fsys); err == nil {
			if f, _ := fsys.Open(sqlfi.Path()); f != nil {
				defer f.Close()
				_, err = snkio.Fprint(out, f)
			}
			return
		}
		return
	})

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	var hndlr http.Handler
	hndlr, _ = fsserve.ServeHttp(fsys, fsys, func(path string) {
		go sbkh.DelProgMod(path)
	}, fsserve.ServeSTDFunc(func(fi fs.FileInfo, fsstat fs.StatFileSystem, fsopen fs.OpenFileSystem, mimeinfo mime.MimeInfo, params parameters.Parameters, ua useragent.UserAgent, w http.ResponseWriter, r *http.Request) (err error) {
		var f fs.File
		if f, err = fsopen.Open(fi.Path()); f != nil {
			defer f.Close()
			snkio.Fprint(w, f)
			return
		}
		return
	}), fsserve.ServeUTFFunc(func(fi fs.FileInfo, fsstat fs.StatFileSystem, fsopen fs.OpenFileSystem, mimeinfo mime.MimeInfo, params parameters.Parameters, ua useragent.UserAgent, w http.ResponseWriter, r *http.Request) (err error) {
		var ssn session.Session
		defer func() {
			if ssn != nil {
				ssn.Close()
			}
		}()
		fst.ServeHTTP(sbkh, w, r, fi, fsstat, fsopen, func(vm any, vmr fst.RApi, r *http.Request, vmsetup func(fst.RApi, ...fst.VMItem)) {
			vmr.Set("hostip", func() string {
				return r.Host
			})
			globaluid := r.Header.Get("Global-Uid")
			if globaluid != "" {
				vmr.Set("globaluid", globaluid)
				vmr.Set("publish", func(event string, a ...any) {
					serversent.PublishSSEContextEvent(globaluid, "", event, a...)
				})
			}
			var sqlhndlr = snksql.InvokeSQLHandler(r.Context(), snksql.FormatQueryFunc(func(out io.Writer, name, driver, query string, a ...any) (err error) {
				return sbkh.FormatQuery(vm, out, name, driver, query)
			}), params)
			ssn = session.InvokeSession(globaluid, sqlhndlr, fsys, params, ua, snkio.PrintFunc(func(a ...any) (perr error) {
				if w != nil {
					_, perr = snkio.Fprint(w, a...)
				}
				return
			}), snkio.PrintlnFunc(func(a ...any) (perr error) {
				if w != nil {
					_, perr = snkio.Fprintln(w, a...)
				}
				return
			}))
			if vmr != nil {
				vmr.Set("req", ssn)
			}
			VmSetupRequestContext(r.Context(), sqlhndlr, fsys, vmr, params, ua)
		})
		return
	}), fsserve.UTF8Ext(".html"), fsserve.UTF8Ext(".js"), fsserve.UTF8Ext(".css"), fsserve.UTF8Ext(".json"), fsserve.UTF8Ext(".m3u"))
	wglst := &sync.WaitGroup{}
	for _, ln := range lstnrs {
		fmt.Println("listening on ", ln.Addr().Network(), ln.Addr().String())
		wglst.Go(func() {
			snknet.ServeHttp2(ln, hndlr)
			fmt.Println("stop listening on ", ln.Addr().Network(), ln.Addr().String())
		})
	}
	<-quit
	clsdln := false
	for _, ln := range lstnrs {
		if !clsdln {
			clsdln = true
		}
		ln.Close()
	}
	if clsdln {
		serversent.BackgoundCancel()
		wglst.Wait()
		fmt.Println("stopped listeners")
	}
	for _, cndef := range snksql.ConnDefinitions() {
		snksql.CloseConnDef(cndef)
		fmt.Println("closed db connection ->", cndef)
	}
}
