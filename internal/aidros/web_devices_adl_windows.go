//go:build windows

package aidros

import (
	"sync"
	"syscall"
	"unsafe"
)

var (
	adlKernel32       = syscall.NewLazyDLL("kernel32.dll")
	adlProcLocalAlloc = adlKernel32.NewProc("LocalAlloc")

	adlDLL                = syscall.NewLazyDLL("atiadlxx.dll")
	adlProcMainCreate     = adlDLL.NewProc("ADL_Main_Control_Create")
	adlProcMainDestroy    = adlDLL.NewProc("ADL_Main_Control_Destroy")
	adlProcNumAdapters    = adlDLL.NewProc("ADL_Adapter_NumberOfAdapters_Get")
	adlProcAdapterInfo    = adlDLL.NewProc("ADL_Adapter_AdapterInfo_Get")
	adlProcMain2Create    = adlDLL.NewProc("ADL2_Main_Control_Create")
	adlProcMain2Destroy   = adlDLL.NewProc("ADL2_Main_Control_Destroy")
	adlProcPMLogStart     = adlDLL.NewProc("ADL2_Adapter_PMLog_Start")
	adlProcQueryPMLogData = adlDLL.NewProc("ADL2_New_QueryPMLogData_Get")
)

const (
	adlVendorAMD      = 1002
	adlPMLogMaxSensor = 256
	adlSensorHotspot  = 27
	adlSensorEdge     = 8
)

func adlMallocCallback(size uintptr) uintptr {
	ret, _, _ := adlProcLocalAlloc.Call(0, size)
	return ret
}

var adlMallocCallbackPtr = sync.OnceValue(func() uintptr {
	return syscall.NewCallback(adlMallocCallback)
})

type adlAdapterInfo struct {
	Size           int32
	AdapterIndex   int32
	UDID           [256]byte
	BusNumber      int32
	DeviceNumber   int32
	FunctionNumber int32
	VendorID       int32
	AdapterName    [256]byte
	DisplayName    [256]byte
	Present        int32
	Exist          int32
	DriverPath     [256]byte
	DriverPathExt  [256]byte
	PNPString      [256]byte
	OSDisplayIndex int32
}

type adlPMLogStartInput struct {
	Sensors    [adlPMLogMaxSensor]uint16
	SampleRate uint32
	Reserved   [15]int32
}

type adlPMLogStartOutput struct {
	LoggingAddress uintptr
	Reserved       [14]int32
}

type adlSingleSensorData struct {
	Supported int32
	Value     int32
}

type adlPMLogDataOutput struct {
	Size    int32
	Sensors [adlPMLogMaxSensor]adlSingleSensorData
}

var adlCallMu sync.Mutex

func adlAMDHotspotTempC() (temp int, ok bool) {
	adlCallMu.Lock()
	defer adlCallMu.Unlock()

	defer func() {
		if recover() != nil {
			temp, ok = 0, false
		}
	}()

	if err := adlDLL.Load(); err != nil {
		return 0, false
	}

	if r, _, _ := adlProcMainCreate.Call(adlMallocCallbackPtr(), 1); int32(r) != 0 {
		return 0, false
	}
	defer adlProcMainDestroy.Call()

	var numAdapters int32
	adlProcNumAdapters.Call(uintptr(unsafe.Pointer(&numAdapters)))
	if numAdapters <= 0 {
		return 0, false
	}
	infos := make([]adlAdapterInfo, numAdapters)
	adlProcAdapterInfo.Call(uintptr(unsafe.Pointer(&infos[0])), uintptr(int(unsafe.Sizeof(adlAdapterInfo{}))*int(numAdapters)))

	candidats := make([]candidatAdl, 0, len(infos))
	for i := range infos {
		candidats = append(candidats, candidatAdl{
			index:      infos[i].AdapterIndex,
			vendeurAMD: infos[i].VendorID == adlVendorAMD,
			present:    infos[i].Present != 0,
			existe:     infos[i].Exist != 0,
		})
	}
	amdIdx, choisi := choixDeLAdaptateurAMD(candidats)
	if !choisi {
		return 0, false
	}

	var ctx uintptr
	if r, _, _ := adlProcMain2Create.Call(adlMallocCallbackPtr(), 1, uintptr(unsafe.Pointer(&ctx))); int32(r) != 0 || ctx == 0 {
		return 0, false
	}
	defer adlProcMain2Destroy.Call(ctx)

	var start adlPMLogStartInput
	start.Sensors[0] = adlSensorHotspot
	start.Sensors[1] = adlSensorEdge
	start.SampleRate = 1000
	var startOut adlPMLogStartOutput
	adlProcPMLogStart.Call(ctx, uintptr(amdIdx), uintptr(unsafe.Pointer(&start)), uintptr(unsafe.Pointer(&startOut)))

	var data adlPMLogDataOutput
	data.Size = int32(unsafe.Sizeof(data))
	if r, _, _ := adlProcQueryPMLogData.Call(ctx, uintptr(amdIdx), uintptr(unsafe.Pointer(&data))); int32(r) != 0 {
		return 0, false
	}
	if hot := data.Sensors[adlSensorHotspot]; hot.Supported != 0 {
		return int(hot.Value), true
	}
	if edge := data.Sensors[adlSensorEdge]; edge.Supported != 0 {
		return int(edge.Value), true
	}
	return 0, false
}
