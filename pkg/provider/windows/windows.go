//go:build windows

package windows

import (
	"context"
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"github.com/sourabh-khot65/roamr/pkg/model"
	"github.com/sourabh-khot65/roamr/pkg/provider/internal/sys"
)

// --- wlanapi.dll bindings -------------------------------------------------
//
// Loaded lazily so importing this package has no cost until a call is made.
// Every Wlan* function returns a DWORD (0 == ERROR_SUCCESS); out-params return
// heap memory that must be released with WlanFreeMemory. See
// docs/adr/0004-windows-native-wifi-api.md.
//
// Calls use (*LazyProc).Call with uintptr(unsafe.Pointer(&x)) arguments. The
// formal unsafe.Pointer keepalive rule is specified for the syscall assembly
// entry points; with Call the referenced locals stay live because they are read
// after the call returns, and Go's collector does not move heap objects — so
// this is safe under the current runtime. If Go ever adopts a moving collector,
// these sites must switch to syscall.SyscallN(proc.Addr(), …) with the pointer
// conversions inline in the call.

var (
	wlanapi                   = syscall.NewLazyDLL("wlanapi.dll")
	procWlanOpenHandle        = wlanapi.NewProc("WlanOpenHandle")
	procWlanCloseHandle       = wlanapi.NewProc("WlanCloseHandle")
	procWlanEnumInterfaces    = wlanapi.NewProc("WlanEnumInterfaces")
	procWlanScan              = wlanapi.NewProc("WlanScan")
	procWlanGetNetworkBssList = wlanapi.NewProc("WlanGetNetworkBssList")
	procWlanGetProfileList    = wlanapi.NewProc("WlanGetProfileList")
	procWlanQueryInterface    = wlanapi.NewProc("WlanQueryInterface")
	procWlanFreeMemory        = wlanapi.NewProc("WlanFreeMemory")
)

const (
	wlanClientVersion       = 2 // Vista+ struct layouts
	dot11BSSTypeAny         = 3
	interfaceStateConnected = 1
	opcodeCurrentConnection = 7
	scanWait                = 4 * time.Second // Windows logo requirement: scan completes in ≤4s
	errorInvalidState       = 5023            // ERROR_INVALID_STATE: interface not connected
)

// --- C struct layouts (64-bit; amd64 and arm64 share the LLP64 layout). Field
// order and padding mirror the Windows SDK headers exactly; see ADR-0004 and
// the verified layout notes. ---

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type dot11SSID struct {
	Length uint32
	SSID   [32]byte
}

func (s dot11SSID) string() string {
	n := s.Length
	if n > 32 {
		n = 32
	}
	return string(s.SSID[:n])
}

type wlanInterfaceInfo struct {
	InterfaceGUID guid
	Description   [256]uint16
	State         uint32
}

type wlanInterfaceInfoList struct {
	NumberOfItems uint32
	Index         uint32
	InterfaceInfo [1]wlanInterfaceInfo
}

type wlanRateSet struct {
	RateSetLength uint32
	RateSet       [126]uint16
}

// wlanBSSEntry mirrors WLAN_BSS_ENTRY. The x64 padding (2 bytes after the MAC,
// then alignment up to the 8-byte ullTimestamp) is produced naturally by Go's
// field alignment given this exact field order — do not reorder.
type wlanBSSEntry struct {
	SSID              dot11SSID
	PhyID             uint32
	BSSID             [6]byte
	BSSType           uint32
	BSSPhyType        uint32
	RSSI              int32 // dBm, signed
	LinkQuality       uint32
	InRegDomain       uint8
	BeaconPeriod      uint16
	Timestamp         uint64
	HostTimestamp     uint64
	CapabilityInfo    uint16
	ChCenterFrequency uint32 // kHz
	RateSet           wlanRateSet
	IeOffset          uint32
	IeSize            uint32
}

type wlanBSSList struct {
	TotalSize     uint32
	NumberOfItems uint32
	Entries       [1]wlanBSSEntry
}

type wlanProfileInfo struct {
	ProfileName [256]uint16
	Flags       uint32
}

type wlanProfileInfoList struct {
	NumberOfItems uint32
	Index         uint32
	ProfileInfo   [1]wlanProfileInfo
}

