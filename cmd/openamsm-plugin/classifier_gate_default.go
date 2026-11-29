//go:build !testonlyclassifier

package main

// classifierDoubleEnabled reports whether this build contains the test-only
// classifier double. Production builds never do.
func classifierDoubleEnabled() bool { return false }
