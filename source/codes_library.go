package main

// مكتبة الأكواد (2.28): لما مكتبة Task / Cost تتغير
//  1) ترفع القوائم الجديدة ← البرنامج يقارنها بالحالية (اتضاف / اتشال / اتغير معناه / زي ما هو)
//  2) لكل كود اتشال أو اتغير معناه، عقل التكويد بيقترح الكود الجديد (من وصف الكود + كل البنود اللي كانت متكوّدة بيه)
//  3) تراجع الخريطة وتعتمدها ← البرنامج:
//     - يحفظ القوائم الجديدة (ونسخة من القديمة)
//     - ينقل كل ذاكرته (المستودعات، المستخلصات، المالية، Coding، اللي علّمته للعقل) للأكواد الجديدة
//     - ينقل قواعده الجاهزة، ويتدرّب تاني
//     - يطلّعلك ملف «تحديث أكواد PCS» بكل سجل على PCS محتاج يتغير كوده (المشروع، الجدول، البند، القديم ← الجديد)

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type libMap struct {
	At   string            `json:"at"`
	Task map[string]string `json:"task"`
	Cost map[string]string `json:"cost"`
	Note string            `json:"note,omitempty"`
}

var libMaps struct {
	sync.Mutex
	list    []libMap
	applied int // كام خريطة اتطبقت على القواعد اللي جوه البرنامج في التشغيلة دي
}

func libMapsPath() string { return filepath.Join(appDir(), "codes_maps.json") }

func loadLibMaps() {
	libMaps.Lock()
	defer libMaps.Unlock()
	libMaps.list = nil
	if b, err := os.ReadFile(libMapsPath()); err == nil {
		json.Unmarshal(b, &libMaps.list)
	}
}

func saveLibMapsLocked() error {
	b, _ := json.MarshalIndent(libMaps.list, "", " ")
	os.MkdirAll(appDir(), 0o755)
	return os.WriteFile(libMapsPath(), b, 0o644)
}

// الكود بعد كل الخرايط اللي اتعملت بعد التاريخ ده (فاضي = كلهم)
func mapCodeSince(code string, task bool, since string) string {
	if code == "" {
		return code
	}
	libMaps.Lock()
	defer libMaps.Unlock()
	for _, m := range libMaps.list {
		if since != "" && m.At <= since {
			continue
		}
		mm := m.Cost
		if task {
			mm = m.Task
		}
		if v, ok := mm[code]; ok {
			code = v
		}
	}
	return code
}

// القواعد الجاهزة اللي جوه البرنامج معمولة على مكتبة 14-11-2026 — بتتنقل مرة في كل تشغيلة
func applyLibMapBuiltins() {
	libMaps.Lock()
	todo := libMaps.list[libMaps.applied:]
	libMaps.applied = len(libMaps.list)
	libMaps.Unlock()
	loadKnown()
	for _, m := range todo {
		t := func(c string) string {
			if v, ok := m.Task[c]; ok {
				return v
			}
			return c
		}
		c := func(x string) string {
			if v, ok := m.Cost[x]; ok {
				return v
			}
			return x
		}
		for k, r := range finSeed {
			r.task, r.cost = t(r.task), c(r.cost)
			finSeed[k] = r
		}
		for i := range finKw {
			finKw[i].task, finKw[i].cost = t(finKw[i].task), c(finKw[i].cost)
		}
		for k, v := range seedTask {
			seedTask[k] = t(v)
		}
		for k, v := range seedTradeTask {
			seedTradeTask[k] = t(v)
		}
		nc := map[string]string{}
		for k, v := range seedCost {
			nc[t(k)] = c(v)
		}
		for k := range seedCost {
			delete(seedCost, k)
		}
		for k, v := range nc {
			seedCost[k] = v
		}
		for i := range seedKw {
			seedKw[i].task, seedKw[i].code = t(seedKw[i].task), c(seedKw[i].code)
		}
		for i := range storeKW {
			storeKW[i].task, storeKW[i].cost = t(storeKW[i].task), c(storeKW[i].cost)
		}
		for k, v := range sectionTaskRules {
			sectionTaskRules[k] = t(v)
		}
		nd := map[string]string{}
		for k, v := range taskDefaultCost {
			nd[t(k)] = c(v)
		}
		for k := range taskDefaultCost {
			delete(taskDefaultCost, k)
		}
		for k, v := range nd {
			taskDefaultCost[k] = v
		}
		nl := map[string]string{}
		for k, v := range taskCostSeed {
			var cs []string
			for _, x := range strings.Fields(v) {
				cs = append(cs, c(x))
			}
			nl[t(k)] = strings.TrimSpace(nl[t(k)] + " " + strings.Join(cs, " "))
		}
		for k := range taskCostSeed {
			delete(taskCostSeed, k)
		}
		for k, v := range nl {
			taskCostSeed[k] = v
		}
		fallbackTask, fallbackCost = t(fallbackTask), c(fallbackCost)
		for i := range knownList {
			knownList[i].T, knownList[i].K = t(knownList[i].T), c(knownList[i].K)
		}
		for k, v := range knownByCode {
			v.T, v.K = t(v.T), c(v.K)
			knownByCode[k] = v
		}
		for k, v := range knownByName {
			v.T, v.K = t(v.T), c(v.K)
			knownByName[k] = v
		}
		for _, r := range csiRules {
			r.Task = t(r.Task)
			r.Mat, r.Lab, r.Sub, r.Eqp = c(r.Mat), c(r.Lab), c(r.Sub), c(r.Eqp)
		}
	}
}

