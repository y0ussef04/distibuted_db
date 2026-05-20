# Example: fill in your team's LAN IPs (same Wi-Fi / lab switch)
# Run: ipconfig   ->  IPv4 Address under Wi-Fi

$MASTER_IP  = "192.168.1.3"    # PC of student running master (node 1)
$SLAVE2_IP  = "192.168.1.10"   # PC of student 2
$SLAVE3_IP  = "192.168.1.11"   # PC of student 3

# --- On MASTER machine (node 1) ---
# go run ./cmd/node -id=1 -role=master -addr="${MASTER_IP}:9001" -peers="${SLAVE2_IP}:9002,${SLAVE3_IP}:9003" -cluster-ids="1,2,3"

# --- On SLAVE 2 machine ---
# go run ./cmd/node -id=2 -role=slave -addr="${SLAVE2_IP}:9002" -peers="${MASTER_IP}:9001,${SLAVE3_IP}:9003" -master="${MASTER_IP}:9001" -cluster-ids="1,2,3"

# --- On SLAVE 3 machine ---
# go run ./cmd/node -id=3 -role=slave -addr="${SLAVE3_IP}:9003" -peers="${MASTER_IP}:9001,${SLAVE2_IP}:9002" -master="${MASTER_IP}:9001" -cluster-ids="1,2,3"

# Firewall (run as Administrator on each PC):
# New-NetFirewallRule -DisplayName "DistDB" -Direction Inbound -Protocol TCP -LocalPort 9001-9003 -Action Allow

Write-Host "Edit IPs in this file, then copy the matching go run command to each laptop."
