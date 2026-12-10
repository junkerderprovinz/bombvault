// The VSS bindings in this file are ported from restic's
// internal/fs/vss_windows.go, Copyright (c) 2014 Alexander Neumann
// <alexander@bumpern.de>, under the BSD 2-Clause License in LICENSE-restic.txt.

//nolint:gosec // G103: COM calls pass interface and out pointers as the vtables take them
package diskimage

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type hresult uint32

const (
	sOK                       hresult = 0x00000000
	sFalse                    hresult = 0x00000001
	eAccessDenied             hresult = 0x80070005
	rpcETooLate               hresult = 0x80010119
	vssEBadState              hresult = 0x80042301
	vssEProviderVeto          hresult = 0x80042306
	vssEObjectNotFound        hresult = 0x80042308
	vssEVolumeNotSupported    hresult = 0x8004230C
	vssEUnexpectedProvider    hresult = 0x8004230F
	vssEMaxVolumes            hresult = 0x80042312
	vssEFlushWritesTimeout    hresult = 0x80042313
	vssEHoldWritesTimeout     hresult = 0x80042314
	vssESnapshotSetInProgress hresult = 0x80042316
	vssEMaxSnapshots          hresult = 0x80042317
	vssEInsufficientStorage   hresult = 0x8004231F
	vssEUnselectedVolume      hresult = 0x8004232A
)

var hresultNames = map[hresult]string{
	eAccessDenied:             "E_ACCESSDENIED",
	vssEBadState:              "VSS_E_BAD_STATE",
	vssEProviderVeto:          "VSS_E_PROVIDER_VETO",
	vssEObjectNotFound:        "VSS_E_OBJECT_NOT_FOUND",
	vssEVolumeNotSupported:    "VSS_E_VOLUME_NOT_SUPPORTED",
	vssEUnexpectedProvider:    "VSS_E_UNEXPECTED_PROVIDER_ERROR",
	vssEMaxVolumes:            "VSS_E_MAXIMUM_NUMBER_OF_VOLUMES_REACHED",
	vssEFlushWritesTimeout:    "VSS_E_FLUSH_WRITES_TIMEOUT",
	vssEHoldWritesTimeout:     "VSS_E_HOLD_WRITES_TIMEOUT",
	vssESnapshotSetInProgress: "VSS_E_SNAPSHOT_SET_IN_PROGRESS",
	vssEMaxSnapshots:          "VSS_E_MAXIMUM_NUMBER_OF_SNAPSHOTS_REACHED",
	vssEInsufficientStorage:   "VSS_E_INSUFFICIENT_STORAGE",
	vssEUnselectedVolume:      "VSS_E_UNSELECTED_VOLUME",
}

func (h hresult) Error() string {
	if n, ok := hresultNames[h]; ok {
		return fmt.Sprintf("%s (%#x)", n, uint32(h))
	}
	return fmt.Sprintf("HRESULT %#x", uint32(h))
}

// vssError names the VSS call that failed; errors.Is reaches the HRESULT.
type vssError struct {
	call string
	hr   hresult
}

func (e *vssError) Error() string { return fmt.Sprintf("vss: %s: %v", e.call, e.hr) }
func (e *vssError) Unwrap() error { return e.hr }

func check(call string, r uintptr) error {
	if hresult(r) == sOK {
		return nil
	}
	return &vssError{call: call, hr: hresult(r)}
}

const (
	vssCtxBackup = 0
	vssCtxAll    = 0xffffffff

	vssBtCopy = 5

	vssObjectSnapshotSet = 2
	vssObjectSnapshot    = 3

	vssAsyncPending   = 0x00042309
	vssAsyncFinished  = 0x0004230A
	vssAsyncCancelled = 0x0004230B
)

