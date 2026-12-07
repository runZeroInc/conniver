//go:build linux

/**
 * Copyright (c) 2022, Xerra Earth Observation Institute
 * See LICENSE.TXT in the root directory of this source tree.
 */

package tcpinfo

import (
	"fmt"
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/runZeroInc/conniver/pkg/kernel"
)

const (
	minKernel      int = 6
	minKernelMajor int = 7
	minKernelMinor int = 0
)

func TestGetTCPInfo_LiveSocket(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live network test in short mode")
	}

	conn, err := net.DialTimeout("tcp", "1.1.1.1:443", 5*time.Second)
	if err != nil {
		t.Skipf("skipping: cannot reach 1.1.1.1:443: %v", err)
	}
	defer conn.Close()

	tcpConn := conn.(*net.TCPConn)
	rawConn, err := tcpConn.SyscallConn()
	if err != nil {
		t.Fatalf("SyscallConn: %v", err)
	}

	var sysInfo *SysInfo
	var infoErr error
	if err := rawConn.Control(func(fd uintptr) {
		sysInfo, infoErr = GetTCPInfo(fd)
	}); err != nil {
		t.Fatalf("Control: %v", err)
	}
	if infoErr != nil {
		t.Fatalf("GetTCPInfo: %v", infoErr)
	}
	if sysInfo == nil {
		t.Fatal("GetTCPInfo returned nil SysInfo")
	}

	t.Logf("SysInfo: %+v", sysInfo)

	if sysInfo.StateName != "ESTABLISHED" {
		t.Errorf("StateName = %q, want ESTABLISHED", sysInfo.StateName)
	}
	if sysInfo.RTT == 0 {
		t.Error("RTT = 0, want > 0")
	}
	if sysInfo.TxMSS == 0 {
		t.Error("TxMSS = 0, want > 0")
	}

	// Verify ToInfo round-trips the key fields correctly.
	info := sysInfo.ToInfo()
	if info == nil {
		t.Fatal("ToInfo returned nil")
	}
	if info.RTT != sysInfo.RTT {
		t.Errorf("Info.RTT = %v, want %v", info.RTT, sysInfo.RTT)
	}
	if info.Sys != sysInfo {
		t.Error("Info.Sys does not point to the original SysInfo")
	}
}

// packBitfields packs bitfield0 and bitfield1 in the order Unpack reads them on this host.
func packBitfields(txScale, rxScale uint8, appLimited bool, tfoFail uint8) (b0, b1 uint8) {
	var al uint8
	if appLimited {
		al = 1
	}
	if nativeIsBigEndian {
		return txScale<<4 | rxScale&0x0f, al<<7 | (tfoFail&0x3)<<5
	}
	return rxScale<<4 | txScale&0x0f, (tfoFail&0x3)<<1 | al
}

