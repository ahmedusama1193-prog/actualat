package main

// 2.41: المستودعات — كذا شهر مع بعض
//   - ملفات من غير صف عناوين (زي أبريل سديل): الأعمدة بتتعرف من البيانات نفسها
//   - شيت الصرف بيتختار صح في كل ملف (مش «الوارد»)
//   - شهر كل ملف من تواريخه، والملفات بتترتب بالشهر
//   - تنبيه للشهور الناقصة في النص، وللشهور اللي اتصدّرت قبل كده
//   - تختار الملفات اللي تدخل من غير ما ترفع تاني

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/xuri/excelize/v2"
)

var reDotCode = regexp.MustCompile(`^\d+(\.\d+){2,}$`)
var reVilla = regexp.MustCompile(`^\s*\d+\s*/\s*\d+`)

func hasArabic(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Arabic, r) {
			return true
		}
	}
	return false
}

func numVal(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

// inferHeaderless: شيت من غير صف عناوين — بيعرف كل عمود من محتواه ويرجّع أسماء عناوين
// بنفس الأسماء اللي في باقي الملفات (التاريخ، الكود، الصنف، الكمية، السعر، القيمة، جهة الصرف…)
func inferHeaderless(rows [][]string) ([]string, bool) {
	n := len(rows)
	if n > 400 {
		n = 400
	}
	if n < 3 {
		return nil, false
	}
	nc := 0
	for _, r := range rows[:n] {
		if len(r) > nc {
			nc = len(r)
		}
	}
	type st struct{ ne, num, date, code, ar, villa, ints int; distinct map[string]bool }
	sts := make([]*st, nc)
	for j := range sts {
		sts[j] = &st{distinct: map[string]bool{}}
	}
	for _, r := range rows[:n] {
		for j := 0; j < nc && j < len(r); j++ {
			v := strings.TrimSpace(r[j])
			if v == "" {
				continue
			}
			s := sts[j]
			s.ne++
			s.distinct[v] = true
			if f, ok := numVal(v); ok {
				s.num++
				if f == math.Trunc(f) {
					s.ints++
				}
				if f > 20000 && f < 80000 && f == math.Trunc(f) {
					s.date++
				}
			} else if _, ok := parseDateCell(v); ok {
				s.date++
			}
			if reDotCode.MatchString(v) {
				s.code++
			}
			if hasArabic(v) {
				s.ar++
			}
			if reVilla.MatchString(v) {
				s.villa++
			}
		}
	}
	frac := func(a, b int) float64 {
		if b == 0 {
			return 0
		}
		return float64(a) / float64(b)
	}
	names := make([]string, nc)
	used := map[int]bool{}
	pick := func(j int, name string) { names[j] = name; used[j] = true }
	// التاريخ
	dateC := -1
	for j, s := range sts {
		if s.ne >= n/2 && frac(s.date, s.ne) >= 0.8 {
			dateC = j
			pick(j, "التاريخ")
			break
		}
	}
	// الكود
	for j, s := range sts {
		if !used[j] && s.ne >= n/3 && frac(s.code, s.ne) >= 0.6 {
			pick(j, "الكود")
			break
		}
	}
	// الصنف = عمود عربي فيه أكتر قيم مختلفة
	nameC, best := -1, 0
	for j, s := range sts {
		if !used[j] && frac(s.ar, s.ne) >= 0.6 && s.ne >= n/2 && len(s.distinct) > best {
			nameC, best = j, len(s.distinct)
		}
	}
	if nameC >= 0 {
		pick(nameC, "الصنف")
	}
	// الكمية × السعر = القيمة
	var numCols []int
	for j, s := range sts {
		if !used[j] && s.ne >= n/2 && frac(s.num, s.ne) >= 0.9 {
			numCols = append(numCols, j)
		}
	}
	qC, pC, vC, bestHit := -1, -1, -1, 0.0
	for a := 0; a < len(numCols); a++ {
		for b := a + 1; b < len(numCols); b++ {
			for c := 0; c < len(numCols); c++ {
				if c == a || c == b {
					continue
				}
				hit, tot := 0, 0
				for _, r := range rows[:n] {
					get := func(k int) (float64, bool) {
						if k < len(r) {
							return numVal(r[k])
						}
						return 0, false
					}
					x, ok1 := get(numCols[a])
					y, ok2 := get(numCols[b])
					z, ok3 := get(numCols[c])
					if !ok1 || !ok2 || !ok3 || z == 0 {
						continue
					}
					tot++
					if math.Abs(x*y-z) <= math.Max(0.02, math.Abs(z)*0.005) {
						hit++
					}
				}
				if tot >= 5 {
					if h := frac(hit, tot); h >= 0.7 && h > bestHit {
						bestHit, qC, pC, vC = h, numCols[a], numCols[b], numCols[c]
					}
				}
			}
		}
	}
	if qC >= 0 {
		pick(qC, "الكمية")
		pick(pC, "السعر")
		pick(vC, "القيمة")
	} else {
		// مفيش قيمة: أول عمود أرقام بعد الصنف = الكمية
		for _, j := range numCols {
			if !used[j] && sts[j].date == 0 && j > nameC {
				pick(j, "الكمية")
				break
			}
		}
	}
	// جهة الصرف = عمود عربي تاني بقيم قليلة
	for j, s := range sts {
		if !used[j] && frac(s.ar, s.ne) >= 0.6 && s.ne >= n/3 {
			pick(j, "جهة الصرف")
			break
		}
	}
	// رقم الفيلا (155/165)
	for j, s := range sts {
		if !used[j] && s.ne >= n/10 && frac(s.villa, s.ne) >= 0.5 {
			pick(j, "رقم الفيلا")
			break
		}
	}
	// إذن الصرف = أرقام صحيحة متكررة قبل التاريخ أو بعده
	for j, s := range sts {
		if !used[j] && s.ne >= n/2 && frac(s.ints, s.ne) >= 0.95 && len(s.distinct) <= s.ne/2 && (j == dateC-1 || j == dateC+1) {
			pick(j, "اذن الصرف")
			break
		}
	}
	for j := range names {
		if names[j] == "" && sts[j].ne > 0 {
			c, _ := excelize.ColumnNumberToName(j + 1)
			names[j] = "عمود " + c
		}
	}
	ok := dateC >= 0 && nameC >= 0
	for _, x := range names {
		if x == "الكمية" {
			return names, ok
		}
	}
	return names, false
}

// issueSheetOf: أحسن شيت صرف في الملف. لو الشيت من غير عناوين بيرجّع rows بصف عناوين متركّب في الأول (headerless=true)
func issueSheetOf(data []byte, prefer string) (sheet string, rows [][]string, headerless bool, err error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return "", nil, false, err
	}
	defer f.Close()
	bs := -1 << 30
	for _, sh := range f.GetSheetList() {
		rr, err := f.GetRows(sh, excelize.Options{RawCellValue: true})
		if err != nil || len(rr) < 2 {
			continue
		}
		hdrScore := scoreHeader(rr[detectHeader(rr)])
		sc := hdrScore * 10
		hl := false
		var syn []string
		if hdrScore < 3 {
			if names, ok := inferHeaderless(rr); ok {
				syn, hl = names, true
				sc = 25 // زي شيت بعناوين متوسطة
			}
		}
		ln := strings.ToLower(normAr(sh))
		switch {
		case strings.Contains(ln, normAr("صرف")) || strings.Contains(ln, "issue"):
			sc += 60 // شيت اسمه «الصرف» أولى حتى لو من غير عناوين
		case strings.Contains(ln, normAr("وارد")) || strings.Contains(ln, normAr("اضافه")) || strings.Contains(ln, normAr("رصيد")) || strings.Contains(ln, normAr("تحويل")) || strings.Contains(ln, "receipt") || strings.Contains(ln, "balance"):
			sc -= 60
		}
		if prefer != "" && sh == prefer && (hdrScore > 0 || hl) {
			sc += 1000
		}
		if sc > bs {
			bs, sheet, headerless = sc, sh, hl
			if hl {
				rows = append([][]string{syn}, rr...)
			} else {
				rows = rr
			}
		}
	}
	if rows == nil || bs <= 0 {
		return "", nil, false, fmt.Errorf("مافيهوش شيت صرف")
	}
	return sheet, rows, headerless, nil
}

