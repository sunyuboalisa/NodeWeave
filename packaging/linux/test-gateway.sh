#!/bin/bash
set -euo pipefail
tmp=$(mktemp -d)
trap 'rm -f "$tmp/test"; rmdir "$tmp"' EXIT
go test -trimpath -c -o "$tmp/test" ./internal/tunnel
unshare -Urn bash -eu -s "$tmp/test" <<'NS'
ip link add ndtest type veth peer name echo0
ip addr add 192.168.88.1/24 dev ndtest
ip link set ndtest up
unshare -n python3 - <<'PY' &
import threading,socket,subprocess,time,os
for i in range(100):
 if os.path.exists('/sys/class/net/echo0'): break
 time.sleep(.02)
subprocess.run('ip addr add 192.168.88.2/24 dev echo0'.split(),check=True)
subprocess.run('ip link set echo0 up'.split(),check=True)
a=('192.168.88.2',33333)
def tcp():
 with socket.socket() as s:
  s.bind(a)
  s.listen()
  while True:
   c,_=s.accept()
   with c: c.sendall(c.recv(64))
threading.Thread(target=tcp,daemon=True).start()
with socket.socket(type=socket.SOCK_DGRAM) as s:
 s.bind(a)
 while True:
  b,p=s.recvfrom(64)
  s.sendto(b,p)
PY
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
sleep .2
ip link set echo0 netns "$pid"
sleep .4
NETDOCK_VETH_TEST=1 "$1" -test.run TestIsolatedGateway -test.v -test.timeout 12s
NS