// ذاكرة البرنامج كلها -> الأكواد الجديدة (مرة واحدة وقت الاعتماد، وبنسخة قبلها)
func migrateMemories(m libMap) {
	t := func(c string) string {
		if v, ok := m.Task[c]; ok {
			return v
		}
		return c
	}
	c := func(x string) string {
		if v, ok := m.Cost[x]; ok {
			return v
		}
		return x
	}
	stamp := time.Now().Format("20060102-1504")
	bak := func(p string) {
		if b, err := os.ReadFile(p); err == nil {
			os.WriteFile(strings.TrimSuffix(p, filepath.Ext(p))+".before-lib-"+stamp+filepath.Ext(p), b, 0o644)
		}
	}
	for _, p := range []string{smemPath(), memPath(), cdMemPath(), fmemPath(), brUserPath()} {
		bak(p)
	}
	smem.mu.Lock()
	for k, v := range smem.Codes {
		smem.Codes[k] = [2]string{t(v[0]), c(v[1])}
	}
	for k, v := range smem.Learned {
		v.Task, v.Cost = t(v.Task), c(v.Cost)
		smem.Learned[k] = v
	}
	for k, v := range smem.Sections {
		smem.Sections[k] = t(v)
	}
	smem.mu.Unlock()
	saveStoreMem()
	mem.mu.Lock()
	for k, v := range mem.Task {
		mem.Task[k] = t(v)
	}
	for k, v := range mem.Cost {
		mem.Cost[k] = c(v)
	}
	mem.mu.Unlock()
	saveMem()
	cdMem.Lock()
	for k, v := range cdMem.M {
		v.Task, v.Cost = t(v.Task), c(v.Cost)
		cdMem.M[k] = v
	}
	cdMem.Unlock()
	saveCdMem()
	fmem.mu.Lock()
	for k, v := range fmem.Accounts {
		fmem.Accounts[k] = [2]string{t(v[0]), c(v[1])}
	}
	fmem.mu.Unlock()
	saveFinMem()
	u := loadBrUser()
	for _, e := range u {
		e.T, e.C = t(e.T), c(e.C)
	}
	saveBrUser(u)
}

// ------------------------------------------------------------------ المقارنة واقتراح الخريطة

type libChange struct {
	Code    string    `json:"code"`
	Kind    string    `json:"kind"` // added | removed | changed | same
	Old     string    `json:"old,omitempty"`
	New     string    `json:"new,omitempty"`
	To      string    `json:"to,omitempty"` // الكود الجديد المقترح
	ToLabel string    `json:"toLabel,omitempty"`
	Conf    float64   `json:"conf,omitempty"`
	Items   int       `json:"items"` // بنود متكوّدة بيه (PCS + الذاكرة)
	Alt     []brPick  `json:"alt,omitempty"`
	samples []*brEx
}

type libPending struct {
	TaskB, CostB []byte
	Task, Cost   []*Code
	TaskCh       []*libChange
	CostCh       []*libChange
}

var libPend struct {
	sync.Mutex
	p *libPending
}

func codeLabel(c *Code) string {
	if c == nil {
		return ""
	}
	s := strings.TrimSpace(c.EN)
	if c.AR != "" {
		s += " — " + c.AR
	}
	return s
}

func labelSim(a, b *Code) float64 {
	return sim(tokens(a.EN+" "+a.AR), tokens(b.EN+" "+b.AR))
}

