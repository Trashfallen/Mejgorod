package main

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const sampleUUID = "11111111-2222-3333-4444-555555555555"

func sampleKey(c string) string {
	return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(c, 32)))
}
func sampleWG() string {
	return `# sample
[Interface]
Address = 10.1.1.2/32, fd00::2/128
PrivateKey = ` + sampleKey("a") + `
DNS = 192.0.2.10
MTU = 1380
PostUp = ignored

[Peer]
PublicKey = ` + sampleKey("b") + `
PresharedKey = ` + sampleKey("c") + `
Endpoint = 192.0.2.1:51820
AllowedIPs = 0.0.0.0/0
PersistentKeepalive = 25
[Peer]
PublicKey = ` + sampleKey("d") + `
Endpoint = [2001:db8::1]:51820
AllowedIPs = ::/0
PersistentKeepalive = 25`
}

func mixedLinks() string {
	enc := base64.RawURLEncoding.EncodeToString
	return strings.Join([]string{
		"vless://" + sampleUUID + "@192.0.2.1:443#V",
		"hy2://a%3Ab@192.0.2.2:443,8443-8445/?obfs=salamander&obfs-password=a%26b&sni=example.com#H",
		"hysteria2://pass@[2001:db8::3]/?insecure=1#H6",
		"trojan://a%40b@192.0.2.4:443?type=ws&path=%2Fa&sni=example.com#T",
		"ss://" + enc([]byte("aes-256-gcm:a:b")) + "@192.0.2.5:443#S",
		"ss://" + enc([]byte("chacha20-ietf-poly1305:a@b@192.0.2.5:8443")) + "#Old",
		"tuic://" + sampleUUID + ":pass@192.0.2.6:443?congestion_control=bbr&udp_relay_mode=native&alpn=h3#U",
		"tuic://token@192.0.2.6:8443#U4",
		"anytls://a%23b@192.0.2.7:443?sni=example.com&fp=chrome#A",
		"vmess://" + enc([]byte(`{"ps":"M","add":"192.0.2.8","port":443,"id":"`+sampleUUID+`","aid":"0","tls":"tls","net":"ws","host":"example.com","path":"/ws"}`)),
		"wg://" + sampleKey("a") + "@192.0.2.9:51820?address=10.1.2.3%2F32&publickey=" + sampleKey("b") + "&reserved=1,2,3#W",
	}, "\n")
}

func TestMixedLinks(t *testing.T) {
	for _, body := range []string{mixedLinks(), base64.StdEncoding.EncodeToString([]byte(mixedLinks()))} {
		servers, errs := parseSubscription(body)
		if len(errs) != 0 || len(servers) != 11 {
			t.Fatalf("%d: %v", len(servers), errs)
		}
		for i, s := range servers {
			info := s.info()
			if info.Type != strings.Fields("vless hysteria2 hysteria2 trojan ss ss tuic tuic anytls vmess wireguard")[i] || info.Host == "" || info.Port == "" {
				t.Fatal(info)
			}
			lines, err := s.entryLines()
			if err != nil {
				t.Fatal(err)
			}
			var items []map[string]any
			if err := yaml.Unmarshal([]byte(blockYAML(lines[0])), &items); err != nil {
				t.Fatal(err)
			}
			p := items[0]
			if p["name"] != s.Name || p["type"] != info.Type {
				t.Fatal(p)
			}
			if i == 1 && (p["password"] != "a:b" || p["obfs-password"] != "a&b" || info.Port != "443,8443-8445" || info.Net != "quic" || !strings.Contains(info.Sec, "Salamander")) {
				t.Fatal(p, info)
			}
			if i == 4 && p["password"] != "a:b" || i == 5 && p["password"] != "a@b" || i == 9 && p["servername"] != "example.com" {
				t.Fatal(p)
			}
		}
	}
}

func TestLinkVariants(t *testing.T) {
	for _, tc := range []struct{ link, want string }{
		{"vmess://" + sampleUUID + "@192.0.2.7:443?security=tls&type=grpc&serviceName=test", `grpc-service-name: "test"`},
		{"ss://aes-128-gcm:pass%40word@192.0.2.1:8080/?plugin=obfs-local%3Bobfs%3Dhttp%3Bobfs-host%3Dexample.com", `plugin-opts: {mode: "http", host: "example.com"}`},
		{"ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:a%2Fb@192.0.2.1:8888")), `password: "a%2Fb"`},
		{"hy2://pass@192.0.2.8:443?mport=4000-5000", `ports: "4000-5000"`},
		{"wireguard://" + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("\xff", 32))) + "@192.0.2.1:5000?publickey=" + sampleKey("a") + "&address=10.1.1.1", `type: "wireguard"`},
	} {
		_, entry, err := linkEntry(tc.link, "")
		if err != nil || !strings.Contains(entry, tc.want) {
			t.Errorf("want %s, got %s (%v)", tc.want, entry, err)
		}
	}
}

func TestBadLinks(t *testing.T) {
	for _, in := range []string{"hy2://secret@x:0", "hy2://secret@x:20-10", "hy2://secret@x:443?obfs=salamander", "trojan://x:443", "anytls://secret@x:66000", "tuic://x:secret@x:443", "ss://secret", "vmess://secret", "wg://secret@x:1", "[Interface]\nPrivateKey = secret"} {
		list, errs := parseServersInput(in)
		if len(list) > 0 || len(errs) == 0 || strings.Contains(strings.Join(errs, " "), "secret") {
			t.Errorf("%s: %v", in, errs)
		}
	}
}

func TestWGConfigAndRoutes(t *testing.T) {
	servers, errs := parseServersInput("\ufeff" + sampleWG())
	if len(errs) > 0 || len(servers) != 1 {
		t.Fatal(errs)
	}
	s := servers[0]
	if s.info().Type != "wireguard" || strings.Contains(s.YAML, "ignored") || !strings.Contains(s.YAML, "pre-shared-key") {
		t.Fatal(s)
	}
	ips := strings.Join(serverIPs(nil, servers), " ")
	if !strings.Contains(ips, "192.0.2.1/32") || !strings.Contains(ips, "2001:db8::1/128") {
		t.Fatal(ips)
	}
}

func TestMixedMihomo(t *testing.T) {
	exe := os.Getenv("MEJGOROD_TEST_CORE")
	if exe == "" {
		t.Skip("set MEJGOROD_TEST_CORE for offline verification")
	}
	dir := t.TempDir()
	a := &App{paths: Paths{CoreExe: exe, CheckHome: dir, UserConfig: dir + "/profile.yaml"}, settings: &SettingsStore{s: defaultSettings()}}
	servers, errs := parseServersInput(mixedLinks())
	wg, err := parseWGConfig(sampleWG())
	if err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	servers = append(servers, wg)
	if err := a.validateWithServers(servers); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.paths.UserConfig, []byte("proxy-groups:\n  - {name: Test, type: select, include-all: true}\nrules:\n  - MATCH,Test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.validateWithServers(servers); err != nil {
		t.Fatal(err)
	}
	if err := a.validateWithServers([]Server{{Name: "bad", YAML: "- {name: bad, type: unknown}"}}); err == nil {
		t.Fatal("core accepted invalid protocol")
	}
}
