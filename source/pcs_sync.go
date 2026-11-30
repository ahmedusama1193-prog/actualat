package main

// مزامنة PCS (قراية بس — البرنامج مابيكتبش أي حاجة على PCS)
// أحمد بيدخل اسم المستخدم وكلمة السر (وكود التحقق لو PCS طلبه) — كلمة السر مابتتحفظش.
// البرنامج بيسحب من كل المشاريع: الموارد، الـ Price Codes، الـ BOQ، الـ Actual Costs، الـ Indirect،
// حركات المخازن، وعقود الباطن — ويعمل منهم أمثلة تدريب لعقل التكويد + نسخة للتقارير.

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const pcsBase = "https://portal.project-control-solutions.com"

// سجل واحد من PCS (للتقارير وإعادة التكويد)
type pcsRec struct {
	Proj  string  `json:"p"`
	Table string  `json:"tb"`
	ID    string  `json:"id,omitempty"`
	Ref   string  `json:"ref,omitempty"` // كود المورد / الـ Price Code / رقم المرجع
	X     string  `json:"x"`
	U     string  `json:"u,omitempty"`
	Y     string  `json:"y,omitempty"`
	T     string  `json:"t,omitempty"`
	C     string  `json:"c,omitempty"`
	K     string  `json:"k,omitempty"` // Issue | Receipt (المخازن) / التصنيف (Actuals)
	N     float64 `json:"n,omitempty"` // عدد الحركات (المخازن)
	Amt   float64 `json:"a,omitempty"`
}

type pcsSnap struct {
	At       string    `json:"at"`
	User     string    `json:"user"`
	Projects []string  `json:"projects"`
	Recs     []*pcsRec `json:"recs"`
	Clean    bool      `json:"clean,omitempty"` // النسخة اللي جوه البرنامج: من غير مبالغ ولا IDs ولا أسماء شركات
}

func pcsRawPath() string { return filepath.Join(appDir(), "pcs_snapshot.json.gz") }

var pcs = struct {
	sync.Mutex
	client   *http.Client
	user     string
	loggedIn bool
	busy     bool
	step     string
	done     int
	total    int
	err      string
	last     string
	result   string
}{}

func pcsClient() *http.Client {
	if pcs.client == nil {
		jar, _ := cookiejar.New(nil)
		pcs.client = &http.Client{Jar: jar, Timeout: 120 * time.Second}
	}
	return pcs.client
}

// الـ cookies بتاعة PCS بنحتفظ بيها بنفسنا (حتى لو PCS عاملها على الدومين كله)
var pcsCookies = struct {
	sync.Mutex
	m map[string]string
}{m: map[string]string{}}

func pcsKeepCookies(resp *http.Response) {
	pcsCookies.Lock()
	defer pcsCookies.Unlock()
	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 || c.Value == "" {
			delete(pcsCookies.m, c.Name)
			continue
		}
		pcsCookies.m[c.Name] = c.Value
	}
}

// الرد ممكن ييجي مضغوط (gzip) حتى لو PCS مش كاتب كده في الـ headers — نفكه بنفسنا
func pcsBody(resp *http.Response) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(resp.Body, 512<<20))
	if err != nil {
		return nil, err
	}
	for i := 0; i < 2 && len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b; i++ {
		zr, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
		u, err := io.ReadAll(zr)
		zr.Close()
		if err != nil {
			return nil, err
		}
		b = u
	}
	return b, nil
}

// نفس اللي المتصفح بيبعته
func pcsHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36 Actualat/"+appVersion)
	req.Header.Set("Origin", pcsBase)
	req.Header.Set("Referer", pcsBase+"/projects")
	pcsCookies.Lock()
	var parts []string
	for k, v := range pcsCookies.m {
		parts = append(parts, k+"="+v)
	}
	pcsCookies.Unlock()
	if len(parts) > 0 {
		sort.Strings(parts)
		req.Header.Set("Cookie", strings.Join(parts, "; "))
	}
}

