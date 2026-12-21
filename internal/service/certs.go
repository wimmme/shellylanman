package service

// Device certificates (DECISIONS §46): the trust settings, the pinned
// certificates and the user's decision on a new or changed certificate.

import (
	"errors"
	"fmt"
	"net"
	"sort"

	"github.com/wimmme/shellylanman/internal/model"
	"github.com/wimmme/shellylanman/internal/shelly"
	"github.com/wimmme/shellylanman/internal/store"
)

// LoadTrust gives the client the stored pins and the current settings; call
// it once before Start.
func (m *Devices) LoadTrust() error {
	pins := map[string]shelly.Pin{}
	if _, err := m.store.LoadJSON(store.CertPinsFile, &pins); err != nil {
		m.log.Error("certificates", "err", err)
	}
	m.client.Trust = shelly.NewTrust(pins, func(p map[string]shelly.Pin) error {
		return m.store.SaveJSON(store.CertPinsFile, p)
	})
	return m.TLSChanged()
}

// TLSChanged applies Settings → Security → Device certificates and reads every
// HTTPS device again: one waiting for a decision may now be trusted, and one
// trusted only through a CA that was removed is no longer.
func (m *Devices) TLSChanged() error {
	st := m.store.Settings().TLS
	m.client.Trust.SetAskFirst(st.AskFirst)
	if err := m.client.Trust.SetCA(st.CA); err != nil {
		return err
	}
	m.client.HTTP.CloseIdleConnections() // connections open since an older choice are checked again
	m.mu.Lock()
	var ids []string
	for id, e := range m.devs {
		if e.dev.Status == model.StatusCert || e.dev.HTTPS {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Reload(id)
	}
	return nil
}

// ErrCertNotWaiting: the device has no certificate waiting for a decision.
var ErrCertNotWaiting = errors.New("this device has no certificate waiting to be trusted")

// TrustCertificate trusts the certificate the device (or, for a BLU device,
// its gateway) shows, when its fingerprint is sha256 — the one the user saw.
func (m *Devices) TrustCertificate(id, sha256 string) (host string, err error) {
	m.mu.Lock()
	e, ok := m.devs[id]
	if ok && e.blu != nil {
		e, ok = m.devs[e.blu.gwID]
	}
	var d model.Device
	if ok {
		d = e.dev
	}
	m.mu.Unlock()
	if !ok || e.conn == nil {
		return "", ErrNotFound
	}
	if d.Status != model.StatusCert || d.Cert == nil {
		return "", ErrCertNotWaiting
	}
	host, _, _ = net.SplitHostPort(e.conn.Addr())
	if err := m.client.Trust.Accept(host, sha256); err != nil {
		return host, err
	}
	m.Reload(d.ID)
	return host, nil
}

// CertPin is a trusted device certificate with the device now at its address.
type CertPin struct {
	IP string `json:"ip"`
	shelly.Pin
	DeviceID   string `json:"deviceId,omitempty"`
	DeviceName string `json:"deviceName,omitempty"`
}

// CertPins lists the pinned certificates by IP address.
func (m *Devices) CertPins() []CertPin {
	pins := m.client.Trust.Pins()
	m.mu.Lock()
	byIP := map[string]model.Device{}
	for _, e := range m.devs {
		if e.blu == nil {
			byIP[e.dev.IP] = e.dev
		}
	}
	m.mu.Unlock()
	out := make([]CertPin, 0, len(pins))
	for ip, p := range pins {
		c := CertPin{IP: ip, Pin: p}
		if d, ok := byIP[ip]; ok {
			c.DeviceID, c.DeviceName = d.ID, d.Name
			if c.DeviceName == "" {
				c.DeviceName = d.Hostname
			}
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return ipLess(out[i].IP, out[j].IP) })
	return out
}

// ForgetCertificate removes the pin for ip; the device is read again (and pinned
// again, or asked, at the next contact).
func (m *Devices) ForgetCertificate(ip string) error {
	if net.ParseIP(ip) == nil {
		return fmt.Errorf("%q is not an IP address", ip)
	}
	if _, ok := m.client.Trust.Pins()[ip]; !ok {
		return ErrNotFound
	}
	if err := m.client.Trust.Forget(ip); err != nil {
		return err
	}
	m.client.HTTP.CloseIdleConnections() // the next request shakes hands (and pins or asks) again
	m.mu.Lock()
	var ids []string
	for id, e := range m.devs {
		if e.blu == nil && e.dev.IP == ip {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Reload(id)
	}
	return nil
}

func ipLess(a, b string) bool {
	x, y := net.ParseIP(a).To16(), net.ParseIP(b).To16()
	if x == nil || y == nil {
		return a < b
	}
	return string(x) < string(y)
}
