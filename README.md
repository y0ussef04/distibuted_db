# Distributed Database (Go)

A 3-node distributed in-memory database using **TCP**, **goroutines**, **replication**, and **master failover**.

## Requirements covered

- Go implementation with at least 3 nodes over TCP
- Master: `create_db`, `create_table`, `drop_db`
- All nodes: `insert`, `select`, `update`, `delete`, `delete_table`, `search`
- Replication of writes from master to slaves
- Fault tolerance: if master stops, backup node promotes automatically

## Project layout

```
project/
  cmd/node/          # start a cluster node
  cmd/client/        # CLI to send JSON commands
  internal/store/    # thread-safe in-memory storage
  internal/protocol/ # request/response types
  internal/node/     # TCP server, replication, failover (goroutines)
```

## Run the cluster (3 terminals)

**Terminal 1 — Master (node 1)**

```powershell
cd "d:\Year4 Material\semester2\Distributed Database\project"
go run ./cmd/node -id=1 -role=master -addr=:9001 -peers="127.0.0.1:9002,127.0.0.1:9003" -cluster-ids="1,2,3"
```

**Terminal 2 — Slave (node 2)**

```powershell
go run ./cmd/node -id=2 -role=slave -addr=:9002 -peers="127.0.0.1:9001,127.0.0.1:9003" -master=127.0.0.1:9001 -cluster-ids="1,2,3"
```

**Terminal 3 — Slave (node 3)**

```powershell
go run ./cmd/node -id=3 -role=slave -addr=:9003 -peers="127.0.0.1:9001,127.0.0.1:9002" -master=127.0.0.1:9001 -cluster-ids="1,2,3"
```

## Example client commands

```powershell
go run ./cmd/client -addr 127.0.0.1:9001 create_db school
go run ./cmd/client -addr 127.0.0.1:9001 create_table school students id,name,age
go run ./cmd/client -addr 127.0.0.1:9001 insert school students name=Alice,age=20
go run ./cmd/client -addr 127.0.0.1:9002 select school students
go run ./cmd/client -addr 127.0.0.1:9003 search school students name Alice
```

Slaves are read-only. All writes and schema commands must use the master address. Reads work on any node after replication.

### Who runs which command? (important for lab)

**Any slave** (`:9002`, `:9003`, …) is **read-only**. Writes and schema are **master-only**.

| On slave address | Allowed | Rejected |
|------------------|---------|----------|
| Read | `select`, `search`, `list_dbs`, `list_tables`, `ping` | — |
| Write / schema | — | `create_db`, `create_table`, `drop_db`, `insert`, `update`, `delete`, `delete_table` |

Use **master IP** (`:9001`) for all writes and create/drop. Use **slave IP** only to read replicated data.

## Fault tolerance test

1. Start all 3 nodes.
2. Create DB/table and insert rows on master.
3. Stop master (Ctrl+C in terminal 1).
4. After ~6 seconds, node 2 promotes to master.
5. Continue writes against node 2:

```powershell
go run ./cmd/client -addr 127.0.0.1:9001 insert school students name=Bob,age=22
go run ./cmd/client -addr 127.0.0.1:9003 select school students
```

## Goroutines used

- One goroutine per incoming TCP connection
- Goroutine pool for replicating writes to all peers in parallel
- Heartbeat goroutine on each slave to detect master failure
- Promotion announcement goroutine to notify peers

---

## التجربة مع لابات الزملاء (شبكة اللاب / الواي فاي)

كل شخص لازم يكون على **نفس الشبكة** (Hotspot واحد أو Wi-Fi اللاب).

### 1) اعرف الـ IP بتاع كل لاب

على كل جهاز:

```powershell
ipconfig
```

خد **IPv4** من Wi-Fi (مثلاً `192.168.1.10`). اكتبهم في جروب:

| الطالب | الدور | IP | بورت |
|--------|------|-----|------|
| أنت | Master (node 1) | `192.168.1.3` | 9001 |
| زميل 2 | Slave (node 2) | `192.168.1.10` | 9002 |
| زميل 3 | Slave (node 3) | `192.168.1.11` | 9003 |

