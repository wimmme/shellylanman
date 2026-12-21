package shelly

// Devices that only speak HTTPS (DECISIONS §46). A device with
// enhanced_security answers every plain HTTP request with 307 to the same path
// on https:// (seen on a Plug S Gen3, firmware 2.2.0); its certificate comes
// from Shelly's private CA or from the user. Trust decides which certificates
// are accepted: one that chains to the user's CA and names the device, or the
// one pinned for the device's address (automatically on first contact unless
// the user asks to be asked first). A changed certificate is never accepted
// without the user.

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Pin is a trusted device certificate.
type Pin struct {
	SHA256   string `json:"sha256"`             // fingerprint of the certificate, "AB:CD:…"
	Subject  string `json:"subject,omitempty"`  // as the certificate names itself
	Issuer   string `json:"issuer,omitempty"`   //
	NotAfter int64  `json:"notAfter,omitempty"` // unix ms
	Pinned   int64  `json:"pinned,omitempty"`   // unix ms: when it was trusted
}

// CertError: the device's certificate is not trusted (yet). Changed: a
// different one than the pinned certificate (Old).
type CertError struct {
	Host    string
	Changed bool
	Old     Pin
	Cert    Pin // what the device shows now
}

func (e *CertError) Error() string {
	if e.Changed {
		return fmt.Sprintf("the certificate of %s changed (was %s, now %s)", e.Host, e.Old.SHA256, e.Cert.SHA256)
	}
	return fmt.Sprintf("the certificate of %s is not trusted yet (%s)", e.Host, e.Cert.SHA256)
}

// IsCertError reports whether err is (or wraps) a CertError.
func IsCertError(err error) (*CertError, bool) {
	var ce *CertError
	ok := errors.As(err, &ce)
	return ce, ok
}

// Trust holds the user's CA, the pinned certificates and the pin-on-first-contact choice.
type Trust struct {
	mu       sync.Mutex
	roots    *x509.CertPool
	askFirst bool
	pins     map[string]Pin // IP address → pinned certificate
	seen     map[string]Pin // IP address → the last certificate refused
	save     func(map[string]Pin) error
}

// NewTrust starts with the stored pins; save (may be nil) is called with every change.
func NewTrust(pins map[string]Pin, save func(map[string]Pin) error) *Trust {
	t := &Trust{pins: map[string]Pin{}, seen: map[string]Pin{}, save: save}
	maps.Copy(t.pins, pins)
	return t
}

// SetAskFirst: true = a new device's certificate waits for the user (no pin on first contact).
func (t *Trust) SetAskFirst(on bool) {
	t.mu.Lock()
	t.askFirst = on
	t.mu.Unlock()
}

// ParseCA reads one or more PEM certificates; "" is no CA.
func ParseCA(data string) (*x509.CertPool, int, error) {
	if strings.TrimSpace(data) == "" {
		return nil, 0, nil
	}
	pool := x509.NewCertPool()
	n := 0
	rest := []byte(data)
	for {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			break
		}
		if b.Type != "CERTIFICATE" {
			return nil, 0, fmt.Errorf("the CA contains a %s; only certificates belong here", strings.ToLower(b.Type))
		}
		c, err := x509.ParseCertificate(b.Bytes)
		if err != nil {
			return nil, 0, fmt.Errorf("the CA: %w", err)
		}
		if !c.IsCA {
			return nil, 0, fmt.Errorf("%q is not a CA certificate", c.Subject.String())
		}
		pool.AddCert(c)
		n++
	}
	if n == 0 {
		return nil, 0, errors.New("the CA is not a PEM certificate (-----BEGIN CERTIFICATE-----)")
	}
	return pool, n, nil
}

// SetCA sets (or with "" clears) the user's CA.
func (t *Trust) SetCA(data string) error {
	pool, _, err := ParseCA(data)
	if err != nil {
		return err
	}
	t.mu.Lock()
	t.roots = pool
	t.mu.Unlock()
	return nil
}

// Pins returns a copy of the pinned certificates by IP address.
func (t *Trust) Pins() map[string]Pin {
	t.mu.Lock()
	defer t.mu.Unlock()
	return maps.Clone(t.pins)
}

// Accept trusts the certificate the device at host showed last, when its
// fingerprint is sha (the one the user saw).
func (t *Trust) Accept(host, sha string) error {
	t.mu.Lock()
	c, ok := t.seen[host]
	if !ok || !strings.EqualFold(c.SHA256, sha) {
		t.mu.Unlock()
		return fmt.Errorf("the device at %s does not show this certificate (any more); reload it and try again", host)
	}
	c.Pinned = time.Now().UnixMilli()
	t.pins[host] = c
	delete(t.seen, host)
	err := t.saveLocked()
	t.mu.Unlock()
	return err
}

