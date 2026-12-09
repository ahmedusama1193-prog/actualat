package main

// 2.15: أصناف من غير سعر في شيت المخازن
// 1) البرنامج بيدور على سعر نفس الصنف في أقرب شهر (قبل أو بعد) في نفس الشيت/الملفات
// 2) اللي مالقاش ليه سعر بيظهر في جدول قبل التحويل وانت بتكتب سعره (وبيتحفظ للمرة الجاية كاقتراح)

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/xuri/excelize/v2"
)

func monthIdx(k string) int {
	var y, m int
	if len(k) >= 7 {
		for _, c := range k[:4] {
			y = y*10 + int(c-'0')
		}
		m = int(k[5]-'0')*10 + int(k[6]-'0')
	}
	return y*12 + m
}

type noPriceItem struct {
	Key    string   `json:"key"`
	Code   string   `json:"code"`
	Name   string   `json:"name"`
	Unit   string   `json:"unit"`
	Rows   int      `json:"rows"`
	Qty    float64  `json:"qty"`
	Months []string `json:"months"`
	Saved  float64  `json:"saved,omitempty"` // آخر سعر دخلته للصنف ده
}

type fillLine struct {
	Code  string  `json:"code"`
	Name  string  `json:"name"`
	Unit  string  `json:"unit"`
	Rows  int     `json:"rows"`
	Qty   float64 `json:"qty"`
	From  string  `json:"from"`
	Price float64 `json:"price"`
	Amt   float64 `json:"amount"`
}

func nameKey(x *sRow) string { return "n:" + normAr(x.label()) }

