package ui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"

	"frameflow/internal/autostart"
	"frameflow/internal/config"
	"frameflow/internal/wm"
)

//go:embed index.html
var indexHTML []byte

//go:embed popup.html
var popupHTML []byte

// Server serves the live Settings Web UI and REST API.
type Server struct {
	store   *config.Store
	manager *wm.Manager
	port    int
	srv     *http.Server
}

// NewServer creates the Settings HTTP server.
func NewServer(store *config.Store, manager *wm.Manager) *Server {
	return &Server{
		store:   store,
		manager: manager,
	}
}

// Start binds to 127.0.0.1:<SettingsPort> (or an ephemeral port if busy) and serves in the background.
func (s *Server) Start() error {
	port := s.store.Get().SettingsPort
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return err
		}
	}
	s.port = ln.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/popup", s.handlePopup)
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/windows", s.handleWindows)
	mux.HandleFunc("/api/float/toggle", s.handleToggleFloat)
	mux.HandleFunc("/api/retile", s.handleRetile)
	mux.HandleFunc("/api/reset", s.handleReset)

	s.srv = &http.Server{Handler: mux}
	go func() {
		_ = s.srv.Serve(ln)
	}()
	return nil
}

// Stop shuts down the HTTP server.
func (s *Server) Stop() {
	if s.srv != nil {
		_ = s.srv.Close()
	}
}

// URL returns the local settings dashboard URL.
func (s *Server) URL() string {
	return fmt.Sprintf("http://127.0.0.1:%d", s.port)
}

// Open opens the full settings UI in a browser or app-window mode across Windows, macOS, and Linux.
func (s *Server) Open() {
	s.openURL(s.URL(), 1120, 760)
}

// OpenPopup opens the compact Quick Settings flyout popup.
func (s *Server) OpenPopup() {
	s.openURL(s.URL()+"/popup", 410, 650)
}

func (s *Server) openURL(url string, w, h int) {
	sizeArg := fmt.Sprintf("--window-size=%d,%d", w, h)
	switch runtime.GOOS {
	case "windows":
		edgePaths := []string{
			`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
			`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
			`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		}
		for _, p := range edgePaths {
			if _, err := exec.LookPath(p); err == nil {
				_ = exec.Command(p, "--app="+url, sizeArg).Start()
				return
			}
		}
		if p, err := exec.LookPath("msedge"); err == nil {
			_ = exec.Command(p, "--app="+url, sizeArg).Start()
			return
		}
		_ = exec.Command("rundll32", filepath.Join("url.dll,FileProtocolHandler"), url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(indexHTML)
}

func (s *Server) handlePopup(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(popupHTML)
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case http.MethodGet:
		cfg := s.store.Get()
		cfg.AutoStart = autostart.IsEnabled()
		_ = json.NewEncoder(w).Encode(cfg)
	case http.MethodPost:
		var incoming config.Config
		if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		persist := r.URL.Query().Get("persist") != "false"
		if err := s.store.Update(incoming, persist); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if persist {
			_ = autostart.SetEnabled(incoming.AutoStart)
		}
		s.manager.RequestRetile()
		_ = json.NewEncoder(w).Encode(s.store.Get())
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleWindows(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.manager.ListOpenWindows())
}

func (s *Server) handleToggleFloat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Process string `json:"process"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	floating, err := s.store.ToggleFloatApp(req.Process)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.manager.RequestRetile()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"process":  req.Process,
		"floating": floating,
		"config":   s.store.Get(),
	})
}

func (s *Server) handleRetile(w http.ResponseWriter, r *http.Request) {
	s.manager.RequestRetile()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	def := config.DefaultConfig()
	_ = s.store.Update(def, true)
	_ = autostart.SetEnabled(def.AutoStart)
	s.manager.RequestRetile()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.store.Get())
}
