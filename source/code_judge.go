package main

// الحَكَم (2.29): رأي تاني مستقل عن PCS على أي كود.
// بيحكم من الكتالوج والمعايير، مش من البيانات اللي اتعلمها:
//   1) نطاق الكود: البند فيه كلمة من «مايشملش» بتاعة الكود
//   2) نوع المورد (AACE): مقاول / توريد بس / تركيب بس ← لازم يطابق نوع الـ Cost Code
//   3) توافق Task و Cost: من نفس قسم MasterFormat أو نفس المجموعة، أو كود عام (مستلزمات/معدات/غير مباشر)، أو زوج معتمد
//   4) الوحدة: وحدة البند مش من عيلة وحدة الـ Task (متر مكعب قصاد متر مسطح مثلاً)
// النتيجة: ok | review (راجعه) | wrong (غلط واضح) + السبب بالعربي.

import (
	"path/filepath"
	"strings"
	"sync"
)

type judgeRes struct {
	Verdict string   `json:"verdict"` // ok | review | wrong
	Why     []string `json:"why,omitempty"`
	Suggest string   `json:"suggest,omitempty"`
}

func (j *judgeRes) add(v, why string) {
	rank := map[string]int{"ok": 0, "review": 1, "wrong": 2}
	if rank[v] > rank[j.Verdict] {
		j.Verdict = v
	}
	j.Why = append(j.Why, why)
}

// مجموعات أقسام MasterFormat القريبة من بعض
var mfGroup = map[string]string{
	"02": "civil", "03": "civil", "04": "civil", "05": "civil", "31": "civil",
	"06": "fin", "07": "fin", "08": "fin", "09": "fin", "10": "fin", "12": "fin", "13": "fin",
	"21": "mech", "22": "mech", "23": "mech", "14": "mech",
	"25": "elec", "26": "elec", "27": "elec", "28": "elec",
	"32": "site", "33": "site",
	"01": "gen",
}

// Cost Codes عامة تنفع مع أي Task (مستلزمات، سلامة، معدات، نقل، وقود…)
func costIsGeneral(c *Code) bool {
	if c == nil {
		return false
	}
	switch c.Code {
	case "1-002-012", "1-003-102":
		return true
	}
	if strings.HasPrefix(c.Code, "2-") || strings.HasPrefix(c.Code, "3-") || strings.HasPrefix(c.Code, "4-") {
		return true
	}
	return false
}

func unitFamily(u string) string {
	u = strings.ToLower(normAr(u))
	u = strings.NewReplacer("²", "2", "³", "3", ".", "", " ", "").Replace(u)
	has := func(ws ...string) bool {
		for _, w := range ws {
			if strings.Contains(u, w) {
				return true
			}
		}
		return false
	}
	switch {
	case u == "":
		return ""
	case has("m3", "cum", "مكعب", "م3"):
		return "vol"
	case has("m2", "sqm", "مسطح", "مربع", "م2"):
		return "area"
	case has("ton", "طن", "kg", "كيلو", "كجم"):
		return "wt"
	case has("lm", "ml", "طولي", "طولى", "rm") || u == "m" || u == "م" || u == "متر":
		return "len"
	case has("ls", "مقطوع", "lump"):
		return "ls"
	case has("month", "شهر"):
		return "time"
	case has("no", "nos", "عدد", "item", "set", "pcs", "point", "نقطه", "each", "ea", "وحده", "طقم"):
		return "cnt"
	}
	return ""
}

var unitClash = map[[2]string]bool{
	{"vol", "area"}: true, {"vol", "len"}: true, {"vol", "cnt"}: true,
	{"area", "vol"}: true, {"area", "wt"}: true,
	{"wt", "area"}: true, {"wt", "vol"}: true,
	{"len", "vol"}: true,
}

// كود واحد على نص (من غير الزوج)
func judgeCode(text, unit, code string, task bool) judgeRes { return judgeCodeX(text, unit, code, task, false) }

// withDef: كمان رأي نموذج التعريفات (للمراجعة والتقرير — أبطأ شوية)
func judgeCodeX(text, unit, code string, task, withDef bool) judgeRes {
	j := judgeRes{Verdict: "ok"}
	cl := curCodes()
	ce := catOf(code, task)
	n := " " + brNorm(text) + " "
	if ce != nil {
		for _, w := range ce.Excl {
			if strings.Contains(n, " "+brNorm(w)) {
				v := "wrong"
				if task {
					v = "review"
				}
				j.add(v, "البند فيه «"+w+"» ودي مش من نطاق "+code)
				break
			}
		}
	}
	if !task && cl != nil {
		if c := cl.byC[code]; c != nil {
			tt := brTextType(reClaimHead.ReplaceAllString(strings.ReplaceAll(text, "Subcontractor Claim", ""), ""))
			ct := strings.ToLower(c.Type)
			switch {
			case tt == "Subcontractor" && strings.HasPrefix(ct, "material"):
				j.add("review", "البند شغل مقاول (توريد وتركيب / مقاول) والكود مواد بس")
			case tt == "Subcontractor" && strings.HasPrefix(ct, "labor"):
				j.add("review", "البند شغل مقاول والكود عمالة")
			case tt == "Labor" && strings.HasPrefix(ct, "material"):
				j.add("review", "البند تركيب/مصنعية والكود مواد")
			}
		}
	}
	if withDef && !task && cl != nil && j.Verdict == "ok" {
		if dc, m := defOpinion(text, unit, false); dc != "" && dc != code && m >= 1.0 {
			d, c := cl.byC[dc], cl.byC[code]
			tt := brTextType(text)
			sameType := d != nil && c != nil && strings.EqualFold(strings.SplitN(d.Type, " ", 2)[0], strings.SplitN(c.Type, " ", 2)[0])
			typeOK := d != nil && (tt == "" || strings.HasPrefix(strings.ToLower(d.Type), strings.ToLower(tt[:3])))
			if sameType && typeOK {
				j.add("review", "حسب تعريف الأكواد الصنف ده أقرب لـ "+dc+" ("+d.EN+")")
				j.Suggest = dc
			}
		}
	}
	return j
}