// fillPrices: بعد parse — بيحط سعر أقرب شهر للأصناف اللي مالهاش سعر، ويرجّع اللي مالقاش ليها سعر
func (s *storeState) fillPrices() []*noPriceItem {
	type acc struct {
		q, a float64
		px   []float64 // 2.41: سعر الوحدة لكل بند (عشان الوسيط)
	}
	byKey := map[string]map[string]*acc{} // key -> month -> sums
	add := func(k, m string, q, a float64) {
		if byKey[k] == nil {
			byKey[k] = map[string]*acc{}
		}
		if byKey[k][m] == nil {
			byKey[k][m] = &acc{}
		}
		byKey[k][m].q += q
		byKey[k][m].a += a
		if q != 0 {
			byKey[k][m].px = append(byKey[k][m].px, a/q)
		}
	}
	for _, x := range s.parsed {
		x.NoPrice, x.Fill, x.FillM, x.PriceBy, x.FillName = false, 0, "", "", ""
		if x.Qty == 0 {
			continue
		}
		if x.amount() == 0 {
			x.NoPrice = true
			continue
		}
		m := "0000-00"
		if x.HasD {
			m = x.Date.Format("2006-01")
		}
		add(x.key, m, x.Qty, x.amount())
		if nk := nameKey(x); nk != x.key {
			add(nk, m, x.Qty, x.amount())
		}
	}
	nearest := func(k string, x *sRow) (float64, string) {
		ms := byKey[k]
		if len(ms) == 0 {
			return 0, ""
		}
		var keys []string
		for m := range ms {
			if ms[m].q != 0 && ms[m].a != 0 {
				keys = append(keys, m)
			}
		}
		if len(keys) == 0 {
			return 0, ""
		}
		sort.Strings(keys)
		best, bd := "", math.MaxInt32
		if !x.HasD {
			best = keys[len(keys)-1] // من غير تاريخ: آخر شهر
		} else {
			t := monthIdx(x.Date.Format("2006-01"))
			for _, m := range keys {
				if m == "0000-00" {
					continue
				}
				d := monthIdx(m) - t
				if d < 0 {
					d = -d
				}
				if d < bd { // التعادل: الشهر اللي قبل (الأقدم) لأنه اتشاف الأول
					best, bd = m, d
				}
			}
			if best == "" {
				best = keys[0]
			}
		}
		// 2.41: الوسيط بدل المتوسط — بند واحد سعره غلط (زي 2,561 على ماسورة) مابيبوظش سعر الشهر.
		// ولو سعر الشهر ده بعيد عن سعر الصنف في كل الشهور (أكتر من 3 أضعاف أو أقل من التلت) بناخد وسيط كل الشهور.
		p := medianOf(ms[best].px)
		var mm []float64
		for _, k2 := range keys {
			if v := medianOf(ms[k2].px); v > 0 {
				mm = append(mm, v)
			}
		}
		if len(mm) >= 3 {
			if g := medianOf(mm); g > 0 && (p/g > 3 || p/g < 1.0/3) {
				return g, "all"
			}
		}
		return p, best
	}
	// أسماء الأصناف اللي ليها سعر (للبحث بأقرب اسم)
	var plist []*pfName
	seenN := map[string]bool{}
	for _, x := range s.parsed {
		if x.NoPrice || x.Qty == 0 {
			continue
		}
		if k := nameKey(x); !seenN[k] && byKey[k] != nil {
			seenN[k] = true
			plist = append(plist, &pfName{name: x.label(), key: k, tk: pfTokens(x.label())})
		}
	}
	items := map[string]*noPriceItem{}
	var order []string
	for _, x := range s.parsed {
		if !x.NoPrice {
			continue
		}
		p, m := nearest(x.key, x)
		if p == 0 {
			p, m = nearest(nameKey(x), x)
		}
		like := ""
		if p == 0 { // نفس الصنف مكتوب بشكل مختلف شوية (مسافة/حرف/ترتيب كلام) — بنفس المقاسات
			if c := pfBest(x.label(), plist); c != nil {
				p, m = nearest(c.key, x)
				like = c.name
			}
		}
		if p != 0 {
			x.Fill, x.FillM, x.PriceBy, x.FillName = p, m, "month", like
			x.Rate, x.HasR = p, true
			continue
		}
		it := items[x.key]
		if it == nil {
			it = &noPriceItem{Key: x.key, Code: x.Code, Name: x.label(), Unit: x.Unit}
			smem.mu.Lock()
			it.Saved = smem.Prices[x.key]
			smem.mu.Unlock()
			items[x.key] = it
			order = append(order, x.key)
		}
		it.Rows++
		it.Qty += x.Qty
		if x.HasD {
			mk := x.Date.Format("2006-01")
			if len(it.Months) == 0 || it.Months[len(it.Months)-1] != mk {
				dup := false
				for _, v := range it.Months {
					dup = dup || v == mk
				}
				if !dup {
					it.Months = append(it.Months, mk)
				}
			}
		}
	}
	out := make([]*noPriceItem, 0, len(order))
	for _, k := range order {
		it := items[k]
		it.Qty = r2(it.Qty)
		sort.Strings(it.Months)
		for i, m := range it.Months {
			it.Months[i] = arMonthLabel(m)
		}
		out = append(out, it)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Qty > out[j].Qty })
	return out
}

// applyPrices: قبل التحويل — الأسعار اللي كتبتها للأصناف اللي مالقاش ليها سعر
func (s *storeState) applyPrices(pr map[string]float64) {
	for _, x := range s.parsed {
		if !x.NoPrice || x.PriceBy == "month" {
			continue
		}
		x.Rate, x.HasR, x.PriceBy = 0, false, ""
		if p := pr[x.key]; p > 0 {
			x.Rate, x.HasR, x.PriceBy = p, true, "user"
		}
	}
	if len(pr) > 0 {
		smem.mu.Lock()
		for k, p := range pr {
			if p > 0 {
				smem.Prices[k] = p
			}
		}
		smem.mu.Unlock()
		saveStoreMem()
	}
}

// fillSummary: الأصناف اللي خدت سعر من شهر تاني (للعرض وشيت «الأسعار»)
func (s *storeState) fillSummary() map[string]interface{} {
	lines := s.priceLines("month", nil)
	var amt float64
	rows := 0
	for _, l := range lines {
		amt += l.Amt
		rows += l.Rows
	}
	return map[string]interface{}{"items": len(lines), "rows": rows, "amount": r2(amt), "lines": lines}
}

