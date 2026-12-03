//go:build !linux

package host

import "errors"

// readUnameRelease has no meaning off Linux. The kernel-module check calls it
// only to locate /lib/modules/<release>/modules.builtin, and treats an error
// as "no builtin list available", so returning one here degrades the check to
// a Skip rather than breaking the build for callers that link this package
// into a tool they develop on a Mac.
func readUnameRelease() (string, error) {
	return "", errors.New("kernel release is only readable on linux")
}