type wlanAssociationAttributes struct {
	SSID          dot11SSID
	BSSType       uint32
	BSSID         [6]byte
	PhyType       uint32
	PhyIndex      uint32
	SignalQuality uint32
	RxRate        uint32
	TxRate        uint32
}

type wlanSecurityAttributes struct {
	SecurityEnabled int32
	OneXEnabled     int32
	AuthAlgorithm   uint32
	CipherAlgorithm uint32
}

type wlanConnectionAttributes struct {
	State                 uint32
	ConnectionMode        uint32
	ProfileName           [256]uint16
	AssociationAttributes wlanAssociationAttributes
	SecurityAttributes    wlanSecurityAttributes
}

// Compile-time layout assertions. These are constant expressions evaluated when
// the package is built for Windows: if a struct's size or a field's offset
// drifts from the documented C ABI (64-bit), the difference becomes a negative
// uintptr constant and the build fails here rather than corrupting reads at
// runtime — the check the missing on-hardware test cannot provide.
const (
	_ = unsafe.Sizeof(wlanBSSEntry{}) - 360
	_ = 360 - unsafe.Sizeof(wlanBSSEntry{})
	_ = unsafe.Offsetof(wlanBSSEntry{}.BSSPhyType) - 52
	_ = 52 - unsafe.Offsetof(wlanBSSEntry{}.BSSPhyType)
	_ = unsafe.Offsetof(wlanBSSEntry{}.RSSI) - 56
	_ = 56 - unsafe.Offsetof(wlanBSSEntry{}.RSSI)
	_ = unsafe.Offsetof(wlanBSSEntry{}.ChCenterFrequency) - 92
	_ = 92 - unsafe.Offsetof(wlanBSSEntry{}.ChCenterFrequency)

	_ = unsafe.Sizeof(wlanAssociationAttributes{}) - 68
	_ = 68 - unsafe.Sizeof(wlanAssociationAttributes{})
	_ = unsafe.Offsetof(wlanAssociationAttributes{}.PhyType) - 48
	_ = 48 - unsafe.Offsetof(wlanAssociationAttributes{}.PhyType)

	_ = unsafe.Sizeof(wlanConnectionAttributes{}) - 604
	_ = 604 - unsafe.Sizeof(wlanConnectionAttributes{})
	_ = unsafe.Offsetof(wlanConnectionAttributes{}.AssociationAttributes) - 520
	_ = 520 - unsafe.Offsetof(wlanConnectionAttributes{}.AssociationAttributes)

	_ = unsafe.Sizeof(wlanInterfaceInfo{}) - 532
	_ = 532 - unsafe.Sizeof(wlanInterfaceInfo{})
	_ = unsafe.Sizeof(wlanProfileInfo{}) - 516
	_ = 516 - unsafe.Sizeof(wlanProfileInfo{})

	// The flexible-array list headers: their first element must sit at offset 8
	// (two uint32s), since entries are read via &list.Entries[0] + i*size.
	_ = unsafe.Offsetof(wlanBSSList{}.Entries) - 8
	_ = 8 - unsafe.Offsetof(wlanBSSList{}.Entries)
	_ = unsafe.Offsetof(wlanProfileInfoList{}.ProfileInfo) - 8
	_ = 8 - unsafe.Offsetof(wlanProfileInfoList{}.ProfileInfo)
	_ = unsafe.Offsetof(wlanInterfaceInfoList{}.InterfaceInfo) - 8
	_ = 8 - unsafe.Offsetof(wlanInterfaceInfoList{}.InterfaceInfo)
)

// wlanErr turns a Wlan* DWORD return into an error (0 == success).
func wlanErr(name string, ret uintptr) error {
	if ret != 0 {
		return fmt.Errorf("%s: WLAN error %d", name, ret)
	}
	return nil
}

// Provider implements provider.NetworkProvider on Windows via wlanapi.dll. The
// sys.Runner is used only for the gateway/ping shell-outs (the WLAN API has no
// latency signal); all WiFi data comes from the native API.
type Provider struct {
	run sys.Runner
}

func New() *Provider { return &Provider{run: sys.Exec{}} }

// newWithRunner injects a Runner for testing the ping/gateway path.
func newWithRunner(r sys.Runner) *Provider { return &Provider{run: r} }

