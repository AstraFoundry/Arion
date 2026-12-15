package cloudpolish

import (
	"fmt"
	"golang.org/x/sys/windows"
)

func deviceOSVersion() string {
	v := windows.RtlGetVersion()
	return fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}