var (
	iidIVssAsync = windows.GUID{Data1: 0x507c37b4, Data2: 0xcf5b, Data3: 0x4e95, Data4: [8]byte{0xb0, 0xaf, 0x14, 0xeb, 0x97, 0x67, 0x46, 0x7e}}
	// msProvider is the system provider, the one that keeps its changes in
	// shadow storage.
	msProvider = windows.GUID{Data1: 0xb5946137, Data2: 0x7b9f, Data3: 0x4925, Data4: [8]byte{0xaf, 0x80, 0x51, 0xab, 0xd6, 0x0b, 0x20, 0xd5}}

	clsidVssSnapshotMgmt   = windows.GUID{Data1: 0x0b5a2c52, Data2: 0x3eb9, Data3: 0x470a, Data4: [8]byte{0x96, 0xe2, 0x6c, 0x6d, 0x45, 0x70, 0xe4, 0x0f}}
	iidIVssSnapshotMgmt    = windows.GUID{Data1: 0xfa7df749, Data2: 0x66e7, Data3: 0x4986, Data4: [8]byte{0xa2, 0x7f, 0xe2, 0xf0, 0x4a, 0xe5, 0x37, 0x72}}
	iidIVssDiffSnapshotMgt = windows.GUID{Data1: 0x214a0f28, Data2: 0xb737, Data3: 0x4026, Data4: [8]byte{0xb8, 0x47, 0x4f, 0x9e, 0x37, 0xd7, 0x95, 0x29}}
)

var (
	vssapi                   = windows.NewLazySystemDLL("VssApi.dll")
	procCreateVssBackupComps = vssapi.NewProc("CreateVssBackupComponentsInternal")
	procVssFreeSnapshotProps = vssapi.NewProc("VssFreeSnapshotPropertiesInternal")
	ole32                    = windows.NewLazySystemDLL("ole32.dll")
	procCoInitializeSecurity = ole32.NewProc("CoInitializeSecurity")
	procCoCreateInstance     = ole32.NewProc("CoCreateInstance")
)

//nolint:unused // each slot holds the place of the ones after it
type iUnknownVtbl struct {
	queryInterface uintptr
	addRef         uintptr
	release        uintptr
}

type iUnknown struct {
	vtbl *iUnknownVtbl
}

func (u *iUnknown) Release() {
	_, _, _ = syscall.SyscallN(u.vtbl.release, uintptr(unsafe.Pointer(u)))
}

func (u *iUnknown) query(iid *windows.GUID) (*iUnknown, error) {
	var out *iUnknown
	r, _, _ := syscall.SyscallN(u.vtbl.queryInterface, uintptr(unsafe.Pointer(u)),
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if err := check("QueryInterface", r); err != nil {
		return nil, err
	}
	return out, nil
}

//nolint:unused // each slot holds the place of the ones after it
type iVssBackupComponentsVtbl struct {
	iUnknownVtbl
	getWriterComponentsCount      uintptr
	getWriterComponents           uintptr
	initializeForBackup           uintptr
	setBackupState                uintptr
	initializeForRestore          uintptr
	setRestoreState               uintptr
	gatherWriterMetadata          uintptr
	getWriterMetadataCount        uintptr
	getWriterMetadata             uintptr
	freeWriterMetadata            uintptr
	addComponent                  uintptr
	prepareForBackup              uintptr
	abortBackup                   uintptr
	gatherWriterStatus            uintptr
	getWriterStatusCount          uintptr
	freeWriterStatus              uintptr
	getWriterStatus               uintptr
	setBackupSucceeded            uintptr
	setBackupOptions              uintptr
	setSelectedForRestore         uintptr
	setRestoreOptions             uintptr
	setAdditionalRestores         uintptr
	setPreviousBackupStamp        uintptr
	saveAsXML                     uintptr
	backupComplete                uintptr
	addAlternativeLocationMapping uintptr
	addRestoreSubcomponent        uintptr
	setFileRestoreStatus          uintptr
	addNewTarget                  uintptr
	setRangesFilePath             uintptr
	preRestore                    uintptr
	postRestore                   uintptr
	setContext                    uintptr
	startSnapshotSet              uintptr
	addToSnapshotSet              uintptr
	doSnapshotSet                 uintptr
	deleteSnapshots               uintptr
	importSnapshots               uintptr
	breakSnapshotSet              uintptr
	getSnapshotProperties         uintptr
	query                         uintptr
	isVolumeSupported             uintptr
}

type vssComponents struct {
	vtbl *iVssBackupComponentsVtbl
}

func (c *vssComponents) this() uintptr { return uintptr(unsafe.Pointer(c)) }

func (c *vssComponents) Release() { (*iUnknown)(unsafe.Pointer(c)).Release() }

func (c *vssComponents) initializeForBackup() error {
	r, _, _ := syscall.SyscallN(c.vtbl.initializeForBackup, c.this(), 0)
	return check("InitializeForBackup", r)
}

func (c *vssComponents) setContext(ctx uint32) error {
	r, _, _ := syscall.SyscallN(c.vtbl.setContext, c.this(), uintptr(ctx))
	return check("SetContext", r)
}

func (c *vssComponents) setBackupState(backupType uint32) error {
	r, _, _ := syscall.SyscallN(c.vtbl.setBackupState, c.this(), 0, 0, uintptr(backupType), 0)
	return check("SetBackupState", r)
}

func (c *vssComponents) async(call string, fn uintptr) (*vssAsync, error) {
	var out *iUnknown
	r, _, _ := syscall.SyscallN(fn, c.this(), uintptr(unsafe.Pointer(&out)))
	if err := check(call, r); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, fmt.Errorf("vss: %s returned no async object", call)
	}
	defer out.Release()
	a, err := out.query(&iidIVssAsync)
	if err != nil {
		return nil, err
	}
	return (*vssAsync)(unsafe.Pointer(a)), nil
}

