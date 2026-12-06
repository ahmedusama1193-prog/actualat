package main

// عقل التكويد (2.28)
// نموذج واحد بيتعلم التكويد من:
//   1) كل اللي اتكوّد على PCS (6 مشاريع: الموارد، الاستلام والصرف، الـ BOQ، الـ Price Codes،
//      مستخلصات المقاولين، الـ Indirect، باقي الـ Actuals) — متخزن جوه البرنامج، وبيتجدد من «مزامنة PCS».
//   2) ذاكرة البرنامج نفسها (كل كود اتعدّل أو اتأكد في المستودعات / المستخلصات / المالية / Coding).
//   3) اللي أحمد بيعلّمه للبرنامج بإيده من صفحة «عقل التكويد».
// وبيتدرّب لوحده كل ما حاجة من دول تتغير (في الخلفية).
//
// القاعدة المهمة في الـ Cost Control:
//   Task Code = البند / المكان اللي اتصرف فيه (WBS)
//   Cost Code = نوع المورد نفسه — الصنف إيه (CBS)
// عشان كده Cost Code بتاع الخامات بيتعلم من مكتبة الموارد والاستلام (الصنف إيه)، مش من الصرف
// (في الجدايا والبياضة الصرف كان بياخد Cost حسب البند، فده مش مرجع لنوع الصنف).

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed assets/pcs_snapshot.json.gz
var embPCSSnap []byte

// مثال تدريب
type brEx struct {
	F string  `json:"f"`           // العيلة: mat | store | boq | sub | ind | act
	X string  `json:"x"`           // النص
	T string  `json:"t,omitempty"` // Task Code
	C string  `json:"c,omitempty"` // Cost Code
	U string  `json:"u,omitempty"` // الوحدة
	Y string  `json:"y,omitempty"` // نوع المورد / التصنيف
	W float64 `json:"w,omitempty"` // الوزن
	P string  `json:"p,omitempty"` // المشاريع
	S string  `json:"s,omitempty"` // المصدر: pcs | memory | user
}

type brCorpus struct {
	Source string  `json:"source"`
	At     string  `json:"at"`
	N      int     `json:"n"`
	Ex     []*brEx `json:"ex"`
}

// كل «رأس» = حاجة واحدة البرنامج بيتوقعها
var brHeads = []struct {
	ID, Fam, Tgt, AR string
	From           map[string]float64 // العيلات اللي بيتعلم منها ووزن كل واحدة
}{
	{"mat:c", "mat", "c", "Cost Code للخامات والموارد (الصنف إيه)", map[string]float64{"mat": 1, "act": 0.4}},
	{"store:t", "store", "t", "Task Code لصرف المخازن (اتصرف فين)", map[string]float64{"store": 1, "boq": 0.15}},
	{"boq:t", "boq", "t", "Task Code لبنود الـ BOQ والـ Price Codes", map[string]float64{"boq": 1, "sub": 0.3, "store": 0.1}},
	{"sub:t", "sub", "t", "Task Code لمستخلصات المقاولين", map[string]float64{"sub": 1, "boq": 0.3, "act": 0.3}},
	{"sub:c", "sub", "c", "Cost Code لمستخلصات المقاولين", map[string]float64{"sub": 1, "act": 0.3}},
	{"ind:t", "ind", "t", "Task Code للمصاريف غير المباشرة", map[string]float64{"ind": 1, "act": 0.3}},
	{"ind:c", "ind", "c", "Cost Code للمصاريف غير المباشرة", map[string]float64{"ind": 1, "act": 0.3}},
	{"act:t", "act", "t", "Task Code لباقي المصاريف (المالية)", map[string]float64{"act": 1, "ind": 0.4, "sub": 0.4}},
	{"act:c", "act", "c", "Cost Code لباقي المصاريف (المالية)", map[string]float64{"act": 1, "ind": 0.4, "sub": 0.4, "mat": 0.2}},
}

// ------------------------------------------------------------------ الكلمات والمميزات

var reSupplyInstall = regexp.MustCompile(`(توريد|تورد)\s*(و|&|and)?\s*(ال)?(تركيب|تنفيذ|تصنيع)|supply\s*(and|&|,)?\s*(install|fix|erect)`)

