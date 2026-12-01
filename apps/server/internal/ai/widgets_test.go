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
const validWidget=`{"version":1,"name":"Checklist","description":"Manual","blocks":[{"type":"checklist","label":"Tasks","items":["Review"]}]}`
func TestWidgetSchemaRejectsExecutableContent(t *testing.T){
 if _,err:=parseWidget([]byte(validWidget));err!=nil{t.Fatal(err)}
 for _,raw:=range []string{
  `{"version":1,"name":"X","description":"","blocks":[{"type":"script","label":"X","text":"run()"}]}`,
  `{"version":1,"name":"X","description":"","blocks":[{"type":"link","label":"X","url":"javascript:alert(1)"}]}`,
  `{"version":1,"name":"X","description":"","blocks":[{"type":"link","label":"X","url":"https://user:secret@example.com"}]}`,
  `{"version":1,"name":"X","description":"","blocks":[{"type":"text","label":"X","text":"ok","onClick":"run()"}]}`,
  `{"version":1,"name":"X","description":null,"blocks":[{"type":"text","label":"X","text":"ok"}]}`,
  validWidget+" trailing",
 }{if _,err:=parseWidget([]byte(raw));err==nil{t.Fatal("accepted invalid schema")}}
}
func TestWidgetStoreRevisionAndEncryption(t *testing.T){
 store:=testStore(t);h:=NewHandler(store,nil,func()bool{return true})
 call:=func(method,path string,body any)*httptest.ResponseRecorder{
  raw,_:=json.Marshal(body);r:=httptest.NewRequest(method,path,bytes.NewReader(raw));r.Header.Set("Content-Type","application/json");w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 created:=call(http.MethodPost,"/api/ai/widgets",map[string]any{"spec":json.RawMessage(validWidget),"revision":""})
 if created.Code!=200{t.Fatal(created.Code,created.Body.String())}
 var item InstalledWidget;if err:=json.Unmarshal(created.Body.Bytes(),&item);err!=nil{t.Fatal(err)}
 var encrypted string;if err:=store.db.QueryRow(`SELECT encrypted_spec FROM ai_widgets WHERE id=$1`,item.ID).Scan(&encrypted);err!=nil{t.Fatal(err)}
 if strings.Contains(encrypted,"Checklist"){t.Fatal("plaintext persisted")}
 if _,err:=store.widget(context.Background(),item.ID);err!=nil{t.Fatal(err)}
 path:="/api/ai/widgets/"+item.ID
 if call(http.MethodPut,path,map[string]any{"spec":json.RawMessage(validWidget),"revision":"stale"}).Code!=409{t.Fatal("stale update accepted")}
 if call(http.MethodDelete,path,map[string]string{"revision":"stale"}).Code!=409{t.Fatal("stale delete accepted")}
 if call(http.MethodDelete,path,map[string]string{"revision":item.Revision}).Code!=204{t.Fatal("delete failed")}
 if call(http.MethodGet,path,nil).Code!=404{t.Fatal("removed widget retained")}
}
