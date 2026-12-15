package main

import (
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	linkLine  = regexp.MustCompile(`(?m)^[ \t]*[A-Za-z][A-Za-z0-9+.-]*://`)
	multiPort = regexp.MustCompile(`:([0-9][0-9,-]*)$`)
	uuidText  = regexp.MustCompile(`(?i)^(?:[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}|[0-9a-f]{32})$`)
	badLink   = errors.New("неверный формат ссылки")
)

func parseLink(link string) (Server, error) {
	name, _, err := linkEntry(link, "")
	if err != nil {
		return Server{}, err
	}
	return Server{Name: name, Link: link}, nil
}

func decodeLink64(s string) (string, error) {
	for _, enc := range subBase64Encodings {
		if b, err := enc.DecodeString(s); err == nil && utf8.Valid(b) {
			return string(b), nil
		}
	}
	return "", errors.New("неверная кодировка Base64")
}

func first(q url.Values, keys ...string) string {
	for _, k := range keys {
		if s := q.Get(k); s != "" {
			return s
		}
	}
	return ""
}
func (m *ymap) optional(k, v string) {
	if v != "" {
		m.add(k, v)
	}
}
func (m *ymap) flag(k, v string) error {
	if v == "" {
		return nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return errors.New("неверное значение " + k)
	}
	m.add(k, b)
	return nil
}
func (m *ymap) number(k, v string, min, max int) error {
	n, err := strconv.Atoi(v)
	if err != nil || n < min || n > max {
		return errors.New("неверное значение " + k)
	}
	m.add(k, n)
	return nil
}

func newProxy(name, kind, host, port string) (*ymap, error) {
	if strings.TrimSpace(host) == "" || strings.ContainsAny(host, " \t\r\n/@?#") || !utf8.ValidString(host+name) {
		return nil, badLink
	}
	m := &ymap{}
	m.add("name", name)
	m.add("type", kind)
	m.add("server", host)
	if err := m.number("port", port, 1, 65535); err != nil {
		return nil, err
	}
	return m, nil
}

// Для Hysteria 2 адрес может содержать список портов. net/url принимает только один.
func hyPorts(raw string) (string, string, error) {
	end := strings.IndexAny(raw, "/?#")
	if end < 0 {
		end = len(raw)
	}
	ports := multiPort.FindStringSubmatch(raw[:end])
	if ports == nil {
		return raw[:end] + ":443" + raw[end:], "", nil
	}
	if !strings.ContainsAny(ports[1], ",-") {
		return raw, "", nil
	}
	total := 0
	for _, part := range strings.Split(ports[1], ",") {
		a, b, pair := strings.Cut(part, "-")
		if !pair {
			b = a
		}
		low, e1 := strconv.Atoi(a)
		high, e2 := strconv.Atoi(b)
		if e1 != nil || e2 != nil || low < 1 || high < low || high > 65535 {
			return "", "", errors.New("неверный диапазон портов Hysteria 2")
		}
		total += high - low + 1
		if total > 65535 {
			return "", "", errors.New("слишком много портов Hysteria 2")
		}
	}
	port := strings.FieldsFunc(ports[1], func(c rune) bool { return c == ',' || c == '-' })[0]
	return raw[:end-len(ports[1])] + port + raw[end:], ports[1], nil
}

