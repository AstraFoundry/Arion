//go:build !sqlcipher || !cgo || (!darwin && !windows && !linux)

package evidencestore

import "context"

func nativeAvailable() bool { return false }

func openNative(context.Context, string, []byte, bool) (database, error) {
	return nil, StoreIO
}
