package portscan

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Listener struct {
	Protocol string `json:"protocol"`
	Address string `json:"address"`
	Port uint16 `json:"port"`
	Process string `json:"process,omitempty"`
	PID int `json:"pid,omitempty"`
}

func Scan(ctx context.Context)([]Listener,error){
	ss,err:=exec.LookPath("ss");if err!=nil{return nil,fmt.Errorf("ss utility is unavailable; cannot safely inspect system listeners")}
	c,cancel:=context.WithTimeout(ctx,4*time.Second);defer cancel()
	out,err:=exec.CommandContext(c,ss,"-H","-lntup").CombinedOutput()
	if err!=nil{return nil,fmt.Errorf("scan system listeners: %w: %s",err,strings.TrimSpace(string(out)))}
	return Parse(string(out))
}

func Parse(output string)([]Listener,error){
	listeners:=make([]Listener,0)
	for lineNo,line:=range strings.Split(output,"\n"){
		fields:=strings.Fields(line);if len(fields)==0{continue}
		if len(fields)<5{return nil,fmt.Errorf("unrecognized ss output at line %d",lineNo+1)}
		proto:=strings.ToLower(fields[0]);if strings.HasSuffix(proto,"6"){proto=strings.TrimSuffix(proto,"6")}
		if proto!="tcp"&&proto!="udp"{continue}
		address,portText,err:=net.SplitHostPort(fields[4]);if err!=nil{return nil,fmt.Errorf("parse listener address at line %d: %w",lineNo+1,err)}
		port,err:=strconv.Atoi(portText);if err!=nil||port<1||port>65535{return nil,fmt.Errorf("invalid listener port at line %d",lineNo+1)}
		item:=Listener{Protocol:proto,Address:address,Port:uint16(port)}
		for _,field:=range fields[5:]{
			if strings.HasPrefix(field,"users:("){
				item.Process=extractValue(field,"\"")
				if at:=strings.Index(field,"pid=");at>=0{tail:=field[at+4:];end:=strings.IndexAny(tail,",)");if end>=0{item.PID,_=strconv.Atoi(tail[:end])}}
			}
		}
		listeners=append(listeners,item)
	}
	return listeners,nil
}

func extractValue(s,delimiter string)string{
	first:=strings.Index(s,delimiter);if first<0{return ""};rest:=s[first+len(delimiter):];end:=strings.Index(rest,delimiter);if end<0{return ""};return rest[:end]
}

func Conflicts(address string,port uint16,transport string,ipv6Only bool,listeners []Listener)[]Listener{
	candidate:=listenerAddress{address:address,port:port,transport:transport,ipv6Only:ipv6Only}
	conflicts:=make([]Listener,0)
	for _,existing:=range listeners{
		if candidate.port!=existing.Port||candidate.transport!=existing.Protocol{continue}
		if overlap(candidate,listenerAddress{address:existing.Address,port:existing.Port,transport:existing.Protocol}){conflicts=append(conflicts,existing)}
	}
	return conflicts
}

type listenerAddress struct{address string;port uint16;transport string;ipv6Only bool}
func overlap(a,b listenerAddress)bool{
	aa,errA:=netip.ParseAddr(a.address);bb,errB:=netip.ParseAddr(b.address);if errA!=nil||errB!=nil{return true}
	if aa==bb{return true}
	if aa.Is4()&&bb.Is4(){return aa.IsUnspecified()||bb.IsUnspecified()}
	if aa.Is6()&&bb.Is6(){if aa.IsUnspecified()||bb.IsUnspecified(){return true};return false}
	if aa.Is6()&&aa.IsUnspecified()&&!a.ipv6Only{return true}
	if bb.Is6()&&bb.IsUnspecified(){return true}
	return false
}