func linkEntry(link, name string) (string, string, error) {
	link = strings.TrimSpace(link)
	kind, raw, ok := strings.Cut(link, "://")
	if !ok {
		return "", "", badLink
	}
	kind = strings.ToLower(kind)
	var ports string
	var err error
	switch kind {
	case "vless":
		entry, err := vlessEntry(link, name)
		if err != nil {
			return "", "", err
		}
		u, _ := url.Parse(link)
		return orDefault(name, orDefault(strings.TrimSpace(u.Fragment), u.Host)), entry, nil
	case "hysteria2", "hy2":
		kind = "hysteria2"
		raw, ports, err = hyPorts(raw)
	case "ss":
		raw, err = normalizeSS(raw)
	case "vmess":
		return vmessEntry(raw, name)
	case "wireguard", "wg":
		kind = "wireguard"
		// Некоторые клиенты не экранируют "/" в Base64 приватного ключа.
		if key, endpoint, ok := strings.Cut(raw, "@"); ok {
			raw = strings.ReplaceAll(key, "/", "%2F") + "@" + endpoint
		}
	case "tuic", "trojan", "anytls":
	default:
		return "", "", errors.New("неподдерживаемый протокол")
	}
	if err != nil {
		return "", "", err
	}
	u, err := url.Parse(kind + "://" + raw)
	if err != nil || u.User == nil || u.Hostname() == "" || u.Path != "" && u.Path != "/" {
		return "", "", badLink
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", "", badLink
	}
	name = orDefault(name, orDefault(strings.TrimSpace(u.Fragment), u.Host))
	m, err := newProxy(name, kind, u.Hostname(), u.Port())
	if err != nil {
		return "", "", err
	}
	user := u.User.Username()
	pass, hasPass := u.User.Password()
	auth := user
	if hasPass {
		auth += ":" + pass
	}
	if auth == "" || !utf8.ValidString(auth) {
		return "", "", errors.New("нет данных авторизации")
	}
	if kind != "ss" && kind != "wireguard" {
		m.optional("sni", first(q, "sni", "peer", "serverName"))
		if v := q.Get("alpn"); v != "" {
			m.add("alpn", strings.Split(v, ","))
		}
		if err := m.flag("skip-cert-verify", first(q, "insecure", "allowInsecure", "allow_insecure", "skip-cert-verify")); err != nil {
			return "", "", err
		}
		m.optional("fingerprint", first(q, "pinSHA256", "fingerprint"))
	}
	switch kind {
	case "hysteria2":
		m.add("password", auth)
		if ports == "" {
			ports = first(q, "mport", "ports")
			if ports != "" {
				if _, _, err := hyPorts("host:" + ports); err != nil || strings.TrimPrefix(multiPort.FindString(":"+ports), ":") != ports {
					return "", "", badLink
				}
			}
		}
		m.optional("ports", ports)
		m.optional("hop-interval", first(q, "hop-interval", "hopInterval"))
		m.optional("up", first(q, "up", "upmbps"))
		m.optional("down", first(q, "down", "downmbps"))
		obfs, key := strings.ToLower(q.Get("obfs")), first(q, "obfs-password", "obfsPassword")
		if obfs != "" || key != "" {
			if obfs != "salamander" || key == "" {
				return "", "", errors.New("для Salamander нужны obfs=salamander и obfs-password")
			}
			m.add("obfs", obfs)
			m.add("obfs-password", key)
		}
	case "trojan", "anytls":
		m.add("password", auth)
		m.add("udp", true)
		m.optional("client-fingerprint", q.Get("fp"))
		netw := strings.ToLower(orDefault(q.Get("type"), "tcp"))
		if netw == "raw" {
			netw = "tcp"
		}
		if netw != "tcp" {
			if kind != "trojan" || (netw != "ws" && netw != "grpc" && netw != "httpupgrade") {
				return "", "", errors.New("транспорт не поддерживается")
			}
			if err := addTransport(m, netw, q); err != nil {
				return "", "", err
			}
		}
		switch q.Get("security") {
		case "", "tls":
		case "reality":
			if kind != "trojan" || q.Get("pbk") == "" {
				return "", "", errors.New("для Trojan REALITY нужен pbk")
			}
			ro := &ymap{}
			ro.add("public-key", q.Get("pbk"))
			ro.optional("short-id", q.Get("sid"))
			m.add("reality-opts", ro)
			if q.Get("fp") == "" {
				m.add("client-fingerprint", "chrome")
			}
		default:
			return "", "", errors.New("неподдерживаемое значение security")
		}
	case "tuic":
		if hasPass {
			if !uuidText.MatchString(user) || pass == "" {
				return "", "", errors.New("TUIC v5 требует UUID и пароль")
			}
			m.add("uuid", user)
			m.add("password", pass)
		} else {
			m.add("token", user)
		}
		m.optional("congestion-controller", first(q, "congestion_control", "congestion_controller", "congestion-controller"))
		m.optional("udp-relay-mode", first(q, "udp_relay_mode", "udp-relay-mode"))
		if err := m.flag("reduce-rtt", first(q, "zero_rtt_handshake", "reduce_rtt", "reduce-rtt")); err != nil {
			return "", "", err
		}
		if err := m.flag("disable-sni", first(q, "disable_sni", "disable-sni")); err != nil {
			return "", "", err
		}
	case "ss":
		if !hasPass || user == "" || pass == "" {
			return "", "", errors.New("нужны шифр и пароль Shadowsocks")
		}
		m.add("cipher", user)
		m.add("password", pass)
		m.add("udp", true)
		if plugin := q.Get("plugin"); plugin != "" {
			parts := strings.Split(plugin, ";")
			opts := &ymap{}
			switch parts[0] {
			case "obfs-local", "simple-obfs", "obfs":
				m.add("plugin", "obfs")
			case "v2ray-plugin":
				m.add("plugin", "v2ray-plugin")
			default:
				return "", "", errors.New("неподдерживаемый плагин Shadowsocks")
			}
			for _, opt := range parts[1:] {
				k, v, has := strings.Cut(opt, "=")
				switch k {
				case "":
					continue
				case "obfs":
					k = "mode"
				case "obfs-host":
					k = "host"
				case "mode", "host", "path", "tls", "mux", "skip-cert-verify":
				default:
					return "", "", errors.New("неподдерживаемая настройка плагина Shadowsocks")
				}
				if !has {
					opts.add(k, true)
				} else {
					opts.add(k, v)
				}
			}
			m.add("plugin-opts", opts)
		}
	case "wireguard":
		err = wireguardLink(m, auth, q)
		if err != nil {
			return "", "", err
		}
	}
	return name, m.flow(), nil
}