func (s *storeState) priceLines(by string, sel map[string]bool) []*fillLine {
	m := map[string]*fillLine{}
	var order []string
	for _, x := range s.parsed {
		if !x.NoPrice || x.PriceBy != by {
			continue
		}
		if sel != nil && x.HasD && !sel[x.Date.Format("2006-01")] {
			continue
		}
		k := x.key + "|" + x.FillM + "|" + x.FillName
		l := m[k]
		if l == nil {
			from := "سعر دخلته"
			if by == "month" {
				from = arMonthLabel(x.FillM)
				if x.FillM == "all" {
					from = "وسيط سعر الصنف في كل الشهور (سعر أقرب شهر كان بعيد)"
				}
				if x.FillM == "0000-00" {
					from = "صفوف من غير تاريخ"
				}
				if x.FillName != "" {
					from += " — صنف بنفس الاسم تقريبًا: " + x.FillName
				}
			}
			l = &fillLine{Code: x.Code, Name: x.label(), Unit: x.Unit, From: from, Price: math.Round(x.Rate*1e4) / 1e4}
			m[k] = l
			order = append(order, k)
		}
		l.Rows++
		l.Qty += x.Qty
		l.Amt += x.amount()
	}
	out := make([]*fillLine, 0, len(order))
	for _, k := range order {
		l := m[k]
		l.Qty, l.Amt = r2(l.Qty), r2(l.Amt)
		out = append(out, l)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Amt > out[j].Amt })
	return out
}

// fillUnits (2.15): صفوف من غير وحدة (مثلاً ملف مافيهوش عمود الوحدة) ← وحدة نفس الصنف من أقرب شهر فيه وحدة
func (s *storeState) fillUnits() map[string]interface{} {
	byKey := map[string]map[string]string{} // key -> month -> unit
	add := func(k, m, u string) {
		if byKey[k] == nil {
			byKey[k] = map[string]string{}
		}
		if _, ok := byKey[k][m]; !ok {
			byKey[k][m] = u
		}
	}
	for _, x := range s.parsed {
		if x.Unit == "" {
			continue
		}
		m := "0000-00"
		if x.HasD {
			m = x.Date.Format("2006-01")
		}
		add(x.key, m, x.Unit)
		add(nameKey(x), m, x.Unit)
	}
	pick := func(k string, x *sRow) string {
		ms := byKey[k]
		if len(ms) == 0 {
			return ""
		}
		best, bd := "", math.MaxInt32
		for m, u := range ms {
			d := 0
			if x.HasD && m != "0000-00" {
				d = monthIdx(m) - monthIdx(x.Date.Format("2006-01"))
				if d < 0 {
					d = -d
				}
			} else {
				d = 1 << 20
			}
			if d < bd || (d == bd && m < best) {
				best, bd = m, d
				_ = u
			}
		}
		return ms[best]
	}
	rows, items, miss := 0, map[string]bool{}, map[string]bool{}
	for _, x := range s.parsed {
		if x.Unit != "" {
			continue
		}
		u := pick(x.key, x)
		if u == "" {
			u = pick(nameKey(x), x)
		}
		if u == "" {
			miss[x.key] = true
			continue
		}
		x.Unit = u
		rows++
		items[x.key] = true
	}
	return map[string]interface{}{"rows": rows, "items": len(items), "missing": len(miss)}
}

