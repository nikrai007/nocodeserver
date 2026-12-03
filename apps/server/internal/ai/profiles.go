package ai

import (
 "context"
 "database/sql"
 "encoding/hex"
 "errors"
 "io"
 "encoding/json"
 "net/http"
 "os"
 "sort"
 "strings"
 "time"
)
func profileIDValid(id string)bool{if id==""||id=="new"{return true};b,err:=hex.DecodeString(id);return err==nil&&len(b)==16}
func (s *Store) LoadProfile(ctx context.Context,id string)(Config,string,error){
 if !profileIDValid(id){return Config{},"",errors.New("invalid profile")}
 if id==""{return s.Load(ctx)}
 c:=Config{ID:id};if id=="new"{return c,"",nil}
 var encrypted string
 err:=s.db.QueryRowContext(ctx,`SELECT name,endpoint,model,encrypted_key,revision FROM ai_profiles WHERE id=$1 AND ($2='' OR owner_id=$2)`,id,s.ownerID).Scan(&c.Name,&c.Endpoint,&c.Model,&encrypted,&c.Revision)
 if err!=nil{return c,"",err}
 key,err:=s.cipher.Decrypt(encrypted);c.Configured=err==nil;return c,key,err
}
func (s *Store) saveProfile(ctx context.Context,c Config,key string)(string,error){
 if c.ID==""{return "",s.Save(ctx,c,key)}
 encrypted,err:=s.cipher.Encrypt(key);if err!=nil{return "",err}
 revision,err:=widgetID();if err!=nil{return "",err}
 id:=c.ID
 if id=="new"{
  var count int;if err=s.db.QueryRowContext(ctx,`SELECT count(*) FROM ai_profiles WHERE ($1='' OR owner_id=$1)`,s.ownerID).Scan(&count);err!=nil{return "",err};if count>=32{return "",errors.New("profile limit reached")}
  id,err=widgetID();if err!=nil{return "",err}
  _,err=s.db.ExecContext(ctx,`INSERT INTO ai_profiles(id,name,endpoint,model,encrypted_key,revision,owner_id) VALUES($1,$2,$3,$4,$5,$6,NULLIF($7,''))`,id,c.Name,c.Endpoint,c.Model,encrypted,revision,s.ownerID)
 }else{
  result,e:=s.db.ExecContext(ctx,`UPDATE ai_profiles SET name=$1,endpoint=$2,model=$3,encrypted_key=$4,revision=$5 WHERE id=$6 AND revision=$7 AND ($8='' OR owner_id=$8)`,c.Name,c.Endpoint,c.Model,encrypted,revision,id,c.Revision,s.ownerID);err=e
  if err==nil{count,_:=result.RowsAffected();if count!=1{err=errors.New("profile changed")}}
 }
 return id,err
}
func (h *Handler) profiles(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodGet{fail(w,405,"method not allowed");return}
 result:=[]Config{}
 c,_,err:=h.store.Load(r.Context());if err!=nil{fail(w,500,"unable to load profiles");return};if c.Configured{c.Name="Default · "+c.Model;result=append(result,c)}
 rows,err:=h.store.db.QueryContext(r.Context(),`SELECT id,name,endpoint,model,revision FROM ai_profiles WHERE ($1='' OR owner_id=$1) ORDER BY name,id LIMIT 32`,h.store.ownerID)
 if err!=nil{fail(w,500,"unable to load profiles");return};defer rows.Close()
 for rows.Next(){var item Config;if err=rows.Scan(&item.ID,&item.Name,&item.Endpoint,&item.Model,&item.Revision);err!=nil{fail(w,500,"unable to load profiles");return};item.Configured=true;result=append(result,item)}
 if rows.Err()!=nil{fail(w,500,"unable to load profiles");return};respond(w,200,map[string]any{"profiles":result})
}
func normalizeEndpoint(raw string)string{
 endpoint:=strings.TrimRight(strings.TrimSpace(raw),"/")
 if !strings.HasSuffix(endpoint,"/chat/completions"){endpoint+="/chat/completions"}
 return endpoint
}
func (h *Handler) models(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost{fail(w,405,"method not allowed");return}
 var in struct{Endpoint string `json:"endpoint"`;APIKey string `json:"apiKey"`;ProfileID string `json:"profileId"`;ConfigRevision string `json:"configRevision"`}
 if decode(w,r,&in)!=nil{fail(w,400,"invalid model discovery request");return}
 if in.ProfileID=="platform" {fail(w,403,"platform model discovery is unavailable; use the configured model");return}
 endpoint:=normalizeEndpoint(in.Endpoint)
 if err:=ValidateConfig(Config{Endpoint:endpoint,Model:"discovery"},os.Getenv("NOCODE_AI_ALLOWED_HOSTS"));err!=nil{fail(w,400,err.Error());return}
 key:=strings.TrimSpace(in.APIKey)
 if key==""{
  c,saved,err:=h.store.LoadProfile(r.Context(),in.ProfileID)
  if err!=nil||!c.Configured||normalizeEndpoint(c.Endpoint)!=endpoint||c.Revision!=in.ConfigRevision{fail(w,409,"Enter an API key, or reload the saved profile before fetching models.");return};key=saved
 }
 if len(key)>8192||strings.ContainsAny(key,"\r\n"){fail(w,400,"invalid API key");return}
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:fail(w,429,"AI is busy");return}
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,strings.TrimSuffix(endpoint,"/chat/completions")+"/models",nil)
 if err!=nil{fail(w,400,"invalid endpoint");return};req.Header.Set("Authorization","Bearer "+key)
 response,err:=NewChatProvider().client.Do(req)
 if err!=nil{fail(w,502,"Unable to fetch models. Check endpoint, key and provider connectivity.");return};defer response.Body.Close()
 if response.StatusCode!=200{fail(w,502,"Provider did not return a model list. Check credentials or enter a model ID manually.");return}
 data,err:=io.ReadAll(io.LimitReader(response.Body,(1<<20)+1));if err!=nil||len(data)>1<<20{fail(w,502,"Model list exceeds limits.");return}
 var body struct{Data []struct{ID string `json:"id"`} `json:"data"`}
 if json.Unmarshal(data,&body)!=nil{fail(w,502,"Unsupported model-list response. Enter a model ID manually.");return}
 ids:=[]string{};seen:=map[string]bool{};for _,m:=range body.Data{if m.ID!=""&&len(m.ID)<=200&&!seen[m.ID]{ids=append(ids,m.ID);seen[m.ID]=true;if len(ids)==1000{break}}};sort.Strings(ids)
 respond(w,200,map[string]any{"models":ids})
}
func (s *Store) deleteProfile(ctx context.Context,id,revision string)error{
 if id==""{return s.Delete(ctx)}
 result,err:=s.db.ExecContext(ctx,`DELETE FROM ai_profiles WHERE id=$1 AND revision=$2 AND ($3='' OR owner_id=$3)`,id,revision,s.ownerID)
 if err!=nil{return err};count,err:=result.RowsAffected();if err!=nil{return err};if count!=1{return sql.ErrNoRows};return nil
}
