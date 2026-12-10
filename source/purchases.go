package main

// 2.43 — المشتريات: لوج أوامر الشراء اللي طالع من PCS (PO Register) بيتكوّد ويرجع بنفس القالب يترفع على PCS.
//   • الافتراضي: Cost Code بس — المشتريات بتتحمّل على Cost Code (الصنف إيه)، والـ Task Code بييجي وقت الصرف من المخازن.
//   • اختياري: Cost + Task Code.
//   • نفس عقل تكويد المستودعات (autoCoder): الذاكرة ← عقل التكويد ← الأصناف المعروفة ← نفس عيلة كود الصنف ← اسم شبيه ← الكلمات ← قايمة PCS.
//   • قوايم الأكواد: لو الملف فيه شيتات «Task Codes» و«Cost Codes» (قوايم المشروع)، مفيش كود بيطلع من براها.
//   • الملف الطالع = نفس الملف بالظبط، بس عمود Task Code / Cost Code اتملوا.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xuri/excelize/v2"
)

type poLine struct {
	Row                              int // رقم الصف في الشيت (1-based)
	PO, Date, Supplier, Status, Line string
	Code, Name, Unit                 string
	Qty, Price, Net                  float64
	OrigTask, OrigCost               string
	item                             *poItem
}

type poItem struct {
	Key   string  `json:"key"`
	Code  string  `json:"code"`
	Name  string  `json:"name"`
	Unit  string  `json:"unit"`
	Lines int     `json:"lines"`
	POs   int     `json:"pos"`
	Qty   float64 `json:"qty"`
	Net   float64 `json:"net"`
	Task  string  `json:"task"`
	Cost  string  `json:"cost"`
	Src   string  `json:"src"`
	SrcL  string  `json:"srcLabel"`
	Score float64 `json:"score"`
	Check string  `json:"check,omitempty"` // ملحوظة لو الكود محتاج مراجعة
	AR    string  `json:"ar,omitempty"`    // اسم الصنف بالعربي من المخازن (نفس كود الصنف) — 2.44
	pos   map[string]bool
}

type poState struct {
	mu       sync.Mutex
	data     []byte
	name     string
	sheet    string
	cols     map[string]int
	lines    []*poLine
	items    []*poItem
	byKey    map[string]*poItem
	cl       *CodeLists
	clSrc    string
	out, rev []byte
	outN     int
	outAmt   float64
	mode     string
}

var pst = &poState{}

var rePcsCode = regexp.MustCompile(`^\d+-\d{3}-\d{3}$`)

// ------------------------------------------------------------------ ذاكرة المشتريات
type poMemory struct {
	mu    sync.Mutex
	Codes map[string][2]string `json:"codes"` // مفتاح الصنف -> Task, Cost (اللي صححته بإيدك)
	Mode  string               `json:"mode"`  // آخر اختيار: cost | both
}

var pmem = &poMemory{Codes: map[string][2]string{}}

func pmemPath() string { return filepath.Join(appDir(), "purchases_memory.json") }

func loadPoMem() {
	pmem.mu.Lock()
	defer pmem.mu.Unlock()
	if b, err := os.ReadFile(pmemPath()); err == nil {
		json.Unmarshal(b, pmem)
	}
	if pmem.Codes == nil {
		pmem.Codes = map[string][2]string{}
	}
}

func savePoMem() {
	defer shareKick()
	pmem.mu.Lock()
	defer pmem.mu.Unlock()
	os.MkdirAll(appDir(), 0o755)
	b, _ := json.Marshal(pmem)
	os.WriteFile(pmemPath(), b, 0o644)
}

// ------------------------------------------------------------------ قراءة الملف
var poHeads = map[string][]string{
	"po":       {"po", "po no", "po number", "رقم امر الشراء", "امر الشراء", "رقم الطلب"},
	"date":     {"date", "po date", "التاريخ"},
	"supplier": {"supplier", "vendor", "المورد"},
	"status":   {"register status", "status", "الحاله"},
	"code":     {"item code", "كود الصنف"},
	"name":     {"item", "item name", "description", "الصنف", "اسم الصنف", "البيان"},
	"unit":     {"unit", "uom", "الوحده"},
	"qty":      {"qty", "quantity", "الكميه"},
	"price":    {"unit price", "price", "rate", "سعر الوحده", "السعر"},
	"net":      {"net before vat", "net", "amount", "total", "القيمه", "الاجمالي"},
	"task":     {"task code", "تاسك كود"},
	"cost":     {"cost code", "كوست كود"},
	"line":     {"line", "line no", "السطر"},
}

