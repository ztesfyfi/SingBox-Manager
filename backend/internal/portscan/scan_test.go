package portscan

import "testing"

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
