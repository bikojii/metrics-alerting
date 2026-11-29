package monitoragent

import (
	"syscall"
	"unsafe"

	"github.com/bikojii/metrics-alerting/internal/monitor"
)

var (
	kernel       = syscall.NewLazyDLL("kernel32.dll")
	systemTimes  = kernel.NewProc("GetSystemTimes")
	memoryStatus = kernel.NewProc("GlobalMemoryStatusEx")
	diskFree     = kernel.NewProc("GetDiskFreeSpaceExW")
)

type memoryStatusData struct {
	Length                                            uint32
	Load                                              uint32
	TotalPhysical, AvailablePhysical                  uint64
	TotalPageFile, AvailablePageFile                  uint64
	TotalVirtual, AvailableVirtual, AvailableExtended uint64
}

func hostSamples(disk string) ([]monitor.Sample, *cpuTicks) {
	samples := []monitor.Sample{}
	var memory memoryStatusData
	memory.Length = uint32(unsafe.Sizeof(memory))
	if ok, _, _ := memoryStatus.Call(uintptr(unsafe.Pointer(&memory))); ok != 0 {
		samples = append(samples, monitor.Sample{Name: "host_memory_percent", Value: float64(memory.Load)})
	}
	if path, err := syscall.UTF16PtrFromString(disk); err == nil {
		var available, total, free uint64
		if ok, _, _ := diskFree.Call(uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(&available)),
			uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&free))); ok != 0 && total > 0 && free <= total {
			samples = append(samples, monitor.Sample{Name: "host_disk_percent", Value: 100 * float64(total-free) / float64(total)})
		}
	}
	var idle, system, user uint64
	if ok, _, _ := systemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&system)),
		uintptr(unsafe.Pointer(&user))); ok != 0 {
		return samples, &cpuTicks{total: system + user, idle: idle}
	}
	return samples, nil
}
