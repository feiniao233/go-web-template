// Package architecture keeps executable dependency rules in generated projects.
//
// The checks run with go test ./... and allow HTTP handlers to call repositories
// directly. Service files (service.go and *_service.go) and files declaring
// methods on *Service types must not import database APIs. HTTP and Service code
// must not access persistence handles named db, sqlDB, orm, conn or connection,
// or their exported equivalents. Keep persistence code in separate repository
// files so the boundary remains visible to readers and these checks.
// Bootstrap may obtain ORM handles for assembly, but must not use SQL execution
// selectors such as Exec, Query, Raw, Prepare or AutoMigrate.
//
// These are deliberately bounded AST checks, not type or data-flow analysis.
// Renamed handles, indirect helpers, new database libraries and services using
// different naming conventions require review and extensions to the rules.
// Selector rules reserve these names in the checked layers without resolving
// their types, so unrelated APIs with these names can also be rejected.
// Service code must not import Gin or net/http; business packages must not
// import HTTP or assembly layers. AutoMigrate and context.TODO are forbidden
// in production. context.Background requires a reason on the preceding line:
// //arch:allow-background <reason>. Exceptions still require review.
// All production Go files are checked, including cmd and build-tagged files;
// tests, .git, testdata, vendor and the removed cmd/scaffold are excluded.
package architecture
