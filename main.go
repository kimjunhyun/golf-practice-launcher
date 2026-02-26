package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

type Config struct {
	ListenAddr        string
	ExecutablePath    string
	WindowTitle       string
	RunWindowTitle    string
	RunProcessName    string
	AdContinueWithKey bool
	AdContinueKey     string
	Args              []string
	WorkingDir        string
	MacroTiming       MacroTiming
	MacroClick        MacroClick
}

type MacroTiming struct {
	StartupWaitMs       int
	LaunchToAdWaitMs    int
	AdWatchWaitMs       int
	AdClickRetryCount   int
	AdClickRetryMs      int
	ExitWindowWaitMs    int
	AfterExitMenuWaitMs int
	AfterPracticeWaitMs int
	AfterSeatEndWaitMs  int
	LoginWindowWaitMs   int
	AfterIDClickWaitMs  int
	AfterIDTypeWaitMs   int
	AfterPWClickWaitMs  int
	AfterPWTypeWaitMs   int
	AfterAnyClickWaitMs int
}

type MacroClick struct {
	StartButtonX  int
	StartButtonY  int
	AnyScreenX    int
	AnyScreenY    int
	ExitMenuX     int
	ExitMenuY     int
	PracticeEndX  int
	PracticeEndY  int
	SeatEndX      int
	SeatEndY      int
	ExitConfirmX  int
	ExitConfirmY  int
	IDFieldX      int
	IDFieldY      int
	PWFieldX      int
	PWFieldY      int
	SubmitButtonX int
	SubmitButtonY int
}

type App struct {
	cfg Config
	mu  sync.Mutex
}

type runRequest struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	User     string `json:"user"`
	Password string `json:"password"`
	Pass     string `json:"pass"`
	PW       string `json:"pw"`
}

type runResponse struct {
	PID          int    `json:"pid"`
	Started      bool   `json:"started"`
	LoginMacro   bool   `json:"login_macro"`
	CredentialID string `json:"credential_id,omitempty"`
	TestMode     bool   `json:"test_mode,omitempty"`
	AlreadyRun   bool   `json:"already_running,omitempty"`
}

type exitResponse struct {
	Requested     bool `json:"requested"`
	TargetRunning bool `json:"target_running"`
}

func main() {
	cfg, err := loadConfig("launcher.ini")
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	if cfg.ExecutablePath == "" {
		log.Fatal("launcher.executable_path is required")
	}

	if cfg.ListenAddr == "" {
		cfg.ListenAddr = ":8080"
	}

	app := &App{cfg: cfg}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", app.handleHealth)
	mux.HandleFunc("/run", app.handleRun)
	mux.HandleFunc("/run-test", app.handleRunTest)
	mux.HandleFunc("/exit", app.handleExit)

	log.Printf("launcher ready: listen=%s target=%s", cfg.ListenAddr, cfg.ExecutablePath)
	if err := http.ListenAndServe(cfg.ListenAddr, mux); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}

func (a *App) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func (a *App) handleRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "only POST is allowed", http.StatusMethodNotAllowed)
		return
	}

	req, err := decodeRunRequest(r.Body)
	if err != nil {
		http.Error(w, fmt.Sprintf("invalid json body: %v", err), http.StatusBadRequest)
		return
	}
	userID, password := req.credentials()
	resp, err := a.startWithMacro(userID, password)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to start process: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

func (a *App) handleRunTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "only GET is allowed", http.StatusMethodNotAllowed)
		return
	}

	resp, err := a.startWithMacro("test_user", "test_pw")
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to start process: %v", err), http.StatusInternalServerError)
		return
	}
	resp.TestMode = true

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

func (a *App) handleExit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "only POST is allowed", http.StatusMethodNotAllowed)
		return
	}

	resp := a.exitWithMacro()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

