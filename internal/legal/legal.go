// Package legal embeds the license and third-party notices shown in About.
package legal

import _ "embed"

// License is the full GPL-3.0 text. Keep in sync with the repository LICENSE
// (`make legal` copies it).
//
//go:embed LICENSE
var License string

//go:embed NOTICES.txt
var Notices string
