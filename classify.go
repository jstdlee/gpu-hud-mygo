package main

import (
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Port category: name plus its color.
type portCat struct {
	name string
	col  ui.Color
}

// remoteCfg is one entry of the settings' remote-host list: an ssh
// target plus whether it is enabled (only enabled ones get a dashboard
// block and a sampling goroutine).
type remoteCfg struct {
	name    string
	enabled bool
}

// hudWidth is the window's fixed width (D 2026-12-06 round 7: the
// 宽度 slider is gone; the window keeps one default size).
const hudWidth = 506

// settings holds every in-memory setting of the panel. Persistence comes
// later; the fields start at the stitch's defaults.
type settings struct {
	darkMode bool
	language string
	// winOpacity is the single 窗口不透明度 (D 2026-12-06 round 8
	// item 8): it drives mygo's window-level SetOpacity on the main
	// and settings windows, so the whole window surface — background
	// and content alike — turns transparent together under WM
	// compositing. It replaces the old winAlpha + contentOpa pair.
	winOpacity   float64
	bgOpacity    float64
	bgColor      ui.Color
	accent       ui.Color
	fontSize     float64
	imagePath    string
	imageMode    string
	imageScale   float64
	imageOpacity float64
	alwaysOnTop  bool
	lockPos      bool
	showHistory  bool
	intervalMS   float64
	remotes      []remoteCfg
	addRemote    string
	portLLM      string
	portWeb      string
	portProxy    string
	// colWidths holds the user-dragged table column widths (round 8
	// item 4), keyed "<table>.<column>"; missing keys fall back to the
	// column's default width.
	colWidths map[string]float64
}

func defaultSettings() settings {
	return settings{
		darkMode:     true,
		language:     "简体中文",
		winOpacity:   1.0,
		bgOpacity:    0.79,
		bgColor:      ui.Hex("#0D0F12"),
		accent:       ui.Hex("#24C568"),
		fontSize:     15,
		imagePath:    "",
		imageMode:    "tile",
		imageScale:   1.0,
		imageOpacity: 0.55,
		alwaysOnTop:  true,
		lockPos:      false,
		showHistory:  true,
		intervalMS:   1000,
		remotes:      []remoteCfg{{name: "leilei@dgx2", enabled: true}},
		portLLM:      "1234,4000,5000-5001,7860-7869,8000-8099,8188,8888",
		portWeb:      "80,443,3000-3999,4200,4321,5173-5174,8100-8999",
		portProxy:    "1080-1089,3128,7890-7899,8118,9050-9051,9150",
	}
}

// portRanges is a parsed list of inclusive port ranges.
type portRanges []struct{ lo, hi uint32 }

func parsePortRanges(s string) portRanges {
	var out portRanges
	for _, tok := range strings.Split(s, ",") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		lo, hi := uint32(0), uint32(0)
		if i := strings.IndexByte(tok, '-'); i >= 0 {
			a, err1 := strconv.ParseUint(strings.TrimSpace(tok[:i]), 10, 32)
			b, err2 := strconv.ParseUint(strings.TrimSpace(tok[i+1:]), 10, 32)
			if err1 != nil || err2 != nil || a == 0 || a > 65535 || b > 65535 {
				continue
			}
			lo, hi = uint32(a), uint32(b)
		} else {
			a, err := strconv.ParseUint(tok, 10, 32)
			if err != nil || a == 0 || a > 65535 {
				continue
			}
			lo, hi = uint32(a), uint32(a)
		}
		if hi < lo {
			lo, hi = hi, lo
		}
		out = append(out, struct{ lo, hi uint32 }{lo, hi})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].lo < out[j].lo })
	return out
}

func (r portRanges) has(port uint32) bool {
	for _, p := range r {
		if port >= p.lo && port <= p.hi {
			return true
		}
	}
	return false
}

// Process-name hints, as the imgui baseline's PortRules::classify.
var (
	llmNames = []string{"ollama", "llama-server", "llama_cpp", "llama.cpp", "llamafile", "vllm", "sglang",
		"lmstudio", "lm-studio", "koboldcpp", "text-generation", "tabbyapi", "exllama",
		"mlc_llm", "localai", "litellm", "tensorrt_llm", "trtllm", "llm-server"}
	proxyNames = []string{"clash", "mihomo", "v2ray", "xray", "sing-box", "privoxy", "squid", "shadowsocks",
		"ss-local", "ss-server", "trojan", "hysteria", "gost", "frpc", "frps", "tinyproxy",
		"3proxy", "sockd", "redsocks", "naive"}
	webNames = []string{"nginx", "caddy", "httpd", "apache2", "lighttpd", "traefik", "vite", "next-server"}
)