func (c *vssComponents) startSnapshotSet() (windows.GUID, error) {
	var id windows.GUID
	r, _, _ := syscall.SyscallN(c.vtbl.startSnapshotSet, c.this(), uintptr(unsafe.Pointer(&id)))
	return id, check("StartSnapshotSet", r)
}

func (c *vssComponents) addToSnapshotSet(volume string) (windows.GUID, error) {
	name, err := windows.UTF16PtrFromString(volume)
	if err != nil {
		return windows.GUID{}, err
	}
	var id windows.GUID
	r, _, _ := syscall.SyscallN(c.vtbl.addToSnapshotSet, c.this(),
		uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&msProvider)), uintptr(unsafe.Pointer(&id)))
	return id, check("AddToSnapshotSet", r)
}

func (c *vssComponents) abortBackup() {
	_, _, _ = syscall.SyscallN(c.vtbl.abortBackup, c.this())
}

// deleteSnapshots deletes a snapshot set or a single snapshot, forced, so a
// snapshot goes even while its volume holds others.
func (c *vssComponents) deleteSnapshots(id windows.GUID, objectType uint32) error {
	var deleted int32
	var failed windows.GUID
	r, _, _ := syscall.SyscallN(c.vtbl.deleteSnapshots, c.this(), uintptr(unsafe.Pointer(&id)),
		uintptr(objectType), 1, uintptr(unsafe.Pointer(&deleted)), uintptr(unsafe.Pointer(&failed)))
	return check("DeleteSnapshots", r)
}

// snapshotProperties is VSS_SNAPSHOT_PROP.
//
//nolint:unused // each slot holds the place of the ones after it
type snapshotProperties struct {
	snapshotID           windows.GUID
	snapshotSetID        windows.GUID
	snapshotsCount       int32
	snapshotDeviceObject *uint16
	originalVolumeName   *uint16
	originatingMachine   *uint16
	serviceMachine       *uint16
	exposedName          *uint16
	exposedPath          *uint16
	providerID           windows.GUID
	snapshotAttributes   int32
	creationTimestamp    int64
	status               int32
}

// snapshotDevice returns the device path of a snapshot.
func (c *vssComponents) snapshotDevice(id windows.GUID) (string, error) {
	var p snapshotProperties
	r, _, _ := syscall.SyscallN(c.vtbl.getSnapshotProperties, c.this(),
		uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&p)))
	if err := check("GetSnapshotProperties", r); err != nil {
		return "", err
	}
	dev := windows.UTF16PtrToString(p.snapshotDeviceObject)
	_, _, _ = procVssFreeSnapshotProps.Call(uintptr(unsafe.Pointer(&p)))
	return dev, nil
}