// 2.16: أسعار من ملف إكسيل — بس لما تختار «أيوه» في شاشة الأصناف اللي من غير سعر
// الملف: أي شيت فيه كود الصنف و/أو اسم الصنف + السعر (أو القيمة والكمية). البرنامج بيلاقي الشيت والعناوين لوحده.
func hStorePriceFile(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(200 << 20); err != nil {
		fail(w, fmt.Errorf("اختار ملف"))
		return
	}
	fh, hdr, err := r.FormFile("file")
	if err != nil {
		fail(w, fmt.Errorf("اختار ملف"))
		return
	}
	defer fh.Close()
	data, _ := io.ReadAll(fh)
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		fail(w, fmt.Errorf("مش قادر أفتح الملف: %v", err))
		return
	}
	defer f.Close()
	type cand struct {
		sheet                       string
		rows                        [][]string
		h                           int
		code, name, price, amt, qty int
		n                           int
	}
	var best *cand
	for _, sh := range f.GetSheetList() {
		rows, err := f.GetRows(sh, excelize.Options{RawCellValue: true})
		if err != nil || len(rows) < 2 {
			continue
		}
		h, cols := pfHeader(rows)
		if h < 0 {
			continue
		}
		c := &cand{sheet: sh, rows: rows, h: h, code: cols[0], name: cols[1], price: cols[2], amt: cols[3], qty: cols[4]}
		// الشيت اللي فيه أكتر صفوف بسعر هو اللي بيتاخد
		for i := h + 1; i < len(rows); i++ {
			r := rows[i]
			j := c.price
			if j < 0 {
				j = c.amt
			}
			if j >= 0 && j < len(r) {
				if v, ok := numv(strings.TrimSpace(r[j])); ok && v != 0 {
					c.n++
				}
			}
		}
		if c.n > 0 && (best == nil || c.n > best.n) {
			best = c
		}
	}
	if best == nil {
		fail(w, fmt.Errorf("مالقيتش في الملف شيت فيه عمود كود الصنف أو اسمه + عمود السعر"))
		return
	}
	type acc struct {
		q, a, p float64
		n       int
	}
	byCode, byName := map[string]*acc{}, map[string]*acc{}
	var plist []*pfName
	codeName := map[string]string{}
	get := func(r []string, j int) string {
		if j < 0 || j >= len(r) {
			return ""
		}
		return strings.TrimSpace(r[j])
	}
	put := func(m map[string]*acc, k string, q, a, p float64) {
		if k == "" {
			return
		}
		x := m[k]
		if x == nil {
			x = &acc{}
			m[k] = x
		}
		if q != 0 && a != 0 {
			x.q += q
			x.a += a
		}
		if p != 0 {
			x.p += p
			x.n++
		}
	}
	lines := 0
	for i := best.h + 1; i < len(best.rows); i++ {
		r := best.rows[i]
		p, _ := numv(get(r, best.price))
		q, _ := numv(get(r, best.qty))
		a, _ := numv(get(r, best.amt))
		if p == 0 && (q == 0 || a == 0) {
			continue
		}
		lines++
		code, name := get(r, best.code), cleanS(get(r, best.name))
		if code != "" {
			put(byCode, "c:"+normAr(code), q, a, p)
			if _, ok := codeName[normAr(code)]; !ok {
				codeName[normAr(code)] = name
			}
		}
		if name != "" {
			k := "n:" + normAr(name)
			if byName[k] == nil {
				plist = append(plist, &pfName{name: name, key: k, tk: pfTokens(name)})
			}
			put(byName, k, q, a, p)
		}
	}
	val := func(x *acc) float64 {
		if x == nil {
			return 0
		}
		if x.q != 0 && x.a != 0 {
			return x.a / x.q
		}
		if x.n > 0 {
			return x.p / float64(x.n)
		}
		return 0
	}
	// طابق على الأصناف اللي لسه من غير سعر — باسم الصنف بس (مش بالكود): نفس الاسم، وإلا أقرب اسم
	matched := map[string]float64{}
	names := map[string]string{}
	seen := map[string]bool{}
	for _, x := range sst.parsed {
		if !x.NoPrice || x.PriceBy == "month" || seen[x.key] {
			continue
		}
		seen[x.key] = true
		p, nm := 0.0, ""
		if x.Code != "" { // بالكود الأول
			if a := byCode["c:"+normAr(x.Code)]; a != nil {
				p, nm = val(a), codeName[normAr(x.Code)]
			}
		}
		if p == 0 { // بنفس الاسم
			p = val(byName[nameKey(x)])
		}
		if p == 0 { // بأقرب اسم — عربي أو إنجليزي
			if cs := pfMatches(x.label(), plist); len(cs) > 0 {
				sum := 0.0
				for _, c := range cs {
					sum += val(byName[c.key])
				}
				p, nm = sum/float64(len(cs)), cs[0].name
				if len(cs) > 1 {
					nm = fmt.Sprintf("%s (+%d صنف شبهه — متوسط سعرهم)", nm, len(cs)-1)
				}
			}
		}
		if p > 0 {
			matched[x.key] = math.Round(p*1e4) / 1e4
			if nm != "" {
				names[x.key] = nm
			}
		}
	}
	writeJSON(w, 200, map[string]interface{}{"file": hdr.Filename, "sheet": best.sheet, "lines": lines,
		"matched": matched, "names": names, "count": len(matched), "total": len(seen)})
}

