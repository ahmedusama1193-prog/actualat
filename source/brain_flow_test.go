package main

// اختبار الشغل كله: السيرفر + العقل + التكويد في الأقسام + تغيير المكتبة + التقرير
// BRAIN_FLOW=1 go test -run TestBrainFlow -v

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func TestBrainFlow(t *testing.T) {
	if os.Getenv("BRAIN_FLOW") == "" {
		t.Skip("BRAIN_FLOW=1")
	}
	dir := t.TempDir()
	os.Setenv("ACTUALAT_DIR", dir)
	base, err := startServerOn("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	base = strings.TrimRight(base, "/")
	if i := strings.Index(base, "/welcome"); i > 0 {
		base = base[:i]
	}
	// السيرفر عليه تسجيل دخول؟ نستخدم الـ functions مباشرة للتكويد، والـ HTTP للـ API
	t0 := time.Now()
	for !brainReady() && time.Since(t0) < 90*time.Second {
		time.Sleep(300 * time.Millisecond)
	}
	if !brainReady() {
		t.Fatal("العقل ماتدرّبش")
	}
	fmt.Println("trained in", time.Since(t0).Round(time.Millisecond))
	brMu.RLock()
	for _, h := range brCur.heads {
		fmt.Printf("  %-8s acc=%.1f%% top3=%.1f%% high=%.0f%% highAcc=%.1f%% train=%d test=%d\n", h.ID, h.Acc*100, h.Top3*100, h.High*100, h.HighAcc*100, h.Train, h.Test)
	}
	brMu.RUnlock()
	cl, _ := loadCodeListsCached()
	show := func(head, text string) {
		p := brainPredict(head, text, "", "")
		if len(p) == 0 {
			fmt.Printf("  %-7s %-45s -> (none)\n", head, text)
			return
		}
		lab := ""
		if strings.HasSuffix(head, ":t") {
			lab = codeLabel(cl.byT[p[0].Code])
		} else {
			lab = codeLabel(cl.byC[p[0].Code])
		}
		fmt.Printf("  %-7s %-45s -> %s %3.0f%% %s  [%s]\n", head, text, p[0].Code, p[0].P*100, trimTo(lab, 45), p[0].Src)
	}
	fmt.Println("--- أمثلة جديدة (مش من PCS)")
	show("mat:c", "سلك نحاس معزول 6 مم احمر")
	show("mat:c", "شيكارة اسمنت بورتلاندي مقاوم")
	show("mat:c", "بلاط بورسلين 60*60 مطفي")
	show("mat:c", "ماسورة صرف upvc 4 بوصة")
	show("mat:c", "دهان بلاستيك جوتن ابيض")
	show("store:t", "سلك نحاس معزول 6 مم احمر")
	show("store:t", "بلاط بورسلين 60*60 مطفي")
	show("boq:t", "توريد وتركيب بلاط بورسلين للأرضيات مقاس 60*60")
	show("boq:t", "أعمال الخرسانة المسلحة للأسقف")
	show("sub:t", "مستخلص أعمال اللياسة الداخلية - مؤسسة النور")
	show("sub:c", "مستخلص أعمال اللياسة الداخلية - مؤسسة النور")
	show("act:t", "ايجار سكن عمال")
	show("act:c", "ايجار سكن عمال")
	// المستودعات: الكود اللي بيطلع من autoCoder
	s := &storeState{cl: cl}
	a := s.newAutoCoder()
	for _, n := range []string{"سلك نحاس معزول 6 مم احمر", "كوع pvc 4 بوصة", "خوذة سلامة"} {
		x := &sRow{Name: n}
		x.key = resKey(x)
		tp, cp := a.code(x)
		fmt.Printf("  store-engine %-30s -> %s / %s (%s)\n", n, tp.Code, cp.Code, tp.Src)
	}
	// IPC
	tp := cl.suggestTask("أعمال الدهانات الداخلية", "", "دهانات")
	cp := cl.suggestCost(tp.Code, costKey("أعمال الدهانات الداخلية", "دهانات", ""), "أعمال الدهانات الداخلية دهانات")
	fmt.Printf("  ipc-engine دهانات -> %s / %s (%s)\n", tp.Code, cp.Code, tp.Src)

	// تعليم + إعادة تدريب
	if err := brainTeach("mat", "مادة سحرية تجريبية", "", "1-004-003", "", ""); err != nil {
		t.Fatal(err)
	}
	brainTrainNow()
	if c, _ := brainBest("mat:c", "مادة سحرية تجريبية", "", ""); c != "1-004-003" {
		t.Fatalf("التعليم ماتحفظش: %s", c)
	}
	fmt.Println("  teach OK")

	// تغيير المكتبة: نشيل 1-002-006 (أسمنت ورمل) ونخلي 1-004-003 (دهانات) يتغير معناه، ونضيف كود جديد
	smem.mu.Lock()
	smem.Codes["n:اسمنت تجربة"] = [2]string{"1-003-001", "1-002-006"}
	smem.mu.Unlock()
	saveStoreMem()
	mk := func(src []byte, edit func(rows [][]string) [][]string) []byte {
		f, _ := excelize.OpenReader(bytes.NewReader(src))
		sh := f.GetSheetList()[0]
		rows, _ := f.GetRows(sh)
		rows = edit(rows)
		nf := excelize.NewFile()
		for i, r := range rows {
			for j, v := range r {
				c, _ := excelize.CoordinatesToCellName(j+1, i+1)
				nf.SetCellValue("Sheet1", c, v)
			}
		}
		b, _ := nf.WriteToBuffer()
		return b.Bytes()
	}
	newCost := mk(embCost, func(rows [][]string) [][]string {
		var out [][]string
		for i, r := range rows {
			if i > 0 && len(r) > 3 && r[3] == "1-002-006" {
				continue
			}
			if i > 0 && len(r) > 5 && r[3] == "1-004-003" {
				r = append([]string{}, r...)
				r[4], r[5] = "Glass Facade Panels", "ألواح واجهات زجاجية"
			}
			out = append(out, r)
		}
		rowOf := func(code string) []string {
			for _, r := range rows {
				if len(r) > 3 && r[3] == code {
					return append([]string{}, r...)
				}
			}
			return append([]string{}, rows[1]...)
		}
		nr := rowOf("1-002-006")
		nr[3], nr[4], nr[5] = "1-002-013", "Cement, Sand & Mortar Supply", "توريد أسمنت ورمل ومونة"
		out = append(out, nr)
		nr2 := rowOf("1-004-003")
		nr2[3], nr2[4], nr2[5] = "1-004-017", "Paints, Primers & Putty Supply", "توريد دهانات وبرايمر ومعجون"
		out = append(out, nr2)
		return out
	})
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("cost", "Cost_Codes.xlsx")
	fw.Write(newCost)
	mw.Close()
	req := httptestReq("POST", "/api/library/upload", &body, mw.FormDataContentType())
	rec := doReq(req)
	var up map[string]interface{}
	json.Unmarshal(rec, &up)
	if up["error"] != nil {
		t.Fatal(up["error"])
	}
	fmt.Println("  library diff:", up["costSum"])
	for _, x := range up["cost"].([]interface{}) {
		m := x.(map[string]interface{})
		if m["kind"] == "removed" || m["kind"] == "changed" {
			fmt.Printf("    %s %-8s -> %v (%.0f%%) items=%v  %v\n", m["code"], m["kind"], m["to"], toF(m["conf"])*100, m["items"], m["toLabel"])
		}
	}
	ab, _ := json.Marshal(map[string]interface{}{"cost": map[string]string{}})
	rec = doReq(httptestReq("POST", "/api/library/apply", bytes.NewReader(ab), "application/json"))
	fmt.Println("  apply:", string(rec))
	smem.mu.Lock()
	got := smem.Codes["n:اسمنت تجربة"]
	smem.mu.Unlock()
	fmt.Println("  memory after apply:", got)
	if got[1] == "1-002-006" {
		t.Fatal("الذاكرة ماتنقلتش")
	}
	for {
		brMu.RLock()
		busy := brTraining
		brMu.RUnlock()
		if !busy {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	brainTrainNow()
	if c, _ := brainBest("mat:c", "شيكارة اسمنت بورتلاندي", "", ""); c == "1-002-006" {
		t.Fatal("لسه بيطلع كود اتشال")
	} else {
		fmt.Println("  after lib change, اسمنت ->", c)
	}
	// التقرير
	rec = doReq(httptestReq("POST", "/api/pcs/report", bytes.NewReader([]byte("{}")), "application/json"))
	var rp map[string]interface{}
	json.Unmarshal(rec, &rp)
	fmt.Println("  report:", rp)
	if rp["path"] == nil {
		t.Fatal("التقرير ماطلعش")
	}
	rf, err := excelize.OpenFile(rp["path"].(string))
	if err != nil {
		t.Fatal(err)
	}
	for _, sh := range rf.GetSheetList() {
		rows, _ := rf.GetRows(sh)
		fmt.Printf("    sheet %-22s rows=%d\n", sh, len(rows))
		for i := 1; i < len(rows) && i < 3; i++ {
			fmt.Printf("      %v\n", rows[i])
		}
	}
	_ = filepath.Join
	_ = io.EOF
}

func toF(v interface{}) float64 { f, _ := v.(float64); return f }

// طلبات مباشرة على الـ mux من غير شبكة (التسجيل مش مطلوب في الاختبار)
var testMux *http.ServeMux

func httptestReq(method, path string, body io.Reader, ct string) *http.Request {
	r, _ := http.NewRequest(method, path, body)
	r.Header.Set("Content-Type", ct)
	return r
}

type recW struct {
	h    http.Header
	b    bytes.Buffer
	code int
}

func (r *recW) Header() http.Header         { return r.h }
func (r *recW) Write(b []byte) (int, error) { return r.b.Write(b) }
func (r *recW) WriteHeader(c int)           { r.code = c }

func doReq(r *http.Request) []byte {
	if testMux == nil {
		testMux = http.NewServeMux()
		testMux.HandleFunc("/api/library/upload", bSafe(hLibUpload))
		testMux.HandleFunc("/api/library/apply", bSafe(hLibApply))
		testMux.HandleFunc("/api/pcs/report", bSafe(hPCSReport))
	}
	w := &recW{h: http.Header{}}
	testMux.ServeHTTP(w, r)
	return w.b.Bytes()
}
