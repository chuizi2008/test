package main

import (
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"client/pb"

	"github.com/gen2brain/beeep"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"google.golang.org/protobuf/proto"
)

// App is the Wails binding surface. Methods on this type are callable from the page.
type App struct {
	ctx     context.Context
	mu      sync.Mutex
	cfg     Config
	client  *Client
	focused bool
	target  int64
	shotPNG []byte
	shotSeq int
	saved   map[string]string // fileKey -> local path of auto-saved incoming files
}

func NewApp() *App {
	a := &App{focused: true, saved: map[string]string{}}
	a.client = NewClient(a)
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.cfg = loadConfig()
	_ = os.MkdirAll(a.cfg.SaveDir, 0o755)
	wailsruntime.OnFileDrop(ctx, a.onDrop)
	go startTray(a)
}

func (a *App) GetConfig() Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg.Server == "" {
		a.cfg = loadConfig()
	}
	return a.cfg
}

func (a *App) SaveSettings(server, saveDir string, sortBySender bool) error {
	cfg := a.GetConfig()
	cfg.SortBySender = sortBySender
	cfg.Server = normalizeHost(server)
	if cfg.Server == "" {
		return errors.New("请填写服务器地址")
	}
	saveDir = strings.TrimSpace(saveDir)
	if saveDir != "" {
		cfg.SaveDir = saveDir
	}
	if err := saveConfig(cfg); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = cfg
	a.mu.Unlock()
	return nil
}

func (a *App) Login(server, nickname, password string) error {
	cfg := a.GetConfig()
	cfg.Server = normalizeHost(server)
	cfg.Nickname = strings.TrimSpace(nickname)
	cfg.Password = password
	if err := saveConfig(cfg); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = cfg
	a.mu.Unlock()
	return a.client.Login(cfg.Server, cfg.Nickname, cfg.Password)
}

func (a *App) Logout() {
	a.client.Logout()
}

func (a *App) SendText(to int64, text string) error {
	text = strings.TrimSpace(text)
	if to == 0 {
		return errors.New("先选择一个会话")
	}
	if text == "" {
		return errors.New("消息是空的")
	}
	data, err := proto.Marshal(&pb.TextMsg{Text: text})
	if err != nil {
		return err
	}
	msg, err := a.client.Send(to, pb.MsgType_TextMsgType, data)
	if err != nil {
		return err
	}
	a.onMessage(a.client.messageView(msg, "done"))
	return nil
}

func (a *App) PickAndSend(to int64, imagesOnly bool) error {
	if to == 0 {
		return errors.New("先选择一个会话")
	}
	opts := wailsruntime.OpenDialogOptions{Title: "选择文件"}
	if imagesOnly {
		opts.Title = "选择图片"
		opts.Filters = []wailsruntime.FileFilter{{
			DisplayName: "图片",
			Pattern:     "*.png;*.jpg;*.jpeg;*.gif;*.webp;*.bmp",
		}}
	}
	paths, err := wailsruntime.OpenMultipleFilesDialog(a.ctx, opts)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return nil
	}
	for _, path := range paths {
		if err := a.sendPath(to, path, imagesOnly); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) SendScreenshot(to int64, x, y, w, h int) error {
	if to == 0 {
		return errors.New("先选择一个会话")
	}
	a.mu.Lock()
	src := append([]byte(nil), a.shotPNG...)
	a.mu.Unlock()
	if len(src) == 0 {
		return errors.New("没有截图")
	}
	buf, err := cropPNG(src, x, y, w, h)
	if err != nil {
		return err
	}
	path := filepath.Join(os.TempDir(), "octopus-send-"+time.Now().Format("20060102-150405")+".png")
	if err := os.WriteFile(path, buf, 0o600); err != nil {
		return err
	}
	defer os.Remove(path)
	return a.sendPath(to, path, true)
}

func (a *App) BeginScreenshot() (string, error) {
	wailsruntime.WindowHide(a.ctx)
	a.setFocused(false)
	ok := false
	defer func() {
		wailsruntime.WindowShow(a.ctx)
		a.setFocused(true)
		if ok {
			wailsruntime.WindowFullscreen(a.ctx)
		}
	}()
	time.Sleep(300 * time.Millisecond)
	buf, err := captureOutsideProcess()
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	a.shotPNG = buf
	a.shotSeq++
	seq := a.shotSeq
	a.mu.Unlock()
	ok = true
	return "/shot.png?v=" + strconv.Itoa(seq), nil
}

func (a *App) EndScreenshot() {
	if a.ctx == nil {
		return
	}
	wailsruntime.WindowUnfullscreen(a.ctx)
}

func (a *App) OpenMessageFile(fileKey, filename string) error {
	path, err := a.materialise(fileKey, filename)
	if err != nil {
		return err
	}
	return openPath(path)
}

