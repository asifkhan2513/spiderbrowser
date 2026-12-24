package browser

import (
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows reports a private working set on recent Windows builds. Sum the
// host and its own WebView2 children, never double-counting shared DLL pages.
// Sample only on request. A shared renderer cannot give accurate per-tab RAM.
func memoryMiB() int {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	children := make(map[uint32][]uint32)
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "msedgewebview2.exe") {
			children[entry.ParentProcessID] = append(children[entry.ParentProcessID], entry.ProcessID)
		}
	}
	getMemory := windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
	var total uintptr
	queue := []uint32{uint32(os.Getpid())}
	for len(queue) > 0 {
		id := queue[0]
		queue = append(queue[1:], children[id]...)
		delete(children, id)
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, id)
		if err != nil {
			continue
		}
		// PROCESS_MEMORY_COUNTERS_EX2. On older systems the final fields remain zero.
		var m struct {
			Size, Faults                                                                                       uint32
			PeakWS, WS, PeakPaged, Paged, PeakNonPaged, NonPaged, Pages, PeakPages, Private, PrivateWS, Shared uintptr
		}
		m.Size = uint32(unsafe.Sizeof(m))
		ok, _, _ := getMemory.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.Size))
		windows.CloseHandle(h)
		if ok != 0 {
			total += m.PrivateWS
		}
	}
	return int((total + 524288) / 1048576)
}
