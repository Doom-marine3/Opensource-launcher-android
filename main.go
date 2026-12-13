package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed ui.html
var ui []byte

//go:embed favicon.png
var favicon []byte

//go:embed xash3d.png
var xashIcon []byte

//go:embed uzdoom.png
var uzIcon []byte

//go:embed quake1.png quake2.png eduke32.png nblood.png rtcw.png quake3.png ecwolf.png raze.png sam.png dhewm3.png doom64.png psydoom.png mod.png youtube.png font.png caixa.png close.png music.webm
var portIcons embed.FS

type State struct {
	Exe     string            `json:"exe"`
	GameDir string            `json:"gameDir"`
	ModDir  string            `json:"modDir"`
	Game    string            `json:"game"`
	Mods    []string          `json:"mods"`
	Args    string            `json:"args"`
	LastRun map[string]string `json:"lastRun"`
	Custom  map[string]Custom `json:"custom"`
}

type Config struct {
	Port  string            `json:"port"`
	Ports map[string]*State `json:"ports"`
	Muted bool              `json:"muted"`
}

type View struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Tag    string `json:"tag"`
	Color  string `json:"color"`
	Hint   string `json:"hint"`
	Single bool   `json:"single"`
	Exe    string `json:"exe"`
	Games  []Item `json:"games"`
	Mods   []Item `json:"mods"`
	State  State  `json:"state"`
}

var (
	base, token string
	mu          sync.Mutex
	clients     int
)

func load() Config {
	var c Config
	if b, err := os.ReadFile(filepath.Join(base, "config.json")); err == nil {
		json.Unmarshal(b, &c)
	}
	if c.Ports == nil {
		c.Ports = map[string]*State{}
	}
	for _, p := range ports {
		if c.Ports[p.ID] == nil {
			c.Ports[p.ID] = &State{}
		}
		if c.Ports[p.ID].LastRun == nil {
			c.Ports[p.ID].LastRun = map[string]string{}
		}
	}
	if c.Ports[c.Port] == nil {
		c.Port = ports[0].ID
	}
	return c
}