func pcsPost(path string, body interface{}) (map[string]interface{}, int, error) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", pcsBase+path, bytes.NewReader(b))
	pcsHeaders(req)
	req.Header.Set("Content-Type", "application/json")
	resp, err := pcsClient().Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	pcsKeepCookies(resp)
	var out map[string]interface{}
	if b, err := pcsBody(resp); err == nil {
		json.Unmarshal(b, &out)
	}
	return out, resp.StatusCode, nil
}

func pcsGet(path string, q url.Values) (map[string]interface{}, error) {
	u := pcsBase + path
	if q != nil {
		u += "?" + q.Encode()
	}
	req, _ := http.NewRequest("GET", u, nil)
	pcsHeaders(req)
	resp, err := pcsClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	pcsKeepCookies(resp)
	if resp.StatusCode == 401 {
		return nil, errors.New("انتهت الجلسة على PCS — ادخل تاني")
	}
	b, err := pcsBody(resp)
	if err != nil {
		return nil, fmt.Errorf("مقدرتش أقرا رد PCS على %s: %v", path, err)
	}
	if resp.StatusCode != 200 {
		if len(b) > 300 {
			b = b[:300]
		}
		return nil, fmt.Errorf("PCS رد بـ %d على %s: %s", resp.StatusCode, path, strings.TrimSpace(string(b)))
	}
	var out map[string]interface{}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("رد PCS على %s مش JSON: %v", path, err)
	}
	return out, nil
}

func pcsErrMsg(m map[string]interface{}, def string) string {
	if m != nil {
		if s, ok := m["error"].(string); ok && s != "" {
			return s
		}
	}
	return def
}

// تسجيل الدخول: بيرجّع challenge لو PCS طالب كود تحقق
func pcsLogin(user, pass string) (string, error) {
	pcs.Lock()
	pcs.client = nil
	pcs.loggedIn = false
	pcs.Unlock()
	pcsCookies.Lock()
	pcsCookies.m = map[string]string{}
	pcsCookies.Unlock()
	m, st, err := pcsPost("/api/auth/login", map[string]string{"username": user, "password": pass})
	if err != nil {
		return "", fmt.Errorf("مش قادر أوصل لـ PCS: %v", err)
	}
	if st != 200 {
		msg := pcsErrMsg(m, "")
		if msg == "" || msg == "Login failed" {
			msg = "PCS رفض الدخول — اسم المستخدم أو كلمة السر غلط (اتأكد إن الكيبورد إنجليزي و Caps Lock مقفول)"
		}
		return "", errors.New(msg)
	}
	if d, ok := m["data"].(map[string]interface{}); ok {
		if mfa, _ := d["mfa_required"].(bool); mfa {
			ch, _ := d["challenge"].(string)
			pcs.Lock()
			pcs.user = user
			pcs.Unlock()
			return ch, nil
		}
	}
	if err := pcsCheckSession(); err != nil {
		return "", err
	}
	pcs.Lock()
	pcs.user, pcs.loggedIn = user, true
	pcs.Unlock()
	return "", nil
}

// اتأكد إن PCS شايفنا داخلين فعلاً
func pcsCheckSession() error {
	if _, err := pcsGet("/api/auth/me", nil); err != nil {
		return fmt.Errorf("PCS قبل الدخول بس مش شايف الجلسة (%v) — ابعت الرسالة دي لـ Claude", err)
	}
	return nil
}

func pcsMFA(challenge, code string) error {
	m, st, err := pcsPost("/api/auth/mfa/verify", map[string]string{"challenge": challenge, "code": code})
	if err != nil {
		return fmt.Errorf("مش قادر أوصل لـ PCS: %v", err)
	}
	if st != 200 {
		return errors.New(pcsErrMsg(m, "كود التحقق غلط"))
	}
	if err := pcsCheckSession(); err != nil {
		return err
	}
	pcs.Lock()
	pcs.loggedIn = true
	pcs.Unlock()
	return nil
}

