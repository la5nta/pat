// Copyright 2016 Martin Hebnes Pedersen (LA5NTA). All rights reserved.
// Use of this source code is governed by the MIT-license that can be
// found in the LICENSE file.

package app

import (
	"context"
	"log"
	"net"
	"strings"
	"time"

	"github.com/la5nta/pat/cfg"
	"github.com/la5nta/wl2k-go/rigcontrol/hamlib"
	"github.com/la5nta/wl2k-go/transport/ardop"
	"github.com/la5nta/wl2k-go/transport/ax25"
	"github.com/la5nta/wl2k-go/transport/ax25/agwpe"
	ax25kiss "github.com/la5nta/wl2k-go/transport/ax25/kiss"
)

func (a *App) Unlisten(param string) {
	methods := strings.FieldsFunc(param, SplitFunc)
	for _, method := range methods {
		ok, err := a.listenHub.Disable(method)
		if err != nil {
			log.Printf("Unable to close %s listener: %s", method, err)
		} else if !ok {
			log.Printf("No active %s listener, ignoring.\n", method)
		}
	}
}

func (a *App) Listen(listenStr string) {
	methods := strings.FieldsFunc(listenStr, SplitFunc)
	for _, method := range methods {
		// Rewrite the generic ax25:// scheme to use a specified AX.25 engine.
		if method == MethodAX25 {
			method = a.defaultAX25Method()
		}
		if method == MethodPactor {
			method = a.defaultPactorMethod()
		}

		switch strings.ToLower(method) {
		case MethodArdop:
			a.listenHub.Enable(&ARDOPListener{a: a})
		case MethodTelnet:
			a.listenHub.Enable(TelnetListener{a})
		case MethodAX25AGWPE:
			a.listenHub.Enable(&AX25AGWPEListener{a: a})
		case MethodAX25KISS:
			a.listenHub.Enable(&AX25KISSListener{a: a})
		case MethodAX25Linux:
			a.listenHub.Enable(&AX25LinuxListener{a, nil})
		case MethodVaraFM:
			a.listenHub.Enable(VaraFMListener{a})
		case MethodVaraHF:
			a.listenHub.Enable(VaraHFListener{a})
		case MethodPactorPTB:
			a.listenHub.Enable(PTBListener{a})
		case MethodRatchet:
			a.listenHub.Enable(RatchetListener{a})
		case MethodMercury:
			a.listenHub.Enable(MercuryListener{a})
		case MethodAX25SerialTNC, MethodSerialTNCDeprecated, MethodPactorSerial:
			log.Printf("%s listen not implemented, ignoring.", method)
		default:
			log.Printf("'%s' is not a valid listen method", method)
			return
		}
	}
	log.Printf("Listening for incoming traffic on %s...", listenStr)
}

type AX25LinuxListener struct {
	a interface {
		Options() Options
		Config() cfg.Config
		listenModem(string) (Modem, net.Listener, error)
	}

	stopBeacon func()
}

func (l *AX25LinuxListener) Init() (net.Listener, error) {
	_, ln, err := l.a.listenModem(MethodAX25Linux)
	return ln, err
}

func (l *AX25LinuxListener) BeaconStart() error {
	interval := time.Duration(l.a.Config().AX25.Beacon.Every) * time.Second
	if interval <= 0 {
		return nil
	}
	b, err := ax25.NewAX25Beacon(l.a.Config().AX25Linux.Port, l.a.Options().MyCall, l.a.Config().AX25.Beacon.Destination, l.a.Config().AX25.Beacon.Message)
	if err != nil {
		return err
	}
	l.stopBeacon = doEvery(interval, func() {
		if err := b.Now(); err != nil {
			log.Printf("%s beacon failed: %s", l.Name(), err)
			l.stopBeacon()
		}
	})
	return nil
}

func (l *AX25LinuxListener) BeaconStop() {
	if l.stopBeacon != nil {
		l.stopBeacon()
	}
}

