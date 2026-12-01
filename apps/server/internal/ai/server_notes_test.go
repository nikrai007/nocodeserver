package ai

import (
 "bytes"
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)
func TestServerNotesScopeEncryptionAndRevision(t *testing.T) {
 store:=testStore(t)
 for _,id:=range []string{"one","two"} {
  _,err:=store.db.Exec(`INSERT INTO servers (id,name,host,port,username,auth_type,status,created_at,updated_at) VALUES ($1,'Example','localhost',22,'user','password','offline','now','now')`,id)
  if err!=nil{t.Fatal(err)}
 }
 handler:=NewHandler(store,nil,func()bool{return true}).WithTargetResolver(func(context.Context,string)(string,bool,error){return "Example",false,nil})
 put:=func(notes,revision string)*httptest.ResponseRecorder{
  body,_:=json.Marshal(ServerNotes{Notes:notes,Revision:revision})
  request:=httptest.NewRequest(http.MethodPut,"/api/ai/server-notes?serverId=one",bytes.NewReader(body));request.Header.Set("Content-Type","application/json")
  recorder:=httptest.NewRecorder();handler.ServeHTTP(recorder,request);return recorder
 }
 if result:=put("staging application notes","");result.Code!=200{t.Fatal(result.Code,result.Body.String())}
 notes,err:=store.LoadNotes(context.Background(),"one")
 if err!=nil||notes.Notes!="staging application notes"||notes.Revision==""{t.Fatal("round trip",err)}
 other,err:=store.LoadNotes(context.Background(),"two");if err!=nil||other.Notes!=""{t.Fatal("cross-server leak",err)}
 var raw string;store.db.QueryRow(`SELECT encrypted_notes FROM ai_server_notes WHERE server_id='one'`).Scan(&raw)
 if strings.Contains(raw,"staging application notes"){t.Fatal("plaintext stored")}
 if put("stale","").Code!=409{t.Fatal("stale revision accepted")}
 if put("",notes.Revision).Code!=200{t.Fatal("clear failed")}
 if _,err=store.db.Exec(`DELETE FROM servers WHERE id='one'`);err!=nil{t.Fatal(err)}
 var count int;store.db.QueryRow(`SELECT count(*) FROM ai_server_notes WHERE server_id='one'`).Scan(&count)
 if count!=0{t.Fatal("orphan notes")}
}
