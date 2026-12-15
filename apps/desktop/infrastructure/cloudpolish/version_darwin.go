package cloudpolish

import "golang.org/x/sys/unix"

func deviceOSVersion() string {
	version, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		return "darwin"
	}
	return version
}