func sv(m map[string]interface{}, k string) string {
	switch v := m[k].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		if v == math.Trunc(v) {
			return fmt.Sprintf("%.0f", v)
		}
		return fmt.Sprintf("%g", v)
	case bool:
		if v {
			return "true"
		}
	}
	return ""
}

func fv(m map[string]interface{}, k string) float64 {
	switch v := m[k].(type) {
	case float64:
		return v
	case string:
		var f float64
		fmt.Sscanf(v, "%g", &f)
		return f
	}
	return 0
}

func pcsTable(table, pid string) ([]map[string]interface{}, error) {
	var all []map[string]interface{}
	for page := 1; page < 200; page++ {
		q := url.Values{"table": {table}, "project_id": {pid}, "page": {fmt.Sprint(page)}, "pageSize": {"5000"}}
		m, err := pcsGet("/api/data", q)
		if err != nil {
			return all, err
		}
		arr, _ := m["data"].([]interface{})
		for _, x := range arr {
			if r, ok := x.(map[string]interface{}); ok {
				all = append(all, r)
			}
		}
		if len(arr) < 5000 {
			break
		}
	}
	return all, nil
}

var reClaimHead = regexp.MustCompile(`^Subcontractor Claim #\d+\s*[—-]\s*`)

// المزامنة نفسها (في الخلفية)
func pcsSyncRun() {
	setStep := func(s string, d, t int) {
		pcs.Lock()
		pcs.step, pcs.done, pcs.total = s, d, t
		pcs.Unlock()
	}
	fail := func(e error) {
		pcs.Lock()
		pcs.err, pcs.busy = e.Error(), false
		pcs.Unlock()
	}
	setStep("قايمة المشاريع", 0, 1)
	pm, err := pcsGet("/api/projects", nil)
	if err != nil {
		fail(err)
		return
	}
	arr, _ := pm["data"].([]interface{})
	type proj struct{ id, name string }
	var ps []proj
	for _, x := range arr {
		if r, ok := x.(map[string]interface{}); ok {
			ps = append(ps, proj{sv(r, "id"), sv(r, "name")})
		}
	}
	snap := &pcsSnap{At: time.Now().Format("2006-01-02 15:04"), User: pcs.user}
	tables := []string{"resource_list", "price_list", "boq", "actual_costs", "indirect_budget_items", "subcontractors", "subcontracts", "warehouse_transactions"}
	if len(ps) == 0 {
		fail(errors.New("PCS رجّع قايمة مشاريع فاضية لحسابك"))
		return
	}
	total := len(ps) * len(tables)
	done := 0
	var firstErr error
	rowsN := 0
	for _, p := range ps {
		snap.Projects = append(snap.Projects, p.name)
		data := map[string][]map[string]interface{}{}
		for _, t := range tables {
			setStep(p.name+" · "+t, done, total)
			rows, err := pcsTable(t, p.id)
			if err != nil && len(rows) == 0 {
				if strings.Contains(err.Error(), "الجلسة") {
					fail(err)
					return
				}
				if firstErr == nil {
					firstErr = err
				}
			}
			rowsN += len(rows)
			data[t] = rows
			done++
		}
		snap.Recs = append(snap.Recs, pcsRecords(p.name, data)...)
	}
	if len(snap.Recs) == 0 {
		msg := "PCS ماجابش ولا سجل"
		if firstErr != nil {
			msg += " — " + firstErr.Error()
		}
		fail(errors.New(msg + " (البيانات القديمة زي ما هي)"))
		return
	}
	setStep("حفظ وتدريب", total, total)
	if err := savePCSSnap(snap); err != nil {
		fail(err)
		return
	}
	brainTrainNow()
	pcs.Lock()
	pcs.busy, pcs.err, pcs.last = false, "", snap.At
	pcs.result = fmt.Sprintf("اتسحب %d سجل من %d مشروع", len(snap.Recs), len(ps))
	pcs.Unlock()
}

