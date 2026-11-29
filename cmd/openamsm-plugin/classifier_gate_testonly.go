//go:build testonlyclassifier

package main

// classifierDoubleEnabled reports whether this build contains the test-only
// classifier double. Only an explicit test build enables it.
func classifierDoubleEnabled() bool { return true }