func (a *App) SaveMessageFile(fileKey, filename string) error {
	name := safeName(filename, fileKey)
	dest, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:            "另存为",
		DefaultFilename:  name,
		DefaultDirectory: a.saveDir(),
	})
	if err != nil {
		return err
	}
	if dest == "" {
		return nil
	}
	return a.download(fileKey, dest)
}

func (a *App) PickSaveDir() (string, error) {
	dir, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            "选择保存目录",
		DefaultDirectory: a.saveDir(),
	})
	if err != nil {
		return "", err
	}
	if dir == "" {
		return a.saveDir(), nil
	}
	a.mu.Lock()
	a.cfg.SaveDir = dir
	cfg := a.cfg
	a.mu.Unlock()
	if err := saveConfig(cfg); err != nil {
		return "", err
	}
	return dir, nil
}

func (a *App) SetFocused(focused bool) {
	a.setFocused(focused)
}

func (a *App) SetChatTarget(id int64) {
	a.mu.Lock()
	a.target = id
	a.mu.Unlock()
}

func (a *App) showWindow() {
	if a.ctx == nil {
		return
	}
	wailsruntime.WindowUnminimise(a.ctx)
	wailsruntime.WindowShow(a.ctx)
	a.setFocused(true)
}

func (a *App) hideWindow() {
	if a.ctx == nil {
		return
	}
	wailsruntime.WindowHide(a.ctx)
	a.setFocused(false)
}

func (a *App) onDrop(_ int, _ int, paths []string) {
	a.mu.Lock()
	to := a.target
	a.mu.Unlock()
	if to == 0 {
		a.onToast("先选择一个会话")
		return
	}
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			a.onToast("读不到这个文件")
			continue
		}
		if info.IsDir() {
			a.onToast("不能发送文件夹")
			continue
		}
		if err := a.sendPath(to, path, isImagePath(path)); err != nil {
			a.onToast(err.Error())
		}
	}
}

func (a *App) sendPath(to int64, path string, asImage bool) error {
	name := filepath.Base(path)
	var (
		data []byte
		typ  pb.MsgType
		err  error
	)
	if asImage {
		typ = pb.MsgType_ImageMsgType
		data, err = proto.Marshal(&pb.ImageMsg{FileName: name})
	} else {
		typ = pb.MsgType_FileMsgType
		data, err = proto.Marshal(&pb.FileMsg{FileName: name})
	}
	if err != nil {
		return err
	}
	msg, err := a.client.Send(to, typ, data)
	if err != nil {
		return err
	}
	view := a.client.messageView(msg, "uploading")
	a.onMessage(view)
	err = a.upload(msg.GetID(), path, func(p float64) {
		a.onProgress(msg.GetID(), p)
	})
	if err != nil {
		a.onMsgStatus(msg.GetID(), "error")
		return err
	}
	a.onMsgStatus(msg.GetID(), "done")
	return nil
}

func (a *App) upload(id, path string, progress func(float64)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	pr, pw := io.Pipe()
	writer := multipart.NewWriter(pw)
	contentType := writer.FormDataContentType()
	go func() {
		defer pw.Close()
		part, err := writer.CreateFormFile("file", filepath.Base(path))
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		_, err = io.Copy(part, &progressReader{r: f, total: info.Size(), fn: progress})
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		_ = writer.Close()
	}()
	host := a.client.Host()
	req, err := http.NewRequest(http.MethodPost, "http://"+host+"/upFile?id="+url.QueryEscape(id), pr)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := (&http.Client{Timeout: 30 * time.Minute}).Do(req)
	if err != nil {
		return errors.New("上传失败")
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return errors.New("上传失败")
	}
	return nil
}

// onFileReady saves an incoming file or image into the save directory as soon as the sender finished uploading.
func (a *App) onFileReady(m MessageView) {
	go func() {
		defer func() { recover() }()
		name := safeName(m.FileName, m.FileKey)
		dest := uniquePath(a.receiveDir(m.Sender, m.SenderName), name)
		if err := a.download(m.FileKey, dest); err != nil {
			a.onToast("自动保存失败：" + name)
			return
		}
		a.mu.Lock()
		a.saved[m.FileKey] = dest
		a.mu.Unlock()
		a.onToast("已保存到 " + dest)
	}()
}

// uniquePath returns dir/name, or dir/name (n).ext when that name is already taken.
func uniquePath(dir, name string) string {
	dest := filepath.Join(dir, name)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; ; i++ {
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			return dest
		}
		dest = filepath.Join(dir, base+" ("+strconv.Itoa(i)+")"+ext)
	}
}

