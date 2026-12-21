// Command shellysim runs simulated Shelly devices from fixture sets.
//
//	shellysim -port 8081 testdata/gen1/SHPLG-S testdata/gen2/Plus1
//
// With -vary, power and current readings swing around the fixture's values
// (recordings of the Charts page). With -tls, each device behaves like one
// with enhanced_security (DECISIONS §46): its port answers every request with
// 307 to the same path on https:// at -tls-port, served with a self-signed
// certificate made at start (a new one every run).
//
// Each fixture directory gets its own port, counting up from -port. Useful for
// trying ShellyLanMan without hardware (IP scan of 127.0.0.1) and for tests.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"flag"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/wimmme/shellylanman/internal/sim"
)

func main() {
	port := flag.Int("port", 8081, "first port")
	addr := flag.String("addr", "127.0.0.1", "address to bind")
	varies := flag.Bool("vary", false, "power and current readings swing around the fixture's values")
	useTLS := flag.Bool("tls", false, "redirect to HTTPS like a device with enhanced_security")
	tlsPort := flag.Int("tls-port", 443, "first HTTPS port with -tls")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: shellysim [-addr 127.0.0.1] [-port 8081] [-tls [-tls-port 443]] fixture-dir...")
		os.Exit(2)
	}
	errc := make(chan error, 2*flag.NArg())
	for i, dir := range flag.Args() {
		d, err := sim.New(dir)
		if err != nil {
			log.Fatalf("%s: %v", dir, err)
		}
		d.Vary = *varies
		listen := net.JoinHostPort(*addr, strconv.Itoa(*port+i))
		if !*useTLS {
			log.Printf("%s on http://%s", dir, listen)
			go func() { errc <- http.ListenAndServe(listen, d) }()
			continue
		}
		cert, err := selfSigned(*addr)
		if err != nil {
			log.Fatal(err)
		}
		secure := net.JoinHostPort(*addr, strconv.Itoa(*tlsPort+i))
		base := "https://" + *addr
		if *tlsPort+i != 443 {
			base = "https://" + secure
		}
		srv := &http.Server{Addr: secure, Handler: d, TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}}}
		log.Printf("%s on http://%s → https://%s", dir, listen, secure)
		go func() { errc <- srv.ListenAndServeTLS("", "") }()
		go func() {
			errc <- http.ListenAndServe(listen, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", base+r.URL.RequestURI())
				w.WriteHeader(http.StatusTemporaryRedirect)
			}))
		}()
	}
	log.Fatal(<-errc)
}

// selfSigned makes a certificate for ip, as a device without a factory certificate would get.
func selfSigned(ip string) (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	tpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "Shelly simulator " + ip},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(1, 0, 0),
		IPAddresses:  []net.IP{net.ParseIP(ip)},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}