func (l *AX25LinuxListener) CurrentFreq() (Frequency, bool) { return 0, false }
func (l *AX25LinuxListener) Name() string                   { return MethodAX25Linux }

type ARDOPListener struct {
	a interface {
		listenModem(string) (Modem, net.Listener, error)
		VFOForRig(string) (hamlib.VFO, bool)
		Config() cfg.Config
	}

	tnc        *ardop.TNC
	stopBeacon func()
}

func (l ARDOPListener) Name() string { return MethodArdop }
func (l *ARDOPListener) Init() (net.Listener, error) {
	m, ln, err := l.a.listenModem(MethodArdop)
	if err != nil {
		return nil, err
	}
	l.tnc = m.(*ardop.TNC)
	return ln, nil
}

func (l ARDOPListener) CurrentFreq() (Frequency, bool) {
	if rig, ok := l.a.VFOForRig(l.a.Config().Ardop.Rig); ok {
		f, _ := rig.GetFreq()
		return Frequency(f), ok
	}
	return 0, false
}

func (l *ARDOPListener) BeaconStart() error {
	interval := time.Duration(l.a.Config().Ardop.BeaconInterval) * time.Second
	if interval <= 0 {
		return nil
	}
	m := l.tnc
	l.stopBeacon = func() { m.BeaconEvery(0) }
	return m.BeaconEvery(interval)
}

func (l ARDOPListener) BeaconStop() {
	if l.stopBeacon != nil {
		l.stopBeacon()
	}
}

type VaraFMListener struct {
	a interface {
		Config() cfg.Config
		VFOForRig(string) (hamlib.VFO, bool)
		listenModem(string) (Modem, net.Listener, error)
	}
}

func (l VaraFMListener) Name() string { return MethodVaraFM }
func (l VaraFMListener) Init() (net.Listener, error) {
	_, ln, err := l.a.listenModem(MethodVaraFM)
	return ln, err
}

func (l VaraFMListener) CurrentFreq() (Frequency, bool) {
	if rig, ok := l.a.VFOForRig(l.a.Config().VaraFM.Rig); ok {
		f, _ := rig.GetFreq()
		return Frequency(f), ok
	}
	return 0, false
}

type VaraHFListener struct {
	a interface {
		Config() cfg.Config
		VFOForRig(string) (hamlib.VFO, bool)
		listenModem(string) (Modem, net.Listener, error)
	}
}

func (l VaraHFListener) Name() string { return MethodVaraHF }
func (l VaraHFListener) Init() (net.Listener, error) {
	_, ln, err := l.a.listenModem(MethodVaraHF)
	return ln, err
}

func (l VaraHFListener) CurrentFreq() (Frequency, bool) {
	if rig, ok := l.a.VFOForRig(l.a.Config().VaraHF.Rig); ok {
		f, _ := rig.GetFreq()
		return Frequency(f), ok
	}
	return 0, false
}

type RatchetListener struct {
	a interface {
		Config() cfg.Config
		VFOForRig(string) (hamlib.VFO, bool)
		listenModem(string) (Modem, net.Listener, error)
	}
}

func (l RatchetListener) Name() string { return MethodRatchet }
func (l RatchetListener) Init() (net.Listener, error) {
	_, ln, err := l.a.listenModem(MethodRatchet)
	return ln, err
}

func (l RatchetListener) CurrentFreq() (Frequency, bool) {
	if rig, ok := l.a.VFOForRig(l.a.Config().Ratchet.Rig); ok {
		f, _ := rig.GetFreq()
		return Frequency(f), ok
	}
	return 0, false
}

type MercuryListener struct {
	a interface {
		Config() cfg.Config
		VFOForRig(string) (hamlib.VFO, bool)
		listenModem(string) (Modem, net.Listener, error)
	}
}

func (l MercuryListener) Name() string { return MethodMercury }
func (l MercuryListener) Init() (net.Listener, error) {
	_, ln, err := l.a.listenModem(MethodMercury)
	return ln, err
}

