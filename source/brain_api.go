package main

// صفحة «عقل التكويد»: الحالة والدقة، جرّب، علّم البرنامج، مزامنة PCS، مكتبة الأكواد، تقرير أكواد PCS

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

func bJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func bErr(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(400)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func bSafe(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if e := recover(); e != nil {
				bErr(w, fmt.Sprint("حصل خطأ: ", e))
			}
		}()
		h(w, r)
	}
}

func hBrainStatus(w http.ResponseWriter, r *http.Request) {
	brMu.RLock()
	st, training := brCur, brTraining
	brMu.RUnlock()
	cl, src := loadCodeListsCached()
	out := map[string]interface{}{"ready": st != nil, "training": training, "library": src,
		"taskCodes": len(cl.Task), "costCodes": len(cl.Cost)}
	if st != nil {
		out["heads"] = st.heads
		out["at"] = st.at.Format("2006-01-02 15:04")
		out["took"] = st.took.Round(100 * time.Millisecond).String()
		out["pcs"] = st.nPCS
		out["memory"] = st.nMem
		out["user"] = st.nUser
		out["source"] = st.source
	}
	pcs.Lock()
	out["pcsLogged"] = pcs.loggedIn
	out["pcsUser"] = pcs.user
	out["pcsBusy"] = pcs.busy
	out["pcsStep"] = pcs.step
	out["pcsDone"], out["pcsTotal"] = pcs.done, pcs.total
	out["pcsErr"] = pcs.err
	out["pcsResult"] = pcs.result
	pcs.Unlock()
	s := curPCSSnap()
	out["snapAt"] = s.At
	out["snapRecs"] = len(s.Recs)
	out["snapProjects"] = s.Projects
	out["snapEmbedded"] = s == embeddedSnap()
	libMaps.Lock()
	out["libChanges"] = len(libMaps.list)
	libMaps.Unlock()
	bJSON(w, out)
}

// أقرب بنود اتكوّدت بنفس الكود (عشان أحمد يفهم البرنامج اختار ليه)
func brExplain(fam, text, code string, task bool) []map[string]string {
	c := brPCSCorpus()
	v := tokens(text)
	type cand struct {
		e *brEx
		s float64
	}
	var cs []cand
	seen := map[string]bool{}
	pool := append(append([]*brEx{}, loadBrUser()...), c.Ex...)
	for _, e := range pool {
		k := e.C
		if task {
			k = e.T
		}
		if k != code {
			continue
		}
		n := brNorm(e.X)
		if seen[n] {
			continue
		}
		seen[n] = true
		if s := sim(v, tokens(e.X)); s > 0 {
			cs = append(cs, cand{e, s})
		}
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].s > cs[j].s })
	var out []map[string]string
	for i := 0; i < len(cs) && i < 3; i++ {
		src := cs[i].e.P
		if cs[i].e.S == "user" {
			src = "علّمته انت"
		} else if cs[i].e.S == "memory" {
			src = "ذاكرة البرنامج"
		}
		out = append(out, map[string]string{"x": cs[i].e.X, "p": src})
	}
	return out
}

var brKinds = map[string][2]string{ // النوع -> Task head, Cost head
	"store": {"store:t", "mat:c"}, "mat": {"", "mat:c"}, "boq": {"boq:t", ""}, "sub": {"sub:t", "sub:c"},
	"ind": {"ind:t", "ind:c"}, "act": {"act:t", "act:c"},
}

