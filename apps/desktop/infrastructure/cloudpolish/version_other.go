//go:build !darwin && !windows

package cloudpolish

import "runtime"

func deviceOSVersion() string { return runtime.GOOS }
