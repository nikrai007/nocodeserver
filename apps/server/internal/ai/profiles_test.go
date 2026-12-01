package ai

import (
 "encoding/json"
 "strings"
 "testing"
)

func TestProfileEndpointNormalization(t *testing.T) {
 for _,raw:=range []string{"https://example.com/v1","https://example.com/v1/","https://example.com/v1/chat/completions"} {
  if got:=normalizeEndpoint(raw);got!="https://example.com/v1/chat/completions" { t.Errorf("unexpected endpoint %s",got) }
 }
}
func TestChatProfileValidationAndContextJSON(t *testing.T) {
 var in ChatInput
 if err:=json.Unmarshal([]byte(`{"mode":"assist","context":"reviewed context","messages":[{"role":"user","content":"help"}]}`),&in);err!=nil {t.Fatal(err)}
 if in.Context!="reviewed context" {t.Fatal("context JSON field lost")}
 for _,id:=range []string{"",strings.Repeat("a",32)} {
  in.ProfileID=id
  if err:=validateInput(in);err!=nil {t.Fatal(err)}
 }
 for _,id:=range []string{"new","../other","bad"} {
  in.ProfileID=id
  if validateInput(in)==nil {t.Fatal("invalid chat profile accepted")}
 }
}