func poHeadKey(cell string) string {
	n := strings.ToLower(normAr(cell))
	for k, al := range poHeads {
		for _, a := range al {
			if n == a {
				return k
			}
		}
	}
	return ""
}

// شيت السطور: أول شيت فيه عمود Cost Code وعمود الصنف
func poFindSheet(f *excelize.File) (string, int, map[string]int, [][]string, error) {
	for _, sh := range f.GetSheetList() {
		rows, err := f.GetRows(sh, excelize.Options{RawCellValue: true})
		if err != nil {
			continue
		}
		for h := 0; h < len(rows) && h < 15; h++ {
			cols := map[string]int{}
			for i, c := range rows[h] {
				if k := poHeadKey(c); k != "" {
					if _, ok := cols[k]; !ok {
						cols[k] = i
					}
				}
			}
			_, hasCost := cols["cost"]
			_, hasName := cols["name"]
			_, hasCode := cols["code"]
			if hasCost && (hasName || hasCode) {
				return sh, h, cols, rows, nil
			}
		}
	}
	return "", 0, nil, nil, fmt.Errorf("مالقيتش شيت فيه عمود «Cost Code» وعمود الصنف — ده لوج المشتريات (PO Register) من PCS؟")
}

// قوايم أكواد المشروع لو موجودة جوه الملف (شيت «Task Codes» و«Cost Codes»)
func poFileCodes(f *excelize.File) (map[string]string, map[string]string) {
	read := func(want string) map[string]string {
		for _, sh := range f.GetSheetList() {
			if !strings.Contains(strings.ToLower(sh), want) {
				continue
			}
			rows, _ := f.GetRows(sh, excelize.Options{RawCellValue: true})
			out := map[string]string{}
			for i, r := range rows {
				if i == 0 || len(r) == 0 {
					continue
				}
				c := strings.TrimSpace(r[0])
				if !rePcsCode.MatchString(c) {
					continue
				}
				nm := ""
				if len(r) > 1 {
					nm = strings.TrimSpace(r[1])
				}
				out[c] = nm
			}
			if len(out) > 0 {
				return out
			}
		}
		return nil
	}
	return read("task"), read("cost")
}