// pfHeader: عناوين ملف الأسعار بمرونة (أي عنوان «فيه» الكلمة): صف العناوين و [كود، اسم، سعر، قيمة، كمية]
func pfHeader(rows [][]string) (int, [5]int) {
	has := func(n string, ws ...string) bool {
		for _, w := range ws {
			if strings.Contains(n, normAr(w)) {
				return true
			}
		}
		return false
	}
	bestH, bestS := -1, 0
	var bestC [5]int
	for i := 0; i < len(rows) && i < 40; i++ {
		c := [5]int{-1, -1, -1, -1, -1}
		cs := [5]int{}
		set := func(k, j, pr int) {
			if c[k] < 0 || pr > cs[k] {
				c[k], cs[k] = j, pr
			}
		}
		for j, x := range rows[i] {
			n := normH(x)
			if n == "" || len([]rune(n)) > 40 {
				continue
			}
			skip := has(n, "مستوي", "تصنيف", "تاسك", "task", "cost", "تكلفه", "level", "نسبه", "%")
			switch {
			case !skip && has(n, "كود", "code", "رقم الصنف", "رقم البند"):
				pr := 1
				if has(n, "صنف", "بند", "item", "ماده", "resource") {
					pr = 3
				} else if n == "كود" || n == "code" || n == "الكود" {
					pr = 2
				}
				set(0, j, pr)
			case has(n, "سعر", "price", "rate", "unit cost", "الفئه"):
				pr := 1
				if has(n, "وحده", "unit") {
					pr = 2
				}
				set(2, j, pr)
			case has(n, "كميه", "qty", "quantity"):
				set(4, j, 1)
			case has(n, "قيمه", "اجمالي", "amount", "total", "value"):
				set(3, j, 1)
			case !skip && has(n, "اسم", "الصنف", "البند", "الوصف", "بيان", "item", "description", "name", "material", "ماده"):
				pr := 1
				if has(n, "اسم", "name") {
					pr = 2
				}
				set(1, j, pr)
			}
		}
		if c[0] < 0 && c[1] < 0 {
			continue
		}
		if c[2] < 0 && (c[3] < 0 || c[4] < 0) {
			continue
		}
		sc := 0
		for _, v := range c {
			if v >= 0 {
				sc++
			}
		}
		if sc > bestS {
			bestH, bestS, bestC = i, sc, c
		}
	}
	return bestH, bestC
}

type pfName struct {
	name, key string
	tk        map[string]bool
}

var reNumUnit = regexp.MustCompile(`(\d+(?:\.\d+)?)`)