// SIP002, открытая пара cipher:password и старые ссылки с Base64 всего адреса.
func normalizeSS(raw string) (string, error) {
	body, fragment, tag := strings.Cut(raw, "#")
	body, query, hasQuery := strings.Cut(body, "?")
	legacy := !strings.Contains(body, "@")
	if legacy {
		decoded, err := decodeLink64(body)
		if err != nil {
			return "", err
		}
		body = decoded
	}
	at := strings.LastIndexByte(body, '@')
	if at < 1 {
		return "", badLink
	}
	credentials := body[:at]
	if !legacy {
		unescaped, err := url.PathUnescape(credentials)
		if err != nil {
			return "", badLink
		}
		credentials = unescaped
	}
	if !strings.Contains(credentials, ":") {
		var err error
		credentials, err = decodeLink64(credentials)
		if err != nil {
			return "", err
		}
	}
	cipher, pass, ok := strings.Cut(credentials, ":")
	if !ok {
		return "", badLink
	}
	out := url.UserPassword(cipher, pass).String() + body[at:]
	if hasQuery {
		out += "?" + query
	}
	if tag {
		out += "#" + fragment
	}
	return out, nil
}

// Форматы VMess - URI с UUID и JSON v2rayN в Base64.
// В разных клиентах port и aid бывают строками или числами.
func vmessParams(payload string) (url.Values, error) {
	if strings.Contains(payload, "@") {
		u, err := url.Parse("vmess://" + payload)
		if err != nil || u.User == nil {
			return nil, badLink
		}
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			return nil, badLink
		}
		q.Set("add", u.Hostname())
		q.Set("port", u.Port())
		q.Set("id", u.User.Username())
		if pw, has := u.User.Password(); has {
			q.Set("scy", u.User.Username())
			q.Set("id", pw)
		} else {
			q.Set("scy", first(q, "scy", "encryption"))
		}
		q.Set("tls", first(q, "security", "tls"))
		q.Set("net", first(q, "net", "type"))
		q.Set("aid", first(q, "aid", "alterId"))
		return q, nil
	}
	body, err := decodeLink64(payload)
	if err != nil {
		return nil, err
	}
	var obj map[string]any
	if json.Unmarshal([]byte(body), &obj) != nil {
		return nil, errors.New("ожидается VMess в формате URI или Base64 JSON")
	}
	q := url.Values{}
	for k, v := range obj {
		switch x := v.(type) {
		case string:
			q.Set(k, x)
		case float64:
			q.Set(k, strconv.FormatFloat(x, 'f', -1, 64))
		case bool:
			q.Set(k, strconv.FormatBool(x))
		}
	}
	return q, nil
}

func vmessEntry(raw, name string) (string, string, error) {
	payload, tag, _ := strings.Cut(raw, "#")
	q, err := vmessParams(payload)
	if err != nil {
		return "", "", err
	}
	if !uuidText.MatchString(q.Get("id")) {
		return "", "", errors.New("неверный UUID VMess")
	}
	tag, _ = url.PathUnescape(tag)
	host, port := strings.Trim(q.Get("add"), "[]"), q.Get("port")
	name = orDefault(name, orDefault(strings.TrimSpace(tag), orDefault(strings.TrimSpace(q.Get("ps")), net.JoinHostPort(host, port))))
	m, err := newProxy(name, "vmess", host, port)
	if err != nil {
		return "", "", err
	}
	m.add("uuid", q.Get("id"))
	if err := m.number("alterId", orDefault(q.Get("aid"), "0"), 0, 65535); err != nil {
		return "", "", err
	}
	m.add("cipher", orDefault(q.Get("scy"), "auto"))
	m.add("udp", true)
	switch q.Get("tls") {
	case "tls", "true", "1":
		m.add("tls", true)
		m.optional("servername", first(q, "sni", "host"))
		m.optional("client-fingerprint", q.Get("fp"))
		if v := q.Get("alpn"); v != "" {
			m.add("alpn", strings.Split(v, ","))
		}
		if err := m.flag("skip-cert-verify", first(q, "allowInsecure", "insecure")); err != nil {
			return "", "", err
		}
	case "", "none", "false", "0":
	default:
		return "", "", errors.New("неподдерживаемый тип TLS у VMess")
	}
	network := orDefault(q.Get("net"), "tcp")
	if network == "grpc" {
		q.Set("serviceName", first(q, "serviceName", "path"))
	}
	if network == "xhttp" || network == "splithttp" {
		return "", "", errors.New("VMess не поддерживает XHTTP")
	}
	if err := addTransport(m, network, q); err != nil {
		return "", "", err
	}
	return name, m.flow(), nil
}
