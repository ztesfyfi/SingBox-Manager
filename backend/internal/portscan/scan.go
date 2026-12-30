package portscan

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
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
	Unit string `json:"unit,omitempty"`
}

func Scan(ctx context.Context)([]Listener,error){
	ss,err:=exec.LookPath("ss");if err!=nil{return nil,fmt.Errorf("ss utility is unavailable; cannot safely inspect system listeners")}
	c,cancel:=context.WithTimeout(ctx,4*time.Second);defer cancel()
	out,err:=exec.CommandContext(c,ss,"-H","-lntup").CombinedOutput()
	if err!=nil{return nil,fmt.Errorf("scan system listeners: %w: %s",err,strings.TrimSpace(string(out)))}
	listeners, err := Parse(string(out))
	if err != nil { return nil, err }
	return annotateOwnership(listeners, func(pid int) ([]byte, error) {
		return os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cgroup"))
	}), nil
}

// annotateOwnership only marks a socket as manager-owned when the kernel cgroup
// file proves the exact dedicated unit. Missing PID, permission errors, exited
// processes and malformed cgroup data remain unowned and therefore conflict.
func annotateOwnership(listeners []Listener, readCgroup func(int) ([]byte, error)) []Listener {
	annotated := append([]Listener(nil), listeners...)
	for i := range annotated {
		if annotated[i].PID <= 0 { continue }
		data, err := readCgroup(annotated[i].PID)
		if err != nil { continue }
		if belongsToCoreUnit(string(data)) {
			annotated[i].Unit = "singbox-manager-core.service"
		}
	}
	return annotated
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
		// Only exclude sockets whose PID is proven to belong to our dedicated unit.
		// A process name such as "sing-box" alone is never sufficient.
		if existing.Unit == "singbox-manager-core.service" { continue }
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

func belongsToCoreUnit(cgroup string) bool {
	for _, line := range strings.Split(cgroup, "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 { continue }
		path := strings.TrimSuffix(parts[2], "/")
		if path == "/system.slice/singbox-manager-core.service" || strings.HasSuffix(path, "/system.slice/singbox-manager-core.service") {
			return true
		}
	}
	return false
}
