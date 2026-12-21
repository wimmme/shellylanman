package shelly

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// tlsDevice is a device with enhanced_security: plain HTTP redirects (307) to
// the same path on its HTTPS port, as a Plug S Gen3 on 2.2.0 does.
type tlsDevice struct {
	plain, secure *httptest.Server
	plainHits     atomic.Int32
	secureHits    atomic.Int32
	addr          string // the plain "ip:port", as discovery knows it
}

func newTLSDevice(t *testing.T, h http.HandlerFunc) *tlsDevice {
	t.Helper()
	d := &tlsDevice{}
	d.secure = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.secureHits.Add(1)
		h(w, r)
	}))
	_, port, _ := net.SplitHostPort(d.secure.Listener.Addr().String())
	d.plain = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.plainHits.Add(1)
		w.Header().Set("Location", "https://127.0.0.1:"+port+r.URL.RequestURI())
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	d.addr = d.plain.Listener.Addr().String()
	t.Cleanup(func() { d.plain.Close(); d.secure.Close() })
	return d
}

func (d *tlsDevice) caPEM() string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: d.secure.Certificate().Raw}))
}

func shellyHandler(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/shelly":
		io.WriteString(w, `{"mac":"AABBCC000009","gen":3,"app":"PlugSG3","id":"shellyplugsg3-aabbcc000009"}`)
	case "/rpc":
		b, _ := io.ReadAll(r.Body)
		var req struct{ Method string }
		_ = json.Unmarshal(b, &req)
		io.WriteString(w, `{"id":1,"result":{"method":"`+req.Method+`"}}`)
	default:
		io.WriteString(w, `{"ok":true}`)
	}
}

func TestHTTPSFollowedAndPinnedOnFirstContact(t *testing.T) {
	dev := newTLSDevice(t, shellyHandler)
	var saved map[string]Pin
	c := NewClient()
	c.Trust = NewTrust(nil, func(p map[string]Pin) error { saved = p; return nil })
	conn := c.Conn(dev.addr, false)
	ctx := context.Background()

	if _, err := conn.Get(ctx, "/rpc/Shelly.GetStatus"); err != nil {
		t.Fatal(err)
	}
	pin, ok := saved["127.0.0.1"]
	if !ok || pin.SHA256 != Fingerprint(dev.secure.Certificate()) || pin.Pinned == 0 {
		t.Fatalf("not pinned on first contact: %+v", saved)
	}
	if res, err := conn.Call(ctx, "Switch.Set", map[string]any{"id": 0}); err != nil || !strings.Contains(string(res), "Switch.Set") {
		t.Fatalf("POST /rpc over HTTPS: %s, %v", res, err)
	}
	if got := dev.plainHits.Load(); got != 1 {
		t.Fatalf("plain HTTP asked %d times; after the first redirect HTTPS should be used directly", got)
	}
	if u := c.URL(dev.addr, "/rpc", true); !strings.HasPrefix(u, "wss://127.0.0.1:") {
		t.Fatalf("WebSocket URL = %s", u)
	}
}