// pfTokens: كلمات الاسم (عربي/إنجليزي) + الأرقام لوحدها + توحيد الوحدات (مم=mm، سم=cm)
func pfTokens(s string) map[string]bool {
	s = normAr(s)
	s = strings.NewReplacer("×", " ", "*", " x ", "\\", " ", "\"", " ", "'", " ").Replace(s)
	out := map[string]bool{}
	// كلمة فيها شرطة (ppr-uv) بتتحسب كمان ملزوقة (ppruv)
	for _, w := range strings.Fields(s) {
		if strings.Contains(w, "-") || strings.Contains(w, "/") {
			j := strings.NewReplacer("-", "", "/", "").Replace(w)
			if j != "" && !isNum(j) {
				out[j] = true
			}
		}
	}
	s = reNumUnit.ReplaceAllString(s, " $1 ")
	for _, w := range strings.FieldsFunc(s, func(r rune) bool {
		return !(r >= '0' && r <= '9' || r == '.' || r >= 'a' && r <= 'z' || r >= 0x0621 && r <= 0x064A)
	}) {
		w = strings.Trim(w, ".")
		switch w {
		case "مم", "ملي", "ملم":
			w = "mm"
		case "سم":
			w = "cm"
		case "م", "متر":
			w = "m"
		case "وات", "watt":
			w = "w"
		case "انش", "بوصه", "inches", "in":
			w = "inch"
		case "كجم", "كيلو", "kgs":
			w = "kg"
		case "x", "", "و", "of", "with", "and", "the", "for", "size", "مقاس", "نوع", "ref":
			continue
		}
		if strings.HasPrefix(w, "ال") && len([]rune(w)) > 4 {
			w = string([]rune(w)[2:])
		}
		if w == "" {
			continue
		}
		out[canonWord(w)] = true
	}
	if out["pipe"] && out["electrical"] { // ماسورة كهرباء = conduit
		out["conduit"] = true
		delete(out, "pipe")
		delete(out, "electrical")
	}
	return out
}

func isNum(w string) bool { return w != "" && strings.Trim(w, "0123456789.") == "" }

// pfBest / pfMatches: أقرب اسم — لازم معظم كلمات اسم الصنف (بعد الترجمة عربي↔إنجليزي) تكون موجودة، والمقاسات (الأرقام) كلها موجودة.
// لو فيه كذا اسم بنفس الدرجة (زي خوذة بكذا لون) بيرجعهم كلهم والسعر بيبقى متوسطهم.
func pfMatches(name string, list []*pfName) []*pfName {
	a := pfTokens(name)
	if len(a) == 0 {
		return nil
	}
	wa := 0
	for w := range a {
		if !isNum(w) && !unitTok[w] {
			wa++
		}
	}
	if wa == 0 {
		return nil
	}
	var out []*pfName
	bc, bj := 0.0, 0.0
	for _, c := range list {
		n, wh, numA, numHit := 0, 0, 0, 0
		for w := range a {
			hit := c.tk[w]
			if hit {
				n++
			}
			if isNum(w) {
				numA++
				if hit {
					numHit++
				}
			} else if !unitTok[w] && hit {
				wh++
			}
		}
		if numHit < numA || wh == 0 || (wa >= 2 && wh < 2) {
			continue
		}
		cov := float64(wh) / float64(wa)
		if cov < 0.6 {
			continue
		}
		j := float64(n) / float64(len(a)+len(c.tk)-n)
		if j < 0.12 { // اسم طويل فيه الكلمة بالصدفة (زي باب كامل فيه «Lock») — مش نفس الصنف
			continue
		}
		switch {
		case cov > bc+1e-9 || (cov > bc-1e-9 && j > bj+1e-9):
			out, bc, bj = []*pfName{c}, cov, j
		case cov > bc-1e-9 && j > bj-1e-9:
			out = append(out, c)
		}
	}
	return out
}

func pfBest(name string, list []*pfName) *pfName {
	if m := pfMatches(name, list); len(m) > 0 {
		return m[0]
	}
	return nil
}

var unitTok = map[string]bool{"mm": true, "cm": true, "m": true, "inch": true, "w": true, "kg": true, "l": true, "v": true, "pcs": true}

