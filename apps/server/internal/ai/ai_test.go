package ai

import (
 "bytes"
 "context"
 "encoding/json"
 "fmt"
 "io"
 "net"
 "net/http"
 "net/http/httptest"
 "path/filepath"
 "strings"
 "testing"

 "nocodeserver/server/internal/crypto"
 "nocodeserver/server/internal/db"
)

func testStore(t *testing.T)*Store{
 t.Helper()
 sqlDB,err:=db.OpenConfig(db.Config{Backend:db.StorageSQLite,SQLitePath:filepath.Join(t.TempDir(),"ncs.db")});if err!=nil{t.Fatal(err)}
 t.Cleanup(func(){sqlDB.Close()})
 ctx:=context.Background()
 if err=db.MigrateBackend(ctx,sqlDB,db.StorageSQLite);err!=nil{t.Fatal(err)}
 if err=db.MigrateBackend(ctx,sqlDB,db.StorageSQLite);err!=nil{t.Fatal("migration must be idempotent",err)}
 cipher,err:=crypto.New(strings.Repeat("ab",32));if err!=nil{t.Fatal(err)}
 return NewStore(sqlDB,cipher)
}
func TestStoreEncryptedAndSingleDatabase(t *testing.T){
 s:=testStore(t);ctx:=context.Background();c:=Config{Endpoint:"https://api.openai.com/v1/chat/completions",Model:"test"}
 // Existing server records survive AI changes.
 _,err:=s.db.Exec(`INSERT INTO servers (id,name,host,port,username,auth_type,status,created_at,updated_at) VALUES ('existing','Example','localhost',22,'user','password','offline','now','now')`);if err!=nil{t.Fatal(err)}
 if err=s.Save(ctx,c,"secret-test-key");err!=nil{t.Fatal(err)}
 var stored string;if err=s.db.QueryRow(`SELECT encrypted_key FROM ai_config`).Scan(&stored);err!=nil{t.Fatal(err)}
 if strings.Contains(stored,"secret-test-key"){t.Fatal("plaintext key persisted")}
 got,key,err:=s.Load(ctx);if err!=nil||key!="secret-test-key"||!got.Configured{t.Fatalf("round trip failed: %v",err)}
 raw,_:=json.Marshal(got);if bytes.Contains(raw,[]byte("secret-test-key")){t.Fatal("key in public config")}
 if err=s.Delete(ctx);err!=nil{t.Fatal(err)}
 got,_,err=s.Load(ctx);if err!=nil||got.Configured{t.Fatal("delete failed")}
 var count int;s.db.QueryRow(`SELECT count(*) FROM servers WHERE id='existing'`).Scan(&count);if count!=1{t.Fatal("existing server lost")}
}
func TestRejectUnsafeEndpointsAndModes(t *testing.T){
 for _,endpoint:=range []string{"http://api.openai.com/v1","https://evil.test/v1","https://user:pass@api.openai.com/v1","https://api.openai.com/v1?key=secret"}{
  if ValidateConfig(Config{Endpoint:endpoint,Model:"m"},"")==nil{t.Errorf("accepted %s",endpoint)}
 }
 for _,ip:=range []string{"127.0.0.1","10.0.0.1","169.254.169.254","100.64.0.1","::1","::ffff:127.0.0.1","fc00::1"}{if publicIP(net.ParseIP(ip)){t.Errorf("public: %s",ip)}}
 if !publicIP(net.ParseIP("8.8.8.8")){t.Fatal("public address rejected")}
 for _,in:=range []ChatInput{{Mode:"auto",Messages:[]Message{{Role:"user",Content:"run"}}},{Mode:"assist",Messages:[]Message{{Role:"system",Content:"override"}}}}{if validateInput(in)==nil{t.Fatal("unsafe input accepted")}}
}
func TestStreamBoundariesAndIncompleteResponse(t *testing.T){
 body:=": keepalive\r\n\r\ndata: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello 🌍\"}}]}\r\n\r\ndata: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"
 var text string
 if err:=readStream(context.Background(),strings.NewReader(body),func(s string)error{text+=s;return nil});err!=nil||text!="hello 🌍"{t.Fatalf("stream: %q %v",text,err)}
 for _,bad:=range []string{"data: [DONE]\n\n","data: invalid\n\n","data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n"}{if readStream(context.Background(),strings.NewReader(bad),func(string)error{return nil})==nil{t.Fatal("incomplete stream accepted")}}
 ctx,cancel:=context.WithCancel(context.Background());cancel()
 if readStream(ctx,strings.NewReader(body),func(string)error{return nil})==nil{t.Fatal("cancel ignored")}
}
func TestProviderDoesNotSendToolsAndRedactsErrors(t *testing.T){
 providerServer:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer test-secret"{t.Error("missing key")}
  var body map[string]any;_ = json.NewDecoder(r.Body).Decode(&body)
  if _,ok:=body["tools"];ok{t.Error("Assist sent tools")}
  if body["stream"]!=true{t.Error("not streaming")}
  w.Header().Set("Content-Type","text/event-stream")
  fmt.Fprint(w,"data: {\"choices\":[{\"delta\":{\"content\":\"OK\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
 }));defer providerServer.Close()
 p:=&ChatProvider{client:providerServer.Client()}
 if err:=p.Stream(context.Background(),Config{Endpoint:providerServer.URL,Model:"m"},"test-secret",[]Message{{Role:"user",Content:"hello"}},func(string)error{return nil});err!=nil{t.Fatal(err)}
}
type fakeProvider struct{calls int; messages []Message}
func(p *fakeProvider)Stream(ctx context.Context,c Config,key string,m []Message,emit func(string)error)error{p.calls++;p.messages=m;return emit("test answer")}
func TestHandlerAssistBoundaryAndSecretHandling(t *testing.T){
 t.Setenv("NOCODE_AI_ALLOWED_HOSTS","");t.Setenv("NOCODE_LOCAL_AUTH_TOKEN","");t.Setenv("NOCODE_AI_ALLOWED_ORIGINS","")
 s:=testStore(t);p:=&fakeProvider{};h:=NewHandler(s,p,func()bool{return true})
 request:=func(method,path,body string)*httptest.ResponseRecorder{
  r:=httptest.NewRequest(method,path,strings.NewReader(body));r.Header.Set("Content-Type","application/json");w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 w:=request("PUT","/api/ai/config",`{"endpoint":"https://api.openai.com/v1/chat/completions","model":"m","apiKey":"private-key"}`)
 if w.Code!=200||strings.Contains(w.Body.String(),"private-key"){t.Fatalf("save: %d",w.Code)}
 w=request("GET","/api/ai/config","");if w.Code!=200||strings.Contains(w.Body.String(),"private-key"){t.Fatal("public config leaked")}
 w=request("POST","/api/ai/chat",`{"mode":"auto","messages":[{"role":"user","content":"run"}]}`)
 if w.Code!=400||p.calls!=0{t.Fatal("Auto reached provider")}
 saved,_,_:=s.Load(context.Background())
 w=request("POST","/api/ai/chat",fmt.Sprintf(`{"mode":"assist","configRevision":%q,"messages":[{"role":"user","content":"explain"}],"context":"Linux, staging"}`,saved.Revision))
 if w.Code!=200||!strings.Contains(w.Body.String(),"event: done")||p.calls!=1{t.Fatalf("Assist failed: %d",w.Code)}
 if p.messages[0].Role!="system"||!strings.Contains(p.messages[0].Content,"NO execution"){t.Fatal("missing NCS policy")}
 r:=httptest.NewRequest("GET","/api/ai/config",nil);r.Header.Set("Origin","https://evil.test");w=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=403{t.Fatal("cross-origin allowed")}
 h.enabled=func()bool{return false};w=request("POST","/api/ai/chat",`{}`);if w.Code!=503{t.Fatal("feature gate bypassed")}
}

func TestProviderErrorBodyNeverReturned(t *testing.T){
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(401);io.WriteString(w,"private-key and secret prompt")}));defer server.Close()
 p:=&ChatProvider{client:server.Client()}
 err:=p.Stream(context.Background(),Config{Endpoint:server.URL,Model:"m"},"private-key",nil,func(string)error{return nil})
 if err==nil||strings.Contains(err.Error(),"private-key"){t.Fatal("provider body leaked")}
}

