package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"distdb/internal/node"
	"distdb/internal/protocol"
)

type logEntry struct {
	Ts    string `json:"ts"`
	Level string `json:"level"`
	Text  string `json:"text"`
}

var (
	srvLogs   []logEntry
	srvLogsMu sync.Mutex
)

func addServerLog(level, text string) {
	srvLogsMu.Lock()
	defer srvLogsMu.Unlock()
	srvLogs = append(srvLogs, logEntry{Ts: time.Now().Format(time.RFC3339), Level: level, Text: text})
	// keep a reasonable cap
	if len(srvLogs) > 1000 {
		srvLogs = srvLogs[len(srvLogs)-1000:]
	}
}

// Query handler: forwards actions to a node via TCP client.Call
func queryHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, `{"ok":false,"message":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		addServerLog("error", "bad request json: "+err.Error())
		http.Error(w, `{"ok":false,"message":"invalid json"}`, http.StatusBadRequest)
		return
	}
	addrI, _ := req["addr"].(string)
	addr := strings.TrimSpace(addrI)
	if addr == "" {
		addServerLog("error", "missing addr in query request")
		http.Error(w, `{"ok":false,"message":"missing addr"}`, http.StatusBadRequest)
		return
	}
	action, _ := req["action"].(string)

	// Build protocol.Request
	var preq protocol.Request
	switch action {
	case "ping":
		preq = protocol.Request{Action: protocol.ActionPing}
	case "create_db":
		db, _ := req["db"].(string)
		preq = protocol.Request{Action: protocol.ActionCreateDB, DB: db}
	case "create_table":
		db, _ := req["db"].(string)
		table, _ := req["table"].(string)
		var cols []string
		if ci, ok := req["columns"]; ok {
			switch v := ci.(type) {
			case []interface{}:
				for _, x := range v {
					if s, ok := x.(string); ok {
						cols = append(cols, s)
					}
				}
			case string:
				for _, s := range strings.Split(v, ",") {
					cols = append(cols, strings.TrimSpace(s))
				}
			}
		}
		preq = protocol.Request{Action: protocol.ActionCreateTable, DB: db, Table: table, Columns: cols}
	case "insert":
		db, _ := req["db"].(string)
		table, _ := req["table"].(string)
		row := make(map[string]string)
		if ri, ok := req["row"].(map[string]interface{}); ok {
			for k, v := range ri {
				if s, ok := v.(string); ok {
					row[k] = s
				} else {
					// try marshal
					b, _ := json.Marshal(v)
					row[k] = string(b)
				}
			}
		}
		preq = protocol.Request{Action: protocol.ActionInsert, DB: db, Table: table, Row: row}
	case "select":
		db, _ := req["db"].(string)
		table, _ := req["table"].(string)
		preq = protocol.Request{Action: protocol.ActionSelect, DB: db, Table: table}
	case "update":
		db, _ := req["db"].(string)
		table, _ := req["table"].(string)
		key, _ := req["key"].(string)
		row := make(map[string]string)
		if ri, ok := req["row"].(map[string]interface{}); ok {
			for k, v := range ri {
				if s, ok := v.(string); ok {
					row[k] = s
				} else {
					b, _ := json.Marshal(v)
					row[k] = string(b)
				}
			}
		}
		preq = protocol.Request{Action: protocol.ActionUpdate, DB: db, Table: table, Key: key, Row: row}
	case "delete":
		db, _ := req["db"].(string)
		table, _ := req["table"].(string)
		key, _ := req["key"].(string)
		preq = protocol.Request{Action: protocol.ActionDelete, DB: db, Table: table, Key: key}
	case "search":
		db, _ := req["db"].(string)
		table, _ := req["table"].(string)
		column, _ := req["column"].(string)
		value, _ := req["value"].(string)
		preq = protocol.Request{Action: protocol.ActionSearch, DB: db, Table: table, Column: column, Value: value}
	case "list_dbs":
		preq = protocol.Request{Action: protocol.ActionListDBs}
	case "list_tables":
		db, _ := req["db"].(string)
		preq = protocol.Request{Action: protocol.ActionListTables, DB: db}
	default:
		addServerLog("error", "unknown action: "+action)
		http.Error(w, `{"ok":false,"message":"unknown action"}`, http.StatusBadRequest)
		return
	}

	// Send request to node
	resp, err := node.Call(addr, preq)
	if err != nil {
		addServerLog("error", "call to "+addr+" failed: "+err.Error())
		out := map[string]interface{}{"ok": false, "message": err.Error()}
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	addServerLog("info", "call to "+addr+" action="+action+" ok="+boolToStr(resp.OK))

	// Build response for frontend
	out := map[string]interface{}{
		"ok":         resp.OK,
		"status":     resp.Status,
		"message":    resp.Message,
		"request_id": resp.RequestID,
		"key":        resp.Key,
		"list":       resp.List,
		"rows":       resp.Rows,
		"role":       resp.Role,
		"node_id":    resp.NodeID,
		"node_name":  resp.NodeName,
	}
	_ = json.NewEncoder(w).Encode(out)
}

func boolToStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// logsHandler returns server-side logs collected from API calls
func logsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	srvLogsMu.Lock()
	defer srvLogsMu.Unlock()
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"logs": srvLogs})
}

// nodesHandler probes a set of node addresses and reports status
func nodesHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	// addresses may be provided with ?addrs=host1:port,host2:port
	addrsParam := r.URL.Query().Get("addrs")
	var addrs []string
	if addrsParam != "" {
		for _, a := range strings.Split(addrsParam, ",") {
			a = strings.TrimSpace(a)
			if a != "" {
				addrs = append(addrs, a)
			}
		}
	}
	if len(addrs) == 0 {
		// default 6 nodes (1 master + 5 slaves) on localhost ports 9001..9006
		for p := 9001; p <= 9006; p++ {
			addrs = append(addrs, "127.0.0.1:"+itoa(p))
		}
	}

	type nodeInfo struct {
		Addr   string `json:"addr"`
		Online bool   `json:"online"`
		Role   string `json:"role,omitempty"`
		NodeID int    `json:"id,omitempty"`
		Name   string `json:"name,omitempty"`
	}

	out := make([]nodeInfo, 0, len(addrs))
	for _, a := range addrs {
		ni := nodeInfo{Addr: a, Online: false}
		resp, err := node.Call(a, protocol.Request{Action: protocol.ActionPing})
		if err != nil {
			addServerLog("warning", "ping "+a+" failed: "+err.Error())
		} else {
			ni.Online = true
			ni.Role = resp.Role
			ni.NodeID = resp.NodeID
			ni.Name = resp.NodeName
		}
		out = append(out, ni)
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"nodes": out})
}

func itoa(i int) string { return fmt.Sprintf("%d", i) }
