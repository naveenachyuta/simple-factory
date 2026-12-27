// Package assets embeds the skills, templates, references and eval fixtures that
// `simple-factory load` and `simple-factory eval` copy out of the binary.
package assets

import "embed"

//go:embed all:skills
var Skills embed.FS

//go:embed all:templates
var Templates embed.FS

//go:embed all:references
var References embed.FS

//go:embed all:eval
var Eval embed.FS