// fileQuick: شهر الملف وقوة عناويه — عشان نرتّب الملفات ونختار الملف الأساسي
type fileQuick struct {
	idx      int
	month    string
	hdrScore int
	hl       bool
}

func quickLook(data []byte) fileQuick {
	var q fileQuick
	sh, rows, hl, err := issueSheetOf(data, "")
	if err != nil {
		return q
	}
	_ = sh
	q.hl = hl
	h := 0
	if !hl {
		h = detectHeader(rows)
		q.hdrScore = scoreHeader(rows[h])
	}
	q.month = monthOfRows(rows, h)
	return q
}

// monthOfRows: الشهر الأغلب في عمود التاريخ
func monthOfRows(rows [][]string, h int) string {
	if h >= len(rows) {
		return ""
	}
	dc := -1
	for j, x := range rows[h] {
		for _, a := range storeAliases["date"] {
			if normH(x) == normAr(a) {
				dc = j
				break
			}
		}
		if dc >= 0 {
			break
		}
	}
	if dc < 0 {
		return ""
	}
	cnt := map[string]int{}
	for i := h + 1; i < len(rows); i++ {
		if dc < len(rows[i]) {
			if t, ok := parseDateCell(rows[i][dc]); ok {
				cnt[t.Format("2006-01")]++
			}
		}
	}
	best, bn := "", 0
	for k, v := range cnt {
		if v > bn || (v == bn && k > best) {
			best, bn = k, v
		}
	}
	return best
}

