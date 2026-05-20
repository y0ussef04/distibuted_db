package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"distdb/internal/node"
	"distdb/internal/protocol"
	"distdb/internal/store"
)

func main() {
	addr := flag.String("addr", "", "node address")
	flag.Parse()

	if *addr == "" {
		fmt.Println("error: -addr is required")
		printUsage()
		os.Exit(1)
	}

	if flag.NArg() == 0 {
		printUsage()
		os.Exit(1)
	}

	cmd := flag.Arg(0)
	args := flag.Args()[1:]

	req, err := buildRequest(cmd, args)
	if err != nil {
		log.Fatal(err)
	}

	resp, err := node.Call(*addr, req)
	if err != nil {
		log.Fatal(err)
	}
	printResponse(resp)
	if !resp.OK {
		os.Exit(1)
	}
}

func buildRequest(cmd string, args []string) (protocol.Request, error) {
	switch cmd {
	case "create_db":
		require(args, 1)
		return protocol.Request{Action: protocol.ActionCreateDB, DB: args[0]}, nil
	case "drop_db":
		require(args, 1)
		return protocol.Request{Action: protocol.ActionDropDB, DB: args[0]}, nil
	case "create_table":
		require(args, 3)
		return protocol.Request{
			Action:  protocol.ActionCreateTable,
			DB:      args[0],
			Table:   args[1],
			Columns: strings.Split(args[2], ","),
		}, nil
	case "delete_table":
		require(args, 2)
		return protocol.Request{Action: protocol.ActionDeleteTable, DB: args[0], Table: args[1]}, nil
	case "insert":
		require(args, 3)
		row, err := parseRow(args[2])
		if err != nil {
			return protocol.Request{}, err
		}
		return protocol.Request{Action: protocol.ActionInsert, DB: args[0], Table: args[1], Row: row}, nil
	case "select":
		require(args, 2)
		return protocol.Request{Action: protocol.ActionSelect, DB: args[0], Table: args[1]}, nil
	case "update":
		require(args, 4)
		row, err := parseRow(args[3])
		if err != nil {
			return protocol.Request{}, err
		}
		return protocol.Request{Action: protocol.ActionUpdate, DB: args[0], Table: args[1], Key: args[2], Row: row}, nil
	case "delete":
		require(args, 3)
		return protocol.Request{Action: protocol.ActionDelete, DB: args[0], Table: args[1], Key: args[2]}, nil
	case "search":
		require(args, 4)
		return protocol.Request{
			Action: protocol.ActionSearch,
			DB:     args[0], Table: args[1],
			Column: args[2], Value: args[3],
		}, nil
	case "list_dbs":
		return protocol.Request{Action: protocol.ActionListDBs}, nil
	case "list_tables":
		require(args, 1)
		return protocol.Request{Action: protocol.ActionListTables, DB: args[0]}, nil
	case "ping":
		return protocol.Request{Action: protocol.ActionPing}, nil
	default:
		return protocol.Request{}, fmt.Errorf("unknown command %q", cmd)
	}
}

func parseRow(s string) (store.Row, error) {
	// format: key=val,key2=val2
	row := make(store.Row)
	if s == "" {
		return row, nil
	}
	for _, pair := range strings.Split(s, ",") {
		kv := strings.SplitN(strings.TrimSpace(pair), "=", 2)
		if len(kv) != 2 {
			return nil, fmt.Errorf("invalid row pair %q", pair)
		}
		row[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
	}
	return row, nil
}

func require(args []string, n int) {
	if len(args) < n {
		log.Fatalf("expected %d arguments, got %d", n, len(args))
	}
}

func printResponse(resp protocol.Response) {
	if resp.Status != "" {
		fmt.Println("status:", resp.Status)
	}
	if resp.RequestID != "" {
		fmt.Println("request_id:", resp.RequestID)
	}
	if resp.Message != "" {
		fmt.Println(resp.Message)
	}
	if resp.Key != "" {
		fmt.Println("key:", resp.Key)
	}
	if len(resp.List) > 0 {
		for _, item := range resp.List {
			fmt.Println(item)
		}
	}
	if len(resp.Rows) > 0 {
		data, _ := json.MarshalIndent(resp.Rows, "", "  ")
		fmt.Println(string(data))
	}
	if resp.Role != "" {
		fmt.Println("role:", resp.Role)
	}
	if !resp.OK && resp.Message == "" {
		fmt.Println("error")
	}
}

func printUsage() {
	fmt.Println(`Distributed DB client

Usage: go run ./cmd/client -addr HOST:PORT <command> [args]

Master only (writes + schema) — use master -addr:
  create_db       <db>
  drop_db         <db>
  create_table    <db> <table> <col1,col2,...>
  delete_table    <db> <table>
  insert          <db> <table> <col=val,...>
  update          <db> <table> <key> <col=val,...>
  delete          <db> <table> <key>

Slave allowed (read-only) — use slave -addr:
  select          <db> <table>
  search          <db> <table> <column> <value>
  list_dbs
  list_tables     <db>
  ping`)
}