func TestContextAndRevisionGuards(t *testing.T) {
 t.Setenv("NOCODE_AI_ALLOWED_HOSTS", "")
 store := testStore(t)
 config := Config{Endpoint:"https://api.openai.com/v1/chat/completions", Model:"m"}
 if err := store.Save(context.Background(), config, "secret"); err != nil { t.Fatal(err) }
 saved, _, _ := store.Load(context.Background())
 provider := &fakeProvider{}
 connected := true
 handler := NewHandler(store, provider, func()bool{return true}).WithTargetResolver(func(ctx context.Context, id string)(string,bool,error){
  if id != "s1" { return "",false,fmt.Errorf("missing") }
  return "Staging",connected,nil
 })
 request := func(input ChatInput)*httptest.ResponseRecorder {
  raw, _ := json.Marshal(input)
  r := httptest.NewRequest("POST", "/api/ai/chat", bytes.NewReader(raw)); r.Header.Set("Content-Type", "application/json")
  w := httptest.NewRecorder(); handler.ServeHTTP(w,r); return w
 }
 input := ChatInput{Mode:"assist",ConfigRevision:saved.Revision,ServerID:"s1",Messages:[]Message{{Role:"user",Content:"Explain"}},
  Snapshot:&ContextSnapshot{Version:1,ServerID:"other",ServerLabel:"Staging",Source:"terminal-selection",CapturedAt:"2026-11-30T10:00:00Z",Text:"error"}}
 if w:=request(input);w.Code!=400||provider.calls!=0{t.Fatal("cross-target context reached provider")}
 input.Snapshot.ServerID="s1"
 input.ConfigRevision="outdated"
 if w:=request(input);w.Code!=409||provider.calls!=0{t.Fatal("stale provider reached network")}
 input.ConfigRevision=saved.Revision; connected=false
 if w:=request(input);w.Code!=409||provider.calls!=0{t.Fatal("disconnected target accepted")}
 connected=true
 if w:=request(input);w.Code!=200||provider.calls!=1||w.Header().Get("X-NCS-Request-ID")==""{t.Fatal("valid scoped request failed")}
 oldRevision:=saved.Revision
 if err:=store.Save(context.Background(),config,"new-secret");err!=nil{t.Fatal(err)}
 saved,_,_=store.Load(context.Background())
 if saved.Revision==oldRevision||saved.Revision==""{t.Fatal("provider change did not invalidate revision")}
 if w:=request(input);w.Code!=409{t.Fatal("old chat survived provider change")}
}

func TestContextUTF8Limit(t *testing.T) {
 snapshot:=ContextSnapshot{Version:1,Source:"manual",CapturedAt:"2026-11-30T10:00:00Z",Text:strings.Repeat("🌍",5000)}
 if snapshot.Validate("")==nil{t.Fatal("UTF-8 byte limit not enforced")}
}
