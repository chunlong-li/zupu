package discovery

import (
	"database/sql"
	"log"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/hashicorp/mdns"
	"github.com/miekg/dns"
	"golang.org/x/net/ipv4"
)

const (
	// mDNS 组播地址/端口。只使用 IPv4 组播（224.0.0.251:5353），不创建任何 IPv6 监听。
	mdnsGroupIPv4 = "224.0.0.251"
	mdnsPort      = 5353
)

// MDNSEnv 返回环境变量 FAMILY_TREE_MDNS 的规范化取值（空 = 未设置）。
func MDNSEnv() string {
	return strings.ToLower(strings.TrimSpace(os.Getenv("FAMILY_TREE_MDNS")))
}

// MDNSEnvOverride 返回环境变量显式指定的开关：("0"/"1", true) 表示强制覆盖；第二项 false = 未指定/非法值。
func MDNSEnvOverride() (string, bool) {
	switch MDNSEnv() {
	case "1", "true", "on", "yes":
		return "1", true
	case "0", "false", "off", "no":
		return "0", true
	}
	return "", false
}

// MDNSEnabled 启动时判定顺序：
//  1. FAMILY_TREE_MDNS 环境变量显式 0/1（覆盖设置）；
//  2. settings.mdns_enabled（系统设置 → 服务器设置 的开关，默认 0）；
//  3. 默认关闭。
func MDNSEnabled(db *sql.DB) bool {
	if v, ok := MDNSEnvOverride(); ok {
		return v == "1"
	}
	if db == nil {
		return false
	}
	var setting string
	db.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'mdns_enabled'), '0')`).Scan(&setting)
	return setting == "1" || setting == "true"
}

// StartMDNS 在「局域网自动发现」开启时，用标准 mDNS/Bonjour 广播本服务（服务类型 _zupu._tcp）。
//
// 适用场景：
//   - 非容器安装（二进制 / tar.gz / zip 直接跑在宿主机）→ 多播可达局域网，手机 App 能自动发现；
//   - 容器安装必须用 host 网络（bridge 不转发多播，广播出不去）。
//
// 默认关闭（可在系统设置 → 服务器设置 开启）。开启后只监听 IPv4 的 5353/UDP，
// 不会绑定 IPv6 的 5353/UDP；需要临时覆盖时用环境变量 FAMILY_TREE_MDNS=1/0。
func StartMDNS(servicePort int, version string, db *sql.DB) {
	if !MDNSEnabled(db) {
		if v := MDNSEnv(); v == "0" || v == "false" || v == "off" || v == "no" {
			log.Printf("[发现] mDNS 已关闭（环境变量 FAMILY_TREE_MDNS=%s）", v)
		} else {
			log.Printf("[发现] mDNS 默认关闭（可在 系统设置→服务器设置 开启「局域网自动发现」）")
		}
		return
	}
	port := servicePort
	if p := observed(); p > 0 { // 复用「从请求里学到的对外端口」
		port = p
	}
	name := "zupu"
	if v := strings.TrimSpace(os.Getenv("FAMILY_TREE_MDNS_NAME")); v != "" {
		name = v
	}
	instance := name + "-" + strconv.Itoa(port)

	txt := []string{"app=zupu", "path=/", "name=族谱系统", "port=" + strconv.Itoa(port)}
	if version != "" {
		txt = append(txt, "version="+version)
	}

	// 只传一个首选的局域网 IPv4 地址：这样 A 记录是 IPv4，AAAA 记录为空，
	// 服务不会对外暴露 IPv6 地址，也不会把 Docker 网桥地址广播给手机。
	ips := pickLanIPs()
	if len(ips) == 0 {
		log.Printf("[发现] mDNS 未启动：没有可用的局域网 IPv4 地址")
		return
	}

	// 目标主机名用标准的 <hostname>.local.（与系统 avahi 发布一致），
	// 否则 hashicorp 默认的 "<hostname>." 可能让手机解析 SRV 目标失败。
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "zupu"
	}
	host = strings.TrimSuffix(strings.TrimSpace(host), ".")
	host = strings.TrimSuffix(host, ".local") + ".local."

	svc, err := mdns.NewMDNSService(instance, "_zupu._tcp", "", host, port, ips, txt)
	if err != nil {
		log.Printf("[发现] mDNS 服务构造失败：%v", err)
		return
	}
	if err := startMDNSv4(svc); err != nil {
		log.Printf("[发现] mDNS 广播启动失败（容器内需 host 网络）：%v", err)
		return
	}
	log.Printf("[发现] mDNS 已广播（仅 IPv4 5353/UDP）：%s _zupu._tcp 端口 %d", instance, port)
}

// startMDNSv4 自己实现一个最小的 IPv4-only mDNS 应答器。
//
// 不用 github.com/hashicorp/mdns 的 NewServer 是因为它无条件同时创建
// "udp4" 和 "udp6" 两个 5353 监听，无法只绑 IPv4（飞牛应用商店审核要求默认不监听公网 IPv6）。
// 这里复用它的 Zone 记录生成逻辑，但只用 net.ListenMulticastUDP("udp4", ...) 绑定 224.0.0.251:5353。
func startMDNSv4(zone mdns.Zone) error {
	group := &net.UDPAddr{IP: net.ParseIP(mdnsGroupIPv4), Port: mdnsPort}
	conn, err := net.ListenMulticastUDP("udp4", nil, group)
	if err != nil {
		return err
	}
	// net.ListenMulticastUDP 默认关闭组播回环（IP_MULTICAST_LOOP=0），本机上的发现端
	// （例如同机浏览器/模拟器）看不到应答；这里打开回环，本机与局域网都能搜到。
	// 只作用于 IPv4 套接字，不会额外创建 IPv6 监听。
	if pc := ipv4.NewPacketConn(conn); pc != nil {
		_ = pc.SetMulticastLoopback(true)
	}
	go mdnsServeConn(conn, zone)
	return nil
}

// mdnsServeConn 是最小 mDNS 查询应答循环：解析查询、用 Zone 生成记录、按原协议应答。
func mdnsServeConn(conn *net.UDPConn, zone mdns.Zone) {
	defer conn.Close()
	group := &net.UDPAddr{IP: net.ParseIP(mdnsGroupIPv4), Port: mdnsPort}
	buf := make([]byte, 65536)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		var query dns.Msg
		if err := query.Unpack(buf[:n]); err != nil {
			continue
		}
		// 只应答标准查询；忽略别的应答/反向查询，避免回环。
		if query.Response || query.Opcode != dns.OpcodeQuery || query.Rcode != 0 {
			continue
		}
		var multicastRecs, unicastRecs []dns.RR
		for _, q := range query.Question {
			recs := zone.Records(q)
			if len(recs) == 0 {
				continue
			}
			if q.Qclass&(1<<15) != 0 { // QU 位：请求单播应答
				unicastRecs = append(unicastRecs, recs...)
			} else {
				multicastRecs = append(multicastRecs, recs...)
			}
		}
		reply := func(recs []dns.RR, dst *net.UDPAddr, echoQuestion bool) {
			if len(recs) == 0 {
				return
			}
			resp := &dns.Msg{
				MsgHdr: dns.MsgHdr{
					Response:      true,
					Authoritative: true,
					Opcode:        dns.OpcodeQuery,
				},
				Compress: true,
				Answer:   recs,
			}
			if echoQuestion {
				resp.Id = query.Id
				resp.Question = query.Question
			}
			packet, err := resp.Pack()
			if err != nil {
				return
			}
			_, _ = conn.WriteToUDP(packet, dst)
		}
		// 来自 5353 的标准 mDNS 查询：常规记录组播应答；QU 位要求单播。
		// 来自临时端口的老式（legacy unicast）查询：按 RFC 6762 §6.7 单播回给来源，并回显 Question。
		if from.Port != mdnsPort {
			reply(multicastRecs, from, true)
		} else {
			reply(multicastRecs, group, false)
		}
		reply(unicastRecs, from, true)
	}
}

// pickLanIPs 挑一个最像「局域网」的 IPv4 地址（优先 192.168 / 10 / 172.16-31，并避开虚拟网桥）。
// 只广播一个地址，避免把 docker0 / br-* 的地址塞进 A 记录、让手机连错 IP。
func pickLanIPs() []net.IP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	bestScore := -1
	var best string
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		virtual := strings.HasPrefix(i.Name, "docker") || strings.HasPrefix(i.Name, "br-") ||
			strings.HasPrefix(i.Name, "veth") || strings.HasPrefix(i.Name, "virbr") ||
			strings.HasPrefix(i.Name, "tun") || strings.HasPrefix(i.Name, "tap")
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP.To4() == nil {
				continue
			}
			ip := ipnet.IP.To4()
			if ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			s := ip.String()
			score := 1
			switch {
			case strings.HasPrefix(s, "192.168."):
				score = 5
			case strings.HasPrefix(s, "10."):
				score = 4
			case strings.HasPrefix(s, "172."):
				score = 3
			}
			if virtual {
				score -= 2
			}
			if score > bestScore {
				bestScore = score
				best = s
			}
		}
	}
	if best == "" {
		return nil
	}
	if ip := net.ParseIP(best); ip != nil {
		return []net.IP{ip.To4()}
	}
	return nil
}
