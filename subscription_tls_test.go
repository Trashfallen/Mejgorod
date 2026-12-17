package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSubscriptionCertificate(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/private", 302)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer server.Close()
	raw := server.URL + "/private?key=secret"
	fetch := func(pin string) error {
		_, _, err := fetchSubscription(context.Background(), raw, pin)
		if err != nil && strings.Contains(err.Error(), "private") {
			t.Fatal("URL leaked")
		}
		return err
	}
	pin := subscriptionFingerprint(server.Certificate())
	var c *certificateChallenge
	if err := fetch(""); !errors.As(err, &c) || c.Fingerprint != pin {
		t.Fatalf("challenge: %v", err)
	}
	if err := fetch(strings.Repeat("0", 64)); !errors.As(err, &c) || c.Fingerprint != pin {
		t.Fatalf("rotation: %v", err)
	}
	if hits.Load() != 0 {
		t.Fatal("request before confirmation")
	}
	if err := fetch(pin); err != nil {
		t.Fatal(err)
	}
	if err := fetch(""); err == nil || hits.Load() != 1 {
		t.Fatal("trust leaked")
	}
	if _, _, err := fetchSubscription(context.Background(), server.URL+"/redirect", pin); !errors.Is(err, errSubRedirect) || hits.Load() != 2 {
		t.Fatalf("redirect: %v", err)
	}
	if _, _, err := fetchSubscription(context.Background(), "http://example.invalid", pin); err == nil {
		t.Fatal("plaintext pin")
	}
	cert := *server.Certificate()
	cert.NotAfter = time.Now().Add(-time.Hour)
	if checkSubscriptionDate(&cert) == nil {
		t.Fatal("expired certificate")
	}
}

func TestSubscriptionHostnameAndStorage(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	u, _ := url.Parse(srv.URL + "/private")
	cert := srv.Certificate()
	verification := &tls.CertificateVerificationError{UnverifiedCertificates: []*x509.Certificate{cert}, Err: x509.HostnameError{Certificate: cert, Host: u.Hostname()}}
	failure := &url.Error{Op: "Get", URL: u.String(), Err: verification}
	var c *certificateChallenge
	if err := subscriptionError(failure, u); !errors.As(err, &c) || c.Host != u.Host || strings.Contains(err.Error(), "private") {
		t.Fatal(err)
	}
	failure.URL += "/redirect"
	if errors.As(subscriptionError(failure, u), &c) {
		t.Fatal("redirect target trusted")
	}
	path := filepath.Join(t.TempDir(), "servers.json")
	if err := loadServers(path).Update(func(f *serversFile) error {
		f.Subs = []Subscription{{URL: u.String(), Pin: c.Fingerprint}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sub := loadServers(path).Snapshot().Subs[0]
	_, _, err := fetchSubscription(context.Background(), sub.URL, sub.Pin)
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("saved fingerprint failed: %v", err)
	}
}