### 2) فتح الـ Firewall (على كل لاب — مرة واحدة)

PowerShell **كمسؤول**:

```powershell
New-NetFirewallRule -DisplayName "DistDB" -Direction Inbound -Protocol TCP -LocalPort 9001-9003 -Action Allow
```

### 3) تشغيل العقد — كل أمر على اللاب بتاعه

**مهم:** كل لاب لازم `-id` مختلف (`1` أو `2` أو `3`) و `-name` باسم صاحب اللاب.  
لو الكل نسخ نفس الأمر هتشوفوا عند الكل `node 2` — ده غلط.

**على لابك أنت (Master):**

```powershell
cd "d:\Year4 Material\semester2\Distributed Database\project"
go run ./cmd/node -id=1 -name="Ahmed" -role=master -addr="192.168.1.3:9001" -peers="192.168.1.10:9002,192.168.1.11:9003" -cluster-ids="1,2,3"
```

**على لاب زميل 2 (Slave):**

```powershell
go run ./cmd/node -id=2 -name="Sara" -role=slave -addr="192.168.1.10:9002" -peers="192.168.1.3:9001,192.168.1.11:9003" -master="192.168.1.3:9001" -cluster-ids="1,2,3"
```

**على لاب زميل 3 (Slave):**

```powershell
go run ./cmd/node -id=3 -name="Omar" -role=slave -addr="192.168.1.11:9003" -peers="192.168.1.3:9001,192.168.1.10:9002" -master="192.168.1.3:9001" -cluster-ids="1,2,3"
```

في اللوج: `LOCAL` = جهازك | `REMOTE` = زميل على لاب تاني.

> استبدل الـ IPs بالأرقام الحقيقية. مثال جاهز: `scripts/lab-example.ps1`

**الترتيب:** شغّل Master الأول، بعدين Slaves خلال 30 ثانية.

### 4) اختبار من أي لاب

**أي سليف** (`:9002`, `:9003`, …) **قراءة فقط**.  
`create` / `drop` / `insert` / `update` / `delete` → **عنوان الماستر بس**.

```powershell
# ماستر — create + write
go run ./cmd/client -addr 192.168.1.3:9001 create_db school
go run ./cmd/client -addr 192.168.1.3:9001 create_table school students id,name,age
go run ./cmd/client -addr 192.168.1.3:9001 insert school students name=Ali,age=21

# سليف — read فقط (بعد replication)
go run ./cmd/client -addr 192.168.1.10:9002 select school students
go run ./cmd/client -addr 192.168.1.11:9003 search school students name Ali

# على أي سليف — ده هيفشل:
# go run ./cmd/client -addr 192.168.1.10:9002 insert school students name=X,age=20
```

### 5) لو مش شغال

| المشكلة | الحل |
|---------|------|
| `connection refused` | تأكد إن الـ node شغال على اللاب الصح والـ IP صح |
| `timeout` | Firewall، أو مش على نفس الواي فاي |
| Slave بقى master غلط | استنى 10 ثواني بعد ما الكل يفتح؛ شغّل Master الأول |
| مشروع مش موجود عند زميل | ابعتله فولدر `project` أو clone من Git |

**مهم:** استخدم `-addr=IP_اللاب:port` مش `-addr=:9001` — ده للتجربة على جهاز واحد بس.
# DDB-Project — Final Report

## Distributed Database System with Automatic Leader Election

---

## 1. Introduction

This project implements a distributed database system in Go, designed to run across multiple machines with automatic master-slave coordination. The system provides full data replication, automatic leader election using the Bully Algorithm, transparent failover, GUI-based write approval for slave-originated requests, and a modern desktop client for interacting with the cluster.

The primary goal was to build a practical distributed system that demonstrates key concepts: replication, consistency, fault tolerance, leader election, and access control — while remaining simple enough to deploy on a small network of laptops.

---

## 2. System Architecture

### 2.1 Overview

