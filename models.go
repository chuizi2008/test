package main

// Views are the JSON shapes sent to the webview.
// Field names follow encoding/json, which is what Wails uses on the bridge.

type Config struct {
	Server   string `json:"server"`
	Nickname string `json:"nickname"`
	Password string `json:"password"`
	SaveDir  string `json:"saveDir"`
	// SortBySender stores received files in SaveDir/<sender id>/.
	SortBySender bool `json:"sortBySender"`
}

type FriendView struct {
	ID       int64  `json:"id"`
	Nickname string `json:"nickname"`
	Letter   string `json:"letter"`
	Bg       string `json:"bg"`
	Fg       string `json:"fg"`
	Online   bool   `json:"online"`
	Group    bool   `json:"group"`
}

type LoginView struct {
	Me        FriendView   `json:"me"`
	Friends   []FriendView `json:"friends"`
	Reconnect bool         `json:"reconnect"`
}

type MessageView struct {
	ID         string  `json:"id"`
	Sender     int64   `json:"sender"`
	SenderName string  `json:"senderName"`
	From       int64   `json:"from"`
	To         int64   `json:"to"`
	Mine       bool    `json:"mine"`
	Type       string  `json:"type"`
	Text       string  `json:"text"`
	FileName   string  `json:"fileName"`
	FileKey    string  `json:"fileKey"`
	Status     string  `json:"status"`
	Progress   float64 `json:"progress"`
}

type ProgressView struct {
	ID    string  `json:"id"`
	Value float64 `json:"value"`
}

type StatusView struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}