func TestHTTPSChangedCertificateWaitsForTheUser(t *testing.T) {
	dev := newTLSDevice(t, shellyHandler)
	c := NewClient()
	c.Trust = NewTrust(map[string]Pin{"127.0.0.1": {SHA256: "00:11"}}, nil)
	conn := c.Conn(dev.addr, false)
	conn.SetCredentials(&Credentials{Password: "secret"})

	_, err := conn.Get(context.Background(), "/rpc/Shelly.GetStatus")
	ce, ok := IsCertError(err)
	if !ok || !ce.Changed || ce.Old.SHA256 != "00:11" || ce.Cert.SHA256 != Fingerprint(dev.secure.Certificate()) {
		t.Fatalf("want a changed-certificate error, got %v", err)
	}
	if IsOffline(err) {
		t.Fatal("a certificate problem is not offline")
	}
	if dev.secureHits.Load() != 0 {
		t.Fatal("a request (with credentials) reached a device whose certificate is not trusted")
	}
	if err := c.Trust.Accept("127.0.0.1", "00:22"); err == nil {
		t.Fatal("accepted a fingerprint the device did not show")
	}
	if err := c.Trust.Accept("127.0.0.1", strings.ToLower(ce.Cert.SHA256)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Get(context.Background(), "/rpc/Shelly.GetStatus"); err != nil {
		t.Fatalf("after accepting: %v", err)
	}
}

func TestHTTPSAskFirstStillListsTheDevice(t *testing.T) {
	dev := newTLSDevice(t, shellyHandler)
	c := NewClient()
	c.Trust.SetAskFirst(true)

	info, _, err := c.Probe(context.Background(), dev.addr, 5*time.Second)
	if err != nil || info.MAC != "AABBCC000009" {
		t.Fatalf("probe of an untrusted HTTPS device: %+v, %v", info, err)
	}
	_, err = c.Conn(dev.addr, false).Get(context.Background(), "/rpc/Shelly.GetStatus")
	if ce, ok := IsCertError(err); !ok || ce.Changed {
		t.Fatalf("want a not-yet-trusted error, got %v", err)
	}
	if len(c.Trust.Pins()) != 0 {
		t.Fatal("pinned although the user asked to be asked first")
	}
}

func TestHTTPSTrustedThroughTheUsersCA(t *testing.T) {
	dev := newTLSDevice(t, shellyHandler)
	c := NewClient()
	c.Trust.SetAskFirst(true)
	if err := c.Trust.SetCA(dev.caPEM()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Conn(dev.addr, false).Get(context.Background(), "/shelly"); err != nil {
		t.Fatalf("certificate from the user's CA refused: %v", err)
	}
	if len(c.Trust.Pins()) != 0 {
		t.Fatal("a CA-signed certificate needs no pin")
	}
}

func TestParseCA(t *testing.T) {
	dev := newTLSDevice(t, shellyHandler)
	if _, n, err := ParseCA(dev.caPEM() + dev.caPEM()); err != nil || n != 2 {
		t.Fatalf("two certificates: %d, %v", n, err)
	}
	if p, _, err := ParseCA("  "); p != nil || err != nil {
		t.Fatal("empty is no CA")
	}
	for _, bad := range []string{"hello", "-----BEGIN EC PRIVATE KEY-----\nAAAA\n-----END EC PRIVATE KEY-----\n"} {
		if _, _, err := ParseCA(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestHTTPSAddressForgottenWhenItStopsAnswering(t *testing.T) {
	dev := newTLSDevice(t, shellyHandler)
	c := NewClient()
	conn := c.Conn(dev.addr, false)
	if _, err := conn.Get(context.Background(), "/shelly"); err != nil {
		t.Fatal(err)
	}
	dev.secure.Close() // e.g. a factory reset: back on plain HTTP only
	if _, err := conn.Get(context.Background(), "/shelly"); !IsOffline(err) {
		t.Fatalf("want offline, got %v", err)
	}
	if _, ok := c.HTTPS(dev.addr); ok {
		t.Fatal("the HTTPS address is still used after it failed")
	}
}

func TestNotificationsOverWSS(t *testing.T) {
	dev := newTLSDevice(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rpc" || r.Header.Get("Upgrade") == "" {
			shellyHandler(w, r)
			return
		}
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		_, _, _ = ws.Read(r.Context())
		_ = ws.Write(r.Context(), websocket.MessageText, []byte(`{"method":"NotifyEvent","params":{"x":1}}`))
		<-r.Context().Done()
	})
	c := NewClient()
	conn := c.Conn(dev.addr, false)
	if _, err := conn.Get(context.Background(), "/shelly"); err != nil { // learns HTTPS and pins
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got := make(chan string, 1)
	err := conn.Notifications(ctx, "BTHome.StartDeviceDiscovery", nil, func(m string, _ json.RawMessage) {
		got <- m
		cancel()
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case m := <-got:
		if m != "NotifyEvent" {
			t.Fatalf("got %s", m)
		}
	default:
		t.Fatal("no notification over wss")
	}
}
