package main

import (
	"errors"
	"log"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"client/pb"

	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/proto"
)

// ProtocolVersion is the string the existing server accepts.
const ProtocolVersion = "2.0.2"

type Events interface {
	onLogin(LoginView)
	onLogout(msg string)
	onMessage(MessageView)
	onProgress(id string, value float64)
	onMsgStatus(id, status string)
	onOnline(FriendView)
	onOffline(id int64)
	onStatus(FriendView)
	onToast(string)
	onConn(string)
	onNotify(title, body string)
	// onFileReady fires once the sender's upload of an incoming file/image has finished.
	onFileReady(MessageView)
}

type rpcResult struct {
	body []byte
	err  string
}

// Client speaks the existing Octopus websocket protocol.
type Client struct {
	events Events

	mu      sync.Mutex
	writeMu sync.Mutex
	host    string
	nick    string
	pass    string
	ws      *websocket.Conn
	pending map[int64]chan rpcResult
	nextID  int64
	gen     int
	auto    bool
	me      int64
	names   map[int64]string
	// incoming holds received file/image messages that are still being uploaded by the sender.
	incoming map[string]MessageView
}

func NewClient(events Events) *Client {
	return &Client{
		events:   events,
		pending:  map[int64]chan rpcResult{},
		names:    map[int64]string{},
		incoming: map[string]MessageView{},
	}
}

func (c *Client) Host() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.host
}

func (c *Client) Login(host, nick, pass string) error {
	host = normalizeHost(host)
	if host == "" {
		return errors.New("请填写服务器地址")
	}
	if strings.TrimSpace(nick) == "" || pass == "" {
		return errors.New("请填写账号和密码")
	}
	c.mu.Lock()
	c.host = host
	c.nick = strings.TrimSpace(nick)
	c.pass = pass
	c.auto = false
	c.gen++
	gen := c.gen
	if c.ws != nil {
		_ = c.ws.Close()
		c.ws = nil
	}
	c.mu.Unlock()
	return c.dial(gen, false)
}

func (c *Client) Logout() {
	c.mu.Lock()
	c.auto = false
	c.gen++
	conn := c.ws
	c.ws = nil
	c.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
	c.events.onLogout("")
}

func (c *Client) Send(to int64, typ pb.MsgType, data []byte) (*pb.Msg, error) {
	req := &pb.Msg{To: to, Type: typ, Data: data}
	resp := &pb.Msg{}
	if err := c.call("Chat/Send", req, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

func (c *Client) dial(gen int, reconnect bool) error {
	c.mu.Lock()
	host, nick, pass := c.host, c.nick, c.pass
	c.mu.Unlock()

	q := url.Values{}
	q.Set("u", nick)
	q.Set("p", pass)
	if reconnect {
		q.Set("r", "true")
	} else {
		q.Set("r", "false")
	}
	q.Set("v", ProtocolVersion)
	u := url.URL{Scheme: "ws", Host: host, Path: "/chat", RawQuery: q.Encode()}

	dialer := websocket.Dialer{HandshakeTimeout: 8 * time.Second}
	conn, _, err := dialer.Dial(u.String(), nil)
	if err != nil {
		return errors.New("连接失败")
	}

	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	_, buf, err := conn.ReadMessage()
	if err != nil {
		_ = conn.Close()
		return errors.New("服务器没有响应")
	}

	var pkg pb.S2CData
	if err := proto.Unmarshal(buf, &pkg); err != nil || pkg.GetMethod() != "Login" {
		_ = conn.Close()
		return errors.New("登录响应无法识别")
	}
	var welcome pb.OnLogin
	if err := proto.Unmarshal(pkg.GetBody(), &welcome); err != nil {
		_ = conn.Close()
		return errors.New("登录响应无法识别")
	}
	if welcome.GetMsg() != "" {
		_ = conn.Close()
		if reconnect {
			c.mu.Lock()
			c.auto = false
			c.mu.Unlock()
			c.events.onLogout(welcome.GetMsg())
		}
		return errors.New(welcome.GetMsg())
	}

	c.mu.Lock()
	if gen != c.gen {
		c.mu.Unlock()
		_ = conn.Close()
		return errors.New("连接已取消")
	}
	c.ws = conn
	c.auto = true
	c.me = welcome.GetMe().GetID()
	c.names = map[int64]string{c.me: welcome.GetMe().GetNickname()}
	for _, f := range welcome.GetFriends() {
		c.names[f.GetID()] = f.GetNickname()
	}
	c.mu.Unlock()

	_ = conn.SetReadDeadline(time.Time{})
	conn.SetReadLimit(32 << 20)

	c.events.onLogin(LoginView{
		Me:        friendView(welcome.GetMe()),
		Friends:   friendViews(welcome.GetFriends()),
		Reconnect: reconnect || welcome.GetReconnect(),
	})
	c.events.onConn("online")

	go c.readLoop(conn, gen)
	go c.pingLoop(conn, gen)
	return nil
}

func (c *Client) reconnectLoop(gen int) {
	for {
		c.events.onConn("reconnecting")
		time.Sleep(2 * time.Second)
		c.mu.Lock()
		stop := gen != c.gen || !c.auto
		c.mu.Unlock()
		if stop {
			return
		}
		if err := c.dial(gen, true); err == nil {
			return
		}
	}
}

func (c *Client) readLoop(conn *websocket.Conn, gen int) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("read panic: %v", rec)
		}
		_ = conn.Close()
		c.mu.Lock()
		if c.ws == conn {
			c.ws = nil
		}
		auto := c.auto && c.gen == gen
		c.mu.Unlock()
		if auto {
			c.reconnectLoop(gen)
		}
	}()

	for {
		_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
		_, buf, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var pkg pb.S2CData
		if err := proto.Unmarshal(buf, &pkg); err != nil {
			continue
		}
		if pkg.GetCallback() != 0 {
			c.mu.Lock()
			ch := c.pending[pkg.GetCallback()]
			delete(c.pending, pkg.GetCallback())
			c.mu.Unlock()
			if ch != nil {
				ch <- rpcResult{body: pkg.GetBody(), err: pkg.GetError()}
			}
			continue
		}
		c.dispatch(pkg.GetMethod(), pkg.GetBody())
	}
}

