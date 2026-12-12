package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	agentVersion = "0.1.0"
	// localOrigin keys tokens of non-browser local clients, which send no Origin header.
	localOrigin      = "local"
	pairCodeTTL      = 2 * time.Minute
	maxPairAttempts  = 5
	maxCopies        = 100
	maxPrinterName   = 256
	maxPDFBytes      = 50 << 20
	tokenHeader      = "X-Agent-Token"
	jobRetentionSize = 200
)

type Calibration struct {
	OffsetXMm float64 `json:"offsetXMm"`
	OffsetYMm float64 `json:"offsetYMm"`
}

type PrinterInfo struct {
	Name        string      `json:"name"`
	IsDefault   bool        `json:"isDefault"`
	Status      string      `json:"status"`
	Calibration Calibration `json:"calibration"`
}

type AgentConfig struct {
	AllowedOrigins map[string]string      `json:"allowedOrigins"` // origin -> token
	Calibrations   map[string]Calibration `json:"calibrations"`   // printerName -> mm offset
}

type PrintJob struct {
	ID        string `json:"jobId"`
	Printer   string `json:"printer"`
	Copies    int    `json:"copies"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
	CreatedAt string `json:"createdAt"`
}

// printBackend talks to the operating system print system.
type printBackend interface {
	ListPrinters() []string
	Submit(printer string, copies int, pdfPath string) error
}

type pendingPair struct {
	code     string
	expires  time.Time
	attempts int
}

type Agent struct {
	mu      sync.RWMutex
	cfgPath string
	cfg     AgentConfig
	jobs    map[string]*PrintJob
	jobIDs  []string
	pending map[string]*pendingPair
	backend printBackend
	// announcePair shows a pairing code to the person at this computer (console / tray).
	announcePair func(origin, code string)
}

func newAgent(dir string, backend printBackend) *Agent {
	_ = os.MkdirAll(dir, 0700)
	a := &Agent{
		cfgPath: filepath.Join(dir, "config.json"),
		cfg: AgentConfig{
			AllowedOrigins: map[string]string{},
			Calibrations:   map[string]Calibration{},
		},
		jobs:    map[string]*PrintJob{},
		pending: map[string]*pendingPair{},
		backend: backend,
		announcePair: func(origin, code string) {
			fmt.Printf("\n  [配对请求] %s 请求使用本机打印机。\n  如确认允许，请在网页中输入配对码：%s（%d 分钟内有效）\n\n", origin, code, int(pairCodeTTL.Minutes()))
		},
	}
	if raw, err := os.ReadFile(a.cfgPath); err == nil {
		_ = json.Unmarshal(raw, &a.cfg)
		if a.cfg.AllowedOrigins == nil {
			a.cfg.AllowedOrigins = map[string]string{}
		}
		if a.cfg.Calibrations == nil {
			a.cfg.Calibrations = map[string]Calibration{}
		}
	}
	return a
}

func (a *Agent) saveCfg() {
	raw, _ := json.MarshalIndent(a.cfg, "", "  ")
	_ = os.WriteFile(a.cfgPath, raw, 0600)
}

func requestOrigin(r *http.Request) string {
	if o := strings.TrimSpace(r.Header.Get("Origin")); o != "" {
		return o
	}
	return localOrigin
}

// isLoopbackHost rejects DNS-rebinding requests: a page on evil.example whose name later resolves
// to 127.0.0.1 still sends Host: evil.example.
func isLoopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// authorized reports whether the request carries the token paired with its origin.
func (a *Agent) authorized(r *http.Request) bool {
	got := r.Header.Get(tokenHeader)
	if got == "" {
		return false
	}
	a.mu.RLock()
	want, ok := a.cfg.AllowedOrigins[requestOrigin(r)]
	a.mu.RUnlock()
	return ok && want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func randomPairCode() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1000000))
	return fmt.Sprintf("%06d", n.Int64())
}

// validPrinterName rejects names that could only be an injection attempt.
func validPrinterName(name string) bool {
	if len(name) > maxPrinterName {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// handlePair implements the D07 consent flow: the first call shows a one-time code on this
// computer; the page must send that code back to receive its origin-bound token.
func (a *Agent) handlePair(w http.ResponseWriter, r *http.Request) {
	origin := requestOrigin(r)
	var req struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)

	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.pending[origin]
	if strings.TrimSpace(req.Code) == "" {
		p = &pendingPair{code: randomPairCode(), expires: time.Now().Add(pairCodeTTL)}
		a.pending[origin] = p
		a.announcePair(origin, p.code)
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "pending", "origin": origin, "message": "请输入本机打印代理显示的 6 位配对码"})
		return
	}
	if p == nil || time.Now().After(p.expires) {
		delete(a.pending, origin)
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "配对码已过期，请重新发起配对"})
		return
	}
	p.attempts++
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.Code)), []byte(p.code)) != 1 {
		if p.attempts >= maxPairAttempts {
			delete(a.pending, origin)
		}
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "配对码错误"})
		return
	}
	delete(a.pending, origin)
	tok := "iga_" + randomHex(16)
	a.cfg.AllowedOrigins[origin] = tok
	a.saveCfg()
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "origin": origin})
}

func (a *Agent) listPrinters() []PrinterInfo {
	names := a.backend.ListPrinters()
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]PrinterInfo, 0, len(names))
	for i, name := range names {
		out = append(out, PrinterInfo{Name: name, IsDefault: i == 0, Status: "ready", Calibration: a.cfg.Calibrations[name]})
	}
	return out
}

func (a *Agent) knownPrinter(name string) bool {
	for _, p := range a.backend.ListPrinters() {
		if p == name {
			return true
		}
	}
	return false
}

func (a *Agent) handlePrintPDF(w http.ResponseWriter, r *http.Request) {
	printer := r.URL.Query().Get("printer")
	copies := 1
	if c := r.URL.Query().Get("copies"); c != "" {
		n, err := strconv.Atoi(c)
		if err != nil || n < 1 || n > maxCopies {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("copies 必须为 1-%d 的整数", maxCopies)})
			return
		}
		copies = n
	}
	if printer != "" && (!validPrinterName(printer) || !a.knownPrinter(printer)) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "打印机不存在"})
		return
	}
	pdfBytes, err := io.ReadAll(io.LimitReader(r.Body, maxPDFBytes+1))
	if err != nil || len(pdfBytes) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "空 PDF 负载"})
		return
	}
	if len(pdfBytes) > maxPDFBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "PDF 超过 50 MB 上限"})
		return
	}
	if !strings.HasPrefix(string(pdfBytes[:min(len(pdfBytes), 5)]), "%PDF-") {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "负载不是 PDF 文件"})
		return
	}

	job := &PrintJob{
		ID: "job_" + randomHex(6), Printer: printer, Copies: copies, Status: "printing",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	a.mu.Lock()
	a.jobs[job.ID] = job
	a.jobIDs = append(a.jobIDs, job.ID)
	if len(a.jobIDs) > jobRetentionSize {
		delete(a.jobs, a.jobIDs[0])
		a.jobIDs = a.jobIDs[1:]
	}
	a.mu.Unlock()

	err = a.spoolAndSubmit(printer, copies, pdfBytes)
	a.mu.Lock()
	if err != nil {
		job.Status, job.Error = "failed", err.Error()
	} else {
		job.Status = "completed"
	}
	snapshot := *job
	a.mu.Unlock()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, snapshot)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (a *Agent) spoolAndSubmit(printer string, copies int, pdfBytes []byte) error {
	tmp, err := os.CreateTemp("", "inkgrid-print-*.pdf")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	_, werr := tmp.Write(pdfBytes)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("写入临时文件失败")
	}
	// The OS spooler reads the file asynchronously; remove it once it has surely been picked up.
	go func() {
		time.Sleep(30 * time.Second)
		_ = os.Remove(tmpPath)
	}()
	return a.backend.Submit(printer, copies, tmpPath)
}

func (a *Agent) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":   "ok",
			"agent":    "inkgrid-agent",
			"version":  agentVersion,
			"platform": runtime.GOOS + "/" + runtime.GOARCH,
			"paired":   a.authorized(r),
		})
	})
	mux.HandleFunc("POST /v1/pair", a.handlePair)
	mux.HandleFunc("GET /v1/printers", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"printers": a.listPrinters()})
	})
	mux.HandleFunc("PUT /v1/printers/{name}/calibration", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if !validPrinterName(name) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "打印机名称无效"})
			return
		}
		var cal Calibration
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&cal); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		a.mu.Lock()
		a.cfg.Calibrations[name] = cal
		a.saveCfg()
		a.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"printer": name, "calibration": cal})
	})
	mux.HandleFunc("POST /v1/print/pdf", a.handlePrintPDF)
	mux.HandleFunc("GET /v1/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.mu.RLock()
		job, ok := a.jobs[r.PathValue("id")]
		var snapshot PrintJob
		if ok {
			snapshot = *job
		}
		a.mu.RUnlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "job not found"})
			return
		}
		writeJSON(w, http.StatusOK, snapshot)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackHost(r.Host) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "仅接受本机回环地址访问"})
			return
		}
		// Any page may probe health and start pairing; everything else needs the origin's token,
		// so CORS is opened to exactly the paired origin and nothing else.
		public := r.URL.Path == "/v1/health" || r.URL.Path == "/v1/pair"
		if origin := r.Header.Get("Origin"); origin != "" {
			a.mu.RLock()
			_, paired := a.cfg.AllowedOrigins[origin]
			a.mu.RUnlock()
			if public || paired {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, "+tokenHeader)
				w.Header().Set("Access-Control-Allow-Private-Network", "true")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !public && !a.authorized(r) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "未配对或 " + tokenHeader + " 无效，请先完成本机配对"})
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// osPrinter drives the Windows spooler or CUPS. Untrusted values (file path, printer name) reach
// PowerShell only through environment variables and lp only as separate argv entries, so they are
// never parsed as code.
type osPrinter struct{}

func (osPrinter) ListPrinters() []string {
	var names []string
	if runtime.GOOS == "windows" {
		out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
			"Get-Printer | Select-Object -ExpandProperty Name | ConvertTo-Json -Compress").Output()
		if err != nil || len(out) == 0 {
			return nil
		}
		if json.Unmarshal(out, &names) != nil {
			var single string
			if json.Unmarshal(out, &single) == nil && single != "" {
				names = []string{single}
			}
		}
		return names
	}
	// macOS / Linux / 信创统信麒麟 CUPS
	out, err := exec.Command("lpstat", "-p").Output()
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && (fields[0] == "printer" || fields[0] == "打印机") {
			names = append(names, fields[1])
		}
	}
	return names
}

func (osPrinter) Submit(printer string, copies int, pdfPath string) error {
	return printCommand(runtime.GOOS, printer, copies, pdfPath).Run()
}

// windowsPrintScript reads its inputs from the environment; it contains no request data.
const windowsPrintScript = `if ($env:IG_PRINTER) { Start-Process -FilePath $env:IG_PDF -Verb PrintTo -ArgumentList ('"' + $env:IG_PRINTER + '"') -WindowStyle Hidden } else { Start-Process -FilePath $env:IG_PDF -Verb Print -WindowStyle Hidden }`

func printCommand(goos, printer string, copies int, pdfPath string) *exec.Cmd {
	if goos == "windows" {
		cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", windowsPrintScript)
		cmd.Env = append(os.Environ(), "IG_PDF="+pdfPath, "IG_PRINTER="+printer)
		return cmd
	}
	// macOS / Linux / 信创 CUPS 1:1 no-scaling silent print
	args := []string{"-n", strconv.Itoa(copies), "-o", "fit-to-page=false"}
	if printer != "" {
		args = append(args, "-d", printer)
	}
	args = append(args, pdfPath)
	return exec.Command("lp", args...)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:19527", "Local loopback listen address")
	flag.Parse()

	host, _, err := net.SplitHostPort(*addr)
	if err != nil || !isLoopbackHost(host) {
		log.Fatalf("inkgrid-agent must listen on a loopback address, got %q", *addr)
	}

	home, _ := os.UserHomeDir()
	ag := newAgent(filepath.Join(home, ".inkgrid-agent"), osPrinter{})

	fmt.Printf("  墨格本地静默打印代理 inkgrid-agent v%s 已启动 (%s)\n", agentVersion, *addr)
	fmt.Printf("  ➜  替代 Lodop · 跨平台零水印 · 本机回环监听 · 网页需配对后方可打印\n")
	srv := &http.Server{Addr: *addr, Handler: ag.handler(), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