func hBrainPredict(w http.ResponseWriter, r *http.Request) {
	var q struct{ Kind, Text, Unit string }
	json.NewDecoder(r.Body).Decode(&q)
	hs, ok := brKinds[q.Kind]
	if !ok {
		hs = brKinds["store"]
	}
	cl, _ := loadCodeListsCached()
	fam := map[string]string{"store:t": "store", "mat:c": "mat", "boq:t": "boq", "sub:t": "sub", "sub:c": "sub", "ind:t": "ind", "ind:c": "ind", "act:t": "act", "act:c": "act"}
	res := map[string]interface{}{"ready": brainReady()}
	for i, h := range hs {
		if h == "" {
			continue
		}
		typ := ""
		if q.Kind == "sub" {
			typ = "Subcontractor"
		}
		ps := brainPredict(h, q.Text, q.Unit, typ)
		var arr []map[string]interface{}
		for j, p := range ps {
			if j >= 3 {
				break
			}
			lab := ""
			if i == 0 {
				lab = codeLabel(cl.byT[p.Code])
			} else {
				lab = codeLabel(cl.byC[p.Code])
			}
			x := map[string]interface{}{"code": p.Code, "p": p.P, "src": p.Src, "label": lab}
			if j == 0 {
				x["why"] = brExplain(fam[h], q.Text, p.Code, i == 0)
				x["judge"] = judgeCodeX(q.Text, q.Unit, p.Code, i == 0, i == 1)
				if ce := catOf(p.Code, i == 0); ce != nil {
					x["cat"] = ce
				}
			}
			arr = append(arr, x)
		}
		if i == 0 {
			res["task"] = arr
		} else {
			res["cost"] = arr
		}
	}
	tc, cc := "", ""
	if a, ok := res["task"].([]map[string]interface{}); ok && len(a) > 0 {
		tc, _ = a[0]["code"].(string)
	}
	if a, ok := res["cost"].([]map[string]interface{}); ok && len(a) > 0 {
		cc, _ = a[0]["code"].(string)
	}
	if tc != "" && cc != "" {
		res["pair"] = judgePair(q.Text, q.Unit, tc, cc)
	}
	bJSON(w, res)
}

func hBrainTeach(w http.ResponseWriter, r *http.Request) {
	var q struct{ Kind, Text, Task, Cost, Unit string }
	json.NewDecoder(r.Body).Decode(&q)
	cl, _ := loadCodeListsCached()
	q.Task, q.Cost = strings.TrimSpace(q.Task), strings.TrimSpace(q.Cost)
	if q.Task != "" && cl.byT[q.Task] == nil {
		bErr(w, "الـ Task Code ده مش في المكتبة: "+q.Task)
		return
	}
	if q.Cost != "" && cl.byC[q.Cost] == nil {
		bErr(w, "الـ Cost Code ده مش في المكتبة: "+q.Cost)
		return
	}
	if strings.TrimSpace(q.Text) == "" || (q.Task == "" && q.Cost == "") {
		bErr(w, "اكتب البند واختار كود واحد على الأقل")
		return
	}
	f := q.Kind
	if _, ok := brKinds[f]; !ok {
		f = "store"
	}
	// الخامات: Task للصرف، Cost لنوع الصنف
	if f == "store" {
		if q.Task != "" {
			brainTeach("store", q.Text, q.Task, "", q.Unit, "")
		}
		if q.Cost != "" {
			brainTeach("mat", q.Text, "", q.Cost, q.Unit, "")
		}
	} else if err := brainTeach(f, q.Text, q.Task, q.Cost, q.Unit, ""); err != nil {
		bErr(w, err.Error())
		return
	}
	go brainTrainNow()
	bJSON(w, map[string]interface{}{"ok": true, "n": len(loadBrUser())})
}

func hBrainUser(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var q struct{ Remove []int }
		json.NewDecoder(r.Body).Decode(&q)
		x := loadBrUser()
		rm := map[int]bool{}
		for _, i := range q.Remove {
			rm[i] = true
		}
		var keep []*brEx
		for i, e := range x {
			if !rm[i] {
				keep = append(keep, e)
			}
		}
		saveBrUser(keep)
		go brainTrainNow()
	}
	bJSON(w, map[string]interface{}{"items": loadBrUser()})
}

func hBrainRetrain(w http.ResponseWriter, r *http.Request) {
	go brainTrainNow()
	bJSON(w, map[string]bool{"ok": true})
}

// ------------------------------------------------------------------ PCS

func hPCSLogin(w http.ResponseWriter, r *http.Request) {
	var q struct{ Username, Password, Challenge, Code string }
	json.NewDecoder(r.Body).Decode(&q)
	if q.Challenge != "" {
		if err := pcsMFA(q.Challenge, strings.TrimSpace(q.Code)); err != nil {
			bErr(w, err.Error())
			return
		}
		bJSON(w, map[string]bool{"ok": true})
		return
	}
	if strings.TrimSpace(q.Username) == "" || q.Password == "" {
		bErr(w, "اكتب اسم المستخدم وكلمة السر بتوع PCS")
		return
	}
	ch, err := pcsLogin(strings.TrimSpace(q.Username), q.Password)
	if err != nil {
		bErr(w, err.Error())
		return
	}
	if ch != "" {
		bJSON(w, map[string]interface{}{"mfa": true, "challenge": ch})
		return
	}
	bJSON(w, map[string]bool{"ok": true})
}