func (c *Client) pingLoop(conn *websocket.Conn, gen int) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		c.mu.Lock()
		alive := c.gen == gen && c.ws == conn
		c.mu.Unlock()
		if !alive {
			return
		}
		if err := c.call("Chat/Ping", &pb.Empty{}, &pb.Empty{}); err != nil {
			_ = conn.Close()
			return
		}
		<-tick.C
	}
}

func (c *Client) call(method string, req, resp proto.Message) error {
	body, err := proto.Marshal(req)
	if err != nil {
		return err
	}
	c.mu.Lock()
	if c.ws == nil {
		c.mu.Unlock()
		return errors.New("未连接")
	}
	c.nextID++
	id := c.nextID
	ch := make(chan rpcResult, 1)
	c.pending[id] = ch
	conn := c.ws
	c.mu.Unlock()

	pkg, err := proto.Marshal(&pb.C2SData{Method: method, Body: body, Callback: id})
	if err != nil {
		c.dropPending(id)
		return err
	}
	c.writeMu.Lock()
	err = conn.WriteMessage(websocket.BinaryMessage, pkg)
	c.writeMu.Unlock()
	if err != nil {
		c.dropPending(id)
		return errors.New("发送失败")
	}

	select {
	case r := <-ch:
		if r.err != "" {
			return errors.New(r.err)
		}
		if resp != nil && len(r.body) > 0 {
			if err := proto.Unmarshal(r.body, resp); err != nil {
				return errors.New("响应无法识别")
			}
		}
		return nil
	case <-time.After(15 * time.Second):
		c.dropPending(id)
		return errors.New("请求超时")
	}
}

func (c *Client) dropPending(id int64) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

func (c *Client) dispatch(method string, body []byte) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("dispatch %s panic: %v", method, rec)
		}
	}()
	switch method {
	case "Login":
		var m pb.OnLogin
		if err := proto.Unmarshal(body, &m); err != nil {
			return
		}
		if m.GetMsg() != "" {
			c.mu.Lock()
			c.auto = false
			c.mu.Unlock()
			c.events.onLogout(m.GetMsg())
			return
		}
	case "Kick":
		var m pb.KickReq
		_ = proto.Unmarshal(body, &m)
		c.mu.Lock()
		c.auto = false
		c.gen++
		c.mu.Unlock()
		msg := m.GetMsg()
		if msg == "" {
			msg = "已断开"
		}
		c.events.onLogout(msg)
	case "OnMsg":
		var m pb.Msg
		if err := proto.Unmarshal(body, &m); err != nil {
			return
		}
		view := c.messageView(&m, incomingStatus(m.GetType()))
		if !view.Mine {
			title := view.SenderName
			if title == "" {
				title = "新消息"
			}
			bodyText := "发来一条消息"
			if view.Type == "focus" {
				bodyText = "戳了你一下"
			}
			c.events.onNotify(title, bodyText)
			if view.FileKey != "" {
				c.mu.Lock()
				c.incoming[view.ID] = view
				c.mu.Unlock()
			}
		}
		c.events.onMessage(view)
	case "Online":
		var m pb.OnlineReq
		if err := proto.Unmarshal(body, &m); err != nil || m.GetWho() == nil {
			return
		}
		c.remember(m.GetWho())
		c.events.onOnline(friendView(m.GetWho()))
	case "Offline":
		var m pb.OfflineReq
		if err := proto.Unmarshal(body, &m); err != nil {
			return
		}
		c.events.onOffline(m.GetID())
	case "Status":
		var m pb.StatusReq
		if err := proto.Unmarshal(body, &m); err != nil || m.GetWho() == nil {
			return
		}
		c.remember(m.GetWho())
		c.events.onStatus(friendView(m.GetWho()))
	case "OnUpload":
		var m pb.OnUploadReq
		if err := proto.Unmarshal(body, &m); err != nil {
			return
		}
		c.events.onMsgStatus(m.GetID(), "done")
		c.mu.Lock()
		view, ok := c.incoming[m.GetID()]
		delete(c.incoming, m.GetID())
		c.mu.Unlock()
		if ok {
			c.events.onFileReady(view)
		}
	default:
		log.Printf("ignore push %s", method)
	}
}