//nolint:unused // each slot holds the place of the ones after it
type iVssAsyncVtbl struct {
	iUnknownVtbl
	cancel      uintptr
	wait        uintptr
	queryStatus uintptr
}

type vssAsync struct {
	vtbl *iVssAsyncVtbl
}

func (a *vssAsync) this() uintptr { return uintptr(unsafe.Pointer(a)) }

func (a *vssAsync) cancel() { _, _, _ = syscall.SyscallN(a.vtbl.cancel, a.this()) }

// finish waits for the operation until the deadline and releases it.
func (a *vssAsync) finish(call string, deadline time.Time) error {
	defer (*iUnknown)(unsafe.Pointer(a)).Release()
	timeout := time.Until(deadline)
	if timeout <= 0 {
		a.cancel()
		return fmt.Errorf("vss: %s did not finish in time", call)
	}
	ms := min(timeout.Milliseconds(), math.MaxInt32)
	r, _, _ := syscall.SyscallN(a.vtbl.wait, a.this(), uintptr(ms))
	if err := check(call, r); err != nil {
		a.cancel()
		return err
	}
	var state int32
	r, _, _ = syscall.SyscallN(a.vtbl.queryStatus, a.this(), uintptr(unsafe.Pointer(&state)), 0)
	if err := check(call, r); err != nil {
		a.cancel()
		return err
	}
	switch uint32(state) {
	case vssAsyncFinished:
		return nil
	case vssAsyncCancelled:
		return fmt.Errorf("vss: %s was cancelled", call)
	case vssAsyncPending:
		a.cancel()
		return fmt.Errorf("vss: %s did not finish in time", call)
	}
	return &vssError{call: call, hr: hresult(uint32(state))}
}

func (c *vssComponents) run(call string, fn uintptr, deadline time.Time) error {
	a, err := c.async(call, fn)
	if err != nil {
		return err
	}
	return a.finish(call, deadline)
}

// newComponents creates an IVssBackupComponents in the given context. The
// caller runs on the COM thread.
func newComponents(ctx uint32) (*vssComponents, error) {
	if err := procCreateVssBackupComps.Find(); err != nil {
		return nil, fmt.Errorf("vss: %w", err)
	}
	var c *vssComponents
	r, _, _ := procCreateVssBackupComps.Call(uintptr(unsafe.Pointer(&c)))
	if err := check("CreateVssBackupComponents", r); err != nil {
		return nil, err
	}
	if err := c.initializeForBackup(); err != nil {
		c.Release()
		return nil, err
	}
	if err := c.setContext(ctx); err != nil {
		c.Release()
		return nil, err
	}
	return c, nil
}

// comThread runs every COM call on one OS thread that joined the
// multithreaded apartment and never leaves it, so the VSS objects a run holds
// for hours keep a live apartment.
type comThread struct {
	calls chan func()
	err   error
}

var com = startCOM()

func startCOM() *comThread {
	t := &comThread{calls: make(chan func())}
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		t.err = initCOM()
		close(ready)
		for f := range t.calls {
			f()
		}
	}()
	<-ready
	return t
}

func initCOM() error {
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil && !errors.Is(err, syscall.Errno(sFalse)) {
		return fmt.Errorf("vss: CoInitializeEx: %w", err)
	}
	// VSS calls back into the requester, so the process has to take calls at
	// packet privacy. RPC_E_TOO_LATE means something in this process set
	// that up already.
	const authnLevelPktPrivacy, impLevelImpersonate, eoacStaticCloaking = 6, 3, 0x20
	r, _, _ := procCoInitializeSecurity.Call(0, ^uintptr(0), 0, 0,
		authnLevelPktPrivacy, impLevelImpersonate, 0, eoacStaticCloaking, 0)
	if hresult(r) != sOK && hresult(r) != rpcETooLate {
		return check("CoInitializeSecurity", r)
	}
	return nil
}

func (t *comThread) do(f func() error) error {
	if t.err != nil {
		return t.err
	}
	done := make(chan error, 1)
	t.calls <- func() { done <- f() }
	return <-done
}