func hPCSSync(w http.ResponseWriter, r *http.Request) {
	pcs.Lock()
	if !pcs.loggedIn {
		pcs.Unlock()
		bErr(w, "ادخل على PCS الأول")
		return
	}
	if pcs.busy {
		pcs.Unlock()
		bJSON(w, map[string]bool{"ok": true})
		return
	}
	pcs.busy, pcs.err, pcs.step, pcs.done, pcs.total = true, "", "بيبدأ", 0, 1
	pcs.Unlock()
	go func() {
		defer func() {
			if e := recover(); e != nil {
				pcs.Lock()
				pcs.busy, pcs.err = false, fmt.Sprint("حصل خطأ: ", e)
				pcs.Unlock()
			}
		}()
		pcsSyncRun()
	}()
	bJSON(w, map[string]bool{"ok": true})
}

// ------------------------------------------------------------------ المكتبة

func hLibUpload(w http.ResponseWriter, r *http.Request) {
	r.ParseMultipartForm(64 << 20)
	read := func(k string) []byte {
		f, _, err := r.FormFile(k)
		if err != nil {
			return nil
		}
		defer f.Close()
		b, _ := io.ReadAll(f)
		return b
	}
	tb, cb := read("task"), read("cost")
	if len(tb) == 0 && len(cb) == 0 {
		bErr(w, "ارفع ملف Task Codes أو Cost Codes (أو الاتنين)")
		return
	}
	p, err := libPrepare(tb, cb)
	if err != nil {
		bErr(w, err.Error())
		return
	}
	sum := func(chs []*libChange) map[string]int {
		m := map[string]int{}
		for _, c := range chs {
			m[c.Kind]++
		}
		return m
	}
	opts := func(l []*Code) []map[string]string {
		var o []map[string]string
		for _, c := range l {
			o = append(o, map[string]string{"code": c.Code, "label": codeLabel(c)})
		}
		return o
	}
	bJSON(w, map[string]interface{}{"task": p.TaskCh, "cost": p.CostCh, "taskSum": sum(p.TaskCh), "costSum": sum(p.CostCh),
		"taskOpts": opts(p.Task), "costOpts": opts(p.Cost)})
}

func hLibApply(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Task, Cost map[string]string
		Note       string
	}
	json.NewDecoder(r.Body).Decode(&q)
	m, err := libApply(q.Task, q.Cost, q.Note)
	if err != nil {
		bErr(w, err.Error())
		return
	}
	bJSON(w, map[string]interface{}{"ok": true, "task": len(m.Task), "cost": len(m.Cost), "at": m.At})
}

// ------------------------------------------------------------------ تقرير أكواد PCS (Excel)

