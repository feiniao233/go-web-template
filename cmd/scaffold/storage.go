package main

import (
	_ "embed"
	"strings"
	"text/template"
)

//go:embed storage.go.tmpl
var storageSource string

var storageTemplate = template.Must(template.New("storage.go").Parse(storageSource))

func renderStorage(opts options) string {
	data := struct {
		Database, DatabaseName string
		ClickHouse, TDengine   bool
		Redis                  bool
	}{
		ClickHouse: opts.telemetry == "clickhouse",
		TDengine:   opts.telemetry == "tdengine",
		Redis:      opts.redis,
	}
	switch opts.database {
	case "postgres":
		data.Database, data.DatabaseName = "postgres", "PostgreSQL"
	case "mysql":
		data.Database, data.DatabaseName = "mysql", "MySQL"
	}

	var source strings.Builder
	if err := storageTemplate.Execute(&source, data); err != nil {
		panic(err)
	}
	return source.String()
}