func (a *App) startWithMacro(userID, password string) (runResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	alreadyRunning := isTargetProgramRunning(a.cfg)
	if alreadyRunning {
		go runQEDMacro(a.cfg, userID, password, true)
		return runResponse{
			PID:          0,
			Started:      true,
			LoginMacro:   userID != "" && password != "",
			CredentialID: userID,
			AlreadyRun:   true,
		}, nil
	}

	cmd := exec.Command(a.cfg.ExecutablePath, a.cfg.Args...)
	if a.cfg.WorkingDir != "" {
		cmd.Dir = a.cfg.WorkingDir
	}

	if err := cmd.Start(); err != nil {
		return runResponse{}, err
	}

	go runQEDMacro(a.cfg, userID, password, false)

	return runResponse{
		PID:          cmd.Process.Pid,
		Started:      true,
		LoginMacro:   userID != "" && password != "",
		CredentialID: userID,
	}, nil
}

func (a *App) exitWithMacro() exitResponse {
	a.mu.Lock()
	defer a.mu.Unlock()

	running := isTargetProgramRunning(a.cfg)
	if running {
		go runQEDExitMacro(a.cfg)
	}

	return exitResponse{
		Requested:     true,
		TargetRunning: running,
	}
}

func loadConfig(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, err
	}
	defer f.Close()

	cfg := Config{
		ListenAddr:        ":8080",
		MacroTiming:       defaultMacroTiming(),
		MacroClick:        defaultMacroClick(),
		AdContinueWithKey: true,
		AdContinueKey:     "SPACE",
	}
	section := ""

	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}

		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}

		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(v)

		switch section {
		case "server":
			if key == "listen_addr" {
				cfg.ListenAddr = val
			}
		case "launcher":
			switch key {
			case "executable_path":
				cfg.ExecutablePath = val
			case "window_title":
				cfg.WindowTitle = val
			case "run_window_title":
				cfg.RunWindowTitle = val
			case "run_process_name":
				cfg.RunProcessName = val
			case "ad_continue_with_key":
				cfg.AdContinueWithKey = parseBool(val, cfg.AdContinueWithKey)
			case "ad_continue_key":
				if strings.TrimSpace(val) != "" {
					cfg.AdContinueKey = strings.TrimSpace(val)
				}
			case "args":
				cfg.Args = splitArgs(val)
			case "working_dir":
				cfg.WorkingDir = val
			}
		case "macro_timing":
			switch key {
			case "startup_wait_ms":
				cfg.MacroTiming.StartupWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.StartupWaitMs)
			case "launch_to_ad_wait_ms":
				cfg.MacroTiming.LaunchToAdWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.LaunchToAdWaitMs)
			case "ad_watch_wait_ms":
				cfg.MacroTiming.AdWatchWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.AdWatchWaitMs)
			case "ad_click_retry_count":
				cfg.MacroTiming.AdClickRetryCount = parseNonNegativeInt(val, cfg.MacroTiming.AdClickRetryCount)
			case "ad_click_retry_ms":
				cfg.MacroTiming.AdClickRetryMs = parseNonNegativeInt(val, cfg.MacroTiming.AdClickRetryMs)
			case "exit_window_wait_ms":
				cfg.MacroTiming.ExitWindowWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.ExitWindowWaitMs)
			case "after_exit_menu_wait_ms":
				cfg.MacroTiming.AfterExitMenuWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.AfterExitMenuWaitMs)
			case "after_practice_wait_ms":
				cfg.MacroTiming.AfterPracticeWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.AfterPracticeWaitMs)
			case "after_seat_end_wait_ms":
				cfg.MacroTiming.AfterSeatEndWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.AfterSeatEndWaitMs)
			case "after_exit_click_wait_ms":
				// backward compatibility
				cfg.MacroTiming.AfterSeatEndWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.AfterSeatEndWaitMs)
			case "login_window_wait_ms":
				cfg.MacroTiming.LoginWindowWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.LoginWindowWaitMs)
			case "after_id_click_wait_ms":
				cfg.MacroTiming.AfterIDClickWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.AfterIDClickWaitMs)
			case "after_id_type_wait_ms":
				cfg.MacroTiming.AfterIDTypeWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.AfterIDTypeWaitMs)
			case "after_pw_click_wait_ms":
				cfg.MacroTiming.AfterPWClickWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.AfterPWClickWaitMs)
			case "after_pw_type_wait_ms":
				cfg.MacroTiming.AfterPWTypeWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.AfterPWTypeWaitMs)
			case "after_any_click_wait_ms":
				cfg.MacroTiming.AfterAnyClickWaitMs = parseNonNegativeInt(val, cfg.MacroTiming.AfterAnyClickWaitMs)
			}
		case "macro_click":
			switch key {
			case "start_button_x":
				cfg.MacroClick.StartButtonX = parseInt(val, cfg.MacroClick.StartButtonX)
			case "start_button_y":
				cfg.MacroClick.StartButtonY = parseInt(val, cfg.MacroClick.StartButtonY)
			case "ad_close_x":
				cfg.MacroClick.StartButtonX = parseInt(val, cfg.MacroClick.StartButtonX)
			case "ad_close_y":
				cfg.MacroClick.StartButtonY = parseInt(val, cfg.MacroClick.StartButtonY)
			case "any_screen_x":
				cfg.MacroClick.AnyScreenX = parseInt(val, cfg.MacroClick.AnyScreenX)
			case "any_screen_y":
				cfg.MacroClick.AnyScreenY = parseInt(val, cfg.MacroClick.AnyScreenY)
			case "exit_menu_x":
				cfg.MacroClick.ExitMenuX = parseInt(val, cfg.MacroClick.ExitMenuX)
			case "exit_menu_y":
				cfg.MacroClick.ExitMenuY = parseInt(val, cfg.MacroClick.ExitMenuY)
			case "practice_end_x":
				cfg.MacroClick.PracticeEndX = parseInt(val, cfg.MacroClick.PracticeEndX)
			case "practice_end_y":
				cfg.MacroClick.PracticeEndY = parseInt(val, cfg.MacroClick.PracticeEndY)
			case "seat_end_x":
				cfg.MacroClick.SeatEndX = parseInt(val, cfg.MacroClick.SeatEndX)
			case "seat_end_y":
				cfg.MacroClick.SeatEndY = parseInt(val, cfg.MacroClick.SeatEndY)
			case "exit_button_x":
				// backward compatibility
				cfg.MacroClick.ExitMenuX = parseInt(val, cfg.MacroClick.ExitMenuX)
			case "exit_button_y":
				cfg.MacroClick.ExitMenuY = parseInt(val, cfg.MacroClick.ExitMenuY)
			case "exit_confirm_x":
				cfg.MacroClick.ExitConfirmX = parseInt(val, cfg.MacroClick.ExitConfirmX)
			case "exit_confirm_y":
				cfg.MacroClick.ExitConfirmY = parseInt(val, cfg.MacroClick.ExitConfirmY)
			case "id_field_x":
				cfg.MacroClick.IDFieldX = parseInt(val, cfg.MacroClick.IDFieldX)
			case "id_field_y":
				cfg.MacroClick.IDFieldY = parseInt(val, cfg.MacroClick.IDFieldY)
			case "pw_field_x":
				cfg.MacroClick.PWFieldX = parseInt(val, cfg.MacroClick.PWFieldX)
			case "pw_field_y":
				cfg.MacroClick.PWFieldY = parseInt(val, cfg.MacroClick.PWFieldY)
			case "submit_button_x":
				cfg.MacroClick.SubmitButtonX = parseInt(val, cfg.MacroClick.SubmitButtonX)
			case "submit_button_y":
				cfg.MacroClick.SubmitButtonY = parseInt(val, cfg.MacroClick.SubmitButtonY)
			}
		}
	}

	if err := s.Err(); err != nil {
		return Config{}, err
	}
	if cfg.ExecutablePath == "" {
		return Config{}, errors.New("missing launcher.executable_path")
	}

	return cfg, nil
}