// open opens a WLAN client handle. The caller must closeHandle it.
func open() (syscall.Handle, error) {
	var negotiated uint32
	var h syscall.Handle
	ret, _, _ := procWlanOpenHandle.Call(
		uintptr(wlanClientVersion), 0,
		uintptr(unsafe.Pointer(&negotiated)),
		uintptr(unsafe.Pointer(&h)))
	if err := wlanErr("WlanOpenHandle", ret); err != nil {
		return 0, err
	}
	return h, nil
}

func closeHandle(h syscall.Handle) {
	procWlanCloseHandle.Call(uintptr(h), 0)
}

func freeMemory(p unsafe.Pointer) {
	procWlanFreeMemory.Call(uintptr(p))
}

// firstInterface returns the GUID of the first WLAN interface on the system.
func firstInterface(h syscall.Handle) (guid, error) {
	var list *wlanInterfaceInfoList
	ret, _, _ := procWlanEnumInterfaces.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&list)))
	if err := wlanErr("WlanEnumInterfaces", ret); err != nil {
		return guid{}, err
	}
	defer freeMemory(unsafe.Pointer(list))
	if list.NumberOfItems == 0 {
		return guid{}, fmt.Errorf("no WLAN interface present")
	}
	return list.InterfaceInfo[0].InterfaceGUID, nil
}

// bssList reads the current network BSS list for iface into Networks. It does
// not force a scan; callers that want fresh data call WlanScan first.
func bssList(h syscall.Handle, iface guid) ([]model.Network, error) {
	var list *wlanBSSList
	ret, _, _ := procWlanGetNetworkBssList.Call(
		uintptr(h), uintptr(unsafe.Pointer(&iface)),
		0,                        // pDot11Ssid = NULL -> all SSIDs
		uintptr(dot11BSSTypeAny), // dot11BssType
		0,                        // bSecurityEnabled = FALSE (ignored when SSID is NULL)
		0,                        // pReserved
		uintptr(unsafe.Pointer(&list)))
	if err := wlanErr("WlanGetNetworkBssList", ret); err != nil {
		return nil, err
	}
	defer freeMemory(unsafe.Pointer(list))

	nets := make([]model.Network, 0, list.NumberOfItems)
	base := unsafe.Pointer(&list.Entries[0])
	size := unsafe.Sizeof(wlanBSSEntry{})
	for i := uint32(0); i < list.NumberOfItems; i++ {
		e := (*wlanBSSEntry)(unsafe.Add(base, uintptr(i)*size))
		band, ch := freqToBandChannel(e.ChCenterFrequency)
		nets = append(nets, model.Network{
			SSID:     e.SSID.string(),
			BSSID:    macString(e.BSSID),
			RSSI:     int(e.RSSI),
			Band:     band,
			Channel:  ch,
			PHYMode:  phyTypeToString(e.BSSPhyType),
			Security: bssSecurity(e.CapabilityInfo),
		})
	}
	return nets, nil
}

func (p *Provider) Scan(ctx context.Context) ([]model.Network, error) {
	h, err := open()
	if err != nil {
		return nil, err
	}
	defer closeHandle(h)
	iface, err := firstInterface(h)
	if err != nil {
		return nil, err
	}
	// Force a fresh scan, then give the driver up to scanWait to complete it
	// before reading the results. (A notification-based early exit is a possible
	// future refinement; the fixed wait is simpler and within the 4s guarantee.)
	// A WlanScan failure is non-fatal: we fall through and return whatever the
	// driver last cached rather than failing the whole ranking — stale beats no
	// data. The freshness caveat is documented in Capabilities().Notes.
	if ret, _, _ := procWlanScan.Call(uintptr(h), uintptr(unsafe.Pointer(&iface)), 0, 0, 0); ret == 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(scanWait):
		}
	}
	if err := ctx.Err(); err != nil { // bail before the blocking, uncancellable read
		return nil, err
	}
	return bssList(h, iface)
}