// مقارنة قايمة بقايمة + اقتراح الكود الجديد
func libCompare(old, nw []*Code, task bool, examples []*brEx) []*libChange {
	byNew := map[string]*Code{}
	for _, c := range nw {
		byNew[c.Code] = c
	}
	byOld := map[string]*Code{}
	for _, c := range old {
		byOld[c.Code] = c
	}
	var out []*libChange
	keep := map[string]bool{} // أكواد معناها ماتغيرش
	for _, o := range old {
		n := byNew[o.Code]
		ch := &libChange{Code: o.Code, Old: codeLabel(o)}
		switch {
		case n == nil:
			ch.Kind = "removed"
		case labelSim(o, n) < 0.45 && !strings.EqualFold(strings.TrimSpace(o.EN), strings.TrimSpace(n.EN)):
			ch.Kind, ch.New = "changed", codeLabel(n)
		default:
			ch.Kind, ch.New = "same", codeLabel(n)
			keep[o.Code] = true
		}
		out = append(out, ch)
	}
	for _, n := range nw {
		if byOld[n.Code] == nil {
			out = append(out, &libChange{Code: n.Code, Kind: "added", New: codeLabel(n)})
		}
	}
	// أمثلة كل كود
	byCode := map[string][]*brEx{}
	for _, e := range examples {
		k := e.C
		if task {
			k = e.T
		}
		if k != "" {
			byCode[k] = append(byCode[k], e)
		}
	}
	for _, ch := range out {
		ch.Items = len(byCode[ch.Code])
		ch.samples = byCode[ch.Code]
	}
	// نموذج مؤقت على المكتبة الجديدة: أوصاف الأكواد الجديدة + البنود اللي كودها معناه ماتغيرش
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
	var tr []brTrainEx
	for _, n := range nw {
		for r := 0; r < 3; r++ {
			tr = append(tr, brTrainEx{f: brFeats(n.AR+" "+n.EN+" "+n.WPN, n.Unit, n.Type), y: cls(n.Code), w: 1})
		}
	}
	for code, exs := range byCode {
		if !keep[code] {
			continue
		}
		for i, e := range exs {
			if i >= 300 {
				break
			}
			tr = append(tr, brTrainEx{f: brFeats(e.X, e.U, e.Y), y: cls(code), w: math.Min(math.Max(e.W, 0.5), 2)})
		}
	}
	if len(tr) == 0 {
		return out
	}
	m := brTrain(tr, classes, 6)
	for _, ch := range out {
		if ch.Kind != "removed" && ch.Kind != "changed" {
			continue
		}
		vote := map[string]float64{}
		o := byOld[ch.Code]
		add := func(text, unit, typ string, w float64) {
			p := m.scores(brFeats(text, unit, typ), nil)
			for i := 0; i < len(p) && i < 3; i++ {
				vote[p[i].Code] += w * []float64{1, 0.35, 0.15}[i]
			}
		}
		if o != nil {
			add(o.AR+" "+o.EN+" "+o.WPN, o.Unit, o.Type, 4)
		}
		for i, e := range ch.samples {
			if i >= 200 {
				break
			}
			add(e.X, e.U, e.Y, math.Min(math.Max(e.W, 0.5), 2))
		}
		// + تشابه وصف الكود القديم بأوصاف الأكواد الجديدة (الأهم لما الكود يتشال ويتعمل بداله كود جديد)
		var vt float64
		for _, v := range vote {
			vt += v
		}
		score := map[string]float64{}
		if o != nil {
			ov := m.vec(brFeats(o.AR+" "+o.EN, "", ""))
			best := 0.0
			ls := map[string]float64{}
			for _, n := range nw {
				nv := m.vec(brFeats(n.AR+" "+n.EN, "", ""))
				var dot float64
				om := map[string]float64{}
				for i, k := range ov.k {
					om[k] = ov.v[i]
				}
				for i, k := range nv.k {
					dot += om[k] * nv.v[i]
				}
				if o.Type != "" && n.Type == o.Type {
					dot += 0.05
				}
				if byOld[n.Code] == nil {
					dot += 0.05 // كود جديد اتضاف — غالباً هو البديل
				}
				ls[n.Code] = dot
				if dot > best {
					best = dot
				}
			}
			for c, v := range ls {
				if best > 0 {
					score[c] += 0.6 * v / best
				}
			}
		}
		for c, v := range vote {
			if vt > 0 {
				score[c] += 0.4 * v / vt
			}
		}
		var tot float64
		var picks []brPick
		for c, v := range score {
			if v <= 0 {
				continue
			}
			tot += v
			picks = append(picks, brPick{Code: c, P: v})
		}
		sort.Slice(picks, func(i, j int) bool { return picks[i].P > picks[j].P || (picks[i].P == picks[j].P && picks[i].Code < picks[j].Code) })
		for i := range picks {
			picks[i].P = picks[i].P / tot
		}
		if len(picks) > 0 {
			ch.To = picks[0].Code
			// الثقة = قد إيه الأول أحسن من التاني
			ch.Conf = 1
			if len(picks) > 1 {
				ch.Conf = picks[0].P / (picks[0].P + picks[1].P)
			}
			ch.ToLabel = codeLabel(byNew[ch.To])
			if len(picks) > 4 {
				picks = picks[:4]
			}
			ch.Alt = picks
		}
	}
	return out
}