func (a *App) materialise(fileKey, filename string) (string, error) {
	a.mu.Lock()
	savedPath := a.saved[fileKey]
	a.mu.Unlock()
	if savedPath != "" {
		if st, err := os.Stat(savedPath); err == nil && st.Size() > 0 {
			return savedPath, nil
		}
	}
	name := safeName(filename, fileKey)
	dest := filepath.Join(a.saveDir(), name)
	if st, err := os.Stat(dest); err == nil && st.Size() > 0 {
		return dest, nil
	}
	if err := a.download(fileKey, dest); err != nil {
		return "", err
	}
	return dest, nil
}

func (a *App) download(fileKey, dest string) error {
	fileKey = strings.TrimSpace(fileKey)
	if fileKey == "" || strings.Contains(fileKey, "/") || strings.Contains(fileKey, "\\") || strings.Contains(fileKey, "..") {
		return errors.New("文件名无效")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	host := a.client.Host()
	resp, err := (&http.Client{Timeout: 30 * time.Minute}).Get("http://" + host + "/downFile?file=" + url.QueryEscape(fileKey))
	if err != nil {
		return errors.New("下载失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("下载失败")
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return errors.New("下载失败")
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	_ = os.Remove(dest)
	return os.Rename(tmp, dest)
}

// receiveDir is where files from the given sender are stored.
func (a *App) receiveDir(sender int64, senderName string) string {
	dir := a.saveDir()
	a.mu.Lock()
	sorted := a.cfg.SortBySender
	a.mu.Unlock()
	if sorted && sender != 0 {
		dir = filepath.Join(dir, senderDirName(sender, senderName))
		_ = os.MkdirAll(dir, 0o755)
	}
	return dir
}

// senderDirName turns the sender's name into a safe folder name, falling back to the numeric ID.
func senderDirName(id int64, name string) string {
	fallback := strconv.FormatInt(id, 10)
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		switch {
		case r < 32, strings.ContainsRune(`<>:"/\|?*`, r):
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimRight(b.String(), ". ")
	if out == "" {
		return fallback
	}
	switch strings.ToUpper(strings.SplitN(out, ".", 2)[0]) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return "_" + out
	}
	return out
}

func (a *App) saveDir() string {
	a.mu.Lock()
	dir := a.cfg.SaveDir
	a.mu.Unlock()
	if dir == "" {
		dir = defaultSaveDir()
	}
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func (a *App) setFocused(focused bool) {
	a.mu.Lock()
	a.focused = focused
	a.mu.Unlock()
}

func (a *App) onLogin(v LoginView) {
	if v.Friends == nil {
		v.Friends = []FriendView{}
	}
	wailsruntime.EventsEmit(a.ctx, "login", v)
}

func (a *App) onLogout(msg string) {
	wailsruntime.EventsEmit(a.ctx, "logout", msg)
}

func (a *App) onMessage(m MessageView) {
	wailsruntime.EventsEmit(a.ctx, "message", m)
	if m.Type == "focus" && !m.Mine {
		a.showWindow()
	}
}

func (a *App) onProgress(id string, value float64) {
	wailsruntime.EventsEmit(a.ctx, "progress", ProgressView{ID: id, Value: value})
}

func (a *App) onMsgStatus(id, status string) {
	wailsruntime.EventsEmit(a.ctx, "msgstatus", StatusView{ID: id, Status: status})
}

func (a *App) onOnline(f FriendView) {
	wailsruntime.EventsEmit(a.ctx, "online", f)
}

func (a *App) onOffline(id int64) {
	wailsruntime.EventsEmit(a.ctx, "offline", id)
}

func (a *App) onStatus(f FriendView) {
	wailsruntime.EventsEmit(a.ctx, "status", f)
}

func (a *App) onToast(msg string) {
	if msg == "" {
		return
	}
	wailsruntime.EventsEmit(a.ctx, "toast", msg)
}

func (a *App) onConn(state string) {
	wailsruntime.EventsEmit(a.ctx, "conn", state)
}

func (a *App) onNotify(title, body string) {
	a.mu.Lock()
	focused := a.focused
	a.mu.Unlock()
	if focused {
		return
	}
	if title == "" {
		title = "Octopus"
	}
	go func() {
		defer func() { recover() }()
		if err := beeep.Notify(title, body, ""); err != nil {
			a.onToast(title + "：" + body)
		}
	}()
}

type progressReader struct {
	r     io.Reader
	read  int64
	total int64
	fn    func(float64)
}

func (p *progressReader) Read(buf []byte) (int, error) {
	n, err := p.r.Read(buf)
	p.read += int64(n)
	if p.fn != nil && p.total > 0 {
		p.fn(float64(p.read) / float64(p.total))
	}
	return n, err
}

func isImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return true
	default:
		return false
	}
}

func safeName(filename, fallback string) string {
	name := filepath.Base(strings.TrimSpace(filename))
	if name == "." || name == string(filepath.Separator) || name == "" {
		name = filepath.Base(fallback)
	}
	if name == "." || name == "" {
		name = "file"
	}
	return name
}