// قايمة الأكواد اللي هنكوّد منها: قوايم البرنامج (فيها الوصف والنوع)، متفلترة على قوايم المشروع لو موجودة في الملف
func poCodeLists(ft, fc map[string]string) (*CodeLists, string) {
	base := curCodes()
	if len(ft) == 0 && len(fc) == 0 {
		return base, "app"
	}
	cl := &CodeLists{}
	pick := func(base []*Code, allow map[string]string) []*Code {
		if len(allow) == 0 {
			return base
		}
		have := map[string]bool{}
		var out []*Code
		for _, c := range base {
			if _, ok := allow[c.Code]; ok {
				out = append(out, c)
				have[c.Code] = true
			}
		}
		for code, nm := range allow {
			if !have[code] {
				c := &Code{Code: code, EN: nm}
				c.vec = tokens(nm)
				out = append(out, c)
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
		return out
	}
	cl.Task = pick(base.Task, ft)
	cl.Cost = pick(base.Cost, fc)
	cl.index()
	return cl, "file"
}

func hPoLoad(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(200 << 20); err != nil || r.MultipartForm == nil || len(r.MultipartForm.File["file"]) == 0 {
		fail(w, fmt.Errorf("اختار ملف"))
		return
	}
	fh := r.MultipartForm.File["file"][0]
	fr, err := fh.Open()
	if err != nil {
		fail(w, err)
		return
	}
	data, _ := io.ReadAll(fr)
	fr.Close()
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		fail(w, fmt.Errorf("مقدرتش أفتح الملف: %v", err))
		return
	}
	defer f.Close()
	sh, h, cols, rows, err := poFindSheet(f)
	if err != nil {
		fail(w, err)
		return
	}
	ft, fc := poFileCodes(f)
	cl, src := poCodeLists(ft, fc)

	p := pst
	p.data, p.name, p.sheet, p.cols, p.cl, p.clSrc = data, fh.Filename, sh, cols, cl, src
	p.lines, p.items, p.byKey, p.out, p.rev = nil, nil, map[string]*poItem{}, nil, nil
	get := func(rw []string, k string) string {
		if i, ok := cols[k]; ok && i < len(rw) {
			return strings.TrimSpace(rw[i])
		}
		return ""
	}
	num := func(rw []string, k string) float64 {
		v, _ := parseNumCell(get(rw, k))
		return v
	}
	for i := h + 1; i < len(rows); i++ {
		rw := rows[i]
		ln := &poLine{Row: i + 1, PO: get(rw, "po"), Date: get(rw, "date"), Supplier: get(rw, "supplier"), Status: get(rw, "status"),
			Line: get(rw, "line"), Code: get(rw, "code"), Name: get(rw, "name"), Unit: get(rw, "unit"),
			Qty: num(rw, "qty"), Price: num(rw, "price"), Net: num(rw, "net"), OrigTask: get(rw, "task"), OrigCost: get(rw, "cost")}
		if ln.Code == "" && ln.Name == "" {
			continue
		}
		if ln.Net == 0 && ln.Qty != 0 && ln.Price != 0 {
			ln.Net = r2(ln.Qty * ln.Price)
		}
		x := &sRow{Code: ln.Code, Name: ln.Name}
		key := resKey(x)
		it := p.byKey[key]
		if it == nil {
			it = &poItem{Key: key, Code: ln.Code, Name: ln.Name, Unit: ln.Unit, pos: map[string]bool{}}
			p.byKey[key] = it
			p.items = append(p.items, it)
		}
		it.Lines++
		it.Qty += ln.Qty
		it.Net += ln.Net
		it.pos[ln.PO] = true
		ln.item = it
		p.lines = append(p.lines, ln)
	}
	if len(p.lines) == 0 {
		fail(w, fmt.Errorf("الشيت «%s» مافيهوش سطور أصناف", sh))
		return
	}
	p.code()
	pmem.mu.Lock()
	mode := pmem.Mode
	pmem.mu.Unlock()
	if mode == "" {
		mode = "cost"
	}
	writeJSON(w, 200, p.summary(mode))
}

// التكويد — نفس عقل المستودعات
func (p *poState) code() {
	s := &storeState{cl: p.cl}
	// الأصناف اللي ليها أكواد في الملف نفسه بتعلّم الباقي (نفس الصنف / نفس العيلة / اسم شبيه)
	for _, it := range p.items {
		x := &sRow{Code: it.Code, Name: it.Name, Unit: it.Unit, key: it.Key}
		for _, ln := range p.lines {
			if ln.item == it && ln.OrigCost != "" {
				x.Task, x.Cost = ln.OrigTask, ln.OrigCost
				break
			}
		}
		s.parsed = append(s.parsed, x)
	}
	a := s.newAutoCoder()
	validC := func(c string) bool { return c != "" && (p.cl.byC == nil || p.cl.byC[c] != nil) }
	validT := func(t string) bool { return t != "" && (p.cl.byT == nil || p.cl.byT[t] != nil) }
	for i, it := range p.items {
		x := s.parsed[i]
		it.POs = len(it.pos)
		it.Qty, it.Net = r2(it.Qty), r2(it.Net)
		// 1. صححته بإيدك قبل كده في المشتريات
		pmem.mu.Lock()
		m, ok := pmem.Codes[it.Key]
		if !ok && it.Name != "" {
			m, ok = pmem.Codes["n:"+normAr(it.Name)]
		}
		pmem.mu.Unlock()
		if ok && validC(m[1]) {
			it.Task, it.Cost, it.Src, it.Score = m[0], m[1], "po-memory", 1
			if !validT(it.Task) {
				it.Task = ""
			}
			if it.Task == "" {
				t, _ := a.code(x)
				it.Task = t.Code
			}
		} else if x.Cost != "" && validC(x.Cost) {
			// 2. الكود موجود في الملف
			it.Task, it.Cost, it.Src, it.Score = x.Task, x.Cost, "sheet-col", 1
			if !validT(it.Task) {
				t, _ := a.code(&sRow{Code: it.Code, Name: it.Name, Unit: it.Unit, key: it.Key})
				it.Task = t.Code
			}
		} else if r := regStrong(it.Code); r != nil && validC(r.Cost) {
			// 3. سجل الأصناف الموحّد: نفس كود الصنف اتراجع قبل كده (في المخازن أو المشتريات، أي مشروع)
			it.Cost, it.Task, it.Src, it.Score = r.Cost, r.Task, "registry", 0.95
		} else if v, ok := poCatMatch(poSiteCat, it.Code); ok && validC(v[0]) {
			// 3. بند موقع حسب دليل الأصناف (سكن، مكتب، عدد، سلامة، معدات…)
			it.Cost, it.Task, it.Src, it.Score = v[0], v[1], "po-site", 0.9
		} else if r, ok := poRuleMatch(it.Name); ok && validC(r.cost) {
			// 4. اسم الصنف
			it.Cost, it.Task, it.Src, it.Score = r.cost, r.task, "po-rule", 0.85
		} else if k, ok := knownByCode[normAr(it.Code)]; ok && it.Code != "" && validC(k.K) {
			// 5. صنف معروف من المستودعات
			it.Cost, it.Task, it.Src, it.Score = k.K, k.T, "known", 0.85
		} else if v, ok := poCatMatch(poCat, it.Code); ok && validC(v[0]) {
			// 6. باقي دليل الأصناف (عيلة الكود)
			it.Cost, it.Task, it.Src, it.Score = v[0], v[1], "po-cat", 0.65
		} else {
			// 7. عقل تكويد المستودعات
			t, c := a.code(x)
			it.Task, it.Cost, it.Src, it.Score = t.Code, c.Code, c.Src, c.Score
		}
		if !validT(it.Task) {
			t, _ := a.code(x)
			it.Task = t.Code
		}
		it.SrcL = poSrcLabel(it.Src)
		if r := regLookup(it.Code); r != nil {
			it.AR = r.AR
		}
		it.Check = ""
		if j := judgeCode(it.Name, it.Unit, it.Cost, false); j.Verdict == "wrong" || (j.Verdict == "review" && it.Score < 0.6) {
			it.Check = strings.Join(j.Why, " · ")
		}
	}
}

func poSrcLabel(src string) string {
	switch src {
	case "po-memory":
		return "صححته قبل كده"
	case "po-site":
		return "دليل الأصناف"
	case "po-rule":
		return "من اسم الصنف"
	case "po-cat":
		return "دليل الأصناف (عيلة الكود)"
	}
	return autoSrcLabel(src)
}

func (p *poState) summary(mode string) map[string]interface{} {
	status := map[string]int{}
	pos := map[string]bool{}
	sup := map[string]bool{}
	var net float64
	d1, d2 := "", ""
	pre := 0
	for _, ln := range p.lines {
		status[ln.Status]++
		pos[ln.PO] = true
		sup[ln.Supplier] = true
		net += ln.Net
		if ln.Date != "" && (d1 == "" || ln.Date < d1) {
			d1 = ln.Date
		}
		if ln.Date > d2 {
			d2 = ln.Date
		}
		if ln.OrigCost != "" {
			pre++
		}
	}
	type opt struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	opts := func(cs []*Code) []opt {
		var o []opt
		for _, c := range cs {
			nm := c.EN
			if c.AR != "" {
				nm = c.AR + " — " + c.EN
			}
			o = append(o, opt{c.Code, strings.TrimSpace(nm)})
		}
		return o
	}
	src := map[string]int{}
	for _, it := range p.items {
		src[it.SrcL]++
	}
	items := append([]*poItem{}, p.items...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Net > items[j].Net })
	return map[string]interface{}{
		"file": p.name, "sheet": p.sheet, "lines": len(p.lines), "pos": len(pos), "suppliers": len(sup), "items": items,
		"net": r2(net), "from": d1, "to": d2, "status": status, "preCoded": pre, "sources": src,
		"codesFrom": p.clSrc, "taskOpts": opts(p.cl.Task), "costOpts": opts(p.cl.Cost), "mode": mode,
	}
}

