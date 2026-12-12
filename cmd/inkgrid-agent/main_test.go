package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type fakePrinter struct {
	mu        sync.Mutex
	submitted []string
}

func (f *fakePrinter) ListPrinters() []string { return []string{"Epson LQ-630K"} }

func (f *fakePrinter) Submit(printer string, copies int, pdfPath string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.submitted = append(f.submitted, printer)
	return nil
}

func newTestAgent(t *testing.T) (*Agent, *fakePrinter, *httptest.Server, *string) {
	t.Helper()
	fp := &fakePrinter{}
	ag := newAgent(t.TempDir(), fp)
	var lastCode string
	ag.announcePair = func(origin, code string) { lastCode = code }
	ts := httptest.NewServer(ag.handler())
	t.Cleanup(ts.Close)
	return ag, fp, ts, &lastCode
}

func call(t *testing.T, method, url string, hdr map[string]string, body []byte) (*http.Response, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, bytes.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp, out
}

var pdf = []byte("%PDF-1.4\n%fake\n")

func TestAgentRefusesUnpairedWebPages(t *testing.T) {
	_, fp, ts, _ := newTestAgent(t)
	evil := map[string]string{"Origin": "https://evil.example"}

	resp, _ := call(t, http.MethodPost, ts.URL+"/v1/print/pdf", evil, pdf)
	if resp.StatusCode != http.StatusForbidden || len(fp.submitted) != 0 {
		t.Fatalf("unpaired page printed: status %d, jobs %v", resp.StatusCode, fp.submitted)
	}
	if resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("CORS must not be granted to an unpaired origin")
	}
	// Pairing without the code shown on this computer issues no token.
	resp, body := call(t, http.MethodPost, ts.URL+"/v1/pair", evil, nil)
	if resp.StatusCode != http.StatusAccepted || body["token"] != nil {
		t.Fatalf("pairing must wait for local consent, got %d %v", resp.StatusCode, body)
	}
	resp, _ = call(t, http.MethodPost, ts.URL+"/v1/pair", evil, []byte(`{"code":"000000"}`))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong pairing code accepted: %d", resp.StatusCode)
	}
}

func TestAgentRejectsDNSRebinding(t *testing.T) {
	_, _, ts, _ := newTestAgent(t)
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/health", nil)
	req.Host = "attacker.example:19527"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-loopback Host must be rejected, got %d", resp.StatusCode)
	}
}

func TestAgentPairedOriginPrintsToKnownPrinterOnly(t *testing.T) {
	_, fp, ts, code := newTestAgent(t)
	origin := map[string]string{"Origin": "https://erp.acme.cn"}
	call(t, http.MethodPost, ts.URL+"/v1/pair", origin, nil)
	resp, body := call(t, http.MethodPost, ts.URL+"/v1/pair", origin, []byte(`{"code":"`+*code+`"}`))
	tok, _ := body["token"].(string)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(tok, "iga_") {
		t.Fatalf("pairing with the local code failed: %d %v", resp.StatusCode, body)
	}
	auth := map[string]string{"Origin": "https://erp.acme.cn", tokenHeader: tok}

	// The token is bound to its origin.
	resp, _ = call(t, http.MethodPost, ts.URL+"/v1/print/pdf", map[string]string{"Origin": "https://evil.example", tokenHeader: tok}, pdf)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("token replayed from another origin: %d", resp.StatusCode)
	}
	resp, _ = call(t, http.MethodPost, ts.URL+"/v1/print/pdf?printer="+`%24(calc.exe)`, auth, pdf)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown printer name must be rejected, got %d", resp.StatusCode)
	}
	resp, _ = call(t, http.MethodPost, ts.URL+"/v1/print/pdf?printer=Epson+LQ-630K&copies=2", auth, pdf)
	if resp.StatusCode != http.StatusOK || len(fp.submitted) != 1 || fp.submitted[0] != "Epson LQ-630K" {
		t.Fatalf("paired print failed: %d %v", resp.StatusCode, fp.submitted)
	}
}

func TestWindowsPrintCommandKeepsPrinterOutOfScript(t *testing.T) {
	printer := `$(Start-Process calc)`
	cmd := printCommand("windows", printer, 1, `C:\Temp\a.pdf`)
	for _, arg := range cmd.Args {
		if strings.Contains(arg, printer) || strings.Contains(arg, `C:\Temp\a.pdf`) {
			t.Fatalf("request data interpolated into PowerShell command line: %q", arg)
		}
	}
	found := false
	for _, kv := range cmd.Env {
		found = found || kv == "IG_PRINTER="+printer
	}
	if !found {
		t.Fatal("printer name must reach PowerShell through the environment")
	}
}