func splitArgs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func decodeRunRequest(body io.ReadCloser) (runRequest, error) {
	defer body.Close()
	var req runRequest

	dec := json.NewDecoder(body)
	if err := dec.Decode(&req); err != nil {
		if errors.Is(err, io.EOF) {
			return req, nil
		}
		return runRequest{}, err
	}
	return req, nil
}

func (r runRequest) credentials() (string, string) {
	userID := firstNonEmpty(r.ID, r.Username, r.User)
	password := firstNonEmpty(r.Password, r.Pass, r.PW)
	return strings.TrimSpace(userID), strings.TrimSpace(password)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func runQEDMacro(cfg Config, userID, password string, alreadyRunning bool) {
	if !alreadyRunning {
		// Click launcher start button.
		time.Sleep(time.Duration(cfg.MacroTiming.StartupWaitMs) * time.Millisecond)
		activateWindowByTitle(cfg.WindowTitle)
		clickAt(cfg.MacroClick.StartButtonX, cfg.MacroClick.StartButtonY)

		// Wait for QED_Run and ad sequence.
		time.Sleep(time.Duration(cfg.MacroTiming.LaunchToAdWaitMs) * time.Millisecond)
		activateWindowByTitle(cfg.runWindowTitle())
		time.Sleep(time.Duration(cfg.MacroTiming.AdWatchWaitMs) * time.Millisecond)
	}

	// Continue from ad screen.
	activateWindowByTitle(cfg.runWindowTitle())
	if cfg.AdContinueWithKey {
		pressControlKey(cfg.AdContinueKey)
	} else {
		clickContinueScreen(cfg)
	}
	time.Sleep(time.Duration(cfg.MacroTiming.AfterAnyClickWaitMs) * time.Millisecond)

	if userID == "" || password == "" {
		return
	}

	// Login flow.
	time.Sleep(time.Duration(cfg.MacroTiming.LoginWindowWaitMs) * time.Millisecond)
	activateWindowByTitle(cfg.runWindowTitle())
	clickAt(cfg.MacroClick.IDFieldX, cfg.MacroClick.IDFieldY)
	time.Sleep(time.Duration(cfg.MacroTiming.AfterIDClickWaitMs) * time.Millisecond)
	typeText(userID)

	time.Sleep(time.Duration(cfg.MacroTiming.AfterIDTypeWaitMs) * time.Millisecond)
	clickAt(cfg.MacroClick.PWFieldX, cfg.MacroClick.PWFieldY)
	time.Sleep(time.Duration(cfg.MacroTiming.AfterPWClickWaitMs) * time.Millisecond)
	typeText(password)

	time.Sleep(time.Duration(cfg.MacroTiming.AfterPWTypeWaitMs) * time.Millisecond)
	clickAt(cfg.MacroClick.SubmitButtonX, cfg.MacroClick.SubmitButtonY)
}

func runQEDExitMacro(cfg Config) {
	time.Sleep(time.Duration(cfg.MacroTiming.ExitWindowWaitMs) * time.Millisecond)
	activateWindowByTitle(cfg.runWindowTitle())
	clickAt(cfg.MacroClick.ExitMenuX, cfg.MacroClick.ExitMenuY)
	time.Sleep(time.Duration(cfg.MacroTiming.AfterExitMenuWaitMs) * time.Millisecond)
	activateWindowByTitle(cfg.runWindowTitle())
	clickAt(cfg.MacroClick.PracticeEndX, cfg.MacroClick.PracticeEndY)
	time.Sleep(time.Duration(cfg.MacroTiming.AfterPracticeWaitMs) * time.Millisecond)
	activateWindowByTitle(cfg.runWindowTitle())
	clickAt(cfg.MacroClick.SeatEndX, cfg.MacroClick.SeatEndY)
	time.Sleep(time.Duration(cfg.MacroTiming.AfterSeatEndWaitMs) * time.Millisecond)
	activateWindowByTitle(cfg.runWindowTitle())
	clickAt(cfg.MacroClick.ExitConfirmX, cfg.MacroClick.ExitConfirmY)
}

func defaultMacroTiming() MacroTiming {
	return MacroTiming{
		StartupWaitMs:       2000,
		LaunchToAdWaitMs:    5000,
		AdWatchWaitMs:       12000,
		AdClickRetryCount:   6,
		AdClickRetryMs:      400,
		ExitWindowWaitMs:    200,
		AfterExitMenuWaitMs: 300,
		AfterPracticeWaitMs: 300,
		AfterSeatEndWaitMs:  400,
		LoginWindowWaitMs:   1000,
		AfterIDClickWaitMs:  200,
		AfterIDTypeWaitMs:   300,
		AfterPWClickWaitMs:  200,
		AfterPWTypeWaitMs:   300,
		AfterAnyClickWaitMs: 500,
	}
}

func clickContinueScreen(cfg Config) {
	retryCount := cfg.MacroTiming.AdClickRetryCount
	if retryCount < 1 {
		retryCount = 1
	}

	interval := time.Duration(cfg.MacroTiming.AdClickRetryMs) * time.Millisecond
	if interval <= 0 {
		interval = 300 * time.Millisecond
	}

	for i := 0; i < retryCount; i++ {
		activateWindowByTitle(cfg.runWindowTitle())
		clickAt(cfg.MacroClick.AnyScreenX, cfg.MacroClick.AnyScreenY)
		if i < retryCount-1 {
			time.Sleep(interval)
		}
	}
}

func defaultMacroClick() MacroClick {
	return MacroClick{
		StartButtonX:  750,
		StartButtonY:  600,
		AnyScreenX:    750,
		AnyScreenY:    600,
		ExitMenuX:     60,
		ExitMenuY:     700,
		PracticeEndX:  460,
		PracticeEndY:  670,
		SeatEndX:      770,
		SeatEndY:      720,
		ExitConfirmX:  520,
		ExitConfirmY:  430,
		IDFieldX:      420,
		IDFieldY:      350,
		PWFieldX:      420,
		PWFieldY:      430,
		SubmitButtonX: 460,
		SubmitButtonY: 530,
	}
}

func parseNonNegativeInt(raw string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

func parseInt(raw string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return n
}

func parseBool(raw string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "y", "on":
		return true
	case "0", "false", "no", "n", "off":
		return false
	default:
		return fallback
	}
}

func (c Config) runWindowTitle() string {
	if strings.TrimSpace(c.RunWindowTitle) != "" {
		return c.RunWindowTitle
	}
	return c.WindowTitle
}

func isTargetProgramRunning(cfg Config) bool {
	for _, name := range processCandidates(cfg) {
		if isProcessRunning(name) {
			return true
		}
	}
	return false
}

func processCandidates(cfg Config) []string {
	uniq := map[string]bool{}
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if !strings.HasSuffix(strings.ToLower(name), ".exe") {
			name += ".exe"
		}
		uniq[strings.ToLower(name)] = true
	}

	add(cfg.RunProcessName)
	base := filepath.Base(strings.TrimSpace(cfg.ExecutablePath))
	add(base)

	if strings.HasSuffix(strings.ToLower(base), ".exe") {
		withoutExt := base[:len(base)-4]
		add(withoutExt + "_Run.exe")
	}

	out := make([]string, 0, len(uniq))
	for k := range uniq {
		out = append(out, k)
	}
	return out
}

