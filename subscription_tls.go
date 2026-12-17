package main

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"time"
)

type certificateChallenge struct {
	Host        string `json:"host"`
	Reason      string `json:"reason"`
	Fingerprint string `json:"fingerprint"`
}

func (c *certificateChallenge) Error() string {
	return c.Reason + " Откройте ссылку заново в разделе подписок и сверьте отпечаток."
}

func subscriptionFingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return hex.EncodeToString(sum[:])
}

func validSubscriptionPin(u *url.URL, pin string) bool {
	if u.Scheme != "https" || u.Hostname() == "" || len(pin) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(pin)
	return err == nil
}

func checkSubscriptionDate(cert *x509.Certificate) error {
	now := time.Now()
	if now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
		return errSubDate
	}
	return nil
}

var errSubDate = errors.New("сертификат подписки просрочен или еще не действует")
var errSubProxy = errors.New("закрепление сертификата через HTTPS-прокси недоступно")
var errSubRedirect = errors.New("небезопасное перенаправление подписки заблокировано")

func subscriptionClient(u *url.URL, pin string) (*http.Client, error) {
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if pin != "" || (via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https") {
			return errSubRedirect
		}
		if len(via) >= 10 {
			return errors.New("слишком много перенаправлений")
		}
		return nil
	}}
	if pin == "" {
		return client, nil
	}
	if !validSubscriptionPin(u, pin) {
		return nil, errors.New("для отпечатка SHA-256 нужна корректная ссылка HTTPS")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DisableKeepAlives = true
	// TLS настройки транспорта также применяются к HTTPS-прокси.
	tr.Proxy = func(req *http.Request) (*url.URL, error) {
		proxy, err := http.ProxyFromEnvironment(req)
		if proxy != nil && proxy.Scheme == "https" {
			return nil, errSubProxy
		}
		return proxy, err
	}
	tr.TLSClientConfig = &tls.Config{
		// Только для этого запроса. Проверяем весь сертификат до отправки HTTP.
		InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("нет сертификата")
			}
			leaf := cs.PeerCertificates[0]
			if err := checkSubscriptionDate(leaf); err != nil {
				return err
			}
			fp := subscriptionFingerprint(leaf)
			if fp != pin {
				return &certificateChallenge{u.Host, "Сертификат подписки изменился. Возможна подмена.", fp}
			}
			return nil
		},
	}
	client.Transport = tr
	return client, nil
}

// url.Error содержит полный адрес с ключом подписки. Не передаем его в UI и журнал.
func subscriptionError(err error, u *url.URL) error {
	var challenge *certificateChallenge
	if errors.As(err, &challenge) {
		return challenge
	}
	for _, safe := range []error{errSubRedirect, errSubDate, errSubProxy} {
		if errors.Is(err, safe) {
			return safe
		}
	}
	var verification *tls.CertificateVerificationError
	if errors.As(err, &verification) {
		var requestErr *url.Error
		if !errors.As(err, &requestErr) || requestErr.URL != u.Redacted() || u.Scheme != "https" || len(verification.UnverifiedCertificates) == 0 {
			return errors.New("не удалось проверить сертификат при перенаправлении")
		}
		leaf := verification.UnverifiedCertificates[0]
		if e := checkSubscriptionDate(leaf); e != nil {
			return e
		}
		var host x509.HostnameError
		var ca x509.UnknownAuthorityError
		reason := "Не удалось подтвердить доверие к издателю сертификата."
		switch {
		case errors.As(verification, &host):
			reason = "Система не подтвердила соответствие сертификата адресу сервера."
		case errors.As(verification, &ca):
		default:
			return errors.New("сертификат подписки не прошел проверку TLS")
		}
		return &certificateChallenge{u.Host, reason, subscriptionFingerprint(leaf)}
	}
	var requestErr *url.Error
	if errors.As(err, &requestErr) && requestErr.Timeout() {
		return errors.New("истекло время ожидания подписки")
	}
	return errors.New("не удалось скачать подписку. Проверьте адрес и соединение")
}