// ------------------------------------------------------------------ التحويل
func hPoConvert(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Mode  string               `json:"mode"`  // cost | both
		Codes map[string][2]string `json:"codes"` // التصحيحات بإيدك: مفتاح الصنف -> Task, Cost
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		fail(w, err)
		return
	}
	p := pst
	if p.data == nil {
		fail(w, fmt.Errorf("ارفع ملف المشتريات الأول"))
		return
	}
	if b.Mode != "both" {
		b.Mode = "cost"
	}
	// التصحيحات: تتحفظ في ذاكرة المشتريات + عقل التكويد (Cost = الصنف إيه)
	learned := 0
	pmem.mu.Lock()
	pmem.Mode = b.Mode
	pmem.mu.Unlock()
	for k, v := range b.Codes {
		it := p.byKey[k]
		if it == nil || v[1] == "" || p.cl.byC[v[1]] == nil {
			continue
		}
		t := v[0]
		if t == "" || p.cl.byT[t] == nil {
			t = it.Task
		}
		changed := it.Cost != v[1] || (b.Mode == "both" && it.Task != t)
		it.Task, it.Cost = t, v[1]
		if changed {
			it.Src, it.SrcL, it.Score, it.Check = "po-memory", poSrcLabel("po-memory"), 1, ""
			pmem.mu.Lock()
			pmem.Codes[k] = [2]string{t, v[1]}
			pmem.mu.Unlock()
			brainTeach("mat", it.Name, "", v[1], it.Unit, "")
			learned++
		}
	}
	savePoMem()
	// 2.44: سجل الأصناف الموحّد — الاسم الإنجليزي + الكود (اللي اتغيّر بإيدك = user، اللي جاي من الملف = pcs)
	for _, it := range p.items {
		if it.Code != "" {
			regLearn(it.Code, it.Name, it.Unit, it.Task, it.Cost, regSrcRank(it.Src), "po")
		}
	}
	regSave()

	f, err := excelize.OpenReader(bytes.NewReader(p.data))
	if err != nil {
		fail(w, err)
		return
	}
	defer f.Close()
	tc, cc := p.cols["task"], p.cols["cost"]
	_, hasT := p.cols["task"]
	n := 0
	var amt float64
	for _, ln := range p.lines {
		it := ln.item
		ref, _ := excelize.CoordinatesToCellName(cc+1, ln.Row)
		f.SetCellStr(p.sheet, ref, it.Cost)
		if hasT {
			ref, _ = excelize.CoordinatesToCellName(tc+1, ln.Row)
			if b.Mode == "both" {
				f.SetCellStr(p.sheet, ref, it.Task)
			} else {
				f.SetCellStr(p.sheet, ref, ln.OrigTask) // Cost بس: الـ Task زي ما هو في الملف
			}
		}
		n++
		amt += ln.Net
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		fail(w, err)
		return
	}
	p.out, p.mode, p.outN, p.outAmt = buf.Bytes(), b.Mode, n, r2(amt)
	p.rev = p.review()

	// ملخص بالـ Cost Code
	type grp struct {
		Code  string  `json:"code"`
		Name  string  `json:"name"`
		Items int     `json:"items"`
		Lines int     `json:"lines"`
		Net   float64 `json:"net"`
	}
	gs := map[string]*grp{}
	for _, ln := range p.lines {
		c := ln.item.Cost
		g := gs[c]
		if g == nil {
			nm := ""
			if cd := p.cl.byC[c]; cd != nil {
				nm = cd.EN
			}
			g = &grp{Code: c, Name: nm}
			gs[c] = g
		}
		g.Lines++
		g.Net += ln.Net
	}
	for _, it := range p.items {
		gs[it.Cost].Items++
	}
	var gl []*grp
	for _, g := range gs {
		g.Net = r2(g.Net)
		gl = append(gl, g)
	}
	sort.Slice(gl, func(i, j int) bool { return gl[i].Net > gl[j].Net })
	writeJSON(w, 200, map[string]interface{}{"lines": n, "net": r2(amt), "mode": b.Mode, "learned": learned, "byCost": gl})
}