func (c *Client) remember(f *pb.Friend) {
	if f == nil {
		return
	}
	c.mu.Lock()
	c.names[f.GetID()] = f.GetNickname()
	c.mu.Unlock()
}

func (c *Client) messageView(m *pb.Msg, status string) MessageView {
	c.mu.Lock()
	me := c.me
	name := c.names[m.GetSender()]
	c.mu.Unlock()
	return messageView(me, name, m, status)
}

func incomingStatus(t pb.MsgType) string {
	if t == pb.MsgType_FileMsgType || t == pb.MsgType_ImageMsgType {
		return "uploading"
	}
	return "done"
}

func messageView(me int64, senderName string, m *pb.Msg, status string) MessageView {
	view := MessageView{
		ID:         m.GetID(),
		Sender:     m.GetSender(),
		SenderName: senderName,
		From:       m.GetFrom(),
		To:         m.GetTo(),
		Mine:       m.GetSender() == me,
		Status:     status,
		Progress:   0,
	}
	switch m.GetType() {
	case pb.MsgType_FileMsgType:
		var body pb.FileMsg
		_ = proto.Unmarshal(m.GetData(), &body)
		view.Type = "file"
		view.FileName = body.GetFileName()
		view.FileKey = m.GetID() + strings.ToLower(filepath.Ext(body.GetFileName()))
	case pb.MsgType_ImageMsgType:
		var body pb.ImageMsg
		_ = proto.Unmarshal(m.GetData(), &body)
		view.Type = "image"
		view.FileName = body.GetFileName()
		view.FileKey = m.GetID() + strings.ToLower(filepath.Ext(body.GetFileName()))
	case pb.MsgType_FocusMsgType:
		view.Type = "focus"
		view.Status = "done"
	default:
		var body pb.TextMsg
		_ = proto.Unmarshal(m.GetData(), &body)
		view.Type = "text"
		view.Text = body.GetText()
		view.Status = "done"
	}
	return view
}

func friendViews(list []*pb.Friend) []FriendView {
	out := make([]FriendView, 0, len(list))
	for _, f := range list {
		if f == nil {
			continue
		}
		out = append(out, friendView(f))
	}
	return out
}

func friendView(f *pb.Friend) FriendView {
	letter, bg, fg := parseAvatar(f.GetAvatar(), f.GetNickname())
	if !f.GetOnline() {
		bg, fg = "#9aa0a6", "#f4f6f8"
	}
	return FriendView{
		ID:       f.GetID(),
		Nickname: f.GetNickname(),
		Letter:   letter,
		Bg:       bg,
		Fg:       fg,
		Online:   f.GetOnline(),
		Group:    f.GetGroup(),
	}
}

func parseAvatar(avatar, nickname string) (letter, bg, fg string) {
	letter = firstRune(nickname)
	bg, fg = "#1145a4", "#ffffff"
	parts := strings.Split(avatar, "/")
	if len(parts) >= 4 {
		if isHexColor(parts[1]) {
			bg = parts[1]
		}
		if isHexColor(parts[2]) {
			fg = parts[2]
		}
		if parts[3] != "" {
			letter = firstRune(parts[3])
		}
	}
	if letter == "" {
		letter = "?"
	}
	return letter, bg, fg
}

func isHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'a' && r <= 'f':
		case r >= 'A' && r <= 'F':
		default:
			return false
		}
	}
	return true
}

func firstRune(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	r, _ := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return ""
	}
	return string(r)
}