// كل الأمثلة اللي البرنامج عارفها (PCS + الذاكرة + اللي اتعلّمه) بالأكواد الحالية
func allKnownExamples() []*brEx {
	c := brPCSCorpus()
	all := append([]*brEx{}, c.Ex...)
	all = append(all, brMemoryExamples()...)
	all = append(all, loadBrUser()...)
	return all
}

func libPrepare(taskB, costB []byte) (*libPending, error) {
	cur, _ := loadCodeListsCached()
	p := &libPending{TaskB: taskB, CostB: costB}
	ex := allKnownExamples()
	if len(taskB) > 0 {
		l, err := readCodeSheet(taskB)
		if err != nil {
			return nil, err
		}
		if len(l) == 0 {
			return nil, errEmptyList("Task")
		}
		p.Task = l
		p.TaskCh = libCompare(cur.Task, l, true, ex)
	}
	if len(costB) > 0 {
		l, err := readCodeSheet(costB)
		if err != nil {
			return nil, err
		}
		if len(l) == 0 {
			return nil, errEmptyList("Cost")
		}
		p.Cost = l
		p.CostCh = libCompare(cur.Cost, l, false, ex)
	}
	libPend.Lock()
	libPend.p = p
	libPend.Unlock()
	return p, nil
}

type errEmptyList string

func (e errEmptyList) Error() string {
	return "ملف " + string(e) + " Codes فاضي أو مش بنفس أعمدة قالب PCS (Task Code / Cost Code / Description)"
}

// اعتماد المكتبة الجديدة بالخريطة اللي أحمد راجعها
func libApply(taskMap, costMap map[string]string, note string) (libMap, error) {
	libPend.Lock()
	p := libPend.p
	libPend.Unlock()
	m := libMap{At: time.Now().Format("2006-01-02 15:04:05"), Task: map[string]string{}, Cost: map[string]string{}, Note: note}
	if p == nil {
		return m, errNoPending
	}
	clean := func(in map[string]string, chs []*libChange, list []*Code, out map[string]string) {
		ok := map[string]bool{}
		for _, c := range list {
			ok[c.Code] = true
		}
		for _, ch := range chs {
			if ch.Kind != "removed" && ch.Kind != "changed" {
				continue
			}
			to := ch.To
			if v, has := in[ch.Code]; has {
				to = v
			}
			if to != "" && ok[to] && to != ch.Code {
				out[ch.Code] = to
			}
		}
	}
	clean(taskMap, p.TaskCh, p.Task, m.Task)
	clean(costMap, p.CostCh, p.Cost, m.Cost)
	stamp := time.Now().Format("20060102-1504")
	save := func(b []byte, name string) error {
		if len(b) == 0 {
			return nil
		}
		dst := filepath.Join(appDir(), name)
		if old, err := os.ReadFile(dst); err == nil {
			os.WriteFile(filepath.Join(appDir(), strings.TrimSuffix(name, ".xlsx")+".before-"+stamp+".xlsx"), old, 0o644)
		} else {
			// المكتبة اللي جوه البرنامج: نسخة منها برضه
			src := embTask
			if strings.HasPrefix(name, "Cost") {
				src = embCost
			}
			os.WriteFile(filepath.Join(appDir(), strings.TrimSuffix(name, ".xlsx")+".before-"+stamp+".xlsx"), src, 0o644)
		}
		return os.WriteFile(dst, b, 0o644)
	}
	os.MkdirAll(appDir(), 0o755)
	if err := save(p.TaskB, "Task_Codes.xlsx"); err != nil {
		return m, err
	}
	if err := save(p.CostB, "Cost_Codes.xlsx"); err != nil {
		return m, err
	}
	setSetting("codesV2", "lib-"+stamp) // عشان migrateCodeFiles مايركنش الملفات الجديدة
	libMaps.Lock()
	libMaps.list = append(libMaps.list, m)
	err := saveLibMapsLocked()
	libMaps.Unlock()
	if err != nil {
		return m, err
	}
	if len(m.Task)+len(m.Cost) > 0 {
		migrateMemories(m)
	}
	applyLibMapBuiltins()
	libPend.Lock()
	libPend.p = nil
	libPend.Unlock()
	go brainTrainNow()
	return m, nil
}

type errStr string

func (e errStr) Error() string { return string(e) }

const errNoPending = errStr("ارفع القوائم الجديدة الأول")