// orderFiles: الملف الأساسي = أقوى عناوين (لو اتساوى: أحدث شهر)، والباقيين بالشهر من الأقدم للأحدث
func orderFiles(files []sFile) ([]sFile, map[string]string) {
	qs := make([]fileQuick, len(files))
	months := map[string]string{}
	for i, f := range files {
		qs[i] = quickLook(f.data)
		qs[i].idx = i
		months[f.name] = qs[i].month
	}
	if len(files) < 2 {
		return files, months
	}
	prim := 0
	for i := range qs {
		a, b := qs[i], qs[prim]
		if a.hdrScore > b.hdrScore || (a.hdrScore == b.hdrScore && a.month > b.month) {
			prim = i
		}
	}
	var rest []fileQuick
	for i := range qs {
		if i != prim {
			rest = append(rest, qs[i])
		}
	}
	sort.SliceStable(rest, func(i, j int) bool { return rest[i].month < rest[j].month })
	out := []sFile{files[prim]}
	for _, q := range rest {
		out = append(out, files[q.idx])
	}
	return out, months
}

// ------------------------------------------------------------------ ملخص الشهور
type monthInfo struct {
	File       string  `json:"file"`
	Sheet      string  `json:"sheet"`
	Month      string  `json:"month"`
	Label      string  `json:"label"`
	Rows       int     `json:"rows"`
	Amount     float64 `json:"amount"`
	Headerless bool    `json:"headerless,omitempty"`
	Previous   string  `json:"previous,omitempty"` // اتصدّر قبل كده (التاريخ)
}

func coversMonth(period, m string) bool {
	if period == m {
		return true
	}
	if i := strings.Index(period, "_to_"); i > 0 {
		a, b := period[:i], period[i+4:]
		return m >= a && m <= b
	}
	return false
}