func TestRawTCPInfo_Unpack(t *testing.T) {
	type fields struct {
		kernel                 kernel.VersionInfo
		TxWindowScale          uint8
		RxWindowScale          uint8
		DeliveryRateAppLimited NullableBool
		FastOpenClientFail     NullableUint8
	}

	baseDesire := SysInfo{
		DeliveryRateAppLimited: NullableBool{Valid: true},
		FastOpenClientFail:     NullableUint8{Valid: true},
		PacingRate:             NullableUint64{Valid: true},
		MaxPacingRate:          NullableUint64{Valid: true},
		BytesAcked:             NullableUint64{Valid: true},
		BytesReceived:          NullableUint64{Valid: true},
		SegsOut:                NullableUint32{Valid: true},
		SegsIn:                 NullableUint32{Valid: true},
		NotSentBytes:           NullableUint32{Valid: true},
		MinRTT:                 NullableDuration{Valid: true},
		DataSegsIn:             NullableUint32{Valid: true},
		DataSegsOut:            NullableUint32{Valid: true},
		DeliveryRate:           NullableUint64{Valid: true},
		BusyTime:               NullableUint64{Valid: true},
		RxWindowLimited:        NullableUint64{Valid: true},
		TxBufferLimited:        NullableUint64{Valid: true},
		Delivered:              NullableUint32{Valid: true},
		DeliveredCE:            NullableUint32{Valid: true},
		BytesSent:              NullableUint64{Valid: true},
		BytesRetrans:           NullableUint64{Valid: true},
		DSACKDups:              NullableUint32{Valid: true},
		ReordSeen:              NullableUint32{Valid: true},
		RxOutOfOrder:           NullableUint32{Valid: true},
		TxWindow:               NullableUint32{Valid: true},
		RxWindow:               NullableUint32{Valid: true},
		Rehash:                 NullableUint32{Valid: true},
		TotalRTO:               NullableUint16{Valid: true},
		TotalRTORecoveries:     NullableUint16{Valid: true},
		TotalRTOTime:           NullableUint32{Valid: true},
	}

	wantDeliveryRateAppLimited := baseDesire
	wantDeliveryRateAppLimited.DeliveryRateAppLimited.Value = true

	wanFastOpenClientFail0 := baseDesire

	wanFastOpenClientFail1 := baseDesire
	wanFastOpenClientFail1.FastOpenClientFail.Value = 1

	wanFastOpenClientFail2 := baseDesire
	wanFastOpenClientFail2.FastOpenClientFail.Value = 2

	wantSndWScale1 := baseDesire
	wantSndWScale1.TxWindowScale = 1

	wantRcvWScale1 := baseDesire
	wantRcvWScale1.RxWindowScale = 1

	wantSndWScaleF := baseDesire
	wantSndWScaleF.TxWindowScale = 0xf

	wantRcvWScaleF := baseDesire
	wantRcvWScaleF.RxWindowScale = 0xf

	tests := []struct {
		name   string
		fields fields
		want   *SysInfo
	}{
		{
			name: "zeros",
			fields: fields{
				kernel:                 kernel.VersionInfo{Kernel: minKernel, Major: minKernelMajor, Minor: minKernelMinor},
				TxWindowScale:          0,
				RxWindowScale:          0,
				DeliveryRateAppLimited: NullableBool{},
				FastOpenClientFail:     NullableUint8{},
			},
			want: &baseDesire,
		},
		{
			name: "SndWScale1",
			fields: fields{
				kernel:                 kernel.VersionInfo{Kernel: minKernel, Major: minKernelMajor, Minor: minKernelMinor},
				TxWindowScale:          1,
				RxWindowScale:          0,
				DeliveryRateAppLimited: NullableBool{Valid: true, Value: false},
				FastOpenClientFail:     NullableUint8{Valid: true, Value: 0},
			},
			want: &wantSndWScale1,
		},
		{
			name: "RcvWScale1",
			fields: fields{
				kernel:                 kernel.VersionInfo{Kernel: minKernel, Major: minKernelMajor, Minor: minKernelMinor},
				TxWindowScale:          0,
				RxWindowScale:          1,
				DeliveryRateAppLimited: NullableBool{Valid: true, Value: false},
				FastOpenClientFail:     NullableUint8{Valid: true, Value: 0},
			},
			want: &wantRcvWScale1,
		},
		{
			name: "SndWScaleF",
			fields: fields{
				kernel:                 kernel.VersionInfo{Kernel: minKernel, Major: minKernelMajor, Minor: minKernelMinor},
				TxWindowScale:          0xf,
				RxWindowScale:          0,
				DeliveryRateAppLimited: NullableBool{Valid: true, Value: false},
				FastOpenClientFail:     NullableUint8{Valid: true, Value: 0},
			},
			want: &wantSndWScaleF,
		},
		{
			name: "RcvWScaleF",
			fields: fields{
				kernel:                 kernel.VersionInfo{Kernel: minKernel, Major: minKernelMajor, Minor: minKernelMinor},
				TxWindowScale:          0,
				RxWindowScale:          0xf,
				DeliveryRateAppLimited: NullableBool{Valid: true, Value: false},
				FastOpenClientFail:     NullableUint8{Valid: true, Value: 0},
			},
			want: &wantRcvWScaleF,
		},
		{
			name: "DeliveryRateAppLimited",
			fields: fields{
				kernel:                 kernel.VersionInfo{Kernel: minKernel, Major: minKernelMajor, Minor: minKernelMinor},
				TxWindowScale:          0,
				RxWindowScale:          0,
				DeliveryRateAppLimited: NullableBool{Valid: true, Value: true},
				FastOpenClientFail:     NullableUint8{Valid: true, Value: 0},
			},
			want: &wantDeliveryRateAppLimited,
		},
		{
			name: "FastOpenClientFail0",
			fields: fields{
				kernel:                 kernel.VersionInfo{Kernel: minKernel, Major: minKernelMajor, Minor: minKernelMinor},
				TxWindowScale:          0,
				RxWindowScale:          0,
				DeliveryRateAppLimited: NullableBool{Valid: true, Value: false},
				FastOpenClientFail:     NullableUint8{Valid: true, Value: 0},
			},
			want: &wanFastOpenClientFail0,
		},
		{
			name: "FastOpenClientFail0",
			fields: fields{
				kernel:                 kernel.VersionInfo{Kernel: minKernel, Major: minKernelMajor, Minor: minKernelMinor},
				TxWindowScale:          0,
				RxWindowScale:          0,
				DeliveryRateAppLimited: NullableBool{Valid: true, Value: false},
				FastOpenClientFail:     NullableUint8{Valid: true, Value: 1},
			},
			want: &wanFastOpenClientFail1,
		},
		{
			name: "FastOpenClientFail2",
			fields: fields{
				kernel:                 kernel.VersionInfo{Kernel: minKernel, Major: minKernelMajor, Minor: minKernelMinor},
				TxWindowScale:          0,
				RxWindowScale:          0,
				DeliveryRateAppLimited: NullableBool{Valid: true, Value: false},
				FastOpenClientFail:     NullableUint8{Valid: true, Value: 2},
			},
			want: &wanFastOpenClientFail2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var raw RawTCPInfo
			linuxKernelVersion = &tt.fields.kernel
			adaptToKernelVersion()
			raw.bitfield0, raw.bitfield1 = packBitfields(tt.fields.TxWindowScale, tt.fields.RxWindowScale,
				tt.fields.DeliveryRateAppLimited.Value, tt.fields.FastOpenClientFail.Value)
			if got := raw.Unpack(); !reflect.DeepEqual(got, tt.want) {
				for n, s := range tcpInfoSizes {
					fmt.Printf("%d tcpIntoSize = %#v | %v\n", n, s.Version, *s.Flag)
				}

				t.Errorf("For %s Unpack():\n\t got = %#v\n\twant = %#v", tt.name, got, tt.want)
			}
		})
	}
}

