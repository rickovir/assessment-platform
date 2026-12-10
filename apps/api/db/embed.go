// Package db embeds the SQL migrations so the single app binary can run
// `app migrate` without the source tree.
//
// Migration files are named <UTC timestamp>_m<N>_<name>.(up|down).sql, for
// example 20261210000000_m0_init.up.sql. The timestamp is golang-migrate's
// version (it must be numeric and increasing across all modules, so parallel
// branches never collide); m<N> names the owning module. Generate a name with
// `make migration MODULE=3 NAME=modules`.
package db

import "embed"

// Migrations holds every *.sql file in migrations/.
//
//go:embed migrations/*.sql
var Migrations embed.FS