func save(c Config) error {
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(filepath.Join(base, "config.json"), b, 0o644)
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func view(p Port, s State) View {
	v := View{ID: p.ID, Name: p.Name, Tag: p.Tag, Color: p.Color, Hint: p.Hint, Single: single(p.ID)}
	v.Exe = s.Exe
	if v.Exe == "" {
		v.Exe = findExe(p, filepath.Join(base, "ports", p.ID))
	}
	v.Games = findGames(p.ID, or(s.GameDir, filepath.Join(base, "games", p.ID)))
	// o Xash3D costuma ter a pasta valve junto do executável
	if p.ID == "xash3d" && s.GameDir == "" && len(v.Games) == 0 && v.Exe != "" {
		v.Games = findGames(p.ID, filepath.Dir(v.Exe))
	}
	if !find(v.Games, s.Game) {
		s.Game = ""
		if len(v.Games) > 0 {
			s.Game = v.Games[0].Path
		}
	}
	v.Mods = findMods(p.ID, or(s.ModDir, filepath.Join(base, "mods", p.ID)), s.Game)
	keep := []string{}
	for _, m := range s.Mods {
		if find(v.Mods, m) {
			keep = append(keep, m)
		}
	}
	s.Mods = keep
	v.State = s
	return v
}

func find(items []Item, path string) bool {
	for _, i := range items {
		if i.Path == path {
			return true
		}
	}
	return false
}

// splitArgs separa por espaços, respeitando aspas.
func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	quoted, has := false, false
	for _, r := range s {
		switch {
		case r == '"':
			quoted, has = !quoted, true
		case (r == ' ' || r == '\t') && !quoted:
			if has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	if has {
		out = append(out, cur.String())
	}
	return out
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func routes() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(ui)
	})
	m.HandleFunc("/favicon.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(favicon)
	})
	m.HandleFunc("/xash3d.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(xashIcon)
	})
	m.HandleFunc("/uzdoom.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(uzIcon)
	})
	for _, n := range []string{"/quake1.png", "/quake2.png", "/eduke32.png", "/nblood.png", "/rtcw.png", "/quake3.png", "/ecwolf.png", "/raze.png", "/sam.png", "/dhewm3.png", "/doom64.png", "/psydoom.png", "/mod.png", "/youtube.png", "/font.png", "/caixa.png", "/close.png"} {
		m.Handle(n, http.FileServer(http.FS(portIcons)))
	}
	api := func(path string, h http.HandlerFunc) {
		m.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("t") != token {
				http.Error(w, "negado", http.StatusForbidden)
				return
			}
			h(w, r)
		})
	}
	api("/api/state", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		c := load()
		views := []View{}
		for _, p := range ports {
			views = append(views, view(p, *c.Ports[p.ID]))
		}
		reply(w, map[string]any{"port": c.Port, "ports": views, "muted": c.Muted})
	})
	api("/api/save", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var in struct {
			Port  string `json:"port"`
			State State  `json:"state"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			reply(w, map[string]string{"error": err.Error()})
			return
		}
		c := load()
		old := c.Ports[in.Port]
		if old == nil {
			reply(w, map[string]string{"error": "Port desconhecido."})
			return
		}
		in.State.LastRun = old.LastRun
		in.State.Custom = old.Custom
		c.Port, c.Ports[in.Port] = in.Port, &in.State
		if err := save(c); err != nil {
			reply(w, map[string]string{"error": "Não consegui salvar: " + err.Error()})
			return
		}
		reply(w, map[string]string{})
	})
	api("/api/launch", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		c := load()
		fail := func(s string) { reply(w, map[string]string{"error": s}) }
		var v View
		for _, p := range ports {
			if p.ID == c.Port {
				v = view(p, *c.Ports[p.ID])
			}
		}
		if v.State.Game == "" {
			fail("Nenhum jogo encontrado para o " + v.Name + ".")
			return
		}
		// no Serious Sam o próprio jogo é o executável
		if v.ID != "sam" {
			if s, err := os.Stat(v.Exe); err != nil || s.IsDir() {
				fail("Executável do " + v.Name + " não encontrado. Toque na engrenagem.")
				return
			}
		}
		exe, args, work := command(v.ID, v.Exe, v.State.Game, v.State.Mods, v.State.Args)
		cmd := exec.Command(exe, args...)
		cmd.Dir = work
		if v.ID == "xash3d" {
			if root := filepath.Dir(filepath.Dir(v.State.Game)); root != filepath.Dir(exe) {
				cmd.Env = append(os.Environ(), "XASH3D_BASEDIR="+root)
			}
		}
		if err := startGame(cmd); err != nil {
			fail("Não consegui abrir: " + err.Error())
			return
		}
		c.Ports[c.Port].LastRun[v.State.Game] = time.Now().Format("02/01/2006 15:04")
		save(c)
		reply(w, map[string]string{})
	})
	api("/api/youtube", func(w http.ResponseWriter, r *http.Request) {
		if err := openBrowser(channelURL); err != nil {
			reply(w, map[string]string{"error": "Não consegui abrir o navegador: " + err.Error()})
			return
		}
		reply(w, map[string]string{})
	})
	api("/api/status", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]bool{"crashed": gameCrashed(), "running": gameRunning()})
	})
	api("/api/close", func(w http.ResponseWriter, r *http.Request) {
		closeGame()
		reply(w, map[string]string{})
	})
	helpRoutes(m, api)
	m.Handle("/music.webm", http.FileServer(http.FS(portIcons))) // aceita Range, necessário para repetir a faixa
	api("/api/mute", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		c := load()
		c.Muted = r.URL.Query().Get("v") == "1"
		if err := save(c); err != nil {
			reply(w, map[string]string{"error": err.Error()})
			return
		}
		reply(w, map[string]string{})
	})
	customRoutes(m, api)
	// conexão aberta enquanto a janela existir
	api("/api/alive", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		f, ok := w.(http.Flusher)
		if !ok {
			return
		}
		mu.Lock()
		clients++
		mu.Unlock()
		defer func() { mu.Lock(); clients--; mu.Unlock() }()
		w.Write([]byte(": ok\n\n"))
		f.Flush()
		<-r.Context().Done()
	})
	return m
}

const channelURL = "https://youtube.com/@doomer193?si=njYHAbGBDT_6f8tC"

// openBrowser abre o endereço no navegador padrão.
func openBrowser(url string) error {
	if runtime.GOOS != "windows" {
		return exec.Command("xdg-open", url).Start()
	}
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func openWindow(url string) {
	if runtime.GOOS != "windows" {
		return
	}
	for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
		for _, p := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			exe := filepath.Join(root, p)
			if _, err := os.Stat(exe); root != "" && err == nil {
				if exec.Command(exe, "--app="+url, "--window-size=1040,620", "--autoplay-policy=no-user-gesture-required").Start() == nil {
					return
				}
			}
		}
	}
	openBrowser(url)
}

func main() {
	exe, _ := os.Executable()
	base = filepath.Dir(exe)
	if d := os.Getenv("DL_BASE"); d != "" {
		base = d
	}
	for _, p := range ports {
		for _, d := range []string{"ports", "games", "mods"} {
			os.MkdirAll(filepath.Join(base, d, p.ID), 0o755)
		}
	}
	// se falhar (pasta sem permissão, disco cheio), a tela mostra o UZDoom como não instalado
	b := make([]byte, 16)
	rand.Read(b)
	token = hex.EncodeToString(b)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.Exit(1)
	}
	url := "http://" + l.Addr().String() + "/?t=" + token
	if f := os.Getenv("DL_URLFILE"); f != "" {
		os.WriteFile(f, []byte(url), 0o600)
	}
	// encerra quando a janela fica fechada por um tempo
	go func() {
		idle, seen := 0, false
		for range time.Tick(time.Second) {
			mu.Lock()
			n := clients
			mu.Unlock()
			if n > 0 {
				seen, idle = true, 0
				continue
			}
			idle++
			if (seen && idle > 20) || idle > 180 {
				os.Exit(0)
			}
		}
	}()
	openWindow(url)
	http.Serve(l, routes())
}
