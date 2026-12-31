package configapply

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Validator interface { Validate(context.Context,[]byte) error }
type Activator interface { Activate(context.Context) error }
type HealthChecker interface { Healthy(context.Context) error }

type Result struct {
	Stage string `json:"stage"`
	PreviousSHA256 string `json:"previous_sha256"`
	CurrentSHA256 string `json:"current_sha256"`
	BackupPath string `json:"backup_path"`
	AppliedAt time.Time `json:"applied_at"`
	RolledBack bool `json:"rolled_back"`
}

const backupRetention = 10

type Transaction struct { mu sync.Mutex; Validator Validator; Activator Activator; Health HealthChecker }

func(t *Transaction)Apply(ctx context.Context,path string,candidate []byte,expectedSHA string)(Result,error){
	t.mu.Lock();defer t.mu.Unlock()
	var result Result
	result.Stage = "preflight"
	if t.Validator==nil||t.Activator==nil||t.Health==nil{return result,errors.New("config apply requires validator, activator and health checker")}
	if len(candidate)==0{return result,errors.New("candidate config is empty")}
	path=filepath.Clean(path)
	info,err:=os.Lstat(path);if err!=nil{return result,fmt.Errorf("stat active config: %w",err)}
	if info.Mode()&os.ModeSymlink!=0||!info.Mode().IsRegular(){return result,errors.New("active config must be a regular non-symlink file")}
	current,err:=os.ReadFile(path);if err!=nil{return result,fmt.Errorf("read active config: %w",err)}
	oldHash:=digest(current);if expectedSHA==""||oldHash!=expectedSHA{return result,fmt.Errorf("active config changed since preview (expected %q, current %q)",expectedSHA,oldHash)}
	result.PreviousSHA256=oldHash;result.CurrentSHA256=digest(candidate)
	result.Stage = "validation"
	if err=t.Validator.Validate(ctx,candidate);err!=nil{return result,fmt.Errorf("candidate config validation failed: %w",err)}
	result.Stage = "backup"
	dir:=filepath.Dir(path);base:=filepath.Base(path)
	backup,err:=os.CreateTemp(dir,base+".backup-*");if err!=nil{return result,fmt.Errorf("create config backup: %w",err)}
	result.BackupPath=backup.Name()
	backupMode:=info.Mode().Perm()&0600;if backupMode==0{backupMode=0400}
	if err=backup.Chmod(backupMode);err!=nil{backup.Close();os.Remove(result.BackupPath);return result,fmt.Errorf("secure config backup: %w",err)}
	if _,err=backup.Write(current);err!=nil{backup.Close();os.Remove(result.BackupPath);return result,fmt.Errorf("write config backup: %w",err)}
	if err=backup.Sync();err!=nil{backup.Close();os.Remove(result.BackupPath);return result,fmt.Errorf("sync config backup: %w",err)}
	if err=backup.Close();err!=nil{os.Remove(result.BackupPath);return result,fmt.Errorf("close config backup: %w",err)}
	if err=verifyFile(result.BackupPath,current);err!=nil{return result,fmt.Errorf("verify config backup: %w",err)}
	result.Stage = "candidate_write"
	temp,err:=os.CreateTemp(dir,base+".candidate-*");if err!=nil{return result,fmt.Errorf("create candidate config: %w",err)}
	tempPath:=temp.Name();defer os.Remove(tempPath)
	mode:=info.Mode().Perm()&0777
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		if err=temp.Chown(int(stat.Uid),int(stat.Gid));err!=nil{temp.Close();return result,fmt.Errorf("preserve candidate config ownership: %w",err)}
	}
	if err=temp.Chmod(mode);err!=nil{temp.Close();return result,fmt.Errorf("preserve candidate config permissions: %w",err)}
	if _,err=temp.Write(candidate);err!=nil{temp.Close();return result,fmt.Errorf("write candidate config: %w",err)}
	if err=temp.Sync();err!=nil{temp.Close();return result,fmt.Errorf("sync candidate config: %w",err)}
	if err=temp.Close();err!=nil{return result,fmt.Errorf("close candidate config: %w",err)}
	if err=ctx.Err();err!=nil{return result,fmt.Errorf("config apply cancelled before replacement: %w",err)}
	latest,err:=os.ReadFile(path);if err!=nil{return result,fmt.Errorf("recheck active config before replace: %w",err)}
	if digest(latest)!=oldHash{return result,errors.New("active config changed during apply; refusing to overwrite external update")}
	result.Stage = "replace"
	if err=os.Rename(tempPath,path);err!=nil{return result,fmt.Errorf("atomically replace active config: %w",err)}
	if err=syncDir(dir);err!=nil{rolled,rollbackErr:=t.rollback(ctx,path,result.BackupPath,result,info,fmt.Errorf("sync config directory: %w",err));return rolled,rollbackErr}
	result.Stage = "activate"
	if err=t.Activator.Activate(ctx);err!=nil{rolled,rollbackErr:=t.rollback(ctx,path,result.BackupPath,result,info,fmt.Errorf("activate updated service: %w",err));return rolled,rollbackErr}
	result.Stage = "health_check"
	if err=t.Health.Healthy(ctx);err!=nil{rolled,rollbackErr:=t.rollback(ctx,path,result.BackupPath,result,info,fmt.Errorf("service health check failed: %w",err));return rolled,rollbackErr}
	result.Stage = "applied"
	result.AppliedAt=time.Now().UTC()
	// Retention runs only after the new config is healthy. Never prune the
	// backup created by this transaction; it remains the immediate recovery point.
	_ = pruneBackups(dir, base, backupRetention, result.BackupPath)
	return result,nil
}

