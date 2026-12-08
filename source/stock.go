package main

// 2.39: رصيد المخازن (On-hand stock)
// البرنامج بيدوّر على شيت «الرصيد» في نفس ملف المخازن، ويطلّع ملف جاهز لتاب «Opening stock» في PCS
// (اللي بيتمسح ويترفع من جديد كل شهر)، ويقارن متوسط سعر الرصيد بسعر الصرف لكل صنف.

import (
	"bytes"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

type stockItem struct {
	Key    string  `json:"key"`
	Code   string  `json:"code"`
	Name   string  `json:"name"`
	Unit   string  `json:"unit"`
	Qty    float64 `json:"qty"`
	Price  float64 `json:"price"` // متوسط السعر في شيت الرصيد
	Row    int     `json:"row"`
	Task   string  `json:"task,omitempty"`
	Cost   string  `json:"cost,omitempty"`
	IssueP float64 `json:"issueP,omitempty"` // متوسط سعر الصرف لنفس الصنف (مرجّح بالكمية)
	IssueQ float64 `json:"issueQ,omitempty"`
	DiffP  float64 `json:"diffP,omitempty"` // الفرق % (موجب = الصرف أغلى)
}

type stockSheet struct {
	File  string       `json:"file"`
	Sheet string       `json:"sheet"`
	Items []*stockItem `json:"-"`
}

// مفتاح الصنف: الكود لو موجود، وإلا الاسم
func stockKey(code, name string) string {
	if c := strings.TrimSpace(code); c != "" {
		return "c:" + normAr(c)
	}
	return "n:" + normAr(strings.TrimSpace(name))
}

// findStockSheet: يدوّر في ملف واحد على شيت فيه عمود «الرصيد» وعمود «متوسط السعر / السعر»
func findStockSheet(name string, data []byte, skip string) *stockSheet {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	defer f.Close()
	var best *stockSheet
	bestScore := 0
	for _, sh := range f.GetSheetList() {
		if sh == skip {
			continue
		}
		rows, err := f.GetRows(sh, excelize.Options{RawCellValue: true})
		if err != nil || len(rows) < 2 {
			continue
		}
		for hi := 0; hi < len(rows) && hi < 12; hi++ {
			c := map[string]int{"code": -1, "name": -1, "unit": -1, "qty": -1, "price": -1}
			for j, h := range rows[hi] {
				t := strings.ToLower(normH(h))
				if t == "" {
					continue
				}
				switch {
				case c["qty"] < 0 && (strings.Contains(t, normAr("رصيد")) || strings.Contains(t, "balance") || strings.Contains(t, "on hand") || strings.Contains(t, "onhand")):
					c["qty"] = j
				case c["price"] < 0 && (strings.Contains(t, normAr("متوسط")) || strings.Contains(t, normAr("سعر")) || strings.Contains(t, "avg") || strings.Contains(t, "average") || strings.Contains(t, "unit cost") || strings.Contains(t, "price") || strings.Contains(t, "rate")):
					c["price"] = j
				case c["code"] < 0 && (strings.Contains(t, normAr("كود")) || strings.Contains(t, "code")):
					c["code"] = j
				case c["unit"] < 0 && (strings.Contains(t, normAr("وحد")) || t == "unit" || strings.Contains(t, "uom")):
					c["unit"] = j
				case c["name"] < 0 && (strings.Contains(t, normAr("صنف")) || strings.Contains(t, normAr("اسم")) || strings.Contains(t, normAr("بيان")) || strings.Contains(t, "item") || strings.Contains(t, "name") || strings.Contains(t, "description")):
					c["name"] = j
				}
			}
			if c["qty"] < 0 || c["price"] < 0 || (c["code"] < 0 && c["name"] < 0) {
				continue
			}
			sc := 10
			ln := strings.ToLower(normAr(sh))
			if strings.Contains(ln, normAr("رصيد")) || strings.Contains(ln, "stock") || strings.Contains(ln, "balance") {
				sc += 20
			}
			cell := func(r []string, j int) string {
				if j < 0 || j >= len(r) {
					return ""
				}
				return strings.TrimSpace(r[j])
			}
			var items []*stockItem
			for i := hi + 1; i < len(rows); i++ {
				r := rows[i]
				code, nm := cell(r, c["code"]), cell(r, c["name"])
				if code == "" && nm == "" {
					continue
				}
				q, _ := parseNumCell(cell(r, c["qty"]))
				p, _ := parseNumCell(cell(r, c["price"]))
				items = append(items, &stockItem{Key: stockKey(code, nm), Code: code, Name: nm, Unit: cell(r, c["unit"]), Qty: q, Price: p, Row: i + 1})
			}
			if len(items) > 0 && sc > bestScore {
				best, bestScore = &stockSheet{File: name, Sheet: sh, Items: items}, sc
			}
			break
		}
	}
	return best
}

// loadStock: الرصيد من آخر ملف فيه شيت رصيد (لو رفعت كذا شهر، آخر واحد هو الرصيد الحالي)
func (s *storeState) loadStock() {
	s.stock = nil
	files := []sFile{{s.name, s.data}}
	files = append(files, s.extra...)
	for i := len(files) - 1; i >= 0; i-- {
		skip := ""
		if i == 0 {
			skip = s.sheet
		}
		if st := findStockSheet(files[i].name, files[i].data, skip); st != nil {
			s.stock = st
			return
		}
	}
}

// stockCompare: متوسط سعر الصرف لكل صنف في الرصيد + الكود الأغلب من الصرف
func (s *storeState) stockCompare() {
	if s.stock == nil {
		return
	}
	type agg struct {
		q, a  float64
		tasks map[string]float64
	}
	m := map[string]*agg{}
	for _, x := range s.parsed {
		if x.Qty == 0 {
			continue
		}
		k := stockKey(x.Code, x.label())
		g := m[k]
		if g == nil {
			g = &agg{tasks: map[string]float64{}}
			m[k] = g
		}
		if a := x.sheetAmount(); a != 0 {
			g.q += x.Qty
			g.a += a
		}
		if x.Task != "" || x.Cost != "" {
			g.tasks[x.Task+"|"+x.Cost] += math.Abs(x.Qty)
		}
	}
	for _, it := range s.stock.Items {
		it.IssueP, it.IssueQ, it.DiffP = 0, 0, 0
		g := m[it.Key]
		if g == nil && it.Code != "" {
			g = m[stockKey("", it.Name)]
		}
		if g == nil {
			continue
		}
		if g.q != 0 {
			it.IssueP = g.a / g.q
			it.IssueQ = g.q
		}
		if it.Price > 0 && it.IssueP > 0 {
			it.DiffP = (it.IssueP - it.Price) / it.Price * 100
		}
		bk, bq := "", 0.0
		for k, q := range g.tasks {
			if q > bq {
				bk, bq = k, q
			}
		}
		if bk != "" {
			p := strings.SplitN(bk, "|", 2)
			it.Task, it.Cost = p[0], p[1]
		}
	}
}

// stockInfo: اللي بيتبعت للصفحة بعد «التالي»
func (s *storeState) stockInfo() map[string]interface{} {
	if s.stock == nil {
		return nil
	}
	s.stockCompare()
	n, val, noP := 0, 0.0, 0
	var cmp []*stockItem
	for _, it := range s.stock.Items {
		if it.Qty <= 0 {
			continue
		}
		n++
		val += it.Qty * it.Price
		if it.Price <= 0 {
			noP++
		}
		if it.Price > 0 && it.IssueP > 0 && math.Abs(it.DiffP) >= 0.05 {
			cmp = append(cmp, it)
		}
	}
	sort.SliceStable(cmp, func(i, j int) bool { return math.Abs(cmp[i].DiffP) > math.Abs(cmp[j].DiffP) })
	return map[string]interface{}{"file": s.stock.File, "sheet": s.stock.Sheet, "items": n, "value": r2(val), "noPrice": noP, "compare": cmp}
}

// sheetAmount: قيمة البند زي ما هي في الشيت (قبل ما نغيّر سعره لسعر الرصيد)
func (x *sRow) sheetAmount() float64 {
	if x.pxOrig != nil {
		o := *x.pxOrig
		if o.hasA && o.amount != 0 {
			return r2(o.amount)
		}
		return r2(o.rate * x.Qty)
	}
	return x.amount()
}

type pxSave struct {
	rate, amount float64
	hasR, hasA   bool
	by           string
}

// applyStockChoice: «سعر الرصيد» لصنف ← بنود الصرف بتاعته بتاخد سعر الرصيد (وبترجع لأصلها بعد التحويل)
func (s *storeState) applyStockChoice(choice map[string]string) (restore func()) {
	var touched []*sRow
	if s.stock == nil || len(choice) == 0 {
		return func() {}
	}
	price := map[string]float64{}
	for _, it := range s.stock.Items {
		if choice[it.Key] == "stock" && it.Price > 0 {
			price[it.Key] = it.Price
			if it.Code != "" {
				price[stockKey("", it.Name)] = it.Price
			}
		}
	}
	for _, x := range s.parsed {
		p, ok := price[stockKey(x.Code, x.label())]
		if !ok {
			p, ok = price[stockKey("", x.label())]
		}
		if !ok || x.Qty == 0 || x.amount() == 0 {
			continue
		}
		x.pxOrig = &pxSave{x.Rate, x.Amount, x.HasR, x.HasA, x.PriceBy}
		x.Rate, x.HasR, x.Amount, x.HasA = p, true, 0, false
		touched = append(touched, x)
	}
	return func() {
		for _, x := range touched {
			o := x.pxOrig
			x.Rate, x.Amount, x.HasR, x.HasA, x.PriceBy = o.rate, o.amount, o.hasR, o.hasA, o.by
			x.pxOrig = nil
		}
	}
}

// buildStockFile: ملف «Opening stock» لـ PCS + جدول المراجعة
func (s *storeState) buildStockFile(tag string, cutoff time.Time, choice map[string]string) ([]byte, [][]interface{}, map[string]interface{}, error) {
	if s.stock == nil {
		return nil, nil, nil, nil
	}
	s.stockCompare()
	f := excelize.NewFile()
	sh := "Data"
	f.SetSheetName("Sheet1", sh)
	// PCS (Opening stock) بيقبل Cost Code اختياري — من غيره بيطلّع تحذير. Task Code مالوش مكان هنا (بيتحط وقت الصرف)
	hdr := []interface{}{"Resource Code", "Resource Name", "Unit", "Qty", "Unit Cost", "Amount", "Cost Code", "Remarks"}
	f.SetSheetRow(sh, "A1", &hdr)
	hs, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"D9E7E2"}, Pattern: 1}})
	f.SetCellStyle(sh, "A1", "H1", hs)
	rev := [][]interface{}{{"الكود", "الصنف", "الوحدة", "الرصيد", "متوسط سعر الرصيد", "متوسط سعر الصرف", "الفرق %", "السعر اللي اتاخد", "القيمة", "Task Code", "Cost Code", "ملاحظة"}}
	monthLbl := arMonthLabel(tag)
	n, noP, nIssue := 0, 0, 0
	var val float64
	taskVal := map[string]float64{}
	row := 2
	ac := s.newAutoCoder()
	for _, it := range s.stock.Items {
		if it.Qty <= 0 {
			continue
		}
		p := it.Price
		note := "رصيد " + monthLbl
		took := "الرصيد"
		if choice[it.Key] == "issue" && it.IssueP > 0 {
			p = math.Round(it.IssueP*1e6) / 1e6
			took = "الصرف"
			nIssue++
			note += fmt.Sprintf(" — السعر من الصرف (الرصيد كان %s)", fmtNum(it.Price))
		}
		if p <= 0 {
			noP++
			p = 0
			note = "⚠ غير مسعر في شيت الرصيد — " + note
			took = "—"
		}
		if it.Task == "" && it.Cost == "" {
			c, ok := s.stockCodes[it.Key]
			if !ok {
				c = s.stockCodes[stockKey("", it.Name)]
			}
			it.Task, it.Cost = c[0], c[1]
		}
		if it.Task == "" && it.Cost == "" && ac != nil { // مااتصرفش منه الشهر ده: كوّده زي أي صنف
			tp, cp := ac.code(&sRow{Code: it.Code, Name: it.Name, Unit: it.Unit, Qty: it.Qty, key: stockKey(it.Code, it.Name)})
			it.Task, it.Cost = tp.Code, cp.Code
		}
		amt := r2(p * it.Qty)
		vals := []interface{}{it.Code, it.Name, it.Unit, it.Qty, p, amt, it.Cost, note}
		cellA, _ := excelize.CoordinatesToCellName(1, row)
		f.SetSheetRow(sh, cellA, &vals)
		row++
		n++
		val += amt
		t := it.Task
		if t == "" {
			t = "(مااتصرفش منه الشهر ده)"
		}
		taskVal[t] += amt
		var ip, dp interface{} = "", ""
		if it.IssueP > 0 {
			ip = math.Round(it.IssueP*100) / 100
			if it.Price > 0 {
				dp = math.Round(it.DiffP*10) / 10
			}
		}
		rev = append(rev, []interface{}{it.Code, it.Name, it.Unit, it.Qty, it.Price, ip, dp, took, amt, it.Task, it.Cost, note})
	}
	for i, w := range []float64{16, 48, 10, 12, 12, 14, 12, 40} {
		cn, _ := excelize.ColumnNumberToName(i + 1)
		f.SetColWidth(sh, cn, cn, w)
	}
	// شيت التعليمات
	f.NewSheet("Instructions")
	ins := [][]interface{}{
		{"اكشوالات — رصيد المخازن (Opening stock)"},
		{"الفترة", monthLbl},
		{"تاريخ القطع (Cut-off) في PCS", cutoff.Format("2006-01-02")},
		{"عدد الأصناف", n},
		{"القيمة", r2(val)},
		{""},
		{"في PCS: Procurement & Warehouse ← Import Opening Stock / Past Issues ← تاب Opening stock"},
		{"1) امسح رصيد الشهر اللي فات (زرار Undo جنبه في جدول Imports)"},
		{"2) حط تاريخ القطع، وارفع الملف ده، ودوس Import"},
	}
	for i, r := range ins {
		c, _ := excelize.CoordinatesToCellName(1, i+1)
		f.SetSheetRow("Instructions", c, &r)
	}
	f.SetColWidth("Instructions", "A", "A", 70)
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, nil, nil, err
	}
	var tv []map[string]interface{}
	for k, v := range taskVal {
		tv = append(tv, map[string]interface{}{"task": k, "value": r2(v)})
	}
	sort.Slice(tv, func(i, j int) bool { return tv[i]["value"].(float64) > tv[j]["value"].(float64) })
	sum := map[string]interface{}{"items": n, "value": r2(val), "noPrice": noP, "fromIssue": nIssue, "cutoff": cutoff.Format("2006-01-02"),
		"sheet": s.stock.Sheet, "file": s.stock.File, "byTask": tv}
	return buf.Bytes(), rev, sum, nil
}

func fmtNum(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s
}

func hStoreSaveStock(w http.ResponseWriter, r *http.Request) {
	if sst.stockOut == nil {
		fail(w, fmt.Errorf("مفيش ملف رصيد — حوّل الأول (ولازم الملف يكون فيه شيت «الرصيد»)"))
		return
	}
	run := &Run{Kind: "stock", Period: sst.outTag, Label: "رصيد مخازن " + sst.outLabel, Source: sst.srcName() + " — " + sst.stock.Sheet,
		Items: sst.stockItems, Amount: sst.stockValue,
		OutName: "PCS_Opening_Stock_" + sst.outTag + ".xlsx"}
	run.User = reqUser(r)
	saveAndRecord(w, run, sst.stockOut, nil)
}