func savePCSSnap(s *pcsSnap) error {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if err := json.NewEncoder(zw).Encode(s); err != nil {
		return err
	}
	zw.Close()
	os.MkdirAll(appDir(), 0o755)
	return os.WriteFile(pcsRawPath(), buf.Bytes(), 0o644)
}

func loadPCSSnap() *pcsSnap {
	b, err := os.ReadFile(pcsRawPath())
	if err != nil {
		return nil
	}
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	defer zr.Close()
	var s pcsSnap
	if json.NewDecoder(zr).Decode(&s) != nil {
		return nil
	}
	return &s
}

// جداول المشروع -> سجلات
func pcsRecords(pn string, d map[string][]map[string]interface{}) []*pcsRec {
	var out []*pcsRec
	clean := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	byID := map[string]map[string]interface{}{}
	for _, r := range d["resource_list"] {
		byID[sv(r, "id")] = r
		x := clean(sv(r, "name"))
		if x == "" {
			x = clean(sv(r, "description"))
		}
		out = append(out, &pcsRec{Proj: pn, Table: "resource_list", ID: sv(r, "id"), Ref: sv(r, "code"), X: x, U: sv(r, "unit"), Y: sv(r, "resource_type"), C: sv(r, "cost_code")})
	}
	for _, r := range d["price_list"] {
		out = append(out, &pcsRec{Proj: pn, Table: "price_list", ID: sv(r, "id"), Ref: sv(r, "code"), X: clean(sv(r, "description")), U: sv(r, "unit"), Y: sv(r, "category"), T: sv(r, "task_code")})
	}
	for _, r := range d["boq"] {
		if sv(r, "is_header") == "true" || sv(r, "is_sheet_separator") == "true" {
			continue
		}
		out = append(out, &pcsRec{Proj: pn, Table: "boq", ID: sv(r, "id"), Ref: sv(r, "item_no"), X: clean(sv(r, "description")), U: sv(r, "unit"), Y: sv(r, "sheet_name"), T: sv(r, "task_code")})
	}
	for _, r := range d["actual_costs"] {
		out = append(out, &pcsRec{Proj: pn, Table: "actual_costs", ID: sv(r, "id"), Ref: sv(r, "reference_no"), X: clean(sv(r, "description")), Y: sv(r, "credit_account"), K: sv(r, "category"), T: sv(r, "task_code"), C: sv(r, "cost_code"), Amt: fv(r, "amount")})
	}
	for _, r := range d["indirect_budget_items"] {
		out = append(out, &pcsRec{Proj: pn, Table: "indirect_budget_items", ID: sv(r, "id"), X: clean(sv(r, "item_name")), Y: sv(r, "category"), T: sv(r, "task_code"), C: sv(r, "cost_code")})
	}
	subs := map[string]map[string]interface{}{}
	for _, r := range d["subcontractors"] {
		subs[sv(r, "id")] = r
	}
	for _, r := range d["subcontracts"] {
		s := subs[sv(r, "subcontractor_id")]
		x := clean(sv(r, "trade_package"))
		if s != nil {
			x = clean(x + " " + sv(s, "company_name") + " " + sv(s, "trade"))
		}
		out = append(out, &pcsRec{Proj: pn, Table: "subcontracts", ID: sv(r, "id"), Ref: sv(r, "contract_no"), X: x, T: sv(r, "task_code")})
	}
	// حركات المخازن: تجميع لكل صنف + نوع الحركة + الأكواد
	type wk struct{ res, kind, t, c string }
	agg := map[wk]*pcsRec{}
	var keys []wk
	for _, r := range d["warehouse_transactions"] {
		k := wk{sv(r, "resource_id"), sv(r, "transaction_type"), sv(r, "task_code"), sv(r, "cost_code")}
		a := agg[k]
		if a == nil {
			rr := byID[k.res]
			x, u, y, ref := "", "", "", ""
			if rr != nil {
				x, u, y, ref = clean(sv(rr, "name")), sv(rr, "unit"), sv(rr, "resource_type"), sv(rr, "code")
				if x == "" {
					x = clean(sv(rr, "description"))
				}
			}
			if x == "" {
				continue
			}
			a = &pcsRec{Proj: pn, Table: "warehouse_transactions", ID: k.res, Ref: ref, X: x, U: u, Y: y, K: k.kind, T: k.t, C: k.c}
			agg[k] = a
			keys = append(keys, k)
		}
		a.N++
		a.Amt += fv(r, "qty") * fv(r, "unit_cost")
	}
	for _, k := range keys {
		out = append(out, agg[k])
	}
	return out
}

