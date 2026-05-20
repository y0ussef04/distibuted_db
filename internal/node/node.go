package node

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"distdb/internal/protocol"
	"distdb/internal/store"
)

type Role string

const (
	RoleMaster Role = "master"
	RoleSlave  Role = "slave"
)

var promptMu sync.Mutex

type forwardedInsertRequest struct {
	Type      string    `json:"type"`
	Operation string    `json:"operation"`
	Database  string    `json:"database"`
	Table     string    `json:"table"`
	Data      store.Row `json:"data"`
	RequestID string    `json:"requestId"`
}

type Config struct {
	ID         int
	Name       string   // display name in logs (e.g. student name); default node-N
	Addr       string   // address other nodes use to reach this node (LAN IP:port)
	ListenAddr string   // bind address (often 0.0.0.0:port); empty = use Addr
	Peers      []string // other node addresses
	ClusterIDs []int    // all node IDs in the cluster (for failover)
	Role       Role
	Master     string // current master address
	MasterID   int    // node ID of the initial master
	Verbose    bool   // log requests, replication, and peer connectivity
}

type Node struct {
	cfg   Config
	store *store.Store
	ln    net.Listener

	mu         sync.RWMutex
	role       Role
	masterAddr string
	masterID   int
	isLeader   bool

	stopCh chan struct{}
	wg     sync.WaitGroup
}

func New(cfg Config) *Node {
	if len(cfg.ClusterIDs) == 0 {
		cfg.ClusterIDs = []int{cfg.ID}
	}
	if cfg.Master == "" && cfg.Role == RoleMaster {
		cfg.Master = cfg.Addr
	}
	if cfg.MasterID == 0 {
		cfg.MasterID = 1
	}
	n := &Node{
		cfg:        cfg,
		store:      store.New(),
		role:       cfg.Role,
		masterAddr: cfg.Master,
		masterID:   cfg.MasterID,
		isLeader:   cfg.Role == RoleMaster,
		stopCh:     make(chan struct{}),
	}
	if n.masterAddr == "" {
		n.masterAddr = cfg.Addr
	}
	if n.cfg.Name == "" {
		n.cfg.Name = fmt.Sprintf("node-%d", cfg.ID)
	}
	return n
}

func (n *Node) localTag() string {
	return fmt.Sprintf("[LOCAL id=%d %s]", n.cfg.ID, n.cfg.Name)
}

func remoteTag(resp protocol.Response, addr string) string {
	if resp.NodeID > 0 {
		name := resp.NodeName
		if name == "" {
			name = fmt.Sprintf("node-%d", resp.NodeID)
		}
		return fmt.Sprintf("[REMOTE id=%d %s @ %s]", resp.NodeID, name, addr)
	}
	return fmt.Sprintf("[REMOTE @ %s]", addr)
}

func (n *Node) Start() error {
	listen := n.cfg.ListenAddr
	if listen == "" {
		listen = n.cfg.Addr
	}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	n.ln = ln
	log.Printf("%s listening on %s (cluster addr %s) role=%s master=%s",
		n.localTag(), listen, n.cfg.Addr, n.role, n.masterAddr)

	n.wg.Add(1)
	go n.acceptLoop()

	if n.role == RoleSlave {
		n.wg.Add(1)
		go n.heartbeatLoop()
	}

	n.wg.Add(1)
	go n.peerCheckLoop()

	return nil
}

func (n *Node) Stop() {
	close(n.stopCh)
	if n.ln != nil {
		_ = n.ln.Close()
	}
	n.wg.Wait()
}

func (n *Node) acceptLoop() {
	defer n.wg.Done()
	for {
		conn, err := n.ln.Accept()
		if err != nil {
			select {
			case <-n.stopCh:
				return
			default:
				log.Printf("%s accept error: %v", n.localTag(), err)
				continue
			}
		}
		go n.handleConn(conn)
	}
}