The system follows a **master-slave architecture** with automatic role assignment. All nodes run the same binary and start as equals. On startup, nodes discover their peers and run a leader election to determine which node becomes the master. The elected master handles all write operations and replicates them to every slave. Slaves serve read queries locally and forward any write requests to the master transparently.

```
                    ┌──────────────┐
                    │   GUI Client │
                    └──────┬───────┘
                           │ HTTP
            ┌──────────────┼──────────────┐
            │              │              │
      ┌─────▼─────┐ ┌─────▼─────┐ ┌─────▼─────┐
      │  Node 1   │ │  Node 2   │ │  Node 3   │
      │ (Master)  │ │ (Slave)   │ │ (Slave)   │
      └─────┬─────┘ └─────┬─────┘ └─────┬─────┘
            │              │              │
      ┌─────▼─────┐ ┌─────▼─────┐ ┌─────▼─────┐
      │   MySQL   │ │   MySQL   │ │   MySQL   │
      └───────────┘ └───────────┘ └───────────┘
```

Each node consists of four layers:

- **HTTP Server**: Handles client requests, election messages, heartbeats, and replication
- **Election Module**: Implements the Bully Algorithm for automatic master selection
- **Approval Queue**: API-based pending request queue for slave write authorization
- **Database Layer**: Dynamic SQL engine that builds queries at runtime for any table schema

### 2.2 Component Breakdown

| Component          | File                | Responsibility                                          |
|--------------------|---------------------|---------------------------------------------------------|
| Node Server        | `master/main.go`    | HTTP routing, election, heartbeat, replication, proxy, approval queue |
| Database Engine    | `shared/database.go`| Dynamic SQL construction, parameterized queries         |
| GUI Client         | `gui/main.go`       | Desktop interface for cluster management, CRUD, and write approval |

---

## 3. Design Choices

### 3.1 Leader Election: Bully Algorithm (Lowest ID Wins)

We chose the **Bully Algorithm** for leader election because it is deterministic, easy to reason about, and well-suited for small clusters. Each node is assigned a unique numeric ID at startup. The node with the **lowest ID** among all alive nodes becomes the master.

**Why lowest ID?** The lowest ID represents the "oldest" or most trusted node in the cluster. This creates a natural priority hierarchy where the first node deployed is the preferred leader.

**Election flow:**
1. A node detects master failure (heartbeat timeout)
2. It sends an ELECTION challenge to all peers with lower IDs
3. If any lower-ID peer responds, the initiator defers (that peer has priority)
4. If no lower-ID peer responds, the initiator declares itself leader
5. The new leader broadcasts a COORDINATOR message to all peers

This algorithm guarantees convergence: all nodes will independently agree on the same leader because the selection criterion (lowest alive ID) is deterministic.

### 3.2 Full Replication (No Sharding)

Every node holds a **complete copy** of all data. We chose full replication over sharding for several reasons:

- **Simplicity and Reduced Complexity**: Sharding requires a complex routing layer. Every read and write request would need to be hashed against a shard key to determine which node holds the data. By using full replication, any node can independently serve any read request without proxying.
- **Read Availability and Performance**: Since every node holds a complete copy of the database, reads can be served locally by the GUI connecting to any slave node, resulting in zero network latency for read queries.
- **Write Approval Workflow**: A sharded architecture lacks a single global master. This would complicate our GUI-based write approval system, as we would either need a master per shard (requiring the GUI to check multiple queues) or a dedicated coordinator node. A single master approach keeps the approval queue centralized.
- **Fault Tolerance Constraints**: In a sharded system, losing a single node means losing access to that specific shard unless replica sets are also implemented. Full replication ensures that as long as one node survives, 100% of the data remains available.
- **Project Scope**: The dataset (e.g., a `client` table) easily fits within the storage capacity of a single node. The overhead of managing partitioned data is unnecessary when the data volume does not exceed a single machine's limits.

The trade-off is that write operations must be replicated to every node, which limits write throughput. For our use case, this is acceptable.

### 3.3 Asynchronous Replication

When the master processes a write (INSERT, UPDATE, DELETE), it executes the operation locally, responds to the client immediately, and then replicates to slaves asynchronously in a background goroutine. This provides **eventual consistency**:

- **Advantage**: Lower write latency — the client doesn't wait for all slaves to confirm
- **Trade-off**: A slave may briefly serve stale data if read immediately after a write
- **Risk**: If the master crashes between local execution and replication, the write is lost on slaves

For a more robust system, we would implement synchronous replication with write acknowledgment, but asynchronous replication is appropriate for this project's requirements.

### 3.4 Dynamic SQL Engine

The database layer constructs SQL queries dynamically at runtime based on the incoming JSON payload. This means the system is **table-agnostic** — it can work with any table schema without code changes. A single `Operation` struct carries all the information:

```go
type Operation struct {
    Action string                 // "insert", "update", "delete"
    Table  string                 // Target table name
    ID     int                    // Record ID (for update/delete)
    Data   map[string]interface{} // Column-value pairs
}
```

**SQL injection prevention**: All table and column names are validated against a whitelist regex (`^[a-zA-Z_][a-zA-Z0-9_]*$`) before being interpolated into queries. Values are always passed as parameterized placeholders (`?`), never concatenated directly.

### 3.5 Transparent Proxy for Writes

Slaves automatically forward write requests to the master via the `forwardToMaster()` proxy function. From the client's perspective, it doesn't matter which node they connect to — writes always work. The proxy:

1. Reads the incoming request body
2. Injects an `X-Forwarded-From` header with the slave's node ID
3. Forwards the request to the master using a long-timeout HTTP client (1 hour) to support the approval queue
4. Relays the master's exact response (status code and body) back to the GUI client

### 3.6 Write Approval System

When the master receives a forwarded write request from a slave (identified by the `X-Forwarded-From` header), it does **not** execute the SQL immediately. Instead:

1. The request is assigned a unique ID and placed in a **pending approval queue** (`pendingList`)
2. A Go channel (`chan bool`) is created and the HTTP handler blocks on it
3. A GUI user retrieves the pending queue via `GET /approvals` and decides to approve or reject via `POST /approve`
4. The channel unblocks — if approved, the SQL executes and replicates; if rejected, the master returns HTTP 403

This provides **administrative oversight** for writes originating from slave nodes, while writes made directly on the master execute immediately without approval.

### 3.7 GUI Technology: Fyne

We built the desktop client using **Fyne v2**, a cross-platform GUI toolkit for Go. Fyne was chosen because:

- It compiles to a native binary (no browser or JavaScript required)
- Cross-platform support (Linux, macOS, Windows) from a single codebase
- It integrates naturally with the Go HTTP client already used in the project
- Custom theming support allowed us to implement a modern dark Slate color scheme

The GUI features five tabs:

| Tab                  | Purpose                                                  |
|----------------------|----------------------------------------------------------|
| 📊 Dashboard         | Connect to a node, view cluster status                  |
| 📋 Data Viewer       | Browse data with live search and fixed column ordering  |
| ⚙ Operations         | Insert, Update, Delete with async background execution  |
| 🛡️ Admin Approvals  | Approve/reject slave write requests queued on the master |
| 📝 Logs              | Timestamped HTTP activity log with clear functionality  |

---

## 4. Challenges & Solutions

### 4.1 Heartbeat Goroutine Leak

**Problem**: Each time a new master was elected and sent a COORDINATOR message, the receiving slave spawned a new `startHeartbeat()` goroutine. After multiple elections, dozens of heartbeat goroutines were running simultaneously, all triggering overlapping elections on any master failure.

**Solution**: Added a `heartbeatRunning` boolean flag protected by the state mutex. A new heartbeat goroutine is only spawned if one isn't already running. When a heartbeat goroutine exits (because the node became master), it resets the flag.

### 4.2 HTTP Response Body Leaks

**Problem**: Several HTTP calls (replication, proxying, heartbeat) were not closing response bodies, causing connection pool exhaustion over time. Go's `http.Client` reuses TCP connections, but only if the response body is fully read and closed.

**Solution**: Added `defer resp.Body.Close()` to every HTTP call and explicit error checking before accessing the response.