// ملف المراجعة: الأصناف بأكوادها ومصدرها + ملخص بالـ Cost Code
func (p *poState) review() []byte {
	f := excelize.NewFile()
	defer f.Close()
	s1 := "الأصناف"
	f.SetSheetName("Sheet1", s1)
	f.SetSheetView(s1, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
	hd := []interface{}{"كود الصنف", "الصنف", "الوحدة", "عدد السطور", "عدد أوامر الشراء", "الكمية", "القيمة قبل الضريبة", "Cost Code", "اسم الـ Cost Code"}
	if p.mode == "both" {
		hd = append(hd, "Task Code", "اسم الـ Task Code")
	}
	hd = append(hd, "المصدر", "الثقة", "ملحوظة")
	f.SetSheetRow(s1, "A1", &hd)
	items := append([]*poItem{}, p.items...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Net > items[j].Net })
	for i, it := range items {
		cn, tn := "", ""
		if c := p.cl.byC[it.Cost]; c != nil {
			cn = c.EN
		}
		if c := p.cl.byT[it.Task]; c != nil {
			tn = c.EN
		}
		row := []interface{}{it.Code, it.Name, it.Unit, it.Lines, it.POs, it.Qty, it.Net, it.Cost, cn}
		if p.mode == "both" {
			row = append(row, it.Task, tn)
		}
		row = append(row, it.SrcL, fmt.Sprintf("%.0f%%", it.Score*100), it.Check)
		ref, _ := excelize.CoordinatesToCellName(1, i+2)
		f.SetSheetRow(s1, ref, &row)
	}
	st, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"DDE7DF"}}})
	last, _ := excelize.CoordinatesToCellName(len(hd), 1)
	f.SetCellStyle(s1, "A1", last, st)
	f.SetColWidth(s1, "B", "B", 55)
	f.SetColWidth(s1, "I", "I", 40)
	f.AutoFilter(s1, "A1:"+last, nil)
	f.SetPanes(s1, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})

	s2 := "ملخص بالـ Cost Code"
	f.NewSheet(s2)
	f.SetSheetView(s2, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
	f.SetSheetRow(s2, "A1", &[]interface{}{"Cost Code", "الاسم", "عدد الأصناف", "عدد السطور", "القيمة قبل الضريبة"})
	type agg struct {
		items, lines int
		net          float64
	}
	m := map[string]*agg{}
	for _, it := range p.items {
		a := m[it.Cost]
		if a == nil {
			a = &agg{}
			m[it.Cost] = a
		}
		a.items++
		a.lines += it.Lines
		a.net += it.Net
	}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return m[keys[i]].net > m[keys[j]].net })
	for i, k := range keys {
		nm := ""
		if c := p.cl.byC[k]; c != nil {
			nm = c.EN
		}
		ref, _ := excelize.CoordinatesToCellName(1, i+2)
		f.SetSheetRow(s2, ref, &[]interface{}{k, nm, m[k].items, m[k].lines, r2(m[k].net)})
	}
	f.SetCellStyle(s2, "A1", "E1", st)
	f.SetColWidth(s2, "B", "B", 45)
	var buf bytes.Buffer
	f.Write(&buf)
	return buf.Bytes()
}