// Forget removes the pin of host; the next contact pins again (or asks).
func (t *Trust) Forget(host string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.pins[host]; !ok {
		return nil
	}
	delete(t.pins, host)
	return t.saveLocked()
}

func (t *Trust) saveLocked() error {
	if t.save == nil {
		return nil
	}
	return t.save(maps.Clone(t.pins))
}

// Fingerprint is the SHA-256 of the certificate as openssl prints it.
func Fingerprint(c *x509.Certificate) string {
	sum := sha256.Sum256(c.Raw)
	var b strings.Builder
	for i, x := range sum {
		if i > 0 {
			b.WriteByte(':')
		}
		fmt.Fprintf(&b, "%02X", x)
	}
	return b.String()
}

func pinOf(c *x509.Certificate) Pin {
	return Pin{SHA256: Fingerprint(c), Subject: c.Subject.String(), Issuer: c.Issuer.String(), NotAfter: c.NotAfter.UnixMilli()}
}

// verify is the TLS check for a connection to the device at host (an IP
// address: tls.ConnectionState carries no server name for those).
func (t *Trust) verify(host string, cs tls.ConnectionState) error {
	if len(cs.PeerCertificates) == 0 {
		return fmt.Errorf("%s sent no certificate", host)
	}
	leaf := cs.PeerCertificates[0]
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.roots != nil {
		inter := x509.NewCertPool()
		for _, c := range cs.PeerCertificates[1:] {
			inter.AddCert(c)
		}
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: t.roots, Intermediates: inter, DNSName: host}); err == nil {
			return nil
		}
	}
	now := pinOf(leaf)
	old, pinned := t.pins[host]
	switch {
	case pinned && strings.EqualFold(old.SHA256, now.SHA256):
		return nil
	case pinned:
		t.seen[host] = now
		return &CertError{Host: host, Changed: true, Old: old, Cert: now}
	case !t.askFirst:
		now.Pinned = time.Now().UnixMilli()
		t.pins[host] = now
		_ = t.saveLocked() // a lost save pins again next time
		return nil
	default:
		t.seen[host] = now
		return &CertError{Host: host, Cert: now}
	}
}

// ---- the HTTPS address of a device -----------------------------------------

// noteRedirect remembers the HTTPS address of from ("ip:port") when the device
// redirects to https:// on the same host (DECISIONS P36-1).
func (c *Client) noteRedirect(from, toHost, tlsPort string) {
	host, _, _ := net.SplitHostPort(from)
	if toHost != host {
		return
	}
	c.mu.Lock()
	c.tlsAddr[from] = net.JoinHostPort(host, tlsPort)
	c.mu.Unlock()
}

// HTTPS reports the HTTPS address ("ip:port") of the device at addr, if it redirected there.
func (c *Client) HTTPS(addr string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a, ok := c.tlsAddr[addr]
	return a, ok
}

// URL is the address of path on the device at addr: https:// once the device
// redirected there, http:// otherwise. ws selects ws:// / wss://.
func (c *Client) URL(addr, path string, ws bool) string {
	scheme := "http"
	if a, ok := c.HTTPS(addr); ok {
		addr, scheme = a, "https"
	}
	if ws {
		scheme = strings.Replace(scheme, "http", "ws", 1)
	}
	return scheme + "://" + addr + path
}

// WS is the client for WebSocket dials: the same transport and certificate
// check, the time limit from the context (coder/websocket refuses Client.Timeout).
func (c *Client) WS() *http.Client {
	ws := *c.HTTP
	ws.Timeout = 0
	return &ws
}

// dialTLS opens a TLS connection to a device with the certificate checked by Trust.
func (c *Client) dialTLS(ctx context.Context, network, addr string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	raw, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	tc := tls.Client(raw, &tls.Config{
		InsecureSkipVerify: true, // replaced by Trust.verify
		VerifyConnection:   func(cs tls.ConnectionState) error { return c.Trust.verify(host, cs) },
	})
	hctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := tc.HandshakeContext(hctx); err != nil {
		raw.Close()
		return nil, err
	}
	return tc, nil
}

// forgetHTTPS drops the HTTPS address after a network failure on it: the
// device may serve plain HTTP again (e.g. after a factory reset).
func (c *Client) forgetHTTPS(addr string) {
	c.mu.Lock()
	delete(c.tlsAddr, addr)
	c.mu.Unlock()
}
