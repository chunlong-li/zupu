// mdns-sidecar：只干一件事——把族谱服务通过 mDNS 广播到局域网。
// 跑在宿主机网络里（network_mode: host），所以多播能出网卡；
// 主应用仍留在 bridge 网络里，只暴露它自己的端口，安全性不降。
package main

import (
	"net"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/mdns"
)

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func main() {
	name := env("ADVERTISE_NAME", "族谱系统")
	portStr := env("ADVERTISE_PORT", "8888")
	host := env("ADVERTISE_HOST", "") // 为空则由 mdns 自动选网卡地址
	version := env("ADVERTISE_VERSION", "")
	path := env("ADVERTISE_PATH", "/")

	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		log.Fatalf("ADVERTISE_PORT 非法: %q", portStr)
	}

	txt := []string{"path=" + path, "app=zupu"}
	if version != "" {
		txt = append(txt, "version="+version)
	}

	// 实例名带端口，避免同机多实例重名冲突
	instance := name + " :" + portStr

	// 没显式指定 host 时，自动挑本机一个局域网 IPv4（容器 host 网络下就是宿主机地址）；
	// hashicorp/mdns 自带的探测在某些容器/多网卡环境会失败（DRAGON: could not determine host IP），
	// 所以这里自己挑，挑不到再退回默认行为。
	var ips []net.IP
	if host != "" {
		// 显式给了 IPv4 就用它
		if ip := net.ParseIP(host); ip != nil {
			ips = []net.IP{ip.To4()}
		} else {
			host = "" // 给的是主机名，交给 mdns 自己解析
		}
	}
	if len(ips) == 0 {
		if picked := pickLanIP(); picked != "" {
			if ip := net.ParseIP(picked); ip != nil {
				ips = []net.IP{ip.To4()}
			}
		}
	}

	svc, err := mdns.NewMDNSService(instance, "_zupu._tcp", "", host, port, ips, txt)
	if err != nil {
		log.Fatalf("构造 mDNS 服务失败: %v", err)
	}
	server, err := mdns.NewServer(&mdns.Config{Zone: svc})
	if err != nil {
		log.Fatalf("启动 mDNS 广播失败: %v", err)
	}
	defer server.Shutdown()

	log.Printf("mDNS 已广播：%s _zupu._tcp %s:%d（%s）", instance, env("ADVERTISE_HOST", "自动"), port, version)
	// 常驻；每 30 秒打一条心跳，方便 docker logs 观察
	for {
		time.Sleep(30 * time.Second)
		log.Printf("mDNS 心跳：%s 仍在广播（端口 %d）", instance, port)
	}
}

// pickLanIP 挑一个局域网 IPv4（优先 192.168/10./172.16-31）
func pickLanIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	var fallback string
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP.To4() == nil {
				continue
			}
			ip := ipnet.IP
			if ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			s := ip.String()
			if strings.HasPrefix(s, "192.168.") || strings.HasPrefix(s, "10.") {
				return s
			}
			if len(s) > 4 && (strings.HasPrefix(s, "172.16.") || strings.HasPrefix(s, "172.17.") ||
				strings.HasPrefix(s, "172.18.") || strings.HasPrefix(s, "172.19.") ||
				strings.HasPrefix(s, "172.2") || strings.HasPrefix(s, "172.30.") || strings.HasPrefix(s, "172.31.")) {
				return s
			}
			if fallback == "" {
				fallback = s
			}
		}
	}
	return fallback
}