func (p *Provider) KnownNetworks(ctx context.Context) ([]model.SavedNetwork, error) {
	h, err := open()
	if err != nil {
		return nil, err
	}
	defer closeHandle(h)
	iface, err := firstInterface(h)
	if err != nil {
		return nil, err
	}
	var list *wlanProfileInfoList
	ret, _, _ := procWlanGetProfileList.Call(
		uintptr(h), uintptr(unsafe.Pointer(&iface)), 0, uintptr(unsafe.Pointer(&list)))
	if err := wlanErr("WlanGetProfileList", ret); err != nil {
		return nil, err
	}
	defer freeMemory(unsafe.Pointer(list))

	saved := make([]model.SavedNetwork, 0, list.NumberOfItems)
	base := unsafe.Pointer(&list.ProfileInfo[0])
	size := unsafe.Sizeof(wlanProfileInfo{})
	for i := uint32(0); i < list.NumberOfItems; i++ {
		pi := (*wlanProfileInfo)(unsafe.Add(base, uintptr(i)*size))
		// For a Wi-Fi profile the profile name is the SSID.
		saved = append(saved, model.SavedNetwork{SSID: syscall.UTF16ToString(pi.ProfileName[:])})
	}
	return saved, nil
}

func (p *Provider) Current(ctx context.Context) (*model.Network, error) {
	h, err := open()
	if err != nil {
		return nil, err
	}
	defer closeHandle(h)
	iface, err := firstInterface(h)
	if err != nil {
		return nil, err
	}

	var dataSize uint32
	var data *wlanConnectionAttributes
	ret, _, _ := procWlanQueryInterface.Call(
		uintptr(h), uintptr(unsafe.Pointer(&iface)),
		uintptr(opcodeCurrentConnection), 0,
		uintptr(unsafe.Pointer(&dataSize)),
		uintptr(unsafe.Pointer(&data)), 0)
	if ret != 0 {
		// A disconnected interface surfaces as ERROR_INVALID_STATE from this
		// opcode — the expected "not connected" case, reported as nil. Any other
		// failure (bad handle, radio off, out of memory) is a real error we
		// propagate rather than mislabel as disconnected. (The engine calls
		// Current best-effort and treats a nil result as disconnected; the error
		// path matters for `roamr current`, which surfaces it.)
		if ret == errorInvalidState {
			return nil, nil
		}
		return nil, wlanErr("WlanQueryInterface", ret)
	}
	defer freeMemory(unsafe.Pointer(data))
	if data.State != interfaceStateConnected {
		return nil, nil
	}

	assoc := data.AssociationAttributes
	cur := model.Network{
		SSID:     assoc.SSID.string(),
		BSSID:    macString(assoc.BSSID),
		RSSI:     signalQualityToRSSI(assoc.SignalQuality),
		PHYMode:  phyTypeToString(assoc.PhyType),
		Security: authAlgToSecurity(data.SecurityAttributes.AuthAlgorithm),
		Current:  true,
	}
	// Enrich band/channel (absent from the connection attributes) by matching the
	// current BSSID in the cached BSS list.
	if nets, err := bssList(h, iface); err == nil {
		for _, n := range nets {
			if n.BSSID == cur.BSSID {
				cur.Band, cur.Channel = n.Band, n.Channel
				if n.RSSI != 0 {
					cur.RSSI = n.RSSI // real dBm beats the quality-derived estimate
				}
				break
			}
		}
	}
	// Latency/jitter via a gateway ping (the WLAN API has no latency signal).
	if gw := p.gateway(ctx); gw != "" {
		if avg, jitter, err := p.pingStats(ctx, gw); err == nil {
			cur.LatencyMS, cur.JitterMS = avg, jitter
		}
	}
	return &cur, nil
}

// gateway returns the default-route gateway IP to ping for link quality.
func (p *Provider) gateway(ctx context.Context) string {
	out, err := p.run.Run(ctx, "route", "print", "-4")
	if err != nil {
		return ""
	}
	return parseDefaultRoute(string(out))
}

// pingStats sends 5 echoes and returns average latency and jitter. ping's exit
// status is ignored: it is non-zero on packet loss, but the per-reply lines are
// still printed and usable.
func (p *Provider) pingStats(ctx context.Context, host string) (avg, jitter float64, err error) {
	out, _ := p.run.Run(ctx, "ping", "-n", "5", "-w", "1000", host)
	return parsePing(string(out))
}

func (p *Provider) Capabilities() model.Capabilities { return caps() }