// 2.21: تصدير الأصناف اللي من غير سعر لإكسيل — تسعّرها برّه وترفع نفس الملف تاني من «أيوه، استخدم ملف»
func hStoreNoPriceExport(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Prices map[string]float64 `json:"prices"`
		Only   bool               `json:"only"` // اللي لسه من غير سعر بس
	}
	json.NewDecoder(r.Body).Decode(&b)
	var list []*noPriceItem
	for _, it := range sst.noPrice {
		if b.Only && b.Prices[it.Key] > 0 {
			continue
		}
		list = append(list, it)
	}
	if len(list) == 0 {
		fail(w, fmt.Errorf("مفيش أصناف من غير سعر"))
		return
	}
	f := excelize.NewFile()
	defer f.Close()
	sh := "أصناف من غير سعر"
	f.SetSheetName("Sheet1", sh)
	t := true
	f.SetSheetView(sh, 0, &excelize.ViewOptions{RightToLeft: &t})
	hs, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"163F33"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true}})
	ph, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "163F33"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"E3895B"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true}})
	pc, _ := f.NewStyle(&excelize.Style{Fill: excelize.Fill{Type: "pattern", Color: []string{"FFF4D6"}, Pattern: 1}, NumFmt: 4,
		Border:     []excelize.Border{{Type: "left", Color: "E3895B", Style: 1}, {Type: "right", Color: "E3895B", Style: 1}, {Type: "bottom", Color: "E8DCC0", Style: 1}},
		Protection: &excelize.Protection{Locked: false}})
	nf, _ := f.NewStyle(&excelize.Style{NumFmt: 4})
	hdr := []string{"كود الصنف", "اسم الصنف", "الوحدة", "عدد البنود", "الكمية", "الشهور", "سعر الوحدة", "القيمة"}
	for i, h := range hdr {
		c, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue(sh, c, h)
	}
	f.SetCellStyle(sh, "A1", "F1", hs)
	f.SetCellStyle(sh, "G1", "H1", ph)
	f.SetRowHeight(sh, 1, 30)
	for i, it := range list {
		row := i + 2
		set := func(col int, v interface{}) {
			c, _ := excelize.CoordinatesToCellName(col, row)
			f.SetCellValue(sh, c, v)
		}
		set(1, it.Code)
		set(2, it.Name)
		set(3, it.Unit)
		set(4, it.Rows)
		set(5, it.Qty)
		set(6, strings.Join(it.Months, "، "))
		p := b.Prices[it.Key]
		if p <= 0 {
			p = it.Saved
		}
		if p > 0 {
			set(7, p)
		}
		f.SetCellFormula(sh, fmt.Sprintf("H%d", row), fmt.Sprintf(`IF(G%d="","",G%d*E%d)`, row, row, row))
		f.SetCellStyle(sh, fmt.Sprintf("G%d", row), fmt.Sprintf("G%d", row), pc)
		f.SetCellStyle(sh, fmt.Sprintf("E%d", row), fmt.Sprintf("E%d", row), nf)
		f.SetCellStyle(sh, fmt.Sprintf("H%d", row), fmt.Sprintf("H%d", row), nf)
	}
	for i, wd := range []float64{16, 48, 10, 11, 12, 26, 14, 14} {
		cn, _ := excelize.ColumnNumberToName(i + 1)
		f.SetColWidth(sh, cn, cn, wd)
	}
	f.SetPanes(sh, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	f.AutoFilter(sh, fmt.Sprintf("A1:H%d", len(list)+1), nil)
	buf, err := f.WriteToBuffer()
	if err != nil {
		fail(w, err)
		return
	}
	name := "أصناف_من_غير_سعر"
	if !b.Only {
		name = "أصناف_الأسعار_الناقصة_كلها"
	}
	p, err := saveDialog(name + ".xlsx")
	if err != nil {
		fail(w, err)
		return
	}
	if p == "" {
		writeJSON(w, 200, map[string]string{})
		return
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		fail(w, fmt.Errorf("مقدرتش أحفظ الملف — لو مفتوح في Excel اقفله وجرّب تاني"))
		return
	}
	setSetting("lastDir", filepath.Dir(p))
	writeJSON(w, 200, map[string]interface{}{"path": p, "items": len(list)})
}

