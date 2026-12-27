//go:build !unix && !windows

package pace

import "time"

var begun = time.Now()

// Used is the time since the program began: there is nothing better here.
func Used() time.Duration { return time.Since(begun) }
