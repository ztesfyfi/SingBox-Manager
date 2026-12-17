package node

import "testing"

func inbound(id, address string, port uint16) Inbound {
	return Inbound{ID:id, Name:id, Protocol:"vless", Transport:"tcp", Security:"reality", ListenAddress:address, ListenPort:port, Enabled:true}
}

func TestListenerConflict(t *testing.T) {
	tests := []struct{name string; a,b Inbound; want bool}{
		{"same ipv4", inbound("a","127.0.0.1",443), inbound("b","127.0.0.1",443), true},
		{"ipv4 wildcard", inbound("a","0.0.0.0",443), inbound("b","127.0.0.1",443), true},
		{"different ipv4", inbound("a","127.0.0.1",443), inbound("b","192.0.2.1",443), false},
		{"different port", inbound("a","0.0.0.0",443), inbound("b","0.0.0.0",8443), false},
		{"disabled listener", inbound("a","0.0.0.0",443), func() Inbound { x:=inbound("b","0.0.0.0",443); x.Enabled=false; return x }(), false},
		{"ipv6 dual stack overlaps ipv4", inbound("a","::",443), inbound("b","0.0.0.0",443), true},
		{"ipv6 only does not overlap ipv4", func() Inbound { x:=inbound("a","::",443); x.IPv6Only=true; return x }(), inbound("b","0.0.0.0",443), false},
	}
	for _, tt := range tests { t.Run(tt.name,func(t *testing.T){ if got:=ListenerConflict(tt.a,tt.b); got!=tt.want { t.Fatalf("got %v want %v",got,tt.want) } }) }
}

func TestEntryMustMatchInbound(t *testing.T) {
	i:=inbound("in-1","0.0.0.0",443)
	e:=ClientEntry{ID:"entry-1",InboundID:i.ID,Name:"Reality direct",EndpointHost:"example.com",EndpointPort:443,Protocol:"vless",Transport:"tcp",Security:"reality",TemplateID:"vless-reality-tcp",Fingerprint:"fp"}
	if err:=e.ValidateFor(i); err!=nil { t.Fatal(err) }
	e.Security="tls"
	if err:=e.ValidateFor(i); err==nil { t.Fatal("expected incompatible entry to fail") }
}

func TestCheckPortConflicts(t *testing.T) {
	candidate:=inbound("new","0.0.0.0",443)
	existing:=[]Inbound{inbound("old","127.0.0.1",443)}
	if err:=CheckPortConflicts(candidate,existing); err==nil { t.Fatal("expected conflict") }
}
