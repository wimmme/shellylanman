package httpapi

// Device certificates (DECISIONS §46): trust the certificate a device shows,
// list and forget the pinned ones.

import (
	"errors"
	"net/http"

	"github.com/wimmme/shellylanman/internal/service"
)

// trustCertBody: the user's decision on the certificate shown (P36-4).
type trustCertBody struct {
	Confirm bool   `json:"confirm"`
	SHA256  string `json:"sha256"` // the fingerprint the user saw
}

func (s *server) certRoutes(mux router, h func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/v1/devices/{id}/certificate", h(s.trustCertificate))
	mux.HandleFunc("GET /api/v1/certificates", h(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.Devices.CertPins())
	}))
	mux.HandleFunc("DELETE /api/v1/certificates/{ip}", h(s.forgetCertificate))
}

func (s *server) trustCertificate(w http.ResponseWriter, r *http.Request) {
	var body trustCertBody
	if !readJSON(w, r, &body) {
		return
	}
	if !body.Confirm {
		writeErr(w, http.StatusPreconditionRequired, service.ErrConfirm)
		return
	}
	if body.SHA256 == "" {
		writeError(w, http.StatusBadRequest, "sha256 missing: the fingerprint of the certificate to trust")
		return
	}
	id := r.PathValue("id")
	host, err := s.Devices.TrustCertificate(id, body.SHA256)
	s.action(r, "certificate.trust", err, "device", id, "ip", host, "sha256", body.SHA256)
	switch {
	case errors.Is(err, service.ErrNotFound):
		writeErr(w, http.StatusNotFound, err)
	case errors.Is(err, service.ErrCertNotWaiting):
		writeErr(w, http.StatusConflict, err)
	case err != nil:
		writeErr(w, http.StatusConflict, err) // the device shows another certificate by now
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *server) forgetCertificate(w http.ResponseWriter, r *http.Request) {
	ip := r.PathValue("ip")
	err := s.Devices.ForgetCertificate(ip)
	s.action(r, "certificate.forget", err, "ip", ip)
	switch {
	case errors.Is(err, service.ErrNotFound):
		writeErr(w, http.StatusNotFound, err)
	case err != nil:
		writeErr(w, http.StatusBadRequest, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