func isProcessRunning(imageName string) bool {
	cmd := exec.Command("cmd", "/C", "tasklist", "/FI", fmt.Sprintf("IMAGENAME eq %s", imageName), "/FO", "CSV", "/NH")
	b, err := cmd.Output()
	if err != nil {
		return false
	}

	out := strings.ToLower(string(b))
	return strings.Contains(out, strings.ToLower(imageName))
}

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	procSetCursorPos        = user32.NewProc("SetCursorPos")
	procMouseEvent          = user32.NewProc("mouse_event")
	procSendInput           = user32.NewProc("SendInput")
	procGetSysMetric        = user32.NewProc("GetSystemMetrics")
	procEnumWindows         = user32.NewProc("EnumWindows")
	procGetWindowTextW      = user32.NewProc("GetWindowTextW")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procKeybdEvent          = user32.NewProc("keybd_event")
	procVkKeyScanW          = user32.NewProc("VkKeyScanW")
)

const (
	mouseeventfLeftDown = 0x0002
	mouseeventfLeftUp   = 0x0004
	inputKeyboard       = 1
	keyeventfKeyUp      = 0x0002
	keyeventfUnicode    = 0x0004
	smCxScreen          = 0
	smCyScreen          = 1
	baseWidth           = 1024
	baseHeight          = 768
	swRestore           = 9
	keyeventfVkKeyUp    = 0x0002
	vkReturn            = 0x0D
	vkSpace             = 0x20
	vkEscape            = 0x1B
	vkShift             = 0x10
	vkControl           = 0x11
	vkMenu              = 0x12
)