var brPunct = regexp.MustCompile(`[()\[\]/\\\-_,،.:;"'×*+#&%!?{}<>=|~]`)
var brNum = regexp.MustCompile(`^[\d.]+$`)

var brStop = map[string]bool{}
var brUnitW = map[string]bool{}

func init() {
	for _, w := range strings.Fields("و من في الى الي على علي او مع عدد بالعدد بالمتر بالكيلو بالطن المربع المكعب طولي توريد وتركيب تركيب شامل جميع حسب المخططات المواصفات اعمال عمل the and of for with to in on supply install installation including all as per m2 m3 lm no nos pcs") {
		brStop[w] = true
	}
	for _, w := range strings.Fields("متر مكعب مسطح مربع طولي طولى طوبي طزلي عدد كيلو كيلوجرام جرام طن لفه لفة مقطوعيه مقطوعية مقطوعه بالمقطوعيه بالمقطوعية وحده وحدة شيكارة شكاره كيس جالون لتر بوصه بوصة مم سم ملي مللي m mm cm kg ton ltr pc ea each roll bag set box") {
		brUnitW[w] = true
	}
}

func brNorm(s string) string {
	s = normAr(s)
	s = brPunct.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

func brWords(s string) []string {
	var out []string
	for _, w := range strings.Fields(brNorm(s)) {
		if brNum.MatchString(w) {
			continue
		}
		r := []rune(w)
		switch {
		case (strings.HasPrefix(w, "وال") || strings.HasPrefix(w, "بال") || strings.HasPrefix(w, "كال") || strings.HasPrefix(w, "فال")) && len(r) > 5:
			w = string(r[3:])
		case strings.HasPrefix(w, "لل") && len(r) > 4:
			w = string(r[2:])
		case strings.HasPrefix(w, "ال") && len(r) > 4:
			w = string(r[2:])
		}
		if brStop[w] || brUnitW[w] || len([]rune(w)) < 2 {
			continue
		}
		out = append(out, w)
	}
	return out
}

// نوع المورد من الكلام: مقاول / توريد وتركيب = مقاول باطن، تركيب بس = عمالة ...
func brTextType(t string) string {
	n := normAr(t)
	has := func(ws ...string) bool {
		for _, w := range ws {
			if strings.Contains(n, w) {
				return true
			}
		}
		return false
	}
	if has("مقاول", "باطن", "subcontract") {
		return "Subcontractor"
	}
	// «توريد وتركيب» / «توريد وتنفيذ» كعبارة = مقاول باطن؛ «توريد صلايب لزوم تركيب» = مواد
	if reSupplyInstall.MatchString(n) {
		return "Subcontractor"
	}
	sup := has("توريد", "تورد", "supply")
	ins := has("تركيب", "تنفيذ", "install", "مصنعي")
	if ins && !sup {
		return "Labor"
	}
	if has("ايجار", "rent", "معده", "معدات") {
		return "Equipment"
	}
	return ""
}

// جذر خفيف: الجمع والتاء المربوطة والنسب (دهانات -> دهان، مواسير زي ما هي، كهربائية -> كهرب)
func brStem(w string) string {
	r := []rune(w)
	if len(r) <= 4 {
		return w
	}
	for _, suf := range []string{"يات", "ات", "ين", "ون", "يه", "ية", "ه", "ي"} {
		sr := []rune(suf)
		if len(r)-len(sr) >= 3 && strings.HasSuffix(w, suf) {
			return string(r[:len(r)-len(sr)])
		}
	}
	if strings.HasSuffix(w, "s") && len(r) > 4 && !strings.HasSuffix(w, "ss") {
		return string(r[:len(r)-1])
	}
	return w
}

func brFeats(text, unit, typ string) map[string]float64 {
	ws := brWords(text)
	f := map[string]float64{}
	for i, w := range ws {
		f["w:"+w]++
		if st := brStem(w); st != w {
			f["s:"+st] += 0.8
		} else {
			f["s:"+w] += 0.8
		}
		r := []rune(w)
		if len(r) >= 5 {
			for j := 0; j+4 <= len(r); j++ {
				f["g:"+string(r[j:j+4])] += 0.25
			}
		}
		if i+1 < len(ws) {
			f["b:"+w+"_"+ws[i+1]] += 0.7
		}
	}
	if t := brTextType(text); t != "" {
		f["T:"+t] = 1
	}
	if u := brNorm(unit); u != "" {
		f["U:"+u] = 0.5
	}
	if y := brNorm(typ); y != "" {
		f["Y:"+y] = 1
	}
	return f
}

// ------------------------------------------------------------------ النموذج (Averaged multiclass perceptron with margin)

type brModel struct {
	Classes []string
	idf     map[string]float64
	defIdf  float64
	w       map[string]map[int32]float32
	exact   map[string]map[string]float64 // النص بالظبط -> كود -> وزن
	calib   [10]float64                   // دقة متوقعة حسب الفرق بين أول اختيارين
	Acc     float64                       // دقة على بنود ماشافهاش
	AccN    int
	Top3    float64
	TrainN  int
}

type brVec struct {
	k []string
	v []float64
}

func (m *brModel) vec(f map[string]float64) brVec {
	var out brVec
	var n float64
	for k, x := range f {
		idf, ok := m.idf[k]
		if !ok {
			idf = m.defIdf
		}
		v := (1 + math.Log(x+1e-9)) * idf
		if x < 1 {
			v = x * idf
		}
		out.k = append(out.k, k)
		out.v = append(out.v, v)
		n += v * v
	}
	n = math.Sqrt(n)
	if n == 0 {
		n = 1
	}
	for i := range out.v {
		out.v[i] /= n
	}
	return out
}

type brTrainEx struct {
	f    map[string]float64
	y    int
	w    float64
	norm string
}

func brTrain(exs []brTrainEx, classes []string, epochs int) *brModel {
	m := &brModel{Classes: classes, idf: map[string]float64{}, w: map[string]map[int32]float32{}, exact: map[string]map[string]float64{}}
	df := map[string]int{}
	for _, e := range exs {
		for k := range e.f {
			df[k]++
		}
		if e.norm != "" {
			if m.exact[e.norm] == nil {
				m.exact[e.norm] = map[string]float64{}
			}
			m.exact[e.norm][classes[e.y]] += e.w
		}
	}
	N := float64(len(exs))
	for k, v := range df {
		m.idf[k] = math.Log((N + 1) / (float64(v) + 0.5))
	}
	m.defIdf = math.Log(N + 1)
	vs := make([]brVec, len(exs))
	for i, e := range exs {
		vs[i] = m.vec(e.f)
	}
	// الأوزان + مجموع التحديثات (للمتوسط)
	w := map[string]map[int32]float64{}
	u := map[string]map[int32]float64{}
	add := func(k string, c int32, d, cnt float64) {
		if w[k] == nil {
			w[k], u[k] = map[int32]float64{}, map[int32]float64{}
		}
		w[k][c] += d
		u[k][c] += cnt * d
	}
	order := make([]int, len(exs))
	for i := range order {
		order[i] = i
	}
	rnd := rand.New(rand.NewSource(7))
	cnt := 1.0
	sc := make([]float64, len(classes))
	for ep := 0; ep < epochs; ep++ {
		rnd.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		for _, i := range order {
			e, v := exs[i], vs[i]
			for c := range sc {
				sc[c] = 0
			}
			for j, k := range v.k {
				for c, x := range w[k] {
					sc[c] += x * v.v[j]
				}
			}
			y := e.y
			best, bs := -1, math.Inf(-1)
			for c, s := range sc {
				if c != y && s > bs {
					best, bs = c, s
				}
			}
			if best >= 0 && sc[y]-bs < 1 {
				lr := math.Min(e.w, 3)
				for j, k := range v.k {
					add(k, int32(y), lr*v.v[j], cnt)
					add(k, int32(best), -lr*v.v[j], cnt)
				}
			}
			cnt++
		}
	}
	for k, mc := range w {
		for c, x := range mc {
			a := x - u[k][c]/cnt
			if math.Abs(a) < 1e-5 {
				continue
			}
			if m.w[k] == nil {
				m.w[k] = map[int32]float32{}
			}
			m.w[k][c] = float32(a)
		}
	}
	m.TrainN = len(exs)
	for i := range m.calib {
		m.calib[i] = -1
	}
	return m
}

type brPick struct {
	Code string  `json:"code"`
	P    float64 `json:"p"`   // الثقة (0..1) = الدقة المتوقعة
	Src  string  `json:"src"` // exact | model
}

func (m *brModel) scores(f map[string]float64, allowed func(string) bool) []brPick {
	v := m.vec(f)
	sc := map[int32]float64{}
	for j, k := range v.k {
		for c, x := range m.w[k] {
			sc[c] += float64(x) * v.v[j]
		}
	}
	var out []brPick
	for c, s := range sc {
		code := m.Classes[c]
		if allowed != nil && !allowed(code) {
			continue
		}
		out = append(out, brPick{Code: code, P: s, Src: "model"})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].P != out[j].P {
			return out[i].P > out[j].P
		}
		return out[i].Code < out[j].Code
	})
	return out
}

