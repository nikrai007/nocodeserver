package execution

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "log"
 "time"

 "nocodeserver/server/internal/crypto"
)

type Target struct {
 ID string `json:"id"`
 Label string `json:"label"`
 Host string `json:"host"`
 Port int `json:"port"`
 Username string `json:"username"`
 Fingerprint string `json:"-"`
 Connected bool `json:"-"`
}
type Plan struct {
 ID string `json:"id"`
 Owner string `json:"-"`
 Target Target `json:"target"`
 ProviderRevision string `json:"-"`
 Policy string `json:"policy"`
 Actions []Action `json:"actions"`
 Commands []string `json:"commands"`
 Digest string `json:"digest"`
 Status string `json:"status"`
 CreatedAt int64 `json:"createdAt"`
 ExpiresAt int64 `json:"expiresAt"`
 Output string `json:"output,omitempty"`
 ErrorCode string `json:"errorCode,omitempty"`
}
type Store struct { DB *sql.DB; Cipher crypto.Cipher }
func ID() (string,error) {var b [16]byte;_,err:=rand.Read(b[:]);return hex.EncodeToString(b[:]),err}
func NewPlan(owner string,target Target,revision string,actions []Action)(Plan,error){
 id,err:=ID();if err!=nil{return Plan{},err}
 p:=Plan{ID:id,Owner:owner,Target:target,ProviderRevision:revision,Policy:PolicyVersion,Actions:actions,Status:"pending",CreatedAt:time.Now().Unix(),ExpiresAt:time.Now().Add(5*time.Minute).Unix()}
 for _,a:=range actions{command,err:=a.Command();if err!=nil{return Plan{},err};p.Commands=append(p.Commands,command)}
 raw,_:=json.Marshal([]any{p.ID,p.Owner,p.Target.ID,p.Target.Host,p.Target.Port,p.Target.Username,p.Target.Fingerprint,p.ProviderRevision,p.Policy,p.Actions,p.ExpiresAt})
 digest:=sha256.Sum256(raw);p.Digest=hex.EncodeToString(digest[:]);return p,nil
}
func(s *Store)Create(ctx context.Context,p Plan)error{
 actions,_:=json.Marshal(p.Actions)
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 _,err=tx.ExecContext(ctx,`INSERT INTO ai_execution_plans
 (id,owner,target_id,target_label,target_host,target_port,target_username,target_fingerprint,provider_revision,policy,actions,digest,status,created_at,expires_at,updated_at,output_cipher,error_code)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'pending',$13,$14,$13,'','')`,p.ID,p.Owner,p.Target.ID,p.Target.Label,p.Target.Host,p.Target.Port,p.Target.Username,p.Target.Fingerprint,p.ProviderRevision,p.Policy,string(actions),p.Digest,p.CreatedAt,p.ExpiresAt)
 if err!=nil{return err}
 if err=event(ctx,tx,p.ID,p.Owner,"proposed");err!=nil{return err};return tx.Commit()
}
func(s *Store)Get(ctx context.Context,owner,id string)(Plan,error){
 var p Plan;var actions,encrypted string
 err:=s.DB.QueryRowContext(ctx,`SELECT id,owner,target_id,target_label,target_host,target_port,target_username,target_fingerprint,provider_revision,policy,actions,digest,status,created_at,expires_at,output_cipher,error_code FROM ai_execution_plans WHERE id=$1 AND owner=$2`,id,owner).Scan(&p.ID,&p.Owner,&p.Target.ID,&p.Target.Label,&p.Target.Host,&p.Target.Port,&p.Target.Username,&p.Target.Fingerprint,&p.ProviderRevision,&p.Policy,&actions,&p.Digest,&p.Status,&p.CreatedAt,&p.ExpiresAt,&encrypted,&p.ErrorCode)
 if err!=nil{return p,err}
 if err=json.Unmarshal([]byte(actions),&p.Actions);err!=nil{return p,err}
 for _,a:=range p.Actions {command,err:=a.Command();if err!=nil{return p,err};p.Commands=append(p.Commands,command)}
 if encrypted!=""{p.Output,err=s.Cipher.Decrypt(encrypted)}
 return p,err
}
// Transition and its metadata-only audit event commit together. CAS makes approvals single-use.
func(s *Store)Transition(ctx context.Context,p Plan,from,to,output,code string)(bool,error){
 encrypted:="";var err error
 if output!=""{encrypted,err=s.Cipher.Encrypt(output);if err!=nil{return false,err}}
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return false,err};defer tx.Rollback()
 query:=`UPDATE ai_execution_plans SET status=$1,updated_at=$2,output_cipher=$3,error_code=$4 WHERE id=$5 AND owner=$6 AND status=$7 AND digest=$8`
 args:=[]any{to,time.Now().Unix(),encrypted,code,p.ID,p.Owner,from,p.Digest}
 if from=="pending"&&to=="running" {query+=` AND expires_at>$9`;args=append(args,time.Now().Unix())}
 result,err:=tx.ExecContext(ctx,query,args...);if err!=nil{return false,err}
 count,err:=result.RowsAffected();if err!=nil||count!=1{return false,err}
 if err=event(ctx,tx,p.ID,p.Owner,to);err!=nil{return false,err};return true,tx.Commit()
}
func event(ctx context.Context,tx *sql.Tx,id,owner,state string)error{
 eventID,err:=ID();if err!=nil{return err}
 _,err=tx.ExecContext(ctx,`INSERT INTO ai_execution_events (id,plan_id,owner,state,created_at) VALUES ($1,$2,$3,$4,$5)`,eventID,id,owner,state,time.Now().Unix());return err
}
// Recover is called once at startup, before this single backend accepts execution requests.
func(s *Store)Recover(ctx context.Context)error{
 rows,err:=s.DB.QueryContext(ctx,`SELECT id,owner,digest,status FROM ai_execution_plans WHERE status IN ('running','cancelling','pending')`);if err!=nil{return err}
 var plans []Plan
 for rows.Next(){var p Plan;if err=rows.Scan(&p.ID,&p.Owner,&p.Digest,&p.Status);err!=nil{rows.Close();return err};plans=append(plans,p)}
 err=rows.Err();rows.Close();if err!=nil{return err}
 for _,p:=range plans {state:="interrupted";if p.Status=="pending"{state="expired"};if _,err=s.Transition(ctx,p,p.Status,state,"","backend_restarted");err!=nil{return err}}
 return s.Cleanup(ctx)
}
func(s *Store)Cleanup(ctx context.Context)error{
 now:=time.Now().Unix()
 // Keep metadata for seven days; result content only for one day. Audit is 30 days.
 _,err:=s.DB.ExecContext(ctx,`UPDATE ai_execution_plans SET output_cipher='' WHERE updated_at<$1 AND status NOT IN ('running','cancelling')`,now-86400);if err!=nil{return err}
 _,err=s.DB.ExecContext(ctx,`DELETE FROM ai_execution_plans WHERE updated_at<$1 AND status NOT IN ('running','cancelling')`,now-7*86400);if err!=nil{return err}
 _,err=s.DB.ExecContext(ctx,`DELETE FROM ai_execution_events WHERE created_at<$1`,now-30*86400);return err
}
var ErrConflict=errors.New("plan changed, expired or already claimed")

