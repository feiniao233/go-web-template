package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"text/template"
)

//go:embed routes.go.tmpl
var routesSource string

const frontendMakefile = `FRONTEND_BUILD := frontend

.PHONY: frontend
frontend:
	npm --prefix web ci --no-audit --no-fund
	npm --prefix web run build
`

const frontendDockerStage = `FROM node:24-alpine AS frontend
WORKDIR /src/web
COPY web/package*.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build
`

func configureRoutesAndBuild(root string, opts options) error {
	routes := struct{ Notes, Embed, UI bool }{
		Notes: opts.database != "none",
		Embed: opts.frontend == "embed",
		UI:    opts.frontend == "ui-sdk",
	}
	if err := renderFile(filepath.Join(root, "internal/bootstrap/routes.go"), routesSource, routes, "", ""); err != nil {
		return err
	}

	path := filepath.Join(root, "Dockerfile")
	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	docker := struct{ Stage, Copy string }{}
	if routes.UI {
		docker.Stage = frontendDockerStage
		docker.Copy = "COPY --from=frontend /src/internal/httpapi/frontend/dist/app/ ./internal/httpapi/frontend/dist/app/"
		if err := os.WriteFile(filepath.Join(root, "frontend.mk"), []byte(frontendMakefile), 0644); err != nil {
			return err
		}
	}
	return renderFile(path, string(source), docker, "# scaffold:{{", "}}")
}

func renderFile(path, source string, data any, leftDelim, rightDelim string) error {
	name := filepath.Base(path)
	tmpl, err := template.New(name).Delims(leftDelim, rightDelim).Parse(source)
	if err != nil {
		return fmt.Errorf("parse %s template: %w", name, err)
	}
	var result bytes.Buffer
	if err := tmpl.Execute(&result, data); err != nil {
		return fmt.Errorf("render %s: %w", name, err)
	}
	return os.WriteFile(path, result.Bytes(), 0644)
}
