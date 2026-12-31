package integration_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"testing"

	qq "github.com/AlonaBot/alonabot-adapter-qq"
)

// TestQQAdapter 经生成资源、真实 Core/SDK 与本地 QQ 服务验证两种接入和按钮闭环。
func TestQQAdapter(t *testing.T) {
	// 1. 确认公开入口身份，并创建依赖当前适配器源码的隔离工程。
	if got := qq.New().Registry().AdapterID(); got != qq.AdapterID {
		t.Fatalf("adapter id: %q", got)
	}
	cli, err := exec.LookPath("alonabot")
	if err != nil {
		t.Fatal("alonabot CLI is required; see docs/development/en/README.md")
	}
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	files := map[string]string{
		"go.mod":            fmt.Sprintf("module qqintegration\n\ngo 1.27.5\n\nrequire github.com/AlonaBot/alonabot-adapter-qq v0.0.0\n\nreplace github.com/AlonaBot/alonabot-adapter-qq => %s\n", filepath.ToSlash(filepath.Dir(root))),
		"main.go":           integrationProgram,
		"probe/probe.go":    integrationPlugin,
		"probe/plugin.yaml": "id: alonabot-plugin-qq-integration\nname: QQ integration\nversion: 0.1.0\nauthor: AlonaBot\ndescription: Integration probe\nrole: plugin\nsource: github.com/AlonaBot/alonabot-adapter-qq\n",
	}
	for name, content := range files {
		filename := filepath.Join(directory, name)
		if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	// 2. 使用匹配 SDK 的 CLI 生成资源并构建真实 Core 库模式应用。
	command := exec.CommandContext(t.Context(), "go", "mod", "tidy")
	command.Dir = directory
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("resolve integration app: %v\n%s", err, output)
	}
	command = exec.CommandContext(t.Context(), cli, "build", directory, "--out", filepath.Join(directory, "bin"))
	// 带 race 的入口测试也让被构建的真实 Core 应用启用 race。
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "-race" && setting.Value == "true" {
				command.Env = append(os.Environ(), "GOFLAGS=-race")
			}
		}
	}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build integration app: %v\n%s", err, output)
	}
	binaries, err := os.ReadDir(filepath.Join(directory, "bin"))
	if err != nil || len(binaries) != 1 {
		t.Fatalf("integration executable: %v, %v", binaries, err)
	}

	// 3. 执行应用并报告 QQ 模拟端的集成断言结果。
	command = exec.CommandContext(t.Context(), filepath.Join(directory, "bin", binaries[0].Name()))
	command.Dir = directory
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("QQ integration: %v\n%s", err, output)
	} else {
		t.Log(string(output))
	}
}

