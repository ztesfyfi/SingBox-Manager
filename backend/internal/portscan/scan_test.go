package portscan

import (
	"errors"
	"testing"
)

func TestParseSSListeners(t *testing.T){
	input:=`tcp LISTEN 0 4096 0.0.0.0:443 0.0.0.0:* users:(("caddy",pid=120,fd=7))
tcp6 LISTEN 0 4096 [::]:8443 [::]:* users:(("sing-box",pid=321,fd=9))
udp UNCONN 0 0 127.0.0.1:53 0.0.0.0:* users:(("dnsmasq",pid=44,fd=4))
`
	got,err:=Parse(input);if err!=nil{t.Fatal(err)}
	if len(got)!=3{t.Fatalf("listeners=%d want 3",len(got))}
	if got[0].Protocol!="tcp"||got[0].Address!="0.0.0.0"||got[0].Port!=443||got[0].Process!="caddy"||got[0].PID!=120{t.Fatalf("unexpected first listener: %#v",got[0])}
	if got[1].Address!="::"||got[1].Port!=8443||got[1].Process!="sing-box"{t.Fatalf("unexpected IPv6 listener: %#v",got[1])}
	if got[2].Protocol!="udp"||got[2].Port!=53{t.Fatalf("unexpected UDP listener: %#v",got[2])}
}

func TestConflictsRespectsSocketOverlap(t *testing.T){
	listeners:=[]Listener{
		{Protocol:"tcp",Address:"0.0.0.0",Port:443,Process:"caddy",PID:1},
		{Protocol:"tcp",Address:"2001:db8::10",Port:443,Process:"other",PID:2},
		{Protocol:"udp",Address:"0.0.0.0",Port:443,Process:"dns",PID:3},
	}
	if got:=Conflicts("192.0.2.10",443,"tcp",false,listeners);len(got)!=1||got[0].Process!="caddy"{t.Fatalf("IPv4 wildcard conflicts=%#v",got)}
	if got:=Conflicts("2001:db8::10",443,"tcp",false,listeners);len(got)!=1||got[0].Process!="other"{t.Fatalf("specific IPv6 conflicts=%#v",got)}
	if got:=Conflicts("192.0.2.10",443,"udp",false,listeners);len(got)!=1||got[0].Process!="dns"{t.Fatalf("UDP conflicts=%#v",got)}
	if got:=Conflicts("192.0.2.10",8443,"tcp",false,listeners);len(got)!=0{t.Fatalf("unexpected conflicts=%#v",got)}
	if got:=Conflicts("2001:db8::20",8443,"tcp",false,[]Listener{{Protocol:"tcp",Address:"::",Port:8443}});len(got)!=1{t.Fatalf("IPv6 wildcard should conservatively conflict: %#v",got)}
}

func TestConflictsIgnoresOnlyVerifiedCoreUnitSockets(t *testing.T) {
	listeners := []Listener{
		{Protocol:"tcp", Address:"0.0.0.0", Port:443, Process:"sing-box", PID:10, Unit:"singbox-manager-core.service"},
		{Protocol:"tcp", Address:"0.0.0.0", Port:443, Process:"sing-box", PID:11},
	}
	got := Conflicts("0.0.0.0",443,"tcp",false,listeners)
	if len(got)!=1 || got[0].PID!=11 { t.Fatalf("conflicts=%#v; want unrelated PID 11 only",got) }
}

func TestBelongsToCoreUnitRequiresExactServicePath(t *testing.T) {
	if !belongsToCoreUnit("0::/system.slice/singbox-manager-core.service\n") { t.Fatal("expected core service match") }
	if belongsToCoreUnit("0::/system.slice/other-singbox-manager-core.service\n") { t.Fatal("must not match a similarly named unit") }
	if belongsToCoreUnit("0::/system.slice/sing-box.service\n") { t.Fatal("must not match another sing-box service") }
}

func TestAnnotateOwnershipFailsClosedWhenCgroupCannotBeVerified(t *testing.T) {
	listeners := []Listener{
		{Protocol:"tcp", Address:"0.0.0.0", Port:443, PID:10, Process:"sing-box"},
		{Protocol:"tcp", Address:"0.0.0.0", Port:443, PID:11, Process:"sing-box"},
		{Protocol:"tcp", Address:"0.0.0.0", Port:443, PID:12, Process:"sing-box"},
		{Protocol:"tcp", Address:"0.0.0.0", Port:443, Process:"unknown"},
	}
	annotated := annotateOwnership(listeners, func(pid int) ([]byte, error) {
		switch pid {
		case 10:
			return []byte("0::/system.slice/singbox-manager-core.service\n"), nil
		case 11:
			return nil, errors.New("permission denied")
		case 12:
			return []byte("malformed cgroup data"), nil
		default:
			return nil, errors.New("process exited")
		}
	})
	if annotated[0].Unit != "singbox-manager-core.service" { t.Fatalf("verified unit not recognized: %#v", annotated[0]) }
	for i := 1; i < len(annotated); i++ {
		if annotated[i].Unit != "" { t.Fatalf("unverified socket was marked owned: %#v", annotated[i]) }
	}
	conflicts := Conflicts("0.0.0.0", 443, "tcp", false, annotated)
	if len(conflicts) != 3 { t.Fatalf("unknown ownership must remain conflicting; got %#v", conflicts) }
}

func TestAnnotateOwnershipDoesNotMutateInput(t *testing.T) {
	input := []Listener{{Protocol:"tcp", Address:"127.0.0.1", Port:8443, PID:7}}
	got := annotateOwnership(input, func(int) ([]byte,error) {
		return []byte("0::/system.slice/singbox-manager-core.service"), nil
	})
	if input[0].Unit != "" { t.Fatal("input listener was mutated") }
	if got[0].Unit != "singbox-manager-core.service" { t.Fatalf("ownership not annotated: %#v", got[0]) }
}
