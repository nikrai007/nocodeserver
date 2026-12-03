package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nocodeserver/server/internal/auth"
	"nocodeserver/server/internal/crypto"
	"nocodeserver/server/internal/db"
)

func TestHostedReadinessIsPublicBoundedAndDoesNotRenew(t *testing.T) {
	database := ownedAPIDatabase(t, db.StorageSQLite)
	ctx := context.Background()
	if err := db.MigrateBackend(ctx, database, db.StorageSQLite); err != nil { t.Fatal(err) }
	if _,err:=database.Exec(`INSERT INTO users(id,kind,created_at) VALUES('owner','hosted',1)`);err!=nil{t.Fatal(err)}
	now := time.Unix(100000,0)
	store,err:=auth.NewStore(database,time.Hour,func()time.Time{return now});if err!=nil{t.Fatal(err)}
	boundary,err:=auth.NewHTTP(store,"https://ncs.example");if err!=nil{t.Fatal(err)}
	box,err:=crypto.New(strings.Repeat("ab",32));if err!=nil{t.Fatal(err)}
	txns,err:=auth.NewLoginTransactions(database,box,nil);if err!=nil{t.Fatal(err)}
	login,err:=auth.NewLoginHTTP(boundary,txns,hostedProvider{});if err!=nil{t.Fatal(err)}
	router,err:=NewHostedRouter(boundary,login,1,time.Minute,func(string)(http.Handler,func(),error){t.Fatal("readiness allocated owner runtime");return nil,nil,nil});if err!=nil{t.Fatal(err)};defer router.Close()
	token,err:=store.Issue(ctx,"owner");if err!=nil{t.Fatal(err)}
	request:=func(method,path string)*httptest.ResponseRecorder{t.Helper();w:=httptest.NewRecorder();r:=httptest.NewRequest(method,"https://ncs.example"+path,nil);router.ServeHTTP(w,r);return w}
	for _,method:=range []string{"GET","HEAD"}{w:=request(method,"/readyz");if w.Code!=200||w.Header().Get("Cache-Control")!="no-store"{t.Fatalf("ready %s: %d",method,w.Code)};if method=="HEAD"&&w.Body.Len()!=0{t.Fatal("HEAD readiness returned body")}}
	for _,method:=range []string{"POST","PUT","DELETE","OPTIONS"}{w:=request(method,"/readyz");if w.Code!=405||w.Header().Get("Allow")!="GET, HEAD"{t.Fatalf("readiness method %s: %d",method,w.Code)}}
	now=now.Add(599*time.Second)
	if w:=hostedRequest(router,"/readyz",token);w.Code!=200{t.Fatal(w.Code)}
	if session,err:=store.Read(ctx,token);err!=nil||session.LastActivityAt!=100000{t.Fatal("readiness renewed session",err)}
	// Exhaust the SQLite pool: a probe must honor the earlier caller deadline.
	connection,err:=database.Conn(ctx);if err!=nil{t.Fatal(err)}
	probeCtx,cancel:=context.WithTimeout(ctx,20*time.Millisecond)
	r:=httptest.NewRequest("GET","https://ncs.example/readyz",nil).WithContext(probeCtx)
	w:=httptest.NewRecorder();started:=time.Now();router.ServeHTTP(w,r);cancel();connection.Close()
	if w.Code!=503||time.Since(started)>time.Second||w.Body.String()!=`{"status":"unavailable"}`{t.Fatalf("bounded probe: %d %s",w.Code,w.Body.String())}
	if err:=database.Close();err!=nil{t.Fatal(err)}
	for _,method:=range []string{"GET","HEAD"}{w:=request(method,"/readyz");if w.Code!=503{t.Fatal("closed DB ready",w.Code)};if method=="HEAD"&&w.Body.Len()!=0{t.Fatal("HEAD failure returned body")}}
	if w:=request("GET","/healthz");w.Code!=200||w.Body.String()!=`{"status":"ok"}`{t.Fatal("liveness depended on database")}
	if len(router.owners)!=0||router.admissions!=0{t.Fatal("probes allocated runtime or spent login admission")}
}