type keyboardInput struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

type input struct {
	Type uint32
	_    uint32 // 64-bit alignment padding for INPUT union
	Ki   keyboardInput
}

func clickAt(x, y int) {
	ax, ay := resolveCenteredCoordinate(x, y)
	_, _, _ = procSetCursorPos.Call(uintptr(ax), uintptr(ay))
	_, _, _ = procMouseEvent.Call(mouseeventfLeftDown, 0, 0, 0, 0)
	_, _, _ = procMouseEvent.Call(mouseeventfLeftUp, 0, 0, 0, 0)
}

func resolveCenteredCoordinate(x, y int) (int, int) {
	screenW, screenH := getScreenSize()
	if screenW <= 0 || screenH <= 0 {
		return x, y
	}

	baseCenterX := baseWidth / 2
	baseCenterY := baseHeight / 2
	screenCenterX := screenW / 2
	screenCenterY := screenH / 2

	return screenCenterX + (x - baseCenterX), screenCenterY + (y - baseCenterY)
}

func getScreenSize() (int, int) {
	w, _, _ := procGetSysMetric.Call(smCxScreen)
	h, _, _ := procGetSysMetric.Call(smCyScreen)
	return int(w), int(h)
}

func pressControlKey(name string) {
	vk := keyNameToVK(name)
	_, _, _ = procKeybdEvent.Call(uintptr(vk), 0, 0, 0)
	_, _, _ = procKeybdEvent.Call(uintptr(vk), 0, keyeventfVkKeyUp, 0)
}