// سجلات PCS -> أمثلة تدريب (نفس منطق الكوربس اللي جوه البرنامج)
func pcsCorpus(s *pcsSnap) *brCorpus {
	type key struct{ f, x, t, c, u, y string }
	agg := map[key]*brEx{}
	var order []key
	put := func(f string, r *pcsRec, x, t, c string, w float64) {
		if x == "" || (t == "" && c == "") {
			return
		}
		k := key{f, x, t, c, r.U, r.Y}
		e := agg[k]
		if e == nil {
			e = &brEx{F: f, X: x, T: t, C: c, U: r.U, Y: r.Y, S: "pcs"}
			agg[k] = e
			order = append(order, k)
		}
		e.W += w
		if !strings.Contains(","+e.P+",", ","+r.Proj+",") {
			if e.P != "" {
				e.P += ","
			}
			e.P += r.Proj
		}
	}
	// المرسى: الصرف فيه بياخد Cost الصنف نفسه — باقي المشاريع الصرف Cost حسب البند فمش مرجع
	marsaLike := pcsIssueMatchesMaterial(s)
	for _, r0 := range s.Recs {
		// لو المكتبة اتغيرت بعد المزامنة دي: الأكواد تتنقل للجديدة
		r := r0
		if t, c := mapCodeSince(r0.T, true, s.At), mapCodeSince(r0.C, false, s.At); t != r0.T || c != r0.C {
			cp := *r0
			cp.T, cp.C = t, c
			r = &cp
		}
		switch r.Table {
		case "resource_list":
			put("mat", r, r.X, "", r.C, 1)
		case "price_list", "boq":
			put("boq", r, r.X, r.T, "", 1)
		case "indirect_budget_items":
			put("ind", r, r.X, r.T, r.C, 1)
		case "actual_costs":
			if r.K == "Subcontractor Claim" {
				put("sub", r, reClaimHead.ReplaceAllString(r.X, ""), r.T, r.C, 1)
			} else {
				put("act", r, r.X, r.T, r.C, 1)
			}
		case "warehouse_transactions":
			w := 1 + math.Log(math.Max(r.N, 1))
			if r.K == "Receipt" {
				put("mat", r, r.X, "", r.C, w)
			} else if r.K == "Issue" {
				put("store", r, r.X, r.T, "", w)
				if marsaLike[r.Proj] {
					put("mat", r, r.X, "", r.C, 0.5)
				}
			}
		}
	}
	c := &brCorpus{Source: "PCS (مزامنة " + s.At + ")", At: s.At}
	for _, k := range order {
		e := agg[k]
		e.W = math.Round(e.W*1000) / 1000
		c.Ex = append(c.Ex, e)
	}
	c.N = len(c.Ex)
	return c
}

// المشاريع اللي Cost الصرف فيها بيطابق Cost الصنف في مكتبة الموارد (≥ 85%)
func pcsIssueMatchesMaterial(s *pcsSnap) map[string]bool {
	lib := map[string]string{}
	for _, r := range s.Recs {
		if (r.Table == "resource_list" || (r.Table == "warehouse_transactions" && r.K == "Receipt")) && r.C != "" {
			lib[r.Proj+"|"+brNorm(r.X)] = r.C
		}
	}
	ok, n := map[string]float64{}, map[string]float64{}
	for _, r := range s.Recs {
		if r.Table == "warehouse_transactions" && r.K == "Issue" && r.C != "" {
			if c, has := lib[r.Proj+"|"+brNorm(r.X)]; has {
				n[r.Proj] += r.N
				if c == r.C {
					ok[r.Proj] += r.N
				}
			}
		}
	}
	out := map[string]bool{}
	for p, v := range n {
		out[p] = v >= 20 && ok[p]/v >= 0.85
	}
	return out
}