// monthsSummary: لكل ملف (بعد الدمج) الشهر الأغلب، الصفوف، القيمة؛ والشهور الناقصة؛ والشهور اللي اتصدّرت قبل كده
func (s *storeState) monthsSummary(user string) ([]monthInfo, []string) {
	nf := len(s.names)
	if nf == 0 {
		return nil, nil
	}
	dc, qc, rc, ac := s.mapping.Cols["date"], s.mapping.Cols["qty"], s.mapping.Cols["rate"], s.mapping.Cols["amount"]
	cnt := make([]map[string]int, nf)
	rowsN := make([]int, nf)
	amt := make([]float64, nf)
	for i := range cnt {
		cnt[i] = map[string]int{}
	}
	cell := func(r []string, j int) string {
		if j >= 0 && j < len(r) {
			return r[j]
		}
		return ""
	}
	for i := s.hdr + 1; i < len(s.rows); i++ {
		fi := 0
		if i < len(s.rowSrc) {
			fi = s.rowSrc[i]
		}
		if fi >= nf {
			continue
		}
		r := s.rows[i]
		if t, ok := parseDateCell(cell(r, dc)); ok {
			cnt[fi][t.Format("2006-01")]++
			rowsN[fi]++
			if v, ok := numVal(cell(r, ac)); ok {
				amt[fi] += v
			} else if q, ok := numVal(cell(r, qc)); ok {
				if p, ok := numVal(cell(r, rc)); ok {
					amt[fi] += q * p
				}
			}
		}
	}
	runs, _ := listRunsFor(user)
	sheets := map[int]string{0: s.sheet}
	hl := map[int]bool{0: s.primHL}
	for k, m := range s.merged {
		if k > 0 {
			sheets[k] = m.Sheet
			hl[k] = m.Headerless
		}
	}
	var out []monthInfo
	have := map[string]bool{}
	for i := 0; i < nf; i++ {
		best, bn := "", 0
		for k, v := range cnt[i] {
			if v > bn || (v == bn && k > best) {
				best, bn = k, v
			}
		}
		mi := monthInfo{File: s.names[i], Sheet: sheets[i], Month: best, Label: arMonthLabel(best), Rows: rowsN[i], Amount: r2(amt[i]), Headerless: hl[i]}
		if best != "" {
			have[best] = true
			for _, r := range runs {
				if r.Kind == "store" && coversMonth(r.Period, best) {
					mi.Previous = r.Created
					break
				}
			}
		}
		out = append(out, mi)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Month < out[j].Month })
	// الشهور الناقصة بين أول وآخر شهر
	var gaps []string
	if len(have) > 1 {
		var ks []string
		for k := range have {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		t, e1 := time.Parse("2006-01", ks[0])
		end, e2 := time.Parse("2006-01", ks[len(ks)-1])
		if e1 == nil && e2 == nil {
			for ; !t.After(end); t = t.AddDate(0, 1, 0) {
				if k := t.Format("2006-01"); !have[k] {
					gaps = append(gaps, arMonthLabel(k))
				}
			}
		}
	}
	return out, gaps
}

// /api/store/files: تختار الملفات اللي تدخل (من غير رفع تاني)
func hStoreFiles(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Keep []string `json:"keep"`
	}
	json.NewDecoder(r.Body).Decode(&b)
	if len(sst.all) == 0 {
		fail(w, fmt.Errorf("اختار الملفات الأول"))
		return
	}
	keep := map[string]bool{}
	for _, k := range b.Keep {
		keep[k] = true
	}
	var files []sFile
	for _, f := range sst.all {
		if keep[f.name] {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		fail(w, fmt.Errorf("لازم ملف واحد على الأقل"))
		return
	}
	sst.setFiles(files)
	fp, err := sst.loadSheet("", -1)
	if err != nil {
		fail(w, err)
		return
	}
	sheetInfo(w, fp, reqUser(r))
}

// setFiles: يرتّب الملفات (الأساسي + الباقي بالشهر) ويحطهم في الحالة
func (s *storeState) setFiles(files []sFile) {
	files, _ = orderFiles(files)
	s.data, s.name = files[0].data, files[0].name
	s.extra = files[1:]
	s.names = nil
	for _, f := range files {
		s.names = append(s.names, f.name)
	}
}

// stockOrder: الملفات من الأحدث للأقدم بالشهر (عشان الرصيد ييجي من آخر شهر)
func (s *storeState) filesNewestFirst() []sFile {
	files := append([]sFile{{s.name, s.data}}, s.extra...)
	ms := map[string]string{}
	for _, f := range files {
		ms[f.name] = quickLook(f.data).month
	}
	sort.SliceStable(files, func(i, j int) bool { return ms[files[i].name] > ms[files[j].name] })
	return files
}