func hPCSReport(w http.ResponseWriter, r *http.Request) {
	s := curPCSSnap()
	cl, _ := loadCodeListsCached()
	f := excelize.NewFile()
	defer f.Close()
	hd, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF", Family: "Arial"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"2F5D50"}, Pattern: 1}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true}})
	body, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Family: "Arial", Size: 10}, Alignment: &excelize.Alignment{Vertical: "top", WrapText: true}})
	newC, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Family: "Arial", Size: 10, Bold: true, Color: "2F5D50"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"E6F0EA"}, Pattern: 1}})
	low, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Family: "Arial", Size: 10, Color: "9A4A2C"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"FBEDE6"}, Pattern: 1}})
	tl := func(c string) string { return codeLabel(cl.byT[c]) }
	cc := func(c string) string { return codeLabel(cl.byC[c]) }
	sh0 := "الملخص"
	f.SetSheetName("Sheet1", sh0)
	sheet := func(name string, heads []string, widths []float64) {
		f.NewSheet(name)
		f.SetSheetView(name, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
		for i, h := range heads {
			c, _ := excelize.CoordinatesToCellName(i+1, 1)
			f.SetCellValue(name, c, h)
			col, _ := excelize.ColumnNumberToName(i + 1)
			if i < len(widths) {
				f.SetColWidth(name, col, col, widths[i])
			}
		}
		last, _ := excelize.CoordinatesToCellName(len(heads), 1)
		f.SetCellStyle(name, "A1", last, hd)
		f.SetRowHeight(name, 1, 32)
		f.SetPanes(name, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	}
	put := func(name string, row int, vals []interface{}) {
		for i, v := range vals {
			c, _ := excelize.CoordinatesToCellName(i+1, row)
			f.SetCellValue(name, c, v)
		}
		a, _ := excelize.CoordinatesToCellName(1, row)
		b, _ := excelize.CoordinatesToCellName(len(vals), row)
		f.SetCellStyle(name, a, b, body)
	}
	filt := func(name string, cols, rows int) {
		if rows < 2 {
			return
		}
		b, _ := excelize.CoordinatesToCellName(cols, rows)
		f.AutoFilter(name, "A1:"+b, nil)
	}
	// 1) محتاج تحديث (بعد تغيير المكتبة)
	sh1 := "محتاج تحديث"
	sheet(sh1, []string{"المشروع", "الجدول", "المرجع", "البند", "Task الحالي على PCS", "Task الجديد", "Cost الحالي على PCS", "Cost الجديد", "ID في PCS"}, []float64{16, 16, 14, 50, 14, 32, 14, 32, 38})
	row := 2
	upd := 0
	for _, rc := range s.Recs {
		nt, nc := mapCodeSince(rc.T, true, s.At), mapCodeSince(rc.C, false, s.At)
		if nt == rc.T && nc == rc.C {
			continue
		}
		put(sh1, row, []interface{}{rc.Proj, pcsTableAR[rc.Table], rc.Ref, rc.X, rc.T, nt + "  " + tl(nt), rc.C, nc + "  " + cc(nc), rc.ID})
		if nt != rc.T {
			c, _ := excelize.CoordinatesToCellName(6, row)
			f.SetCellStyle(sh1, c, c, newC)
		}
		if nc != rc.C {
			c, _ := excelize.CoordinatesToCellName(8, row)
			f.SetCellStyle(sh1, c, c, newC)
		}
		row++
		upd++
	}
	if upd == 0 {
		put(sh1, 2, []interface{}{"مفيش — مكتبة الأكواد ماتغيرتش بعد آخر مزامنة"})
	}
	filt(sh1, 9, row-1)
	// 2) ناقص كود + اقتراح العقل
	sh2 := "ناقص كود"
	sheet(sh2, []string{"المشروع", "الجدول", "المرجع", "البند", "الوحدة", "Task المقترح", "ثقة Task", "Cost المقترح", "ثقة Cost", "ID في PCS"}, []float64{16, 16, 14, 50, 9, 34, 9, 34, 9, 38})
	row = 2
	q := pcsCheck(s)
	miss := 0
	seen := map[string]bool{}
	for _, rc := range q.Missing {
		th, ch := pcsHeads(rc)
		typ := rc.Y
		if rc.Table == "subcontracts" || (rc.Table == "actual_costs" && rc.K == "Subcontractor Claim") {
			typ = "Subcontractor"
		}
		var tc, cco string
		var tp, cp float64
		if th != "" && rc.T == "" {
			tc, tp = brainBest(th, rc.X, rc.U, "")
		}
		if ch != "" && rc.C == "" {
			cco, cp = brainBest(ch, rc.X, rc.U, typ)
		}
		k := rc.Proj + "|" + rc.Table + "|" + rc.ID
		if rc.ID == "" {
			k += "|" + rc.Ref + "|" + brNorm(rc.X)
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		vals := []interface{}{rc.Proj, pcsTableAR[rc.Table], rc.Ref, rc.X, rc.U, "", "", "", "", rc.ID}
		if tc != "" {
			vals[5], vals[6] = tc+"  "+tl(tc), fmt.Sprintf("%.0f%%", tp*100)
		} else if rc.T != "" {
			vals[5] = rc.T + " (موجود)"
		}
		if cco != "" {
			vals[7], vals[8] = cco+"  "+cc(cco), fmt.Sprintf("%.0f%%", cp*100)
		} else if rc.C != "" {
			vals[7] = rc.C + " (موجود)"
		}
		put(sh2, row, vals)
		for _, pair := range [][2]int{{7, 0}, {9, 0}} {
			p := tp
			if pair[0] == 9 {
				p = cp
			}
			if p > 0 && p < 0.6 {
				c, _ := excelize.CoordinatesToCellName(pair[0], row)
				f.SetCellStyle(sh2, c, c, low)
			}
		}
		row++
		miss++
	}
	filt(sh2, 10, row-1)
	// 3) الصرف بكود مختلف عن الصنف
	sh3 := "صرف بكود غير الصنف"
	sheet(sh3, []string{"المشروع", "الصنف", "Cost الصنف (مكتبة الموارد)", "Cost اللي اتصرف بيه أكتر", "الأكواد اللي اتصرف بيها (عدد الحركات)", "حركات الصرف"}, []float64{16, 46, 36, 36, 60, 12})
	row = 2
	for _, c := range q.Conflicts {
		var parts []string
		for i, x := range c.Codes {
			parts = append(parts, fmt.Sprintf("%s (%.0f)", x, c.Counts[i]))
		}
		mat := ""
		if c.Material != "" {
			mat = c.Material + "  " + cc(c.Material)
		}
		put(sh3, row, []interface{}{c.Proj, c.X, mat, c.Used + "  " + cc(c.Used), strings.Join(parts, " · "), c.N})
		row++
	}
	filt(sh3, 6, row-1)
	// 4) مخالف للتعريف — رأي الحَكَم (المعايير والكتالوج) على أكواد PCS نفسها
	sh4 := "مخالف للتعريف"
	sheet(sh4, []string{"المشروع", "الجدول", "المرجع", "البند", "Task على PCS", "Cost على PCS", "الحكم", "السبب", "المقترح", "ID في PCS"}, []float64{16, 16, 14, 50, 12, 12, 14, 60, 34, 38})
	row = 2
	bad := 0
	seen4 := map[string]bool{}
	for _, rc := range s.Recs {
		var j judgeRes
		switch rc.Table {
		case "resource_list":
			if rc.C == "" {
				continue
			}
			j = judgeCodeX(rc.X, rc.U, rc.C, false, true)
		case "boq", "price_list", "subcontracts":
			if rc.T == "" {
				continue
			}
			j = judgeCode(rc.X, rc.U, rc.T, true)
		case "warehouse_transactions":
			if rc.K == "Issue" {
				j = judgePair(rc.X, "", rc.T, rc.C)
			} else if rc.C != "" {
				j = judgeCodeX(rc.X, rc.U, rc.C, false, true)
			}
		default:
			if rc.T == "" && rc.C == "" {
				continue
			}
			j = judgePair(rc.X, "", rc.T, rc.C)
		}
		if j.Verdict == "ok" || j.Verdict == "" {
			continue
		}
		k := rc.Proj + "|" + rc.Table + "|" + brNorm(rc.X) + "|" + rc.T + "|" + rc.C
		if seen4[k] {
			continue
		}
		seen4[k] = true
		sug := ""
		if j.Suggest != "" {
			sug = j.Suggest + "  " + cc(j.Suggest)
		} else {
			th, ch := pcsHeads(rc)
			for _, hh := range []string{ch, th} {
				if hh == "" {
					continue
				}
				isT := strings.HasSuffix(hh, ":t")
				for _, p := range brainPredict(hh, rc.X, rc.U, "") {
					cur := rc.C
					if isT {
						cur = rc.T
					}
					if p.Code != cur && judgeCode(rc.X, rc.U, p.Code, isT).Verdict == "ok" {
						if isT {
							sug = "Task " + p.Code + "  " + tl(p.Code)
						} else {
							sug = "Cost " + p.Code + "  " + cc(p.Code)
						}
						break
					}
				}
				if sug != "" {
					break
				}
			}
		}
		put(sh4, row, []interface{}{rc.Proj, pcsTableAR[rc.Table], rc.Ref, rc.X, rc.T, rc.C, verdictAR[j.Verdict], strings.Join(j.Why, " · "), sug, rc.ID})
		if j.Verdict == "wrong" {
			c, _ := excelize.CoordinatesToCellName(7, row)
			f.SetCellStyle(sh4, c, c, low)
		}
		row++
		bad++
	}
	filt(sh4, 10, row-1)
	// 5) الملخص
	f.SetSheetView(sh0, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
	f.SetColWidth(sh0, "A", "A", 46)
	f.SetColWidth(sh0, "B", "B", 60)
	lines := [][2]interface{}{
		{"تقرير أكواد PCS", "من اكشوالات " + appVersion},
		{"نسخة PCS", s.At},
		{"المشاريع", strings.Join(s.Projects, " · ")},
		{"سجلات اتراجعت", len(s.Recs)},
		{"محتاج تحديث بعد تغيير المكتبة", upd},
		{"ناقص كود (ومعاه اقتراح)", miss},
		{"أصناف اتصرفت بكود غير كود الصنف", len(q.Conflicts)},
		{"أكواد على PCS مخالفة للتعريف أو محتاجة مراجعة", bad},
		{"", ""},
		{"ملاحظة", "Task Code = البند اللي اتصرف فيه، Cost Code = نوع الصنف نفسه. الاقتراحات الملونة برتقالي ثقتها أقل من 60% — راجعها."},
		{"ملاحظة", "البرنامج مابيكتبش على PCS: التعديل بيتعمل منك على PCS بالـ ID اللي في كل سطر."},
	}
	if s.Clean {
		lines = append(lines, [2]interface{}{"مهم", "التقرير ده من النسخة اللي جوه البرنامج (من غير IDs ولا مبالغ، وعدد الحركات تقريبي). من «عقل التكويد ← اسحب من PCS» اسحب الأول عشان يطلع بالـ IDs والأرقام الحقيقية."})
	}
	for i, l := range lines {
		f.SetCellValue(sh0, fmt.Sprintf("A%d", i+1), l[0])
		f.SetCellValue(sh0, fmt.Sprintf("B%d", i+1), l[1])
	}
	f.SetCellStyle(sh0, "A1", "B1", hd)
	f.SetCellStyle(sh0, "A2", fmt.Sprintf("B%d", len(lines)), body)
	f.SetActiveSheet(0)
	name := "PCS_Codes_Review_" + time.Now().Format("2006-01-02") + ".xlsx"
	buf, err := f.WriteToBuffer()
	if err != nil {
		bErr(w, err.Error())
		return
	}
	p, err := saveDialog(name)
	if err != nil {
		bErr(w, err.Error())
		return
	}
	if p == "" {
		bJSON(w, map[string]string{})
		return
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		bErr(w, "مقدرتش أحفظ الملف — لو مفتوح في Excel اقفله وجرّب تاني")
		return
	}
	setSetting("lastDir", filepath.Dir(p))
	bJSON(w, map[string]interface{}{"path": p, "update": upd, "missing": miss, "conflicts": len(q.Conflicts), "judged": bad})
}

// كتالوج الأكواد (Excel): كل كود + تعريفه + المعايير + نطاقه
func hCatalogExport(w http.ResponseWriter, r *http.Request) {
	cl, _ := loadCodeListsCached()
	f := excelize.NewFile()
	defer f.Close()
	hd, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF", Family: "Arial"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"2F5D50"}, Pattern: 1}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true}})
	body, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Family: "Arial", Size: 10}, Alignment: &excelize.Alignment{Vertical: "top", WrapText: true}})
	heads := []string{"الكود", "Work Package", "الوصف (EN)", "الوصف (AR)", "الوحدة / نوع المورد", "النطاق (يشمل)", "مايشملش", "مفردات الموقع", "MasterFormat 2018", "UNIFORMAT II", "NRM2 Work Section"}
	widths := []float64{12, 22, 34, 34, 16, 40, 22, 50, 22, 16, 12}
	do := func(name string, list []*Code, task bool) {
		if name == "Task Codes" {
			f.SetSheetName("Sheet1", name)
		} else {
			f.NewSheet(name)
		}
		f.SetSheetView(name, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
		for i, h := range heads {
			c, _ := excelize.CoordinatesToCellName(i+1, 1)
			f.SetCellValue(name, c, h)
			col, _ := excelize.ColumnNumberToName(i + 1)
			f.SetColWidth(name, col, col, widths[i])
		}
		f.SetCellStyle(name, "A1", "K1", hd)
		f.SetPanes(name, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
		for i, c := range list {
			ce := catOf(c.Code, task)
			voc := costVocab[c.Code]
			ut := c.Type
			if task {
				voc, ut = taskVocab[c.Code], c.Unit
			}
			vals := []interface{}{c.Code, c.WP + " " + c.WPN, c.EN, c.AR, ut, "", "", voc, "", "", ""}
			if ce != nil {
				vals[5], vals[6] = ce.Note, strings.Join(ce.Excl, "، ")
				vals[8], vals[9], vals[10] = strings.Join(ce.MF, " · "), strings.Join(ce.UNI, " · "), strings.Join(ce.NRM, " · ")
			}
			for k, v := range vals {
				cc, _ := excelize.CoordinatesToCellName(k+1, i+2)
				f.SetCellValue(name, cc, v)
			}
			a, _ := excelize.CoordinatesToCellName(1, i+2)
			b, _ := excelize.CoordinatesToCellName(len(vals), i+2)
			f.SetCellStyle(name, a, b, body)
		}
		b, _ := excelize.CoordinatesToCellName(len(heads), len(list)+1)
		f.AutoFilter(name, "A1:"+b, nil)
	}
	do("Task Codes", cl.Task, true)
	do("Cost Codes", cl.Cost, false)
	f.NewSheet("المراجع")
	f.SetSheetView("المراجع", 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
	f.SetColWidth("المراجع", "A", "A", 24)
	f.SetColWidth("المراجع", "B", "B", 90)
	refs := [][2]string{
		{"CSI MasterFormat 2018", "تصنيف أقسام الأعمال (Work Results) — 50 قسم. الـ Task مربوط بالأقسام اللي بتوصف نفس الشغل."},
		{"ASTM E1557 UNIFORMAT II", "تصنيف عناصر المبنى (المستوى 3): A Substructure، B Shell، C Interiors، D Services، E Equipment، F Special/Demolition، G Sitework، Z General Requirements."},
		{"RICS NRM2", "قواعد القياس التفصيلي — 41 Work Section (1 Preliminaries … 41 Builder's work in connection)."},
		{"AACE (عناصر التكلفة)", "نوع المورد: Material / Labor / Equipment / Subcontractor / Overhead / Financial — الـ Cost Code بيوصف نوع المورد (CBS)، والـ Task بيوصف الشغل (WBS)."},
		{"قاعدة اكشوالات", "Task = البند اللي اتصرف فيه · Cost = الصنف نفسه. الكتالوج ده بيستخدمه «الحَكَم» عشان يراجع أي كود (من PCS أو من البرنامج)."},
	}
	for i, x := range refs {
		f.SetCellValue("المراجع", fmt.Sprintf("A%d", i+1), x[0])
		f.SetCellValue("المراجع", fmt.Sprintf("B%d", i+1), x[1])
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		bErr(w, err.Error())
		return
	}
	p, err := saveDialog("Actualat_Code_Catalog.xlsx")
	if err != nil || p == "" {
		bJSON(w, map[string]string{})
		return
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		bErr(w, "مقدرتش أحفظ الملف — لو مفتوح في Excel اقفله وجرّب تاني")
		return
	}
	setSetting("lastDir", filepath.Dir(p))
	bJSON(w, map[string]interface{}{"path": p})
}

func hBrainCodes(w http.ResponseWriter, r *http.Request) {
	cl, _ := loadCodeListsCached()
	pack := func(l []*Code) []map[string]string {
		var o []map[string]string
		for _, c := range l {
			o = append(o, map[string]string{"code": c.Code, "label": codeLabel(c), "type": c.Type})
		}
		return o
	}
	bJSON(w, map[string]interface{}{"task": pack(cl.Task), "cost": pack(cl.Cost)})
}

func registerBrain(mux *http.ServeMux) {
	loadLibMaps()
	applyLibMapBuiltins()
	registerAdmin(mux)
	mux.HandleFunc("/brain.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(brainHTML)
	})
	mux.HandleFunc("/api/brain/status", adminOnly(bSafe(hBrainStatus)))
	mux.HandleFunc("/api/brain/predict", adminOnly(bSafe(hBrainPredict)))
	mux.HandleFunc("/api/brain/teach", adminOnly(bSafe(hBrainTeach)))
	mux.HandleFunc("/api/brain/user", adminOnly(bSafe(hBrainUser)))
	mux.HandleFunc("/api/brain/retrain", adminOnly(bSafe(hBrainRetrain)))
	mux.HandleFunc("/api/brain/codes", adminOnly(bSafe(hBrainCodes)))
	mux.HandleFunc("/api/brain/catalog", adminOnly(bSafe(hCatalogExport)))
	mux.HandleFunc("/api/pcs/login", adminOnly(bSafe(hPCSLogin)))
	mux.HandleFunc("/api/pcs/sync", adminOnly(bSafe(hPCSSync)))
	mux.HandleFunc("/api/pcs/report", adminOnly(bSafe(hPCSReport)))
	mux.HandleFunc("/api/library/upload", adminOnly(bSafe(hLibUpload)))
	mux.HandleFunc("/api/library/apply", adminOnly(bSafe(hLibApply)))
	brainStart()
}