func (l MercuryListener) CurrentFreq() (Frequency, bool) {
	if rig, ok := l.a.VFOForRig(l.a.Config().Mercury.Rig); ok {
		f, _ := rig.GetFreq()
		return Frequency(f), ok
	}
	return 0, false
}

type PTBListener struct {
	a interface {
		Config() cfg.Config
		VFOForRig(string) (hamlib.VFO, bool)
		listenModem(string) (Modem, net.Listener, error)
	}
}

func (l PTBListener) Name() string { return MethodPactorPTB }
func (l PTBListener) Init() (net.Listener, error) {
	_, ln, err := l.a.listenModem(MethodPactorPTB)
	return ln, err
}
func (l PTBListener) CurrentFreq() (Frequency, bool) {
	if rig, ok := l.a.VFOForRig(l.a.Config().Pactor.Rig); ok {
		f, _ := rig.GetFreq()
		return Frequency(f), ok
	}
	return 0, false
}

type AX25AGWPEListener struct {
	a interface {
		Config() cfg.Config
		listenModem(string) (Modem, net.Listener, error)
	}

	port       *agwpe.TNCPort
	stopBeacon func()
}

func (l *AX25AGWPEListener) Name() string { return MethodAX25AGWPE }

func (l *AX25AGWPEListener) Init() (net.Listener, error) {
	m, ln, err := l.a.listenModem(MethodAX25AGWPE)
	if err != nil {
		return nil, err
	}
	l.port = m.(*agwpe.TNCPort)
	return ln, nil
}

func (l *AX25AGWPEListener) CurrentFreq() (Frequency, bool) { return 0, false }

func (l *AX25AGWPEListener) BeaconStart() error {
	b := l.a.Config().AX25.Beacon
	interval := time.Duration(b.Every) * time.Second
	if interval <= 0 {
		return nil
	}
	m := l.port
	l.stopBeacon = doEvery(interval, func() {
		if err := m.SendUI([]byte(b.Message), b.Destination); err != nil {
			log.Printf("%s beacon failed: %s", l.Name(), err)
			l.stopBeacon()
		}
	})
	return nil
}

func (l AX25AGWPEListener) BeaconStop() {
	if l.stopBeacon != nil {
		l.stopBeacon()
	}
}

type AX25KISSListener struct {
	a interface {
		Config() cfg.Config
		listenModem(string) (Modem, net.Listener, error)
	}

	tnc        *ax25kiss.TNC
	stopBeacon func()
}

func (l *AX25KISSListener) Name() string { return MethodAX25KISS }

func (l *AX25KISSListener) Init() (net.Listener, error) {
	m, ln, err := l.a.listenModem(MethodAX25KISS)
	if err != nil {
		return nil, err
	}
	l.tnc = m.(*ax25kiss.TNC)
	return ln, nil
}

func (l *AX25KISSListener) CurrentFreq() (Frequency, bool) { return 0, false }

func (l *AX25KISSListener) BeaconStart() error {
	b := l.a.Config().AX25.Beacon
	interval := time.Duration(b.Every) * time.Second
	if interval <= 0 {
		return nil
	}
	m := l.tnc
	l.stopBeacon = doEvery(interval, func() {
		if err := m.SendUI([]byte(b.Message), b.Destination); err != nil {
			log.Printf("%s beacon failed: %s", l.Name(), err)
			l.stopBeacon()
		}
	})
	return nil
}

func (l *AX25KISSListener) BeaconStop() {
	if l.stopBeacon != nil {
		l.stopBeacon()
	}
}

type TelnetListener struct {
	a interface {
		listenModem(string) (Modem, net.Listener, error)
	}
}

func (l TelnetListener) Name() string { return MethodTelnet }
func (l TelnetListener) Init() (net.Listener, error) {
	_, ln, err := l.a.listenModem(MethodTelnet)
	return ln, err
}
func (l TelnetListener) CurrentFreq() (Frequency, bool) { return 0, false }

func doEvery(interval time.Duration, fn func()) (cancel func()) {
	if interval == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				fn()
			}
		}
	}()
	return cancel
}
