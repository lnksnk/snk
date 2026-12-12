package sql

import (
	"context"

	"github.com/lnksnk/snk/parameters"
	"github.com/lnksnk/snk/useragent"
)

type SQLHandler interface {
	Query(name string, query string, a ...any) (records func(func(Record, int64) bool), err error)
	Exec(name string, query string, a ...any) (any, error)
	Stats(name string) (stats any)
	Conns() []string
	DefineConn(name string, datasource string) (conndef ConnDefinition, err error)
}

var EmptySQLHandler = struct {
	QueryFunc
	ExecFunc
	StatsFunc
	ConnsFunc
	DefineConnFunc
}{
	QueryFunc: func(name, query string, a ...any) (records func(func(Record, int64) bool), err error) {
		return
	},
	ExecFunc: func(name, query string, a ...any) (result any, err error) {
		return
	},
	StatsFunc: func(name string) (stats any) {
		return
	},
	ConnsFunc: func() []string {
		return nil
	},
	DefineConnFunc: func(name, datasource string) (conndef ConnDefinition, err error) {
		return
	},
}

func InvokeSQLHandler(ctx context.Context, formatQuery FormatQueryFunc, params parameters.Parameters) SQLHandler {
	return &sqlhandler{ctx: ctx, formatQuery: formatQuery, params: params}
}

type sqlhandler struct {
	ctx         context.Context
	formatQuery FormatQueryFunc
	params      parameters.Parameters
	ua          *useragent.UserAgent
}

type QueryFunc func(name string, query string, a ...any) (records func(func(Record, int64) bool), err error)

func (qryf QueryFunc) Query(name string, query string, a ...any) (records func(func(Record, int64) bool), err error) {
	return qryf(name, query, a...)
}

type ExecFunc func(name string, query string, a ...any) (any, error)

func (excf ExecFunc) Exec(name string, query string, a ...any) (any, error) {
	return excf(name, query, a...)
}

type StatsFunc func(name string) (stats any)

func (stsf StatsFunc) Stats(name string) (stats any) {
	return stsf(name)
}

type ConnsFunc func() []string

func (cnssf ConnsFunc) Conns() []string {
	return cnssf()
}

type DefineConnFunc func(name string, datasource string) (conndef ConnDefinition, err error)

func (dfcnnf DefineConnFunc) DefineConn(name string, datasource string) (conndef ConnDefinition, err error) {
	return dfcnnf(name, datasource)
}

func (dh *sqlhandler) Query(name string, query string, a ...any) (records func(func(Record, int64) bool), err error) {
	frmtsqlqry, params := dh.formatQuery, dh.params
	if len(a) > 0 && frmtsqlqry != nil {
		a = append([]any{frmtsqlqry}, a...)
	}
	if len(a) == 0 && frmtsqlqry != nil {
		a = append(a, frmtsqlqry)
	}
	if params != nil {
		a = append(a, params)
	}
	var rws, rwserr = QueryContext(dh.ctx, name, query, a...)
	if err = rwserr; err != nil {
		records = NumberedRecords(nil)
		return
	}
	records = NumberedRecords(rws)
	return
}

func (dh *sqlhandler) Exec(name string, query string, a ...any) (any, error) {
	frmtsqlqry, params := dh.formatQuery, dh.params
	if len(a) > 0 && frmtsqlqry != nil {
		a = append([]any{frmtsqlqry}, a...)
	}
	if len(a) == 0 && frmtsqlqry != nil {
		a = append(a, frmtsqlqry)
	}
	if params != nil {
		a = append(a, params)
	}
	return ExecContext(dh.ctx, name, query, a...)
}

func (dh *sqlhandler) Stats(name string) (stats any) {
	return ConnStats(name)
}

func (dh *sqlhandler) Conns() []string {
	return ConnDefinitions()
}

func (dh *sqlhandler) DefineConn(name string, datasource string) (conndef ConnDefinition, err error) {
	return DefineConn(name, datasource)
}