func (n *Node) handleConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	var req protocol.Request
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		n.writeResp(conn, protocol.Response{OK: false, Message: "invalid JSON: " + err.Error()})
		return
	}
	if t, ok := raw["type"]; ok {
		var typ string
		if err := json.Unmarshal(t, &typ); err == nil && typ == "WRITE_REQUEST" {
			var fw forwardedInsertRequest
			if err := json.Unmarshal([]byte(line), &fw); err != nil {
				n.writeResp(conn, protocol.Response{OK: false, Message: "invalid forwarded request: " + err.Error()})
				return
			}
			if strings.ToUpper(fw.Operation) != "INSERT" {
				n.writeResp(conn, protocol.Response{OK: false, Message: "unsupported forwarded operation"})
				return
			}
			req = protocol.Request{
				Action:    protocol.ActionInsert,
				DB:        fw.Database,
				Table:     fw.Table,
				Row:       fw.Data,
				RequestID: fw.RequestID,
			}
		} else {
			if err := json.Unmarshal([]byte(line), &req); err != nil {
				n.writeResp(conn, protocol.Response{OK: false, Message: "invalid JSON: " + err.Error()})
				return
			}
		}
	} else {
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			n.writeResp(conn, protocol.Response{OK: false, Message: "invalid JSON: " + err.Error()})
			return
		}
	}
	n.logf("%s <- %s | action=%s replicate=%v db=%s table=%s",
		n.localTag(), conn.RemoteAddr(), req.Action, req.Replicate, req.DB, req.Table)
	resp := n.dispatch(req)
	if n.cfg.Verbose && resp.OK {
		n.logf("%s -> %s | action=%s ok", n.localTag(), conn.RemoteAddr(), req.Action)
	}
	n.writeResp(conn, resp)
}

func (n *Node) dispatch(req protocol.Request) protocol.Response {
	switch req.Action {
	case protocol.ActionPing:
		return protocol.Response{
			OK: true, Message: "pong", Role: string(n.currentRole()),
			NodeID: n.cfg.ID, NodeName: n.cfg.Name,
		}
	case protocol.ActionPromote:
		n.applyPromotion(req.DB)
		return protocol.Response{OK: true, Message: "acknowledged promotion", Role: string(n.currentRole())}
	default:
		return n.execute(req)
	}
}

func (n *Node) execute(req protocol.Request) protocol.Response {
	if req.Replicate {
		return n.applyLocal(req)
	}

	if req.Action == protocol.ActionInsert && !n.isMaster() {
		return n.forwardInsertToMaster(req)
	}

	if req.Action == protocol.ActionInsert && n.isMaster() {
		return n.handleMasterInsert(req)
	}

	// Slaves: read-only. All writes + schema (create/drop) must be handled by the master.
	if !n.isMaster() && n.isMasterExclusive(req.Action) {
		master := n.getMasterAddr()
		log.Printf("%s forwarding %s to master %s", n.localTag(), req.Action, master)
		if master == n.cfg.Addr {
			msg := fmt.Sprintf("%s rejected — current master address is local but this node is not master", req.Action)
			log.Printf("%s %s", n.localTag(), msg)
			return protocol.Response{OK: false, Message: msg}
		}
		resp, err := Call(master, req)
		if err != nil {
			msg := fmt.Sprintf("forward to master failed: %v", err)
			log.Printf("%s %s", n.localTag(), msg)
			return protocol.Response{OK: false, Message: msg}
		}
		return resp
	}

	resp := n.applyLocal(req)
	if !resp.OK {
		return resp
	}
	if n.isMaster() && n.shouldReplicate(req.Action) {
		go n.replicateToPeers(req)
	}
	return resp
}

// isMasterExclusive: create, drop, and all writes — any slave must reject (any port/IP).
func (n *Node) isMasterExclusive(action string) bool {
	switch action {
	case protocol.ActionCreateDB, protocol.ActionCreateTable, protocol.ActionDropDB,
		protocol.ActionInsert, protocol.ActionUpdate, protocol.ActionDelete,
		protocol.ActionDeleteTable:
		return true
	default:
		return false
	}
}

