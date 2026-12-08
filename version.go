// Package vcalc holds assets that are compiled into the binary.
//
// It exists because go:embed can only reach files inside the directory of the
// package doing the embedding, and VERSION lives at the module root. Keeping it
// here means the file stays where a reader expects it — one VERSION at the top of
// the repository — while the binary still carries a copy.
package vcalc

import _ "embed"

// VERSION is the content of the VERSION file at build time. `vcalc write` keeps
// that file up to date; the next build picks the new value up.
//
//go:embed VERSION
var VERSION string