func(p Plan)ValidDigest()bool{
 raw,_:=json.Marshal([]any{p.ID,p.Owner,p.Target.ID,p.Target.Host,p.Target.Port,p.Target.Username,p.Target.Fingerprint,p.ProviderRevision,p.Policy,p.Actions,p.ExpiresAt})
 sum:=sha256.Sum256(raw)
 return hex.EncodeToString(sum[:])==p.Digest
}

func(s *Store)RecentIDs(ctx context.Context,owner,target string)([]string,error){
 rows,err:=s.DB.QueryContext(ctx,`SELECT id FROM ai_execution_plans WHERE owner=$1 AND target_id=$2 ORDER BY created_at DESC LIMIT 20`,owner,target)
 if err!=nil{return nil,err};defer rows.Close()
 ids:=[]string{}
 for rows.Next(){var id string;if err=rows.Scan(&id);err!=nil{return nil,err};ids=append(ids,id)}
 return ids,rows.Err()
}

// Maintain applies retention hourly even when execution is disabled after a restart.
func(s *Store)Maintain()func(){
 ctx,cancel:=context.WithCancel(context.Background())
 done:=make(chan struct{})
 go func(){defer close(done);ticker:=time.NewTicker(time.Hour);defer ticker.Stop()
  for{select{case <-ctx.Done():return;case <-ticker.C:
   taskCtx,taskCancel:=context.WithTimeout(ctx,5*time.Second)
   if err:=s.Cleanup(taskCtx);err!=nil{log.Print("ai.execution.retention_failed")};taskCancel()
  }}
 }()
 return func(){cancel();<-done}
}