func anyName(list []string, s string) bool {
	s = strings.ToLower(s)
	for _, n := range list {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

// classifyPort names a socket's category: process hints first, then the
// user's ranges, then the well-known services table, else 其他.
func classifyPort(port uint32, proto, proc string, cfg settings) portCat {
	llm := parsePortRanges(cfg.portLLM)
	web := parsePortRanges(cfg.portWeb)
	proxy := parsePortRanges(cfg.portProxy)

	if proc != "" {
		switch {
		case anyName(llmNames, proc):
			return portCat{"catLLM", catLLM}
		case anyName(proxyNames, proc):
			return portCat{"catProxy", catProxy}
		case anyName(webNames, proc):
			return portCat{"catWeb", catWeb}
		}
	}
	switch {
	case proxy.has(port):
		return portCat{"catProxy", catProxy}
	case llm.has(port):
		return portCat{"catLLM", catLLM}
	case web.has(port):
		return portCat{"catWeb", catWeb}
	}
	if serviceName(port, proto == "udp") {
		return portCat{"catService", catService}
	}
	return portCat{"catOther", catOther}
}

// svc is one well-known service; proto: 0 both, 1 tcp only, 2 udp only.
type svc struct {
	port  uint32
	name  string
	proto int
}

func serviceName(port uint32, udp bool) bool {
	for _, e := range services {
		if e.port == port && (e.proto == 0 || (e.proto == 2) == udp) {
			return true
		}
	}
	return false
}

// services is the well-known service port table (from the imgui baseline).
var services = []svc{
	{20, "ftp-data", 1}, {21, "ftp", 1}, {22, "ssh", 1}, {23, "telnet", 1}, {25, "smtp", 1}, {53, "dns", 0},
	{67, "dhcp", 2}, {68, "dhcp", 2}, {69, "tftp", 2}, {80, "http", 1}, {110, "pop3", 1}, {111, "rpcbind", 0},
	{123, "ntp", 2}, {137, "netbios", 2}, {138, "netbios", 2}, {139, "netbios", 1}, {143, "imap", 1},
	{161, "snmp", 2}, {389, "ldap", 1}, {443, "https", 0}, {445, "smb", 1}, {465, "smtps", 1}, {500, "ike", 2},
	{514, "syslog", 2}, {546, "dhcpv6", 2}, {547, "dhcpv6", 2}, {548, "afp", 1}, {587, "submission", 1},
	{631, "ipp/cups", 0}, {636, "ldaps", 1}, {853, "dns-tls", 1}, {873, "rsync", 1}, {993, "imaps", 1},
	{995, "pop3s", 1}, {1080, "socks", 1}, {1194, "openvpn", 0}, {1234, "lm-studio", 1}, {1433, "mssql", 1},
	{1883, "mqtt", 1}, {1900, "ssdp", 2}, {2049, "nfs", 0}, {2375, "docker", 1}, {2376, "docker-tls", 1},
	{2379, "etcd", 1}, {3000, "dev/grafana", 1}, {3128, "squid", 1}, {3306, "mysql", 1}, {3389, "rdp", 0},
	{3478, "stun", 2}, {4000, "litellm", 1}, {4200, "angular", 1}, {4321, "astro", 1}, {4500, "ipsec-nat", 2},
	{5000, "flask/textgen", 1}, {5001, "textgen-api", 1}, {5037, "adb", 1}, {5173, "vite", 1}, {5353, "mdns", 2},
	{5355, "llmnr", 0}, {5432, "postgres", 1}, {5672, "amqp", 1}, {5900, "vnc", 1}, {5901, "vnc", 1},
	{6006, "tensorboard", 1}, {6379, "redis", 1}, {6443, "k8s-api", 1}, {6881, "bittorrent", 0},
	{7860, "gradio", 1}, {7890, "clash", 1}, {7891, "clash-socks", 1}, {7897, "clash-verge", 1},
	{8000, "vllm/http", 1}, {8080, "llama.cpp/http", 1}, {8081, "http-alt", 1}, {8118, "privoxy", 1},
	{8188, "comfyui", 1}, {8265, "ray", 1}, {8384, "syncthing", 1}, {8443, "https-alt", 1}, {8883, "mqtts", 1},
	{8888, "jupyter", 1}, {9000, "minio/php-fpm", 1}, {9050, "tor-socks", 1}, {9051, "tor-ctl", 1},
	{9090, "prometheus", 1}, {9100, "node-exporter", 1}, {9150, "tor-browser", 1}, {9200, "elasticsearch", 1},
	{9418, "git", 1}, {10808, "v2ray-socks", 1}, {10809, "v2ray-http", 1}, {11211, "memcached", 0},
	{11434, "ollama", 1}, {21027, "syncthing", 2}, {22000, "syncthing", 0}, {27017, "mongodb", 1},
	{30000, "sglang", 1}, {41641, "tailscale", 2}, {51820, "wireguard", 2},
}
