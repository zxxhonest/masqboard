package api

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"dnsmasq-webui/internal/model"
)

type wsFilter struct {
	Domain string `json:"domain"`
	Client string `json:"client"`
	Status string `json:"status"`
}

type wsClient struct {
	conn   *websocket.Conn
	send   chan model.QueryRecord
	mu     sync.RWMutex
	filter wsFilter
}

type LogHub struct {
	mu       sync.RWMutex
	clients  map[*wsClient]struct{}
	upgrader websocket.Upgrader
}

func NewLogHub() *LogHub {
	return &LogHub{
		clients: make(map[*wsClient]struct{}),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin:     func(r *http.Request) bool { return true },
		},
	}
}

func (h *LogHub) Broadcast(rec model.QueryRecord) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for cl := range h.clients {
		if !cl.matches(rec) {
			continue
		}
		select {
		case cl.send <- rec:
		default:
			// Drop message for slow consumer to keep collector non-blocking
		}
	}
}

func (cl *wsClient) matches(rec model.QueryRecord) bool {
	cl.mu.RLock()
	f := cl.filter
	cl.mu.RUnlock()

	if f.Domain != "" && !strings.Contains(strings.ToLower(rec.Domain), strings.ToLower(f.Domain)) {
		return false
	}
	if f.Client != "" &&
		!strings.Contains(strings.ToLower(rec.ClientIP), strings.ToLower(f.Client)) &&
		!strings.Contains(strings.ToLower(rec.ClientHost), strings.ToLower(f.Client)) {
		return false
	}
	if f.Status != "" && f.Status != "all" && string(rec.Status) != f.Status {
		return false
	}
	return true
}

func (h *LogHub) HandleWS(c *gin.Context) {
	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}

	cl := &wsClient{
		conn: conn,
		send: make(chan model.QueryRecord, 128),
	}

	h.mu.Lock()
	h.clients[cl] = struct{}{}
	h.mu.Unlock()

	// Writer goroutine
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer func() {
			ticker.Stop()
			_ = conn.Close()
		}()
		for {
			select {
			case rec, ok := <-cl.send:
				if !ok {
					return
				}
				_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if err := conn.WriteJSON(rec); err != nil {
					return
				}
			case <-ticker.C:
				_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					return
				}
			}
		}
	}()

	// Reader goroutine (listens for optional dynamic filter JSON & close frames)
	for {
		var f wsFilter
		if err := conn.ReadJSON(&f); err != nil {
			break
		}
		cl.mu.Lock()
		cl.filter = f
		cl.mu.Unlock()
	}

	h.mu.Lock()
	delete(h.clients, cl)
	h.mu.Unlock()
	close(cl.send)
}
