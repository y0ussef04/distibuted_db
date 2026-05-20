package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"distdb/internal/node"
)

func main() {
	id := flag.Int("id", 1, "node ID (each laptop MUST use a different id: 1, 2, or 3)")
	name := flag.String("name", "", "your name for logs (e.g. Ahmed, Sara)")
	addr := flag.String("addr", ":9001", "this node's address for the cluster (LAN IP:port for lab)")
	bind := flag.String("bind", "", "listen address (default: 0.0.0.0:port for LAN IP, 127.0.0.1:port for local)")
	role := flag.String("role", "master", "master or slave")
	peers := flag.String("peers", "", "comma-separated peer addresses (their LAN IP:port)")
	master := flag.String("master", "", "master address (required for slaves)")
	cluster := flag.String("cluster-ids", "1,2,3", "comma-separated IDs of all nodes")
	verbose := flag.Bool("verbose", true, "log requests, replication, and peer connectivity")
	flag.Parse()

	clusterIDs := parseInts(*cluster)
	peerList := splitCSV(*peers)

	advertise, listen := resolveAddrs(*addr, *bind)
	displayName := *name
	if displayName == "" {
		displayName = fmt.Sprintf("node-%d", *id)
	}
	warnIDPortMismatch(*id, advertise)

	var r node.Role
	switch strings.ToLower(*role) {
	case "master":
		r = node.RoleMaster
	case "slave":
		r = node.RoleSlave
	default:
		log.Fatalf("invalid role %q", *role)
	}

	masterAddr := *master
	if r == node.RoleMaster && masterAddr == "" {
		masterAddr = advertise
	}

	cfg := node.Config{
		ID:         *id,
		Name:       displayName,
		Addr:       advertise,
		ListenAddr: listen,
		Peers:      peerList,
		ClusterIDs: clusterIDs,
		Role:       r,
		Master:     masterAddr,
		MasterID:   1,
		Verbose:    *verbose,
	}

	printNetworkHint(advertise, listen)
	printThisNodeBanner(*id, displayName, *role, advertise)

	n := node.New(cfg)
	if err := n.Start(); err != nil {
		log.Fatal(err)
	}

	log.Printf("%s is RUNNING on THIS laptop. (Other lines about REMOTE are your teammates' nodes.)", displayName)
	log.Printf("test: go run ./cmd/client -addr %s ping", advertise)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	log.Println("shutting down...")
	n.Stop()
}

// resolveAddrs: ":9001" -> local dev; "192.168.1.3:9001" -> listen on 0.0.0.0:9001
func resolveAddrs(addr, bind string) (advertise, listen string) {
	if !strings.Contains(addr, ":") {
		addr = addr + ":9001"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		log.Fatalf("invalid -addr %q: %v", addr, err)
	}

	if bind != "" {
		return addr, bind
	}

	if host == "" || strings.HasPrefix(addr, ":") {
		advertise = "127.0.0.1:" + port
		listen = advertise
		return advertise, listen
	}

	advertise = net.JoinHostPort(host, port)
	listen = "0.0.0.0:" + port
	return advertise, listen
}

func printThisNodeBanner(id int, name, role, addr string) {
	log.Println("==============================================")
	log.Printf("  THIS LAPTOP = id %d | name %q | role %s", id, name, role)
	log.Printf("  address %s", addr)
	log.Println("  Each student uses a DIFFERENT -id (1, 2, or 3)")
	log.Println("==============================================")
}

func warnIDPortMismatch(id int, addr string) {
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return
	}
	expected := fmt.Sprintf("%d", 9000+id)
	if portStr != expected {
		log.Printf("WARNING: -id=%d usually pairs with port %s (you use :%s)", id, expected, portStr)
	}
}

func printNetworkHint(advertise, listen string) {
	log.Printf("cluster address: %s | bind: %s", advertise, listen)
	if strings.HasPrefix(advertise, "127.") {
		log.Println("TIP: for lab with classmates, use -addr=YOUR_WIFI_IP:port (run ipconfig)")
		return
	}
	log.Println("share this address with teammates for -peers and -master")
	printLocalIPs()
}

func printLocalIPs() {
	ifaces, err := net.Interfaces()
	if err != nil {
		return
	}
	log.Println("--- IPs on this PC ---")
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.To4() == nil {
				continue
			}
			log.Printf("  %s on %s", ip.String(), iface.Name)
		}
	}
	log.Println("----------------------")
}

func splitCSV(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseInts(s string) []int {
	parts := splitCSV(s)
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			log.Fatalf("invalid cluster id %q", p)
		}
		out = append(out, n)
	}
	return out
}