// integrationPlugin 集成测试插件源码。
const integrationPlugin = `// Package probe 登记集成验收使用的消息与按钮处理函数。
package probe
import (
 "bytes"
 "embed"
 "fmt"
 "image"
 "image/png"
 "github.com/AlonaBot/AlonaBot/sdk/media"
 "github.com/AlonaBot/AlonaBot/sdk"
 "github.com/AlonaBot/AlonaBot/sdk/button"
 "github.com/AlonaBot/AlonaBot/sdk/component"
 "github.com/AlonaBot/AlonaBot/sdk/message"
 qqmessage "github.com/AlonaBot/alonabot-adapter-qq/message"
 "github.com/AlonaBot/AlonaBot/sdk/send"
)
//go:embed plugin.yaml
var projectFiles embed.FS

// Failures 将 SDK Handler 的失败送回集成验收主循环。
var Failures=make(chan error,8)
// Receipts 通知主循环发送及平台素材清理已完成。
var Receipts=make(chan struct{},1)
// Value 保存按钮回调参数。
type Value struct { Text string ` + "`json:\"text\"`" + ` }
// New 创建真实 SDK 插件，群聊回复提及发送者，并发送 Markdown 与带类型值的按钮。
func New() *sdk.Plugin {
 p:=sdk.NewPlugin(component.FromFS(projectFiles))
 action:=button.New[Value]("choose")
 reply:=send.Options{ReplyConfig:true}
 p.OnMessage().Handle(func(c *sdk.MessageContext) (handlerErr error) {
  defer func(){if handlerErr!=nil {Failures<-handlerErr}}()
  if c.Text()=="quote" {
   chain:=c.Event().Message.Chain
   if len(chain)!=2 {return fmt.Errorf("unexpected quote chain: %v",chain)}
   ref,ok:=chain[1].(message.ReferenceSegment);if !ok{return fmt.Errorf("missing quote: %v",chain)}
   session,id,err:=message.ParseRef(ref.Ref);if err!=nil{return err};if session!=c.Event().Session{return fmt.Errorf("wrong quote session: %s",session)}
   return c.Reply(id)
  }
  if c.Text()=="inline" {
   if _,err:=c.Send(message.Text("reject"),reply);err==nil{return fmt.Errorf("HTTP 200 with err_code was accepted")}
   _,err:=c.Send(message.Image(message.MediaSource{InlineBase64:"UVEtbWVkaWE="}),reply);return err
  }
  if c.Text()=="upload" {ref,err:=media.Upload(c,bytes.NewReader([]byte("QQ-media")),"image/png");if err!=nil{return err};_,err=c.Send(message.Image(ref.Source()),reply);return err}
  if c.Text()=="mixed" {
   var picture bytes.Buffer;if err:=png.Encode(&picture,image.NewRGBA(image.Rect(0,0,2,3)));err!=nil{return err}
   ref,err:=media.Upload(c,&picture,"image/png");if err!=nil{return err}
   result,err:=c.Send(message.Chain{message.Mention("user"),message.Text("before *literal*"),message.ImageSegment{Source:ref.Source(),Caption:"caption"},message.Markdown("**after**"),message.Buttons([]message.Button{message.URLButton("文档","https://example.com")})},send.Options{KeepSegmentIndexes:true})
   if err!=nil{return err}
   if result.Status!=message.SendAccepted || len(result.PartResults)!=1 || len(result.PlatformMessageIDs)!=1 || fmt.Sprint(result.PartResults[0].SegmentIndexes)!="[0 1 2 3 4]" {return fmt.Errorf("mixed message receipt lost segment mapping: %+v",result)}
   Receipts<-struct{}{}
   return nil
  }
  if c.Text()=="blocks" {_,err:=c.Send(message.Chain{message.Mention("user"),message.Markdown("# Heading\n\n## Subheading\n\n- first\n  - nested\n\n> quote\n\n---\n\n1. one\n2. two\n\n**bold** _italic_ ~~gone~~")});return err}
  for _,segment:=range c.Event().Message.Chain {
   switch segment.(type) {case message.ImageSegment,message.VideoSegment,message.VoiceSegment,message.FileSegment:
    _,err:=c.Send(message.Chain{segment},reply);return err
   }
  }
  options:=reply;options.Mention=c.Event().ChatType==message.ChatGroup
  _,err:=c.Send(message.Chain{qqmessage.Markdown("__choose__"),message.Buttons([]message.Button{action.Button("确认",Value{Text:"selected"}),message.URLButton("文档","https://example.com")})},options)
  return err
 })
 p.OnButton(action).Handle(func(c *sdk.ButtonContext,v Value) (handlerErr error) {
  defer func(){if handlerErr!=nil {Failures<-handlerErr}}()
  return c.Reply(v.Text+":"+c.Event().Actor.ExternalUserID)
 })
 return p
}
`