func brBin(margin float64) int {
	b := int(margin / 0.15)
	if b < 0 {
		b = 0
	}
	if b > 9 {
		b = 9
	}
	return b
}

func (m *brModel) predict(text, unit, typ string, allowed func(string) bool, useExact bool) []brPick {
	if useExact {
		if ex := m.exact[brNorm(text)]; len(ex) > 0 {
			var out []brPick
			var tot float64
			for c, w := range ex {
				if allowed == nil || allowed(c) {
					out = append(out, brPick{c, w, "exact"})
					tot += w
				}
			}
			if len(out) > 0 {
				sort.Slice(out, func(i, j int) bool { return out[i].P > out[j].P || (out[i].P == out[j].P && out[i].Code < out[j].Code) })
				for i := range out {
					out[i].P = math.Min(0.99, out[i].P/tot)
				}
				return out
			}
		}
	}
	out := m.scores(brFeats(text, unit, typ), allowed)
	if len(out) == 0 {
		return nil
	}
	margin := out[0].P
	if len(out) > 1 {
		margin = out[0].P - out[1].P
	}
	p := m.calib[brBin(margin)]
	if p < 0 {
		p = math.Min(0.95, 0.35+margin)
	}
	// الباقيين: بيتقسم عليهم الباقي (1 - ثقة الأول) حسب درجاتهم، ومفيش واحد يعدّي الأول
	n := len(out)
	if n > 5 {
		n = 5
	}
	var z float64
	ex := make([]float64, n)
	for i := 1; i < n; i++ {
		ex[i] = math.Exp(4 * (out[i].P - out[0].P))
		z += ex[i]
	}
	out[0].P = p
	for i := 1; i < n; i++ {
		v := 0.0
		if z > 0 {
			v = (1 - p) * ex[i] / z * 0.9
		}
		out[i].P = math.Min(v, p*0.95)
	}
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

// ------------------------------------------------------------------ الحالة

type brHeadInfo struct {
	ID      string  `json:"id"`
	AR      string  `json:"ar"`
	Train   int     `json:"train"`   // أمثلة التدريب
	Test    int     `json:"test"`    // بنود اتجربت عليها (ماشافهاش)
	Acc     float64 `json:"acc"`     // صح من أول اختيار
	Top3    float64 `json:"top3"`    // الصح في أول 3 اختيارات
	HighAcc float64 `json:"highAcc"` // الدقة لما الثقة عالية (≥ 70%)
	High    float64 `json:"high"`    // نسبة البنود اللي ثقتها عالية
}

type brainState struct {
	models  map[string]*brModel
	heads   []brHeadInfo
	at      time.Time
	took    time.Duration
	nPCS    int
	nMem    int
	nUser   int
	source  string
	srcAt   string
	sig     string
	library string
}

var (
	brMu      sync.RWMutex
	brCur     *brainState
	brTraining bool
	brLastErr string
)

func brainReady() bool {
	brMu.RLock()
	defer brMu.RUnlock()
	return brCur != nil
}

// اقتراحات الرأس ده (مرتبة) — فاضية لو العقل لسه بيتدرّب
func brainPredict(head, text, unit, typ string) []brPick {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	brMu.RLock()
	st := brCur
	brMu.RUnlock()
	if st == nil {
		return nil
	}
	m := st.models[head]
	if m == nil {
		return nil
	}
	cl := curCodes()
	isT := strings.HasSuffix(head, ":t")
	since := st.at.Format("2006-01-02 15:04:05")
	var allowed func(string) bool
	if cl != nil && cl.byT != nil {
		allowed = func(c string) bool {
			c = mapCodeSince(c, isT, since)
			if isT {
				return cl.byT[c] != nil
			}
			return cl.byC[c] != nil
		}
	}
	ps := m.predict(text, unit, typ, allowed, true)
	// الحَكَم: اقتراح مخالف للتعريف بينزل تحت لو فيه بديل سليم
	if len(ps) > 1 && ps[0].Src != "exact" {
		if r := judgeCode(text, unit, mapCodeSince(ps[0].Code, isT, since), isT); r.Verdict == "wrong" {
			for i := 1; i < len(ps) && i < 3; i++ {
				if judgeCode(text, unit, mapCodeSince(ps[i].Code, isT, since), isT).Verdict != "wrong" {
					p0 := ps[0].P
					ps[0], ps[i] = ps[i], ps[0]
					ps[0].P, ps[i].P = math.Min(p0, 0.6), ps[i].P*0.3
					ps[0].Src = "judge"
					break
				}
			}
		}
	}
	// لو المكتبة اتغيرت والعقل لسه بيتدرّب: الأكواد تتنقل للجديدة
	for i := range ps {
		ps[i].Code = mapCodeSince(ps[i].Code, isT, since)
	}
	return ps
}

func brainBest(head, text, unit, typ string) (string, float64) {
	p := brainPredict(head, text, unit, typ)
	if len(p) == 0 {
		return "", 0
	}
	return p[0].Code, p[0].P
}

// ------------------------------------------------------------------ أمثلة التدريب

func brUserPath() string  { return filepath.Join(appDir(), "brain_user.json") }
func brStatsPath() string { return filepath.Join(appDir(), "brain_stats.json") }

var brUserMu sync.Mutex

func loadBrUser() []*brEx {
	brUserMu.Lock()
	defer brUserMu.Unlock()
	var x []*brEx
	if b, err := os.ReadFile(brUserPath()); err == nil {
		json.Unmarshal(b, &x)
	}
	return x
}

func saveBrUser(x []*brEx) error {
	defer shareKick()
	brUserMu.Lock()
	defer brUserMu.Unlock()
	b, _ := json.MarshalIndent(x, "", " ")
	os.MkdirAll(appDir(), 0o755)
	return os.WriteFile(brUserPath(), b, 0o644)
}

func readCorpusGz(b []byte) (*brCorpus, error) {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var c brCorpus
	if err := json.NewDecoder(zr).Decode(&c); err != nil {
		return nil, err
	}
	return &c, nil
}

// نسخة PCS: من آخر مزامنة لو فيه، وإلا النسخة اللي جوه البرنامج (29-11-2026)
func curPCSSnap() *pcsSnap {
	if s := loadPCSSnap(); s != nil && len(s.Recs) > 0 {
		return s
	}
	return embeddedSnap()
}

var (
	embSnapOnce sync.Once
	embSnap     *pcsSnap
)

func embeddedSnap() *pcsSnap {
	embSnapOnce.Do(func() {
		zr, err := gzip.NewReader(bytes.NewReader(embPCSSnap))
		if err != nil {
			embSnap = &pcsSnap{}
			return
		}
		defer zr.Close()
		var s pcsSnap
		json.NewDecoder(zr).Decode(&s)
		embSnap = &s
	})
	return embSnap
}

func brPCSCorpus() *brCorpus {
	s := curPCSSnap()
	c := pcsCorpus(s)
	if s == embeddedSnap() {
		c.Source = "PCS — النسخة اللي جوه البرنامج (" + s.At + ")"
	}
	return c
}

// ذاكرة البرنامج = أمثلة مؤكدة (اتعدلت أو اتأكدت من أحمد)
func brMemoryExamples() []*brEx {
	var out []*brEx
	smem.mu.Lock()
	for k, v := range smem.Codes {
		if !strings.HasPrefix(k, "n:") {
			continue
		}
		x := strings.TrimPrefix(k, "n:")
		if v[0] != "" {
			out = append(out, &brEx{F: "store", X: x, T: v[0], W: 2, S: "memory"})
		}
		if v[1] != "" {
			out = append(out, &brEx{F: "mat", X: x, C: v[1], W: 2, S: "memory"})
		}
	}
	for _, l := range smem.Learned {
		if l.Text == "" {
			continue
		}
		if l.Task != "" {
			out = append(out, &brEx{F: "store", X: l.Text, T: l.Task, W: 1, S: "memory"})
		}
		if l.Cost != "" {
			out = append(out, &brEx{F: "mat", X: l.Text, C: l.Cost, W: 1, S: "memory"})
		}
	}
	smem.mu.Unlock()
	mem.mu.Lock()
	for k, v := range mem.Task {
		if v == "" {
			continue
		}
		out = append(out, &brEx{F: "sub", X: strings.ReplaceAll(k, "|", " "), T: v, W: 2, S: "memory"})
	}
	for k, v := range mem.Cost {
		if v == "" {
			continue
		}
		out = append(out, &brEx{F: "sub", X: strings.ReplaceAll(k, "|", " "), C: v, W: 2, S: "memory"})
	}
	mem.mu.Unlock()
	cdMem.Lock()
	for k, v := range cdMem.M {
		i := strings.Index(k, ":")
		if i < 0 {
			continue
		}
		mode, x := k[:i], k[i+1:]
		if mode == "res" {
			if v.Cost != "" {
				out = append(out, &brEx{F: "mat", X: x, C: v.Cost, W: 2, S: "memory"})
			}
		} else if v.Task != "" {
			out = append(out, &brEx{F: "boq", X: x, T: v.Task, W: 2, S: "memory"})
		}
	}
	cdMem.Unlock()
	fmem.mu.Lock()
	for k, v := range fmem.Accounts {
		if !strings.HasPrefix(k, "name:") {
			continue
		}
		x := strings.TrimPrefix(k, "name:")
		if v[0] != "" || v[1] != "" {
			out = append(out, &brEx{F: "act", X: x, T: v[0], C: v[1], W: 2, S: "memory"})
		}
	}
	fmem.mu.Unlock()
	return out
}

func curCodes() *CodeLists {
	cl, _ := loadCodeListsCached()
	return cl
}

var (
	clCacheMu  sync.Mutex
	clCache    *CodeLists
	clCacheSig string
)

// قوائم الأكواد (بتتقري تاني لو ملفات المكتبة اتغيرت)
func loadCodeListsCached() (*CodeLists, string) {
	sig := fileSig(filepath.Join(appDir(), "Task_Codes.xlsx")) + fileSig(filepath.Join(appDir(), "Cost_Codes.xlsx"))
	clCacheMu.Lock()
	defer clCacheMu.Unlock()
	if clCache == nil || sig != clCacheSig {
		clCache, _ = loadCodeLists()
		clCacheSig = sig
	}
	src := "built-in"
	if sig != "--" {
		src = "file"
	}
	return clCache, src
}

func fileSig(p string) string {
	st, err := os.Stat(p)
	if err != nil {
		return "-"
	}
	return st.ModTime().UTC().Format(time.RFC3339Nano) + "/" + itoa(int(st.Size()))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// ------------------------------------------------------------------ التدريب

type brHeadData struct {
	ex      []brTrainEx
	classes []string
}

func brBuild(all []*brEx, cl *CodeLists, head string) brHeadData {
	var hd brHeadData
	var spec = brHeads[0]
	for _, h := range brHeads {
		if h.ID == head {
			spec = h
		}
	}
	idx := map[string]int{}
	cls := func(c string) int {
		if i, ok := idx[c]; ok {
			return i
		}
		idx[c] = len(hd.classes)
		hd.classes = append(hd.classes, c)
		return idx[c]
	}
	valid := func(c string) bool {
		if cl == nil || cl.byT == nil {
			return c != ""
		}
		if spec.Tgt == "t" {
			return cl.byT[c] != nil
		}
		return cl.byC[c] != nil
	}
	for _, e := range all {
		fw, ok := spec.From[e.F]
		if !ok {
			continue
		}
		code := e.T
		if spec.Tgt == "c" {
			code = e.C
		}
		if !valid(code) {
			continue
		}
		w := e.W
		if w == 0 {
			w = 1
		}
		w *= fw
		if e.S == "user" {
			w *= 2
		}
		if e.S == "pcs" {
			w *= brJudgeWeight(e, spec.Tgt == "t")
		}
		n := ""
		if (e.F == spec.Fam || e.S != "pcs") && e.S != "vocab" {
			n = brNorm(e.X)
		}
		hd.ex = append(hd.ex, brTrainEx{f: brFeats(e.X, e.U, e.Y), y: cls(code), w: w, norm: n})
	}
	// المكتبة نفسها: وصف كل كود (عربي + إنجليزي + الباكدج)
	if cl != nil {
		list := cl.Cost
		if spec.Tgt == "t" {
			list = cl.Task
		}
		for _, c := range list {
			lab := c.AR + " " + c.EN + " " + c.WPN
			for r := 0; r < 2; r++ {
				hd.ex = append(hd.ex, brTrainEx{f: brFeats(lab, c.Unit, c.Type), y: cls(c.Code), w: 1})
			}
		}
	}
	return hd
}

// بيانات PCS اللي الحَكَم شايفها مخالفة للتعريف وزنها بيقل — عشان البرنامج مايتعلمش الغلط
var (
	brJW   sync.Map // key -> float64
)

func brJudgeWeight(e *brEx, task bool) float64 {
	code := e.C
	if task {
		code = e.T
	}
	k := e.F + "|" + e.X + "|" + code
	if v, ok := brJW.Load(k); ok {
		return v.(float64)
	}
	w := 1.0
	r := judgeCodeX(e.X, e.U, code, task, !task && e.F == "mat")
	switch r.Verdict {
	case "wrong":
		w = 0.15
	case "review":
		w = 0.6
	}
	brJW.Store(k, w)
	return w
}

// تدريب رأس: اختبار على 15% من النصوص (ماشافهاش) عشان الدقة والمعايرة، وبعدين تدريب على الكل
func brTrainHead(hd brHeadData, info *brHeadInfo) *brModel {
	if len(hd.ex) == 0 {
		return nil
	}
	isTest := func(n string) bool {
		if n == "" {
			return false
		}
		var h uint32 = 2166136261
		for i := 0; i < len(n); i++ {
			h ^= uint32(n[i])
			h *= 16777619
		}
		return h%100 < 15
	}
	var tr, te []brTrainEx
	for _, e := range hd.ex {
		if isTest(e.norm) {
			te = append(te, e)
		} else {
			tr = append(tr, e)
		}
	}
	var calib [10]float64
	for i := range calib {
		calib[i] = -1
	}
	if len(te) >= 20 && len(tr) > 0 {
		m := brTrain(tr, hd.classes, 8)
		var ok, ok3, tot, hi, hiok float64
		var binOK, binN [10]float64
		for _, e := range te {
			v := m.vec(e.f)
			sc := map[int32]float64{}
			for j, k := range v.k {
				for c, x := range m.w[k] {
					sc[c] += float64(x) * v.v[j]
				}
			}
			type cs struct {
				c int32
				s float64
			}
			var arr []cs
			for c, s := range sc {
				arr = append(arr, cs{c, s})
			}
			sort.Slice(arr, func(i, j int) bool { return arr[i].s > arr[j].s || (arr[i].s == arr[j].s && arr[i].c < arr[j].c) })
			if len(arr) == 0 {
				tot += e.w
				binN[0] += e.w
				continue
			}
			margin := arr[0].s
			if len(arr) > 1 {
				margin = arr[0].s - arr[1].s
			}
			b := brBin(margin)
			hit := int(arr[0].c) == e.y
			in3 := false
			for i := 0; i < len(arr) && i < 3; i++ {
				if int(arr[i].c) == e.y {
					in3 = true
				}
			}
			ww := math.Min(e.w, 3)
			tot += ww
			binN[b] += ww
			if hit {
				ok += ww
				binOK[b] += ww
			}
			if in3 {
				ok3 += ww
			}
		}
		// معايرة: الدقة الفعلية في كل شريحة (متراكمة من فوق عشان تبقى مستقرة)
		var cOK, cN float64
		for b := 9; b >= 0; b-- {
			cOK += binOK[b]
			cN += binN[b]
			if binN[b] >= 8 {
				calib[b] = math.Min(0.99, (binOK[b]+1)/(binN[b]+2))
			} else if cN > 0 {
				calib[b] = math.Min(0.99, (cOK+1)/(cN+2))
			}
		}
		// تأكد إنها مش بتقل لما الفرق يزيد
		for b := 1; b < 10; b++ {
			if calib[b] < calib[b-1] {
				calib[b] = calib[b-1]
			}
		}
		for b := 0; b < 10; b++ {
			if calib[b] >= 0.7 {
				hi += binN[b]
				hiok += binOK[b]
			}
		}
		if tot > 0 {
			info.Acc, info.Top3 = ok/tot, ok3/tot
			info.Test = len(te)
			info.High = hi / tot
			if hi > 0 {
				info.HighAcc = hiok / hi
			}
		}
	}
	m := brTrain(hd.ex, hd.classes, 8)
	m.calib = calib
	m.Acc, m.AccN = info.Acc, info.Test
	info.Train = len(hd.ex)
	return m
}

func brainTrainNow() {
	brMu.Lock()
	if brTraining {
		brMu.Unlock()
		return
	}
	brTraining = true
	brMu.Unlock()
	defer func() {
		brMu.Lock()
		brTraining = false
		brMu.Unlock()
		if r := recover(); r != nil {
			brLastErr = "خطأ أثناء التدريب"
		}
	}()
	t0 := time.Now()
	cl, src := loadCodeListsCached()
	pc := brPCSCorpus()
	var all []*brEx
	for _, e := range pc.Ex {
		if e.S == "" {
			e.S = "pcs"
		}
		all = append(all, e)
	}
	memEx := brMemoryExamples()
	all = append(all, memEx...)
	userEx := loadBrUser()
	for _, e := range userEx {
		e.S = "user"
	}
	all = append(all, userEx...)
	all = append(all, brVocabExamples(cl)...)
	st := &brainState{models: map[string]*brModel{}, nPCS: len(pc.Ex), nMem: len(memEx), nUser: len(userEx), source: pc.Source, srcAt: pc.At, library: src}
	var wg sync.WaitGroup
	var mu sync.Mutex
	infos := make([]brHeadInfo, len(brHeads))
	for i, h := range brHeads {
		wg.Add(1)
		go func(i int, id, ar string) {
			defer wg.Done()
			info := brHeadInfo{ID: id, AR: ar}
			m := brTrainHead(brBuild(all, cl, id), &info)
			mu.Lock()
			if m != nil {
				st.models[id] = m
			}
			infos[i] = info
			mu.Unlock()
		}(i, h.ID, h.AR)
	}
	wg.Wait()
	st.heads = infos
	st.at = time.Now()
	st.took = time.Since(t0)
	st.sig = brSig()
	brMu.Lock()
	brCur = st
	brMu.Unlock()
	b, _ := json.MarshalIndent(map[string]interface{}{"at": st.at, "heads": infos, "pcs": st.nPCS, "memory": st.nMem, "user": st.nUser}, "", " ")
	os.WriteFile(brStatsPath(), b, 0o644)
}

// بصمة الحاجات اللي بيتعلم منها — لو اتغيرت يتدرّب تاني
func brSig() string {
	var sb strings.Builder
	for _, p := range []string{brUserPath(), pcsRawPath(), smemPath(), memPath(), cdMemPath(), fmemPath(),
		filepath.Join(appDir(), "Task_Codes.xlsx"), filepath.Join(appDir(), "Cost_Codes.xlsx")} {
		sb.WriteString(fileSig(p))
		sb.WriteString("|")
	}
	return sb.String()
}

var brOnce sync.Once

// بيبدأ مع البرنامج: يتدرّب في الخلفية، وبعدين يراقب أي تغيير ويتعلمه
func brainStart() {
	brOnce.Do(func() {
		go func() {
			brainTrainNow()
			for {
				time.Sleep(15 * time.Second)
				brMu.RLock()
				st := brCur
				brMu.RUnlock()
				if st == nil || st.sig != brSig() {
					brainTrainNow()
				}
			}
		}()
	})
}

// يتعلم مثال جديد من أحمد (أو من شاشة التصحيح) — بيتسجل ويتدرّب
func brainTeach(f, text, task, cost, unit, typ string) error {
	text = strings.TrimSpace(text)
	if text == "" || (task == "" && cost == "") {
		return nil
	}
	x := loadBrUser()
	n := brNorm(text)
	found := false
	for _, e := range x {
		if e.F == f && brNorm(e.X) == n {
			if task != "" {
				e.T = task
			}
			if cost != "" {
				e.C = cost
			}
			found = true
		}
	}
	if !found {
		x = append(x, &brEx{F: f, X: text, T: task, C: cost, U: unit, Y: typ, W: 1, S: "user"})
	}
	return saveBrUser(x)
}