func (n *Node) applyLocal(req protocol.Request) protocol.Response {
	switch req.Action {
	case protocol.ActionCreateDB:
		if err := n.store.CreateDB(req.DB); err != nil {
			return protocol.Response{OK: false, Message: err.Error()}
		}
		return protocol.Response{OK: true, Message: "database created"}

	case protocol.ActionDropDB:
		if err := n.store.DropDB(req.DB); err != nil {
			return protocol.Response{OK: false, Message: err.Error()}
		}
		return protocol.Response{OK: true, Message: "database dropped"}

	case protocol.ActionCreateTable:
		if err := n.store.CreateTable(req.DB, req.Table, req.Columns); err != nil {
			return protocol.Response{OK: false, Message: err.Error()}
		}
		return protocol.Response{OK: true, Message: "table created"}

	case protocol.ActionDeleteTable:
		if err := n.store.DeleteTable(req.DB, req.Table); err != nil {
			return protocol.Response{OK: false, Message: err.Error()}
		}
		return protocol.Response{OK: true, Message: "table deleted"}

	case protocol.ActionInsert:
		key, err := n.store.Insert(req.DB, req.Table, req.Row)
		if err != nil {
			return protocol.Response{OK: false, Message: err.Error()}
		}
		return protocol.Response{OK: true, Message: "inserted", Key: key}

	case protocol.ActionSelect:
		rows, err := n.store.Select(req.DB, req.Table)
		if err != nil {
			return protocol.Response{OK: false, Message: err.Error()}
		}
		return protocol.Response{OK: true, Rows: rows}

	case protocol.ActionUpdate:
		if err := n.store.Update(req.DB, req.Table, req.Key, req.Row); err != nil {
			return protocol.Response{OK: false, Message: err.Error()}
		}
		return protocol.Response{OK: true, Message: "updated"}

	case protocol.ActionDelete:
		if err := n.store.Delete(req.DB, req.Table, req.Key); err != nil {
			return protocol.Response{OK: false, Message: err.Error()}
		}
		return protocol.Response{OK: true, Message: "deleted"}

	case protocol.ActionSearch:
		rows, err := n.store.Search(req.DB, req.Table, req.Column, req.Value)
		if err != nil {
			return protocol.Response{OK: false, Message: err.Error()}
		}
		return protocol.Response{OK: true, Rows: rows}

	case protocol.ActionListDBs:
		return protocol.Response{OK: true, List: n.store.ListDBs()}

	case protocol.ActionListTables:
		list, err := n.store.ListTables(req.DB)
		if err != nil {
			return protocol.Response{OK: false, Message: err.Error()}
		}
		return protocol.Response{OK: true, List: list}

	default:
		return protocol.Response{OK: false, Message: "unknown action: " + req.Action}
	}
}

func (n *Node) shouldReplicate(action string) bool {
	return n.isMasterExclusive(action)
}

func (n *Node) handleMasterInsert(req protocol.Request) protocol.Response {
	if req.RequestID == "" {
		req.RequestID = generateRequestID()
	}
	log.Printf("%s Incoming INSERT request from slave: db=%s table=%s data=%v requestId=%s",
		n.localTag(), req.DB, req.Table, req.Row, req.RequestID)
	approved := askYesNo("Approve this INSERT? (y/n): ")
	if !approved {
		log.Printf("%s INSERT rejected requestId=%s", n.localTag(), req.RequestID)
		return protocol.Response{
			OK:        false,
			Status:    "REJECTED",
			Message:   "Insert rejected by master",
			RequestID: req.RequestID,
		}
	}
	key, err := n.store.Insert(req.DB, req.Table, req.Row)
	if err != nil {
		log.Printf("%s INSERT failed requestId=%s: %v", n.localTag(), req.RequestID, err)
		return protocol.Response{
			OK:        false,
			Status:    "ERROR",
			Message:   err.Error(),
			RequestID: req.RequestID,
		}
	}
	log.Printf("%s INSERT approved requestId=%s", n.localTag(), req.RequestID)
	resp := protocol.Response{
		OK:        true,
		Status:    "OK",
		Message:   "Insert approved and executed",
		Key:       key,
		RequestID: req.RequestID,
	}
	if n.shouldReplicate(req.Action) {
		go n.replicateToPeers(req)
	}
	return resp
}

