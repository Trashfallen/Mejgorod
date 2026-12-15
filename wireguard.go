package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var wgHeader = regexp.MustCompile(`(?im)^[ \t]*\[interface\][ \t]*(?:[#;].*)?$`)

func wgKey(m *ymap, key, s string) error {
	for _, enc := range subBase64Encodings {
		b, err := enc.DecodeString(strings.ReplaceAll(s, " ", "+"))
		if err == nil && len(b) == 32 {
			m.add(key, base64.StdEncoding.EncodeToString(b))
			return nil
		}
	}
	return errors.New("WireGuard требует 32-байтный ключ " + key + " в Base64")
}

func wgInterface(m *ymap, key, addresses, dns, mtu, keep string) error {
	if err := wgKey(m, "private-key", key); err != nil {
		return err
	}
	m.add("udp", true)
	seen := map[string]bool{}
	for _, v := range strings.Split(addresses, ",") {
		v = strings.TrimSpace(v)
		ip, err := netip.ParseAddr(v)
		if err != nil {
			prefix, e := netip.ParsePrefix(v)
			if e != nil {
				return errors.New("проверьте Address в WireGuard")
			}
			ip = prefix.Addr()
		}
		k := "ip"
		if ip.Is6() {
			k = "ipv6"
		}
		if seen[k] {
			return errors.New("Mihomo принимает по одному адресу IPv4 и IPv6")
		}
		seen[k] = true
		m.add(k, v)
	}
	if dns != "" {
		servers := strings.Split(dns, ",")
		for _, s := range servers {
			if _, err := netip.ParseAddr(strings.TrimSpace(s)); err != nil {
				return errors.New("в DNS WireGuard укажите только IP-адреса")
			}
		}
		m.add("remote-dns-resolve", true)
		m.add("dns", servers)
	}
	if mtu != "" {
		if err := m.number("mtu", mtu, 576, 65535); err != nil {
			return err
		}
	}
	if keep != "" && !strings.EqualFold(keep, "off") {
		return m.number("persistent-keepalive", keep, 0, 65535)
	}
	return nil
}

func wgPeer(m *ymap, pub, psk, allowed, reserved string) error {
	if err := wgKey(m, "public-key", pub); err != nil {
		return err
	}
	if psk != "" {
		if err := wgKey(m, "pre-shared-key", psk); err != nil {
			return err
		}
	}
	if allowed != "" {
		nets := strings.Split(allowed, ",")
		for _, v := range nets {
			if _, err := netip.ParsePrefix(strings.TrimSpace(v)); err != nil {
				return errors.New("проверьте подсети AllowedIPs")
			}
		}
		m.add("allowed-ips", nets)
	}
	if reserved != "" {
		parts := strings.Split(reserved, ",")
		if len(parts) != 3 {
			return errors.New("в reserved нужны три байта")
		}
		for _, v := range parts {
			if _, err := strconv.ParseUint(strings.TrimSpace(v), 10, 8); err != nil {
				return errors.New("проверьте reserved")
			}
		}
		m.add("reserved", parts)
	}
	return nil
}

func wireguardLink(m *ymap, key string, q url.Values) error {
	addr := first(q, "address", "ip", "local_address")
	if v := q.Get("ipv6"); v != "" {
		addr = strings.Trim(addr+","+v, ",")
	}
	if err := wgInterface(m, key, addr, q.Get("dns"), q.Get("mtu"), first(q, "keepalive", "persistent-keepalive", "persistentKeepalive")); err != nil {
		return err
	}
	return wgPeer(m, first(q, "publickey", "publicKey", "public-key", "public_key", "peerpublickey"), first(q, "presharedkey", "preSharedKey", "pre-shared-key", "psk"), first(q, "allowedips", "allowedIPs", "allowed-ips"), q.Get("reserved"))
}

// Читаем только сетевые параметры. Команды wg-quick и системные маршруты не переносим.
func parseWGConfig(text string) (Server, error) {
	type section map[string]string
	iface := section{}
	var peers []section
	var current section
	for i, line := range strings.Split(text, "\n") {
		if j := strings.IndexAny(line, "#;"); j >= 0 {
			line = line[:j]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		switch strings.ToLower(line) {
		case "[interface]":
			if current != nil {
				return Server{}, errors.New("нужен один раздел [Interface]")
			}
			current = iface
			continue
		case "[peer]":
			if current == nil {
				return Server{}, errors.New("сначала нужен раздел [Interface]")
			}
			current = section{}
			peers = append(peers, current)
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if !ok || current == nil || v == "" {
			return Server{}, fmt.Errorf("WireGuard: проверьте строку %d", i+1)
		}
		if current[k] != "" {
			switch k {
			case "address", "dns", "allowedips":
				v = current[k] + "," + v
			case "preup", "postup", "predown", "postdown":
				continue
			default:
				return Server{}, fmt.Errorf("WireGuard: повтор параметра в строке %d", i+1)
			}
		}
		current[k] = v
	}
	if len(peers) == 0 {
		return Server{}, errors.New("нет раздела [Peer]")
	}
	name := peers[0]["endpoint"]
	host, port, err := net.SplitHostPort(name)
	if err != nil {
		return Server{}, errors.New("укажите Endpoint в формате хост:порт")
	}
	m, err := newProxy(name, "wireguard", host, port)
	if err != nil {
		return Server{}, err
	}
	keep := peers[0]["persistentkeepalive"]
	if err := wgInterface(m, iface["privatekey"], iface["address"], iface["dns"], iface["mtu"], keep); err != nil {
		return Server{}, err
	}
	var list []*ymap
	for i, p := range peers {
		host, port, err := net.SplitHostPort(p["endpoint"])
		if err != nil || host == "" || p["allowedips"] == "" {
			return Server{}, fmt.Errorf("узел %d: нужны Endpoint и AllowedIPs", i+1)
		}
		if p["persistentkeepalive"] != keep {
			return Server{}, errors.New("Mihomo требует общий PersistentKeepalive для всех узлов")
		}
		peer := &ymap{}
		peer.add("server", host)
		if err := peer.number("port", port, 1, 65535); err != nil {
			return Server{}, err
		}
		if err := wgPeer(peer, p["publickey"], p["presharedkey"], p["allowedips"], p["reserved"]); err != nil {
			return Server{}, err
		}
		list = append(list, peer)
	}
	m.add("peers", list)
	return Server{Name: name, YAML: "- " + m.flow()}, nil
}