// integrationProgram 集成测试入口源码。
const integrationProgram = `package main
import (
 "bytes"
 "context"
 "crypto/ed25519"
 "crypto/md5"
 "crypto/sha1"
 "image/png"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "net/http/httptest"
 "os"
 "strings"
 "sync"
 "sync/atomic"
 "time"
 "github.com/AlonaBot/AlonaBot/embedded"
 qq "github.com/AlonaBot/alonabot-adapter-qq"
 "github.com/coder/websocket"
 "qqintegration/probe"
)
type transport struct { target string; core string; base http.RoundTripper }
func (t transport) RoundTrip(r *http.Request) (*http.Response,error) {
 clone:=r.Clone(r.Context()); address:=*r.URL;clone.URL=&address
 if address.Host=="api.bot.qq.com" || address.Host=="media.qq.example" {
  clone.URL.Scheme="http";clone.URL.Host=strings.TrimPrefix(t.target,"http://")
 }
 if address.Host=="core.qq.example" {clone.URL.Scheme="http";clone.URL.Host=t.core}
 if clone.URL.Scheme=="https" {return nil,fmt.Errorf("unexpected HTTPS host: %s",r.URL.Host)}
 return t.base.RoundTrip(clone)
}
func check(err error) {if err!=nil {panic(err)}}
func expect(ok bool,format string,args ...any){if !ok {panic(fmt.Sprintf(format,args...))}}
func jsonResponse(w http.ResponseWriter,value any){check(json.NewEncoder(w).Encode(value))}
func main(){
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 for _,mode:=range []string{"webhook","websocket"} {run(ctx,mode)}
 fmt.Println("QQ integration passed: real Core, both transports, four scenes, callbacks and deduplication")
}
func run(ctx context.Context,mode string){
 var mu sync.Mutex
 var endpoint string
 var captured []map[string]any
 var material []byte
 var materialMD5 string
 var materialSHA1 string
 var materialActive bool
 sends:=make(chan map[string]any,32)
 var lookups atomic.Int32
 var retired atomic.Bool
 gateway:=make(chan *websocket.Conn,1)
 handler:=http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  switch {
  case r.URL.Path=="/app/getAppAccessToken":jsonResponse(w,map[string]any{"access_token":"token","expires_in":"3600"})
  case r.URL.Path=="/users/@me":
   expect(r.Header.Get("Authorization")=="QQBot token","missing QQ authentication")
   jsonResponse(w,map[string]string{"id":"bot","username":"QQ bot"})
  case r.URL.Path=="/gateway":
   path:="/ws"
   switch lookups.Add(1) {
   case 2:
    w.WriteHeader(http.StatusBadRequest)
    jsonResponse(w,map[string]int{"err_code":40023001})
    return
   case 3: path="/new-ws"
   }
   jsonResponse(w,map[string]string{"url":"ws"+strings.TrimPrefix(endpoint,"http")+path})
  case r.URL.Path=="/ws" || r.URL.Path=="/new-ws":
   if r.URL.Path=="/ws" && retired.Load() {w.WriteHeader(http.StatusGone);return}
   c,err:=websocket.Accept(w,r,nil);check(err)
   encoded,_:=json.Marshal(map[string]any{"op":10,"d":map[string]int{"heartbeat_interval":1000}})
   check(c.Write(ctx,websocket.MessageText,encoded))
   _,raw,err:=c.Read(ctx);check(err)
   var auth map[string]any;check(json.Unmarshal(raw,&auth))
   if lookups.Load()==1 {
    expect(auth["op"]==float64(2),"expected identify: %s",raw)
    writeWS(ctx,c,map[string]any{"op":0,"s":1,"t":"READY","d":map[string]string{"session_id":"session"}})
   } else {
    expect(auth["op"]==float64(6),"expected resume: %s",raw)
    writeWS(ctx,c,map[string]any{"op":0,"s":1,"t":"RESUMED"})
   }
   gateway<-c
   for {_,raw,err:=c.Read(ctx);if err!=nil{return};var p map[string]any;check(json.Unmarshal(raw,&p));if p["op"]==float64(1){writeWS(ctx,c,map[string]any{"op":11,"d":nil})}}
  case strings.HasPrefix(r.URL.Path,"/interactions/"):
   expect(r.Method=="PUT","wrong interaction method")
   if r.URL.Path=="/interactions/menu" {sends<-map[string]any{"ack":"menu"}}
   jsonResponse(w,map[string]any{})
  case r.URL.Path=="/attachment":
   w.Header().Set("Content-Length","8");_,err:=io.WriteString(w,"QQ-media");check(err)
  case r.URL.Path=="/v2/media-images/prepare":
   var body map[string]any;check(json.NewDecoder(r.Body).Decode(&body));expect(body["content_type"]=="image/png" && body["file_name"]=="image.png","invalid material format: %v",body)
   materialMD5=body["md5"].(string);materialSHA1=body["sha1"].(string)
   jsonResponse(w,map[string]string{"upload_id":"upload","presigned_url":"https://media.qq.example/material-upload"})
  case r.URL.Path=="/material-upload":
   expect(r.Method=="PUT" && r.Header.Get("Authorization")=="" && r.Header.Get("Content-Type")=="image/png","invalid signed upload headers")
   data,err:=io.ReadAll(r.Body);check(err);expect(fmt.Sprintf("%x",md5.Sum(data))==materialMD5 && fmt.Sprintf("%x",sha1.Sum(data))==materialSHA1,"image upload integrity failed")
   mu.Lock();material=data;mu.Unlock();w.Header().Set("ETag","\""+materialMD5+"\"")
  case r.URL.Path=="/v2/media-images/complete":
   var body map[string]string;check(json.NewDecoder(r.Body).Decode(&body));expect(body["upload_id"]=="upload" && body["md5"]==materialMD5,"invalid completion")
   mu.Lock();materialActive=true;mu.Unlock();jsonResponse(w,map[string]string{"image_id":"image","url":"qqbot-media://image/v1/image"})
  case r.URL.Path=="/v2/media-images/image/delete":
   expect(r.Method=="DELETE","invalid cleanup method");mu.Lock();materialActive=false;mu.Unlock();jsonResponse(w,map[string]any{})
  case strings.HasSuffix(r.URL.Path,"/files"):
   var upload map[string]any;check(json.NewDecoder(r.Body).Decode(&upload))
   if data,ok:=upload["file_data"].(string);ok {expect(data=="UVEtbWVkaWE=" && upload["file_name"]!="","invalid direct upload");jsonResponse(w,map[string]string{"file_info":"direct-file-info"});return}
   mediaURL,ok:=upload["url"].(string);expect(ok && mediaURL!="","media upload has no URL")
   response,err:=http.Get(mediaURL);check(err);data,err:=io.ReadAll(response.Body);check(err);check(response.Body.Close())
   expect(response.StatusCode==200 && string(data)=="QQ-media","Core media relay failed: %d %q",response.StatusCode,data)
   jsonResponse(w,map[string]string{"file_info":"media-file-info"})
  case strings.HasSuffix(r.URL.Path,"/messages"):
   var body map[string]any;check(json.NewDecoder(r.Body).Decode(&body))
   if markdown,ok:=body["markdown"].(map[string]any);ok {
    content:=markdown["content"].(string)
    if strings.Contains(content,"![image #2px #3px](qqbot-media://image/v1/image)") {
     mu.Lock();data:=append([]byte(nil),material...);active:=materialActive;mu.Unlock();dimensions,err:=png.DecodeConfig(bytes.NewReader(data));check(err)
     expect(active && dimensions.Width==2 && dimensions.Height==3,"Markdown material is not available or has wrong dimensions")
    }
   }
   mu.Lock();captured=append(captured,body);id:=fmt.Sprint(len(captured));mu.Unlock()
   if body["content"]=="reject" {jsonResponse(w,map[string]int{"err_code":40034006});return}
   if body["msg_id"]=="inline" {jsonResponse(w,map[string]int{"code":11241,"err_code":40034128});sends<-body;return}
   jsonResponse(w,map[string]any{"id":id,"ext_info":map[string]string{"ref_idx":"REFIDX_"+id+"=="}})
   body["_test_message_id"]=id
   sends<-body
  default:panic("unexpected QQ request: "+r.URL.Path)
  }
 })
 platform:=httptest.NewServer(handler);defer platform.Close();endpoint=platform.URL
 old:=http.DefaultTransport;defer func(){http.DefaultTransport=old}()
 host:=httptest.NewUnstartedServer(nil)
 defer host.Close()
 address:=host.Listener.Addr().String();http.DefaultTransport=transport{endpoint,address,old}
 directory,err:=os.MkdirTemp("","qq-real-core-");check(err);defer os.RemoveAll(directory)
 lifetime,stop:=context.WithCancel(ctx)
 core,err:=embedded.New().DataDir(directory).BaseURL("https://core.qq.example").
  Adapter(qq.New()).Instance(qq.AdapterID,"test",map[string]any{"app_id":"123","app_secret":"secret","mode":mode}).
  Plugin(probe.New()).Start(lifetime);check(err)
 defer func(){stop();check(core.Wait())}()
 host.Config.Handler=core.Handler()
 host.Start()
 var connection *websocket.Conn
 if mode=="websocket" {
  nextGateway:=func() *websocket.Conn {select {case c:=<-gateway:return c;case <-ctx.Done():panic(ctx.Err())}}
  connection=nextGateway()
  writeWS(ctx,connection,map[string]any{"op":9,"d":false})
  connection=nextGateway()
  expect(lookups.Load()==1,"unexpected gateway lookup during reconnect")
  writeWS(ctx,connection,map[string]any{"op":7})
  connection=nextGateway()
  expect(lookups.Load()==2,"missing rate-limited gateway lookup")
  retired.Store(true)
  check(connection.CloseNow())
  connection=nextGateway()
  expect(lookups.Load()==3,"expected a new endpoint after the old one failed")
 }
 // HTTP 测试通过真实 Core 代理进入 SDK 托管路由。
 webhookURL:="http://"+address+"/plugins/alonabot-adapter-qq/webhook/test"
 sequence:=1
 deliver:=func(event map[string]any){
  sequence++;event["s"]=sequence
  if mode=="websocket" {writeWS(ctx,connection,event);return}
  raw,err:=json.Marshal(event);check(err)
  request,err:=http.NewRequestWithContext(ctx,"POST",webhookURL,bytes.NewReader(raw));check(err)
  request.Host="core.qq.example"
  timestamp:="123456"
  seed:=strings.Repeat("secret",6)[:32];key:=ed25519.NewKeyFromSeed([]byte(seed))
  request.Header.Set("X-Signature-Timestamp",timestamp)
  request.Header.Set("X-Signature-Ed25519",hex.EncodeToString(ed25519.Sign(key,append([]byte(timestamp),raw...))))
  response,err:=http.DefaultClient.Do(request);check(err);body,err:=io.ReadAll(response.Body);check(err);check(response.Body.Close())
  expect(response.StatusCode==200,"webhook HTTP %d: %s",response.StatusCode,body)
 }
 waitSend:=func()map[string]any {select {case body:=<-sends:return body;case err:=<-probe.Failures:panic(err);case <-ctx.Done():panic(ctx.Err())}}
 for index,scene:=range []string{"group","c2c","guild","dm"} {
  kind:=map[string]string{"group":"GROUP_AT_MESSAGE_CREATE","c2c":"C2C_MESSAGE_CREATE","guild":"AT_MESSAGE_CREATE","dm":"DIRECT_MESSAGE_CREATE"}[scene]
  incoming:=map[string]any{"id":fmt.Sprint("incoming-",index),"content":"hello","timestamp":time.Now().UTC().Format(time.RFC3339Nano),"author":map[string]string{"id":"user","member_openid":"user","user_openid":"user"},"group_openid":"group","channel_id":"channel","guild_id":"dm"}
  if scene=="c2c" {incoming["message_scene"]=map[string]any{"ext":[]string{"msg_idx=REFIDX_incoming=="}}}
  event:=map[string]any{"op":0,"id":"message-"+scene,"t":kind,"d":incoming}
  deliver(event)
  sent:=waitSend()
  expect(sent["markdown"]!=nil && sent["keyboard"]!=nil,"missing Markdown or keyboard: %v",sent)
  if scene=="group" {
   content:=sent["markdown"].(map[string]any)["content"].(string)
   expect(strings.Contains(content,"<qqbot-at-user id=\"user\" />"),"QQ group mention must use the text interaction tag: %s",content)
  } else {
   expect(sent["markdown"].(map[string]any)["content"]=="__choose__","QQ Markdown changed: %v",sent)
  }
  expect(sent["msg_id"]==incoming["id"],"missing passive reply id: %v",sent)
  rows:=sent["keyboard"].(map[string]any)["content"].(map[string]any)["rows"].([]any)
  buttons:=rows[0].(map[string]any)["buttons"].([]any)
  // 核对两种按钮的实际平台载荷，避免类型化后丢失 0 值或字段。
  for j,want:=range []struct{label string; action float64}{{"确认",1},{"文档",0}} {
   b:=buttons[j].(map[string]any)
   render:=b["render_data"].(map[string]any)
   act:=b["action"].(map[string]any)
   expect(b["id"]==fmt.Sprintf("0_%d",j)&&render["label"]==want.label&&render["visited_label"]==want.label&&render["style"]==float64(1),"incorrect keyboard render payload: %v",b)
   expect(act["type"]==want.action&&act["permission"].(map[string]any)["type"]==float64(2),"incorrect keyboard action payload: %v",b)
  }
  expect(buttons[1].(map[string]any)["action"].(map[string]any)["data"]=="https://example.com","URL button lost target: %v",buttons[1])
  token:=buttons[0].(map[string]any)["action"].(map[string]any)["data"].(string)
  expect(len(token)==43,"callback must carry Core token: %q",token)

  click:=map[string]any{"id":"click-"+scene,"application_id":"123","type":11,"scene":map[string]string{"group":"group","c2c":"c2c","guild":"guild","dm":"guild"}[scene],"timestamp":time.Now().UTC().Format(time.RFC3339Nano),"group_openid":"group","group_member_openid":"user","user_openid":"user","channel_id":"channel","data":map[string]any{"resolved":map[string]string{"button_data":token,"user_id":"user","message_id":sent["_test_message_id"].(string)}}}
  if scene=="c2c" {
   // 携带有效按钮令牌，误交付菜单会在正常按钮回复之前产生额外消息。
   click["type"],click["id"]=12,"menu"
   deliver(map[string]any{"op":0,"id":"menu-event","t":"INTERACTION_CREATE","d":click})
   expect(waitSend()["ack"]=="menu","missing menu acknowledgement")
   click["type"],click["id"]=11,"click-"+scene
  }
  deliver(map[string]any{"op":0,"id":"INTERACTION_CREATE:click-"+scene,"t":"INTERACTION_CREATE","d":click})
  reply:=waitSend()
  expect(reply["content"]=="selected:user","button did not reach typed plugin handler: %v",reply)
  expect(reply["event_id"]=="INTERACTION_CREATE:click-"+scene,"button reply lost gateway event id: %v",reply)
  if scene=="c2c" {
   botID:=sent["_test_message_id"].(string)
   for _,want:=range []struct{index,id string}{{"incoming",incoming["id"].(string)},{botID,botID}} {
    id:="quote-"+want.index
    deliver(map[string]any{"op":0,"id":id,"t":kind,"d":map[string]any{"id":id,"content":"quote","timestamp":time.Now(),"author":incoming["author"],"message_scene":map[string]any{"ext":[]string{"ref_msg_idx=REFIDX_"+want.index+"=="}}}})
    expect(waitSend()["content"]==want.id,"wrong quote target for %s",id)
   }
  }
  // 重放相同平台事件，下一条消息的回执必须先于任何重复业务回复。
  deliver(event)
 }
 for _,scene:=range []string{"group","c2c"} {
  for _,mime:=range []string{"image/jpeg","video/mp4","voice","file"} {
   kind:="GROUP_MESSAGE_CREATE";if scene=="c2c" {kind="C2C_MESSAGE_CREATE"}
   eventID:="media-"+scene+"-"+mime
   incoming:=map[string]any{"id":eventID,"content":"","timestamp":time.Now().UTC().Format(time.RFC3339Nano),"author":map[string]string{"member_openid":"user","user_openid":"user"},"group_openid":"group","attachments":[]any{map[string]any{"url":"https://media.qq.example/attachment","filename":"sample","content_type":mime,"size":8}}}
   deliver(map[string]any{"op":0,"id":eventID,"t":kind,"d":incoming})
   sent:=waitSend();expect(sent["msg_type"]==float64(7) && sent["media"]!=nil,"media send failed: %v",sent)
  }
 }
 deliver(map[string]any{"op":0,"id":"uploaded-media","t":"GROUP_MESSAGE_CREATE","d":map[string]any{"id":"uploaded","content":"upload","timestamp":time.Now().UTC().Format(time.RFC3339Nano),"author":map[string]string{"member_openid":"user"},"group_openid":"group"}})
 uploaded:=waitSend();expect(uploaded["msg_type"]==float64(7),"uploaded Core media send failed: %v",uploaded)
 deliver(map[string]any{"op":0,"id":"inline-media","t":"C2C_MESSAGE_CREATE","d":map[string]any{"id":"inline","content":"inline","timestamp":time.Now().UTC().Format(time.RFC3339Nano),"author":map[string]string{"user_openid":"user"}}})
 direct:=waitSend();expect(direct["msg_type"]==float64(7) && direct["msg_id"]=="inline" && direct["msg_seq"]!=nil,"invalid passive send: %v",direct)
 active:=waitSend();expect(active["msg_id"]==nil && active["msg_seq"]==nil && active["event_id"]==nil && active["media"].(map[string]any)["file_info"]=="direct-file-info","invalid proactive send: %v",active)
 for _,scene:=range []string{"group","c2c","guild","dm"} {
  kind:=map[string]string{"group":"GROUP_MESSAGE_CREATE","c2c":"C2C_MESSAGE_CREATE","guild":"AT_MESSAGE_CREATE","dm":"DIRECT_MESSAGE_CREATE"}[scene]
  deliver(map[string]any{"op":0,"id":"mixed-"+scene,"t":kind,"d":map[string]any{"id":"mixed-"+scene,"content":"mixed","timestamp":time.Now().UTC().Format(time.RFC3339Nano),"author":map[string]string{"id":"user","member_openid":"user","user_openid":"user"},"group_openid":"group","channel_id":"channel","guild_id":"dm"}})
  mixed:=waitSend();expect(mixed["msg_type"]==float64(2) && mixed["keyboard"]!=nil,"mixed message lost Markdown or buttons: %v",mixed)
  content:=mixed["markdown"].(map[string]any)["content"].(string)
  expect(strings.HasPrefix(content,"<qqbot-at-user id=\"user\" />before \\*literal\\*\n\n![image #2px #3px](qqbot-media://image/v1/") && strings.HasSuffix(content,")\n\ncaption\n\n**after**"),"mixed message lost order, escaping or dimensions: %s",content)
  select {case <-probe.Receipts:case err:=<-probe.Failures:panic(err);case <-ctx.Done():panic(ctx.Err())}
  mu.Lock();active:=materialActive;mu.Unlock();expect(!active,"completed send retained QQ material quota")
 }
 deliver(map[string]any{"op":0,"id":"blocks","t":"GROUP_MESSAGE_CREATE","d":map[string]any{"id":"blocks","content":"blocks","timestamp":time.Now().UTC().Format(time.RFC3339Nano),"author":map[string]string{"member_openid":"user"},"group_openid":"group"}})
 blocks:=waitSend()["markdown"].(map[string]any)["content"].(string)
 expect(strings.HasPrefix(blocks,"<qqbot-at-user id=\"user\" />\n\n# Heading\n\n## Subheading"),"Markdown headings were escaped or joined to mention: %s",blocks)
 for _,fragment:=range []string{"- first\n    - nested","> quote","---","1. one","2. two","**bold**","*italic*","~~gone~~"} {expect(strings.Contains(blocks,fragment),"lost Markdown block %q: %s",fragment,blocks)}
 select {case duplicate:=<-sends:panic(fmt.Sprintf("duplicate delivery caused a send: %v",duplicate));case <-time.After(100*time.Millisecond):}
}
func writeWS(ctx context.Context,c *websocket.Conn,p any){raw,err:=json.Marshal(p);check(err);check(c.Write(ctx,websocket.MessageText,raw))}
`
