package main

import "syscall"

func readSystemInfo() systemInfo {
	var u syscall.Utsname
	if err := syscall.Uname(&u); err != nil {
		return systemInfo{System: "Linux", Machine: machineName()}
	}
	return systemInfo{
		System:  utsString(u.Sysname[:]),
		Machine: utsString(u.Machine[:]),
		Version: utsString(u.Version[:]),
		Release: utsString(u.Release[:]),
	}
}

// utsString converts a field of Utsname, whose element type depends on the
// architecture, to a string.
func utsString[T int8 | uint8](field []T) string {
	b := make([]byte, 0, len(field))
	for _, c := range field {
		if c == 0 {
			break
		}
		b = append(b, byte(c))
	}
	return string(b)
}
