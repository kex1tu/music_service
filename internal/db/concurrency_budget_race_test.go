//go:build race

package db

import "time"

// Keep the normal performance budget; race instrumentation adds overhead.
const concurrencyStressTimeLimit = 30 * time.Second