func (n *Node) forwardInsertToMaster(req protocol.Request) protocol.Response {
	master := n.getMasterAddr()
	if req.RequestID == "" {
		req.RequestID = generateRequestID()
	}
	wrapper := forwardedInsertRequest{
		Type:      "WRITE_REQUEST",
		Operation: "INSERT",
		Database:  req.DB,
		Table:     req.Table,
		Data:      req.Row,
		RequestID: req.RequestID,
	}
	data, err := json.Marshal(wrapper)
	if err != nil {
		log.Printf("%s failed to marshal forwarded insert: %v", n.localTag(), err)
		return protocol.Response{OK: false, Message: err.Error(), RequestID: req.RequestID, Status: "REJECTED"}
	}
	log.Printf("%s forwarding INSERT to master %s requestId=%s db=%s table=%s",
		n.localTag(), master, req.RequestID, req.DB, req.Table)
	conn, err := net.DialTimeout("tcp", master, 5*time.Second)
	if err != nil {
		msg := fmt.Sprintf("forward to master failed: %v", err)
		log.Printf("%s %s", n.localTag(), msg)
		return protocol.Response{OK: false, Message: msg, RequestID: req.RequestID, Status: "REJECTED"}
	}
	defer conn.Close()
	if _, err := conn.Write(append(data, '\n')); err != nil {
		msg := fmt.Sprintf("failed to send forwarded insert: %v", err)
		log.Printf("%s %s", n.localTag(), msg)
		return protocol.Response{OK: false, Message: msg, RequestID: req.RequestID, Status: "REJECTED"}
	}
	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil {
		msg := fmt.Sprintf("failed to read master response: %v", err)
		log.Printf("%s %s", n.localTag(), msg)
		return protocol.Response{OK: false, Message: msg, RequestID: req.RequestID, Status: "REJECTED"}
	}
	var resp protocol.Response
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &resp); err != nil {
		msg := fmt.Sprintf("invalid master response: %v", err)
		log.Printf("%s %s", n.localTag(), msg)
		return protocol.Response{OK: false, Message: msg, RequestID: req.RequestID, Status: "REJECTED"}
	}
	log.Printf("%s received master response requestId=%s status=%s", n.localTag(), req.RequestID, resp.Status)
	return resp
}

func askYesNo(prompt string) bool {
	promptMu.Lock()
	defer promptMu.Unlock()
	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Print(prompt)
		line, err := reader.ReadString('\n')
		if err != nil {
			return false
		}
		text := strings.TrimSpace(strings.ToLower(line))
		switch text {
		case "y", "yes":
			return true
		case "n", "no":
			return false
		default:
			fmt.Println("Please type y or n.")
		}
	}
}

func generateRequestID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

func (n *Node) replicateToPeers(req protocol.Request) {
	req.Replicate = true
	var wg sync.WaitGroup
	for _, peer := range n.otherPeers() {
		wg.Add(1)
		go func(addr string) {
			defer wg.Done()
			if err := n.sendRequest(addr, req); err != nil {
				log.Printf("%s replicate %s -> %s FAILED: %v", n.localTag(), req.Action, addr, err)
			} else {
				n.logf("%s replicate %s -> %s OK", n.localTag(), req.Action, addr)
			}
		}(peer)
	}
	wg.Wait()
}