func keyNameToVK(name string) byte {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "ENTER", "RETURN":
		return vkReturn
	case "ESC", "ESCAPE":
		return vkEscape
	case "SPACE", "SPACEBAR", "":
		return vkSpace
	default:
		return vkSpace
	}
}

func activateWindowByTitle(title string) bool {
	target := strings.TrimSpace(strings.ToLower(title))
	if target == "" {
		return false
	}

	var found uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		visible, _, _ := procIsWindowVisible.Call(hwnd)
		if visible == 0 {
			return 1
		}

		buf := make([]uint16, 256)
		n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n == 0 {
			return 1
		}

		windowTitle := strings.ToLower(syscall.UTF16ToString(buf))
		if strings.Contains(windowTitle, target) {
			found = hwnd
			return 0
		}
		return 1
	})

	_, _, _ = procEnumWindows.Call(cb, 0)
	if found == 0 {
		return false
	}

	_, _, _ = procShowWindow.Call(found, swRestore)
	_, _, _ = procSetForegroundWindow.Call(found)
	time.Sleep(150 * time.Millisecond)
	return true
}

func typeText(text string) {
	if text == "" {
		return
	}

	for _, r := range text {
		if !sendRuneByVK(r) {
			for _, code := range utf16.Encode([]rune{r}) {
				sendUnicodeKey(code, false)
				sendUnicodeKey(code, true)
			}
		}
	}
}

func sendRuneByVK(r rune) bool {
	ret, _, _ := procVkKeyScanW.Call(uintptr(r))
	if int16(ret) == -1 {
		return false
	}

	vk := byte(ret & 0xFF)
	shiftState := byte((ret >> 8) & 0xFF)

	// bit0=SHIFT, bit1=CTRL, bit2=ALT
	if shiftState&0x01 != 0 {
		keyDown(vkShift)
	}
	if shiftState&0x02 != 0 {
		keyDown(vkControl)
	}
	if shiftState&0x04 != 0 {
		keyDown(vkMenu)
	}

	keyDown(vk)
	keyUp(vk)

	if shiftState&0x04 != 0 {
		keyUp(vkMenu)
	}
	if shiftState&0x02 != 0 {
		keyUp(vkControl)
	}
	if shiftState&0x01 != 0 {
		keyUp(vkShift)
	}
	return true
}

func keyDown(vk byte) {
	_, _, _ = procKeybdEvent.Call(uintptr(vk), 0, 0, 0)
}

func keyUp(vk byte) {
	_, _, _ = procKeybdEvent.Call(uintptr(vk), 0, keyeventfVkKeyUp, 0)
}

func sendUnicodeKey(code uint16, keyUp bool) {
	flags := uint32(keyeventfUnicode)
	if keyUp {
		flags |= keyeventfKeyUp
	}

	in := input{
		Type: inputKeyboard,
		Ki: keyboardInput{
			WScan:   code,
			DwFlags: flags,
		},
	}

	_, _, _ = procSendInput.Call(
		1,
		uintptr(unsafe.Pointer(&in)),
		unsafe.Sizeof(in),
	)
}