func medianOf(v []float64) float64 {
	var a []float64
	for _, x := range v {
		if x > 0 {
			a = append(a, x)
		}
	}
	if len(a) == 0 {
		return 0
	}
	sort.Float64s(a)
	n := len(a)
	if n%2 == 1 {
		return a[n/2]
	}
	return (a[n/2-1] + a[n/2]) / 2
}

// ------------------------------------------------------------------ 2.41: الأسعار الشاذة
// بند سعره في الشيت أكتر من 3 أضعاف أو أقل من التلت من سعر نفس الصنف في باقي الشهور (وسيط كل شهر، شهرين على الأقل)
type outlierRow struct {
	x      *sRow
	Month  string  `json:"month"`
	Code   string  `json:"code"`
	Name   string  `json:"name"`
	Unit   string  `json:"unit"`
	Qty    float64 `json:"qty"`
	Price  float64 `json:"price"`
	Usual  float64 `json:"usual"`
	Diff   float64 `json:"diff"`
	File   string  `json:"file"`
}

func (s *storeState) findOutliers() []*outlierRow {
	type mp map[string][]float64
	by := map[string]mp{}
	month := func(x *sRow) string {
		if x.HasD {
			return x.Date.Format("2006-01")
		}
		return ""
	}
	own := func(x *sRow) bool { return x.Qty != 0 && x.amount() != 0 && x.PriceBy == "" && !x.NoPrice }
	for _, x := range s.parsed {
		if !own(x) {
			continue
		}
		m := month(x)
		if m == "" {
			continue
		}
		for _, k := range []string{x.key, nameKey(x)} {
			if by[k] == nil {
				by[k] = mp{}
			}
			by[k][m] = append(by[k][m], x.unitCost())
		}
	}
	usual := func(k, m string) (float64, int) {
		var mm []float64
		for mo, v := range by[k] {
			if mo != m {
				if p := medianOf(v); p > 0 {
					mm = append(mm, p)
				}
			}
		}
		return medianOf(mm), len(mm)
	}
	var out []*outlierRow
	for _, x := range s.parsed {
		if !own(x) {
			continue
		}
		m := month(x)
		if m == "" {
			continue
		}
		u, n := usual(nameKey(x), m)
		if n < 2 {
			u, n = usual(x.key, m)
		}
		if n < 2 || u <= 0 {
			continue
		}
		p := x.unitCost()
		if p/u > 3 || p/u < 1.0/3 {
			f := x.File
			out = append(out, &outlierRow{x: x, Month: arMonthLabel(m), Code: x.Code, Name: x.label(), Unit: x.Unit, Qty: x.Qty, Price: r2(p), Usual: r2(u), Diff: r2(x.Qty * (p - u)), File: f})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return math.Abs(out[i].Diff) > math.Abs(out[j].Diff) })
	return out
}

func outlierSummary(o []*outlierRow) map[string]interface{} {
	var d float64
	months := map[string]int{}
	for _, r := range o {
		d += r.Diff
		months[r.Month]++
	}
	top := o
	if len(top) > 15 {
		top = top[:15]
	}
	return map[string]interface{}{"rows": len(o), "diff": r2(d), "months": months, "top": top}
}

// applyOutlierFix: البنود الشاذة بتاخد السعر المعتاد وقت التحويل بس (وبترجع لأصلها بعد كده)
func (s *storeState) applyOutlierFix(o []*outlierRow) (restore func()) {
	var touched []*sRow
	for _, r := range o {
		x := r.x
		if x.pxOrig != nil {
			continue
		}
		x.pxOrig = &pxSave{x.Rate, x.Amount, x.HasR, x.HasA, x.PriceBy}
		x.Rate, x.HasR, x.Amount, x.HasA, x.PriceBy = r.Usual, true, 0, false, "usual"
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
