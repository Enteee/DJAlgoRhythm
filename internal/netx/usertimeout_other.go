//go:build !linux

package netx

import "time"

// setUserTimeout does nothing where TCP_USER_TIMEOUT does not exist; the
// keepalive probes still find dead idle connections.
func setUserTimeout(_ uintptr, _ time.Duration) error {
	return nil
}