var approvedPairs map[string]bool

// Task + Cost مع بعض
func judgePair(text, unit, task, cost string) judgeRes {
	j := judgeRes{Verdict: "ok"}
	if task != "" {
		r := judgeCode(text, unit, task, true)
		for _, w := range r.Why {
			j.add(r.Verdict, w)
		}
	}
	if cost != "" {
		r := judgeCode(text, "", cost, false)
		for _, w := range r.Why {
			j.add(r.Verdict, w)
		}
	}
	if task == "" || cost == "" {
		return j
	}
	cl := curCodes()
	if approvedPairs == nil {
		approvedPairs = map[string]bool{}
		for t, cs := range codeLinks(cl) {
			for _, c := range cs {
				approvedPairs[t+"|"+c] = true
			}
		}
	}
	if approvedPairs[task+"|"+cost] {
		return j
	}
	var c *Code
	if cl != nil {
		c = cl.byC[cost]
	}
	if costIsGeneral(c) || !strings.HasPrefix(task, "1-") {
		return j
	}
	te, ce := catOf(task, true), catOf(cost, false)
	if te == nil || ce == nil {
		return j
	}
	// Task غير مباشر مع Cost مباشر: ممكن (خامات للتجهيزات) — تنبيه بس لو مواد بناء تقيلة
	for d := range te.mfDiv {
		if ce.mfDiv[d] {
			return j
		}
	}
	for d := range te.mfDiv {
		for e := range ce.mfDiv {
			if mfGroup[d] != "" && mfGroup[d] == mfGroup[e] && mfGroup[d] != "gen" {
				return j
			}
		}
	}
	for _, a := range te.NRM {
		for _, b := range ce.NRM {
			if a == b && a != "1" {
				return j
			}
		}
	}
	tl, clb := "", ""
	if cl != nil {
		if t := cl.byT[task]; t != nil {
			tl = t.EN
		}
		if c != nil {
			clb = c.EN
		}
	}
	j.add("review", "الـ Task ("+tl+") والـ Cost ("+clb+") مش من نفس الشغل حسب MasterFormat")
	return j
}

var verdictAR = map[string]string{"ok": "سليم", "review": "راجعه", "wrong": "مخالف للتعريف"}

// ------------------------------------------------------------------ نموذج التعريفات (من غير أي بيانات PCS)
// بيتعلم من وصف المكتبة + ملاحظة الكتالوج + مفردات الموقع بس. رأيه مستقل تماماً عن اللي اتكوّد على PCS.

var (
	defMu     sync.Mutex
	defModels = map[string]*brModel{}
	defSig    string
)

func defModel(task bool) *brModel {
	cl := curCodes()
	defMu.Lock()
	defer defMu.Unlock()
	sig := fileSig(filepath.Join(appDir(), "Task_Codes.xlsx")) + fileSig(filepath.Join(appDir(), "Cost_Codes.xlsx"))
	if sig != defSig {
		defModels = map[string]*brModel{}
		defSig = sig
	}
	k := "c"
	if task {
		k = "t"
	}
	if m := defModels[k]; m != nil {
		return m
	}
	var ex []brTrainEx
	idx := map[string]int{}
	var classes []string
	cls := func(c string) int {
		if i, ok := idx[c]; ok {
			return i
		}
		idx[c] = len(classes)
		classes = append(classes, c)
		return idx[c]
	}
	list := cl.Cost
	voc := costVocab
	if task {
		list, voc = cl.Task, taskVocab
	}
	for _, c := range list {
		lab := c.AR + " " + c.EN + " " + c.WPN
		if ce := catOf(c.Code, task); ce != nil {
			lab += " " + ce.Note
		}
		for r := 0; r < 3; r++ {
			ex = append(ex, brTrainEx{f: brFeats(lab, c.Unit, c.Type), y: cls(c.Code), w: 1})
		}
		for _, p := range splitVocab(voc[mapCodeSince(c.Code, task, "")]) {
			ex = append(ex, brTrainEx{f: brFeats(p, "", c.Type), y: cls(c.Code), w: 1})
		}
	}
	m := brTrain(ex, classes, 10)
	defModels[k] = m
	return m
}

// رأي التعريفات: الكود الأقرب للبند وقد إيه متأكد (الفرق بين أول اختيارين)
func defOpinion(text, unit string, task bool) (string, float64) {
	m := defModel(task)
	if m == nil {
		return "", 0
	}
	p := m.scores(brFeats(text, unit, ""), nil)
	if len(p) == 0 {
		return "", 0
	}
	margin := p[0].P
	if len(p) > 1 {
		margin = p[0].P - p[1].P
	}
	return p[0].Code, margin
}
