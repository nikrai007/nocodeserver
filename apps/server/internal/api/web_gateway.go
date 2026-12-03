package api

import (
 "crypto/sha256"
 "crypto/subtle"
 "net/http"
 "net/http/httputil"
 "net/url"
 "os"
 "strings"
)
// WebGatewayEnabled requires a real authenticated entry point, not a trust assertion.
func WebGatewayEnabled()bool{
 return strings.TrimSpace(os.Getenv("NOCODE_WEB_AUTH_USER"))!=""&&len(os.Getenv("NOCODE_WEB_AUTH_PASSWORD"))>=16&&os.Getenv("NOCODE_WEB_UI_URL")!=""
}
func gatewayEqual(a,b string)bool{left,right:=sha256.Sum256([]byte(a)),sha256.Sum256([]byte(b));return subtle.ConstantTimeCompare(left[:],right[:])==1}
// WithWebGateway protects the UI and all API/WebSocket handshakes together.
// Deploy with only this gateway published; the web container must have no host port.
func WithWebGateway(apiHandler http.Handler)http.Handler{
 raw:=os.Getenv("NOCODE_WEB_UI_URL")
 if raw==""{return apiHandler}
 target,err:=url.Parse(raw)
 valid:=err==nil&&target.Host!=""&&target.User==nil&&(target.Scheme=="http"||target.Scheme=="https")&&WebGatewayEnabled()
 if !valid{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){http.Error(w,"NCS web authentication is not configured",503)})}
 proxy:=httputil.NewSingleHostReverseProxy(target)
 proxy.ErrorHandler=func(w http.ResponseWriter,r *http.Request,_ error){http.Error(w,"NCS interface is starting. Retry shortly.",502)}
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  user,password,ok:=r.BasicAuth()
  userOK:=gatewayEqual(user,os.Getenv("NOCODE_WEB_AUTH_USER"));passwordOK:=gatewayEqual(password,os.Getenv("NOCODE_WEB_AUTH_PASSWORD"))
  if !ok||!userOK||!passwordOK{
   w.Header().Set("WWW-Authenticate",`Basic realm="NCS", charset="UTF-8"`);w.Header().Set("Cache-Control","no-store");http.Error(w,"NCS sign-in required",401);return
  }
  // Do not forward login credentials or a client-supplied principal downstream.
  r.Header.Del("Authorization");r.Header.Del("X-NCS-Operator");r.Header.Set("X-NCS-Operator",user)
  // The verified gateway identity is carried in context, not trusted from the header.
  r=r.WithContext(withIdentity(r.Context(),Identity{Name:user,Kind:IdentityGateway}))
  if strings.HasPrefix(r.URL.Path,"/api/")||strings.HasPrefix(r.URL.Path,"/ws/")||r.URL.Path=="/healthz"{apiHandler.ServeHTTP(w,r);return}
  proxy.ServeHTTP(w,r)
 })
}
