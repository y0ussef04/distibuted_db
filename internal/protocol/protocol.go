package protocol

import (
	"distdb/internal/store"
)

type Request struct {
	Action    string    `json:"action"`
	DB        string    `json:"db,omitempty"`
	Table     string    `json:"table,omitempty"`
	Columns   []string  `json:"columns,omitempty"`
	Row       store.Row `json:"row,omitempty"`
	Key       string    `json:"key,omitempty"`
	Column    string    `json:"column,omitempty"`
	Value     string    `json:"value,omitempty"`
	RequestID string    `json:"requestId,omitempty"`
	Replicate bool      `json:"replicate,omitempty"` // internal: from peer replication
}

type Response struct {
	OK        bool        `json:"ok"`
	Status    string      `json:"status,omitempty"`
	Message   string      `json:"message,omitempty"`
	Key       string      `json:"key,omitempty"`
	Rows      []store.Row `json:"rows,omitempty"`
	List      []string    `json:"list,omitempty"`
	Role      string      `json:"role,omitempty"` // master | slave
	NodeID    int         `json:"node_id,omitempty"`
	NodeName  string      `json:"node_name,omitempty"`
	RequestID string      `json:"requestId,omitempty"`
}

const (
	ActionCreateDB    = "create_db"
	ActionDropDB      = "drop_db"
	ActionCreateTable = "create_table"
	ActionDeleteTable = "delete_table"
	ActionInsert      = "insert"
	ActionSelect      = "select"
	ActionUpdate      = "update"
	ActionDelete      = "delete"
	ActionSearch      = "search"
	ActionListDBs     = "list_dbs"
	ActionListTables  = "list_tables"
	ActionPing        = "ping"
	ActionPromote     = "promote" // failover: new master announcement
)
