package service

import (
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wimmme/shellylanman/internal/model"
	"github.com/wimmme/shellylanman/internal/shelly"
	"github.com/wimmme/shellylanman/internal/sim"
	"github.com/wimmme/shellylanman/internal/store"
)

// startTLSSim serves a simulated device the way enhanced_security does (DECISIONS §46):
// plain HTTP redirects (307) to the same path on HTTPS. Returns the plain address and the HTTPS server.
func startTLSSim(t *testing.T, dir string) (string, *httptest.Server) {
	t.Helper()
	d, err := sim.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	secure := httptest.NewTLSServer(d)
	_, port, _ := net.SplitHostPort(secure.Listener.Addr().String())
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://127.0.0.1:"+port+r.URL.RequestURI(), http.StatusTemporaryRedirect)
	}))
	t.Cleanup(func() { plain.Close(); secure.Close() })
	return strings.TrimPrefix(plain.URL, "http://"), secure
}

func TestHTTPSDeviceAskFirstThenTrusted(t *testing.T) {
	m, _, ctx := newService(t, func(s *store.Settings) { s.TLS.AskFirst = true })
	if err := m.LoadTrust(); err != nil {
		t.Fatal(err)
	}
	addr, secure := startTLSSim(t, fixtureDir(t, "gen2/Plus1", nil))
	m.handle(ctx, addr, "shellyplus1", true)
	all := m.List()
	if len(all) != 1 {
		t.Fatalf("devices: %+v", all)
	}
	id := all[0].ID
	dev := waitDevice(t, m, id, func(d model.Device) bool { return d.Status == model.StatusCert })
	want := shelly.Fingerprint(secure.Certificate())
	if dev.Cert == nil || dev.Cert.Changed || dev.Cert.SHA256 != want || !dev.HTTPS {
		t.Fatalf("certificate waiting: %+v https=%v", dev.Cert, dev.HTTPS)
	}
	if _, err := m.TrustCertificate(id, "00:00"); err == nil {
		t.Fatal("trusted a fingerprint the device does not show")
	}
	if _, err := m.TrustCertificate(id, want); err != nil {
		t.Fatal(err)
	}
	dev = waitDevice(t, m, id, online)
	if dev.Cert != nil || !dev.HTTPS {
		t.Fatalf("after trust: %+v", dev)
	}
	pins := m.CertPins()
	if len(pins) != 1 || pins[0].IP != "127.0.0.1" || pins[0].SHA256 != want || pins[0].DeviceID != id {
		t.Fatalf("pins: %+v", pins)
	}
	// The pins survive a restart: they are in /data/certpins.json.
	var saved map[string]shelly.Pin
	if ok, err := m.store.LoadJSON(store.CertPinsFile, &saved); !ok || err != nil || saved["127.0.0.1"].SHA256 != want {
		t.Fatalf("certpins.json: %v %v %+v", ok, err, saved)
	}
	if err := m.ForgetCertificate("127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	waitDevice(t, m, id, func(d model.Device) bool { return d.Status == model.StatusCert })
}

func TestHTTPSDevicePinnedOnFirstContactByDefault(t *testing.T) {
	m, _, ctx := newService(t, nil)
	if err := m.LoadTrust(); err != nil {
		t.Fatal(err)
	}
	addr, _ := startTLSSim(t, fixtureDir(t, "gen2/Plus1", nil))
	m.handle(ctx, addr, "shellyplus1", true)
	all := m.List()
	if len(all) != 1 {
		t.Fatalf("devices: %+v", all)
	}
	dev := waitDevice(t, m, all[0].ID, online)
	if !dev.HTTPS || len(m.CertPins()) != 1 {
		t.Fatalf("not pinned on first contact: %+v %+v", dev, m.CertPins())
	}
}

func TestCAInSettingsMustParse(t *testing.T) {
	_, secure := startTLSSim(t, fixtureDir(t, "gen2/Plus1", nil))
	good := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: secure.Certificate().Raw}))
	m, st, _ := newService(t, nil)
	if err := m.LoadTrust(); err != nil {
		t.Fatal(err)
	}
	st.Update(func(s *store.Settings) { s.TLS.CA = good })
	if err := m.TLSChanged(); err != nil {
		t.Fatal(err)
	}
	st.Update(func(s *store.Settings) { s.TLS.CA = "nonsense" })
	if err := m.TLSChanged(); err == nil {
		t.Fatal("a CA that is no PEM certificate was taken")
	}
}

// A device trusted only through the CA waits for the user as soon as that CA is
// removed, not at the next configuration read (seen on a Plug S Gen3).
func TestHTTPSDeviceWaitsWhenItsCAIsRemoved(t *testing.T) {
	addr, secure := startTLSSim(t, fixtureDir(t, "gen2/Plus1", nil))
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: secure.Certificate().Raw}))
	m, st, ctx := newService(t, func(s *store.Settings) { s.TLS.AskFirst = true; s.TLS.CA = ca })
	if err := m.LoadTrust(); err != nil {
		t.Fatal(err)
	}
	m.handle(ctx, addr, "shellyplus1", true)
	all := m.List()
	if len(all) != 1 {
		t.Fatalf("devices: %+v", all)
	}
	id := all[0].ID
	if dev := waitDevice(t, m, id, online); !dev.HTTPS || len(m.CertPins()) != 0 {
		t.Fatalf("trusted through the CA, not pinned: %+v %+v", dev, m.CertPins())
	}
	st.Update(func(s *store.Settings) { s.TLS.CA = "" })
	if err := m.TLSChanged(); err != nil {
		t.Fatal(err)
	}
	waitDevice(t, m, id, func(d model.Device) bool { return d.Status == model.StatusCert })
}