func hPoSave(w http.ResponseWriter, r *http.Request) {
	p := pst
	if p.out == nil {
		fail(w, fmt.Errorf("دوس «كوّد» الأول"))
		return
	}
	base := strings.TrimSuffix(p.name, filepath.Ext(p.name))
	tag := time.Now().Format("2006-01-02")
	kind := "Cost Code"
	if p.mode == "both" {
		kind = "Cost + Task Code"
	}
	run := &Run{Kind: "po", Period: "po:" + tag, Label: "مشتريات — " + base, Source: p.name, Items: p.outN, Amount: p.outAmt,
		Extra:   fmt.Sprintf("%d سطر · %s", p.outN, kind),
		OutName: finSafeName(base) + "_coded.xlsx", RevName: "مراجعة_تكويد_المشتريات_" + finSafeName(base) + ".xlsx"}
	run.User = reqUser(r)
	saveAndRecord(w, run, p.out, p.rev)
}

func pSafe(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if e := recover(); e != nil {
				writeJSON(w, 500, map[string]string{"error": fmt.Sprint("خطأ غير متوقع: ", e)})
			}
		}()
		pst.mu.Lock()
		defer pst.mu.Unlock()
		h(w, r)
	}
}

func registerPurchases(mux *http.ServeMux) {
	loadPoMem()
	regLoad()
	mux.HandleFunc("/api/po/load", pSafe(hPoLoad))
	mux.HandleFunc("/api/po/convert", pSafe(hPoConvert))
	mux.HandleFunc("/api/po/save", pSafe(hPoSave))
}
