package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/peza-boi-incentive-compliance-tracker/internal/incentive"
)

func newTestServer(t *testing.T, path string) *Server {
	t.Helper()
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	s := NewServer(store, ui, "127.0.0.1:0")
	s.today = func() time.Time { return incentive.Day(2026, 2, 10) }
	return s
}

func call(t *testing.T, s *Server, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestDamagedDataFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"empty": "", "null": "null", "object": "{}", "cut": `{"format":"peza-boi-incentive-tracker-v1","sales":[`, "foreign": `{"format":"something-else"}`,
	} {
		p := filepath.Join(dir, name+".json")
		os.WriteFile(p, []byte(content), 0o600)
		if _, err := OpenStore(p); err == nil {
			t.Errorf("%s file opened", name)
		}
	}
}

func TestSavedDataSurvivesRestart(t *testing.T) {
	p := filepath.Join(t.TempDir(), "d.json")
	s := newTestServer(t, p)
	if code, out := call(t, s, "POST", "/api/sales", `{"month":"2025-12","export":"7,00,000","domestic":"3,00,000.00","note":""}`); code != 200 {
		t.Fatal(out)
	}
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
		t.Fatalf("data file mode %v", info.Mode().Perm())
	}
	s2 := newTestServer(t, p)
	_, st := call(t, s2, "GET", "/api/state?asOf=2026-01-15", "")
	sales := st["sales"].([]any)
	if len(sales) != 1 || sales[0].(map[string]any)["export"].(float64) != 70000000 {
		t.Fatalf("%v", sales)
	}
}

func TestMalformedAmountRefusedAtTheAPI(t *testing.T) {
	s := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	code, out := call(t, s, "POST", "/api/sales", `{"month":"2026-01","export":"1,00,00","domestic":"0"}`)
	if code != 400 || !strings.Contains(out["error"].(string), "1,00,00") {
		t.Fatal(code, out)
	}
	code, _ = call(t, s, "POST", "/api/sales", `{"month":"2026-03","export":"1","domestic":"0"}`)
	if code != 400 {
		t.Fatal("future month accepted")
	}
}

func TestParamTypedAsPercent(t *testing.T) {
	s := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	if code, out := call(t, s, "PUT", "/api/param", `{"key":"export_share_bp","value":"70.5%","confirmed":false}`); code != 200 {
		t.Fatal(out)
	}
	_, st := call(t, s, "GET", "/api/state", "")
	for _, p := range st["params"].([]any) {
		m := p.(map[string]any)
		if m["key"] == "export_share_bp" && m["value"].(float64) != 7050 {
			t.Fatal(m)
		}
	}
	if code, _ := call(t, s, "PUT", "/api/param", `{"key":"fine_first","value":"1,00,00","confirmed":true}`); code != 400 {
		t.Fatal("malformed fine accepted")
	}
}

func TestCrossSiteWritesAndForeignHostsRefused(t *testing.T) {
	s := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	req := httptest.NewRequest("POST", "http://127.0.0.1/api/sales", strings.NewReader(`{"month":"2026-01","export":"1","domestic":"1"}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatal(rec.Code)
	}
	req = httptest.NewRequest("GET", "http://evil.example/api/state", nil)
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatal(rec.Code)
	}
}

func TestFailedWriteLeavesMemoryUnchanged(t *testing.T) {
	s := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	call(t, s, "PUT", "/api/report", `{"name":"Q report","agency":"PEZA","frequency":"quarterly","firstPeriodStart":"2026-01-01","dueKind":"days-after","dueDays":30,"basis":"agreement"}`)
	if code, _ := call(t, s, "PUT", "/api/report", `{"name":"q-report","agency":"PEZA","frequency":"monthly","firstPeriodStart":"2026-01-01","dueKind":"days-after","dueDays":30,"basis":"x"}`); code != 400 {
		t.Fatal("look-alike report accepted")
	}
	_, st := call(t, s, "GET", "/api/state", "")
	if n := len(st["reports"].([]any)); n != 1 {
		t.Fatalf("%d reports", n)
	}
	if code, _ := call(t, s, "PUT", "/api/report", `{"name":"X","agency":"PEZA","bogus":1}`); code != 400 {
		t.Fatal("unknown field accepted")
	}
}

func TestStateOfEmptyTrackerIsDraftAndSaysNothingIsSetUp(t *testing.T) {
	s := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	_, st := call(t, s, "GET", "/api/state", "")
	sum := st["summary"].(map[string]any)
	if sum["draft"] != true || !strings.Contains(sum["reportNote"].(string), "No reports are set up") {
		t.Fatal(sum)
	}
	if code, _ := call(t, s, "GET", "/api/state?asOf=2026-02-30", ""); code != 400 {
		t.Fatal("impossible date accepted")
	}
}

// Review: label.check and .row3 set display, which beat the hidden attribute,
// so the "days after the period ends" rule showed for a one-time report and a
// "Confirmed" box showed for a tool setting; and the settings showed 70.00 and
// 100,000.00 with their unit only in a screen-reader label.
func TestUIShowsUnitsAndHonoursHidden(t *testing.T) {
	css, _ := webFiles.ReadFile("web/assets/app.css")
	js, _ := webFiles.ReadFile("web/assets/app.js")
	if !strings.Contains(string(css), "[hidden] { display: none !important; }") {
		t.Error("app.css lets a display rule show hidden fields")
	}
	if !strings.Contains(string(js), `el("span", "unit", unitText[p.unit])`) {
		t.Error("settings values are drawn without a visible unit")
	}
}

// Review: a file with the right format tag but damaged contents opened, and
// then every page load crashed.
func TestDamagedContentsRefusedAtStartUp(t *testing.T) {
	p := filepath.Join(t.TempDir(), "d.json")
	os.WriteFile(p, []byte(`{"format":"peza-boi-incentive-tracker-v1","params":{"export_share_bp":{"value":0,"confirmed":true}}}`), 0o600)
	if _, err := OpenStore(p); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("damaged file opened: %v", err)
	}
}