### 4.3 Election Race on Startup

**Problem**: If all nodes start simultaneously, they all run elections at the same time. Multiple nodes could temporarily believe they're the master.

**Solution**: The 3-second startup delay (`time.Sleep(3 * time.Second)`) before the first election gives peers time to come online. The Bully Algorithm's determinism then ensures all nodes converge on the same leader — the lowest alive ID always wins, regardless of who initiates the election.

### 4.4 SQL Injection in Dynamic Queries

**Problem**: The dynamic SQL engine constructs queries from user-provided table and column names, which could be exploited for SQL injection.

**Solution**: Implemented a regex-based identifier whitelist (`^[a-zA-Z_][a-zA-Z0-9_]*$`). Every table name and column name is validated before use. Invalid identifiers are rejected with a 400 error. Values continue to use parameterized queries (`?` placeholders), which are inherently safe.

### 4.5 Split-Brain Prevention

**Problem**: If two slaves simultaneously detect master failure and both try to become master, the cluster could enter a split-brain state with two masters accepting conflicting writes.

**Solution**: The Bully Algorithm prevents this by design. Both slaves will run elections, but since the winner is always the lowest alive ID, both will arrive at the same conclusion. The higher-ID node will discover the lower-ID node is alive during its election and defer to it.

### 4.6 Localhost vs LAN IP Conflict

**Problem**: When testing multiple nodes on `localhost`, nodes would auto-detect their LAN IP (e.g., `192.168.x.x`) for their advertisement URL, but peers were using `localhost`. Heartbeats and election messages would be sent to `localhost` but advertised as the LAN IP, causing nodes to fail to recognize each other.

**Solution**: Implemented smart IP detection in the startup logic. If any peer URL contains `localhost` or `127.0.0.1`, the node forces its own URL to `localhost` instead of auto-detecting the LAN IP.

### 4.7 Duplicate Port Binding (Ghost Nodes)

**Problem**: Starting two node processes with the same ID and port would silently fail. The second process couldn't bind to the port but continued running its election logic, declaring itself master while being completely unreachable — a "ghost node."

**Solution**: Added error handling to `http.ListenAndServe()`. If the port binding fails, the node immediately prints `FATAL: Failed to start server` and exits with `os.Exit(1)`, preventing ghost nodes.

### 4.8 GUI Freezing During Approval Wait

**Problem**: When the GUI sent a write request to a slave, the HTTP call would block synchronously until the master approved it. Since Fyne runs on a single UI thread, this froze the entire GUI.

**Solution**: All write operations (Insert, Update, Delete) now run inside Go goroutines. The GUI immediately displays `⏳ Waiting for master approval...` and remains fully interactive while the background request awaits the master's decision.

### 4.9 HTTP Timeout During Approval Wait

**Problem**: The default 5-second HTTP client timeout would cause the GUI to fail with a timeout error if the master took longer than 5 seconds to approve a request.

**Solution**: Introduced a dedicated `opClient` (in the GUI) and `proxyClient` (in the slave node) with a 1-hour timeout, separate from the fast `httpClient` used for heartbeats and status checks.

---

## 5. Summary

| Feature                | Implementation                                    |
|------------------------|---------------------------------------------------|
| Language               | Go 1.21+                                          |
| Database               | MySQL (per-node local instance)                   |
| Replication            | Full (all nodes hold all data)                    |
| Consistency Model      | Eventual (async replication)                      |
| Leader Election        | Bully Algorithm (lowest ID wins)                  |
| Failover               | Automatic (3-second heartbeat detection)          |
| Write Approval         | API-based queue with GUI approve/reject           |
| Communication          | HTTP/JSON                                         |
| GUI                    | Fyne v2 (5 tabs, async operations, live search)   |
| Security               | SQL injection prevention via identifier whitelist |
| Port Safety            | Fatal exit on duplicate port binding              |

The system successfully demonstrates the core concepts of distributed databases: data replication across nodes, automatic leader election, transparent failover, administrative write control, and consistent data access regardless of which node a client connects to.