// ------------------------------------------------------------------ تقرير جودة التكويد في PCS

type pcsQuality struct {
	Missing   []*pcsRec // سجلات من غير كود
	Conflicts []pcsConflict
}

type pcsConflict struct {
	Proj, X, Kind  string
	Codes          []string // الأكواد اللي اتكوّد بيها نفس الصنف
	Counts         []float64
	Material, Used string // Cost الصنف في مكتبة الموارد / Cost اللي اتصرف بيه
	N              float64
}

func pcsCheck(s *pcsSnap) *pcsQuality {
	q := &pcsQuality{}
	lib := map[string]string{}
	for _, r := range s.Recs {
		if r.Table == "resource_list" && r.C != "" {
			lib[r.Proj+"|"+brNorm(r.X)] = r.C
		}
	}
	issue := map[string]map[string]float64{}
	names := map[string]*pcsRec{}
	for _, r := range s.Recs {
		switch r.Table {
		case "resource_list":
			if r.C == "" {
				q.Missing = append(q.Missing, r)
			}
		case "price_list", "boq", "subcontracts":
			if r.T == "" {
				q.Missing = append(q.Missing, r)
			}
		case "actual_costs", "indirect_budget_items":
			if r.T == "" || r.C == "" {
				q.Missing = append(q.Missing, r)
			}
		case "warehouse_transactions":
			if r.K == "Issue" && r.C != "" {
				k := r.Proj + "|" + brNorm(r.X)
				if issue[k] == nil {
					issue[k] = map[string]float64{}
					names[k] = r
				}
				issue[k][r.C] += r.N
			}
		}
	}
	for k, m := range issue {
		mat := lib[k]
		var codes []string
		var tot float64
		for c, n := range m {
			codes = append(codes, c)
			tot += n
		}
		if mat == "" && len(codes) < 2 {
			continue
		}
		bad := 0.0
		for c, n := range m {
			if mat != "" && c != mat {
				bad += n
			}
		}
		if mat != "" && bad == 0 {
			continue
		}
		sort.Slice(codes, func(i, j int) bool { return m[codes[i]] > m[codes[j]] })
		r := names[k]
		cf := pcsConflict{Proj: r.Proj, X: r.X, Kind: "صرف", Codes: codes, Material: mat, N: tot}
		for _, c := range codes {
			cf.Counts = append(cf.Counts, m[c])
		}
		if len(codes) > 0 {
			cf.Used = codes[0]
		}
		q.Conflicts = append(q.Conflicts, cf)
	}
	sort.Slice(q.Conflicts, func(i, j int) bool { return q.Conflicts[i].N > q.Conflicts[j].N })
	return q
}

// اسم الرأس المناسب لسجل PCS (Task, Cost)
func pcsHeads(r *pcsRec) (string, string) {
	switch r.Table {
	case "resource_list":
		return "", "mat:c"
	case "price_list", "boq":
		return "boq:t", ""
	case "subcontracts":
		return "sub:t", ""
	case "indirect_budget_items":
		return "ind:t", "ind:c"
	case "actual_costs":
		if r.K == "Subcontractor Claim" {
			return "sub:t", "sub:c"
		}
		return "act:t", "act:c"
	case "warehouse_transactions":
		return "store:t", "mat:c"
	}
	return "", ""
}

var pcsTableAR = map[string]string{
	"resource_list": "مكتبة الموارد", "price_list": "Price Codes", "boq": "BOQ", "actual_costs": "Actual Costs",
	"indirect_budget_items": "Indirect", "subcontracts": "عقود الباطن", "warehouse_transactions": "حركات المخازن",
}
