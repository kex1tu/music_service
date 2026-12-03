//go:build !production

package web

import "io/fs"

// AppAssets is absent in ordinary Go builds, so tests and development builds need no Node.js.
func AppAssets() fs.FS { return nil }