func TestRawTCPInfo_UnpackLastDataUnits(t *testing.T) {
	linuxKernelVersion = &kernel.VersionInfo{Kernel: minKernel, Major: minKernelMajor, Minor: minKernelMinor}
	adaptToKernelVersion()

	// tcpi_last_data_* are kernel milliseconds; rtt is genuinely microseconds
	raw := RawTCPInfo{
		last_data_sent: 2000,
		last_data_recv: 2000,
		last_ack_recv:  2000,
		rtt:            2000,
	}

	got := raw.Unpack()
	if got.LastRxAt != 2*time.Second {
		t.Errorf("LastRxAt = %v, want %v", got.LastRxAt, 2*time.Second)
	}
	if got.LastTxAt != 2*time.Second {
		t.Errorf("LastTxAt = %v, want %v", got.LastTxAt, 2*time.Second)
	}
	if got.LastRxAckAt != 2*time.Second {
		t.Errorf("LastRxAckAt = %v, want %v", got.LastRxAckAt, 2*time.Second)
	}
	if got.RTT != 2*time.Millisecond {
		t.Errorf("RTT = %v, want %v", got.RTT, 2*time.Millisecond)
	}
}

func TestRawTCPInfo_UnpackWindowScaleOptions(t *testing.T) {
	linuxKernelVersion = &kernel.VersionInfo{Kernel: minKernel, Major: minKernelMajor, Minor: minKernelMinor}
	adaptToKernelVersion()

	raw := RawTCPInfo{
		options: TCPI_OPT_WSCALE,
		snd_wnd: 12345,
		rcv_wnd: 67890,
	}
	raw.bitfield0, raw.bitfield1 = packBitfields(5, 7, false, 0)

	got := raw.Unpack()
	if len(got.TxOptions) != 1 {
		t.Fatalf("TxOptions length = %d, want 1", len(got.TxOptions))
	}
	if got.TxOptions[0].Kind != tcpOptionsMap[TCPI_OPT_WSCALE] {
		t.Fatalf("TxOptions[0].Kind = %q, want %q", got.TxOptions[0].Kind, tcpOptionsMap[TCPI_OPT_WSCALE])
	}
	if got.TxOptions[0].Value != 5 {
		t.Fatalf("TxOptions[0].Value = %d, want 5", got.TxOptions[0].Value)
	}

	if len(got.RxOptions) != 1 {
		t.Fatalf("RxOptions length = %d, want 1", len(got.RxOptions))
	}
	if got.RxOptions[0].Kind != tcpOptionsMap[TCPI_OPT_WSCALE] {
		t.Fatalf("RxOptions[0].Kind = %q, want %q", got.RxOptions[0].Kind, tcpOptionsMap[TCPI_OPT_WSCALE])
	}
	if got.RxOptions[0].Value != 7 {
		t.Fatalf("RxOptions[0].Value = %d, want 7", got.RxOptions[0].Value)
	}
}