func(t *Transaction)rollback(ctx context.Context,path,backupPath string,result Result,originalInfo os.FileInfo,cause error)(Result,error){
	result.Stage = "rollback_restore"
	rollbackCtx,cancel:=context.WithTimeout(context.WithoutCancel(ctx),20*time.Second);defer cancel()
	dir:=filepath.Dir(path);src,err:=os.Open(backupPath);if err!=nil{return result,fmt.Errorf("%v; rollback failed opening backup: %w",cause,err)};defer src.Close()
	temp,err:=os.CreateTemp(dir,filepath.Base(path)+".rollback-*");if err!=nil{return result,fmt.Errorf("%v; rollback failed creating temp file: %w",cause,err)}
	tmp:=temp.Name();defer os.Remove(tmp)
	if stat, ok := originalInfo.Sys().(*syscall.Stat_t); ok {
		if err = temp.Chown(int(stat.Uid), int(stat.Gid)); err != nil {
			temp.Close()
			return result, fmt.Errorf("%v; rollback failed preserving ownership: %w", cause, err)
		}
	}
	if err=temp.Chmod(originalInfo.Mode().Perm());err!=nil{temp.Close();return result,fmt.Errorf("%v; rollback failed chmod: %w",cause,err)}
	if _,err=io.Copy(temp,src);err!=nil{temp.Close();return result,fmt.Errorf("%v; rollback failed copying backup: %w",cause,err)}
	if err=temp.Sync();err!=nil{temp.Close();return result,fmt.Errorf("%v; rollback failed syncing backup: %w",cause,err)}
	if err=temp.Close();err!=nil{return result,fmt.Errorf("%v; rollback failed closing backup: %w",cause,err)}
	if err=os.Rename(tmp,path);err!=nil{return result,fmt.Errorf("%v; rollback failed replacing active config: %w",cause,err)}
	if err=syncDir(dir);err!=nil{return result,fmt.Errorf("%v; rollback failed syncing directory: %w",cause,err)}
	result.RolledBack=true
	result.Stage = "rollback_activate"
	if err=t.Activator.Activate(rollbackCtx);err!=nil{return result,fmt.Errorf("%v; rollback restored file but service activation failed: %w",cause,err)}
	result.Stage = "rollback_health_check"
	if err=t.Health.Healthy(rollbackCtx);err!=nil{return result,fmt.Errorf("%v; rollback restored file but service health failed: %w",cause,err)}
	result.Stage = "rolled_back"
	return result,cause
}

func verifyFile(path string,expected []byte)error{actual,err:=os.ReadFile(path);if err!=nil{return err};if digest(actual)!=digest(expected){return errors.New("backup checksum mismatch")};return nil}
func digest(v []byte)string{sum:=sha256.Sum256(v);return hex.EncodeToString(sum[:])}
func syncDir(path string)error{dir,err:=os.Open(path);if err!=nil{return err};defer dir.Close();return dir.Sync()}


type backupFile struct {
	path string
	modTime time.Time
}

// pruneBackups keeps the newest limit backups for one config file. It is
// deliberately best-effort: retention must never turn a healthy apply into
// a failed transaction or remove the backup needed for immediate recovery.
func pruneBackups(dir, base string, limit int, preserve string) error {
	if limit < 1 { limit = 1 }
	entries, err := os.ReadDir(dir)
	if err != nil { return err }
	prefix := base + ".backup-"
	backups := make([]backupFile, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) { continue }
		path := filepath.Join(dir, entry.Name())
		info, err := entry.Info()
		if err != nil { return err }
		if !info.Mode().IsRegular() { continue }
		backups = append(backups, backupFile{path:path, modTime:info.ModTime()})
	}
	sort.Slice(backups, func(i,j int) bool {
		if backups[i].modTime.Equal(backups[j].modTime) { return backups[i].path > backups[j].path }
		return backups[i].modTime.After(backups[j].modTime)
	})
	kept := 0
	preserveExists := false
	for _, item := range backups { if item.path == preserve { preserveExists = true; break } }
	if preserveExists { kept = 1 }
	for _, item := range backups {
		if item.path == preserve { continue }
		if kept < limit { kept++; continue }
		if err := os.Remove(item.path); err != nil && !errors.Is(err, os.ErrNotExist) { return err }
	}
	return nil
}