func coCreate(clsid, iid *windows.GUID) (*iUnknown, error) {
	const clsctxAll = 0x17
	var out *iUnknown
	r, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(clsid)), 0, clsctxAll,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if err := check("CoCreateInstance", r); err != nil {
		return nil, err
	}
	return out, nil
}

// diffArea is one shadow storage association: the volume that takes the
// changes to Volume and how much room they may use. Max is -1 when the room
// is unbounded.
type diffArea struct {
	Volume   string
	Store    string
	Max      int64
	Allocate int64
	Used     int64
}

// mgmtObjectProp is VSS_MGMT_OBJECT_PROP holding a VSS_DIFF_AREA_PROP.
//
//nolint:unused // each slot holds the place of the ones after it
type mgmtObjectProp struct {
	objType  int32
	_        int32
	volume   *uint16
	store    *uint16
	max      int64
	allocate int64
	used     int64
}

// diffAreasFor lists the shadow storage associations of volume. The caller
// runs on the COM thread.
func diffAreasFor(volume string) ([]diffArea, error) {
	unk, err := coCreate(&clsidVssSnapshotMgmt, &iidIVssSnapshotMgmt)
	if err != nil {
		return nil, err
	}
	defer unk.Release()
	//nolint:unused // each slot holds the place of the ones after it
	type mgmtVtbl struct {
		iUnknownVtbl
		getProviderMgmtInterface uintptr
	}
	mgmt := (*struct{ vtbl *mgmtVtbl })(unsafe.Pointer(unk))
	var diff *iUnknown
	r, _, _ := syscall.SyscallN(mgmt.vtbl.getProviderMgmtInterface, uintptr(unsafe.Pointer(unk)),
		uintptr(unsafe.Pointer(&msProvider)), uintptr(unsafe.Pointer(&iidIVssDiffSnapshotMgt)), uintptr(unsafe.Pointer(&diff)))
	if err := check("GetProviderMgmtInterface", r); err != nil {
		return nil, err
	}
	defer diff.Release()
	//nolint:unused // each slot holds the place of the ones after it
	type diffVtbl struct {
		iUnknownVtbl
		addDiffArea                       uintptr
		changeDiffAreaMaximumSize         uintptr
		queryVolumesSupportedForDiffAreas uintptr
		queryDiffAreasForVolume           uintptr
	}
	d := (*struct{ vtbl *diffVtbl })(unsafe.Pointer(diff))
	name, err := windows.UTF16PtrFromString(volume)
	if err != nil {
		return nil, err
	}
	var enum *iUnknown
	r, _, _ = syscall.SyscallN(d.vtbl.queryDiffAreasForVolume, uintptr(unsafe.Pointer(diff)),
		uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&enum)))
	if hresult(r) == sFalse {
		return nil, nil
	}
	if err := check("QueryDiffAreasForVolume", r); err != nil {
		return nil, err
	}
	if enum == nil {
		return nil, nil
	}
	defer enum.Release()
	//nolint:unused // each slot holds the place of the ones after it
	type enumVtbl struct {
		iUnknownVtbl
		next uintptr
	}
	e := (*struct{ vtbl *enumVtbl })(unsafe.Pointer(enum))
	var out []diffArea
	for {
		var p mgmtObjectProp
		var fetched uint32
		r, _, _ := syscall.SyscallN(e.vtbl.next, uintptr(unsafe.Pointer(enum)), 1,
			uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&fetched)))
		if hresult(r) != sOK && hresult(r) != sFalse {
			return out, check("IVssEnumMgmtObject.Next", r)
		}
		if fetched == 0 {
			return out, nil
		}
		out = append(out, diffArea{
			Volume:   windows.UTF16PtrToString(p.volume),
			Store:    windows.UTF16PtrToString(p.store),
			Max:      p.max,
			Allocate: p.allocate,
			Used:     p.used,
		})
		windows.CoTaskMemFree(unsafe.Pointer(p.volume))
		windows.CoTaskMemFree(unsafe.Pointer(p.store))
	}
}
