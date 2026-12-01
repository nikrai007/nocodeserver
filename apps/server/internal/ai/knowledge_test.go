package ai

import (
 "strings"
 "testing"
 "testing/fstest"
)
func TestProductKnowledgeBundled(t *testing.T) {
 t.Setenv("NOCODE_AI_CONTEXT_DIR", "")
 text,err := productKnowledge()
 if err != nil || !strings.Contains(text,"NoCode Server") || !strings.Contains(text,"Assist") {t.Fatalf("missing product context: %v",err)}
}
func TestProductKnowledgeLimits(t *testing.T) {
 for _,files := range []fstest.MapFS{
  {},
  {"large.md": &fstest.MapFile{Data:[]byte(strings.Repeat("x",32769))}},
  {"invalid.md": &fstest.MapFile{Data:[]byte{0xff}}},
 } {
  if _,err:=readKnowledge(files);err==nil{t.Fatal("invalid knowledge accepted")}
 }
 text,err:=readKnowledge(fstest.MapFS{"b.md": &fstest.MapFile{Data:[]byte("second")},"a.md": &fstest.MapFile{Data:[]byte("first")},"ignore.txt": &fstest.MapFile{Data:[]byte("excluded")}})
 if err!=nil || strings.Index(text,"first")>strings.Index(text,"second") || strings.Contains(text,"excluded") {t.Fatal("order/filter failed",err)}
}
