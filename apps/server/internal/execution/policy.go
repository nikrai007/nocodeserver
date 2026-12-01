package execution

import (
 "encoding/json"
 "encoding/base64"
 "io"
 "errors"
 "strings"
)

// Policy is administrator-controlled deployment configuration, not a model/user grant API.
type Policy struct {
 Grants map[string][]string `json:"grants"`
 HostKeys map[string]string `json:"hostKeys"`
}
func ParsePolicy(raw string)(Policy,error){
 var p Policy
 if len(raw)>65536||strings.TrimSpace(raw)==""{return p,errors.New("execution policy required")}
 decoder:=json.NewDecoder(strings.NewReader(raw));decoder.DisallowUnknownFields()
 if err:=decoder.Decode(&p);err!=nil{return p,errors.New("invalid execution policy")}
 if decoder.Decode(new(any))!=io.EOF{return p,errors.New("unexpected policy content")}
 for principal,ids:=range p.Grants {
  if principal==""||len(principal)>128{return p,errors.New("invalid execution principal")}
  for _,id:=range ids {
   if id==""||!strings.HasPrefix(p.HostKeys[id],"SHA256:"){return p,errors.New("each granted server requires a pinned host key")}
   decoded,err:=base64.RawStdEncoding.DecodeString(strings.TrimPrefix(p.HostKeys[id],"SHA256:"))
   if err!=nil||len(decoded)!=32{return p,errors.New("invalid SHA256 host fingerprint")}
  }
 }
 return p,nil
}
func(p Policy)Allowed(owner,target string)bool{
 if p.HostKeys[target]==""{return false}
 for _,id:=range p.Grants[owner]{if id==target{return true}}
 return false
}
func(p Policy)Targets(owner string)[]string {return append([]string{},p.Grants[owner]...)}