func (n *Node) sendRequest(addr string, req protocol.Request) error {
	resp, err := Call(addr, req)
	if err != nil {
		return err
	}
	if !resp.OK {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (n *Node) writeResp(conn net.Conn, resp protocol.Response) {
	data, _ := json.Marshal(resp)
	_, _ = conn.Write(append(data, '\n'))
}

func (n *Node) isMaster() bool {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.isLeader
}

func (n *Node) currentRole() Role {
	n.mu.RLock()
	defer n.mu.RUnlock()
	if n.isLeader {
		return RoleMaster
	}
	return RoleSlave
}

func (n *Node) getMasterAddr() string {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.masterAddr
}

func (n *Node) logf(format string, args ...any) {
	if n.cfg.Verbose {
		log.Printf(format, args...)
	}
}

// peerCheckLoop pings master and peers so the terminal shows cluster status.
func (n *Node) peerCheckLoop() {
	defer n.wg.Done()
	time.Sleep(3 * time.Second)
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	for {
		n.checkPeers()
		select {
		case <-n.stopCh:
			return
		case <-ticker.C:
		}
	}
}

func (n *Node) checkPeers() {
	log.Printf("%s --- cluster connectivity check ---", n.localTag())

	if len(n.cfg.Peers) == 0 && n.role != RoleSlave {
		log.Printf("%s no -peers configured; other nodes will not replicate here", n.localTag())
	}

	if n.role == RoleSlave {
		master := n.getMasterAddr()
		resp, err := Call(master, protocol.Request{Action: protocol.ActionPing})
		if err != nil {
			log.Printf("%s master %s: NOT REACHABLE (%v)", n.localTag(), master, err)
		} else {
			n.logf("%s master is %s role=%s", n.localTag(), remoteTag(resp, master), resp.Role)
		}
	}

	for _, peer := range n.otherPeers() {
		resp, err := Call(peer, protocol.Request{Action: protocol.ActionPing})
		if err != nil {
			log.Printf("%s %s NOT REACHABLE (%v)", n.localTag(), peer, err)
		} else {
			n.logf("%s found %s role=%s", n.localTag(), remoteTag(resp, peer), resp.Role)
		}
	}

	log.Printf("%s --- check done (this is YOUR machine, id=%d) ---", n.localTag(), n.cfg.ID)
}

func (n *Node) otherPeers() []string {
	out := make([]string, 0, len(n.cfg.Peers))
	for _, p := range n.cfg.Peers {
		if p != n.cfg.Addr {
			out = append(out, p)
		}
	}
	return out
}

func (n *Node) heartbeatLoop() {
	defer n.wg.Done()
	// Wait for the cluster to finish starting before monitoring the master.
	time.Sleep(8 * time.Second)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	failures := 0
	const maxFailures = 3

	for {
		select {
		case <-n.stopCh:
			return
		case <-ticker.C:
			if n.isMaster() {
				continue
			}
			master := n.getMasterAddr()
			resp, err := Call(master, protocol.Request{Action: protocol.ActionPing})
			if err == nil {
				if failures > 0 {
					log.Printf("%s master %s back online %s", n.localTag(), master, remoteTag(resp, master))
				}
				failures = 0
				continue
			}
			failures++
			log.Printf("%s master %s unreachable (%d/%d): %v", n.localTag(), master, failures, maxFailures, err)
			if failures >= maxFailures {
				failures = 0
				if n.tryPromote() {
					go n.announcePromotion()
				}
			}
		}
	}
}

// tryPromote: the backup node with the next-lowest ID becomes master.
func (n *Node) tryPromote() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.isLeader {
		return false
	}
	backupID := nextMasterID(n.cfg.ClusterIDs, n.masterID)
	if n.cfg.ID != backupID {
		return false
	}
	n.isLeader = true
	n.role = RoleMaster
	n.masterAddr = n.cfg.Addr
	n.masterID = n.cfg.ID
	log.Printf("%s promoted to MASTER at %s", n.localTag(), n.cfg.Addr)
	return true
}

func nextMasterID(cluster []int, failedMasterID int) int {
	ids := append([]int(nil), cluster...)
	sort.Ints(ids)
	for _, id := range ids {
		if id > failedMasterID {
			return id
		}
	}
	if len(ids) > 0 {
		return ids[0]
	}
	return failedMasterID + 1
}

func (n *Node) applyPromotion(newMasterAddr string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	// A running master ignores promotion messages (only dead masters fail over).
	if n.isLeader {
		return
	}
	if newMasterAddr == n.cfg.Addr {
		n.isLeader = true
		n.role = RoleMaster
		n.masterID = n.cfg.ID
	} else {
		n.isLeader = false
		n.role = RoleSlave
	}
	n.masterAddr = newMasterAddr
	log.Printf("%s master is now %s (my role=%s)", n.localTag(), newMasterAddr, n.role)
}

func (n *Node) announcePromotion() {
	req := protocol.Request{Action: protocol.ActionPromote, DB: n.cfg.Addr}
	var wg sync.WaitGroup
	for _, peer := range n.otherPeers() {
		wg.Add(1)
		go func(addr string) {
			defer wg.Done()
			_ = n.sendRequest(addr, req)
		}(peer)
	}
	wg.Wait()
}

// Call sends a JSON-line request to a node and returns the response.
func Call(addr string, req protocol.Request) (protocol.Response, error) {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return protocol.Response{}, err
	}
	defer conn.Close()
	data, err := json.Marshal(req)
	if err != nil {
		return protocol.Response{}, err
	}
	if _, err := conn.Write(append(data, '\n')); err != nil {
		return protocol.Response{}, err
	}
	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil {
		return protocol.Response{}, err
	}
	var resp protocol.Response
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &resp); err != nil {
		return protocol.Response{}, err
	}
	return resp, nil
}
