package main

// 2.34: الذاكرة المشتركة — كل جهاز بيكتب تعديلات الأكواد بتاعته في ملف لوحده جوه فولدر
// SharePoint / OneDrive متزامن على كل الأجهزة، وكل جهاز بيقرا ملفات الباقيين ويطبّق آخر تعديل.
//
//   <الفولدر>/<المستخدم>@<الجهاز>.jsonl   سطر لكل تعديل (append بس — محدش بيكتب في ملف حد تاني)
//
// القاعدة: آخر تعديل (بالوقت) هو اللي بيكسب. الذاكرة القديمة اللي كانت على الجهاز قبل ما
// المشاركة تشتغل بتترفع «بذرة» (seed) ومابتغطيش على تعديل حد تاني، بتكمّل الناقص بس.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const shareFolderName = "Actualat Memory"

// لينك فولدر الذاكرة المشتركة على SharePoint (متشارك لكل مكون بصلاحية تعديل)
const shareLink = "https://companymukounforcontracting-my.sharepoint.com/:f:/g/personal/a_abdulqader_mukoun_com_sa/IgCjyYWRLpVBR76wmAGnOJ2AAcW7Ti0vTYHBbYhzKuVD0O8"

type shEv struct {
	ID   string          `json:"id"`
	T    int64           `json:"t"` // unix ms
	U    string          `json:"u"` // اسم المستخدم
	M    string          `json:"m"` // اسم الجهاز
	P    string          `json:"p,omitempty"`
	F    string          `json:"f,omitempty"` // الملف اللي كان شغال عليه
	N    string          `json:"n,omitempty"` // اسم البند (للعرض)
	K    string          `json:"k"`
	Key  string          `json:"key"`
	V    json.RawMessage `json:"v"`
	Old  json.RawMessage `json:"old,omitempty"`
	Seed bool            `json:"seed,omitempty"`
}

type shSeen struct {
	Size int64 `json:"size"`
	Off  int64 `json:"off"`
}

type shState struct {
	Dir     string                       `json:"dir"`
	Snap    map[string]map[string]string `json:"snap"`    // نوع -> مفتاح -> القيمة اللي اتبعتت / اتطبقت
	Applied map[string]map[string]int64  `json:"applied"` // نوع -> مفتاح -> وقت القيمة الحالية
	Seen    map[string]shSeen            `json:"seen"`    // ملف -> لحد فين اتقرا
	Seeded  map[string]bool              `json:"seeded"`  // الأنواع اللي ذاكرتها القديمة اترفعت بذرة
	LastPull int64                       `json:"lastPull"`
	LastErr  string                      `json:"lastErr,omitempty"`
	Pulled   int                         `json:"pulled"` // عدد التعديلات اللي اتطبقت من الباقيين (إجمالي)
}

var (
	shMu      sync.Mutex
	sh        *shState
	shKick    = make(chan struct{}, 1)
	shUser    atomic.Value // آخر مستخدم داخل (البرنامج ديسكتوب — مستخدم واحد في الوقت)
	shLastReq int64
	shSeq     int64
)

func shStatePath() string { return filepath.Join(appDir(), "share_state.json") }

func shLoad() {
	if sh != nil {
		return
	}
	sh = &shState{}
	if b, err := os.ReadFile(shStatePath()); err == nil {
		json.Unmarshal(b, sh)
	}
	if sh.Snap == nil {
		sh.Snap = map[string]map[string]string{}
	}
	if sh.Applied == nil {
		sh.Applied = map[string]map[string]int64{}
	}
	if sh.Seen == nil {
		sh.Seen = map[string]shSeen{}
	}
	if sh.Seeded == nil {
		sh.Seeded = map[string]bool{}
	}
}

func shSave() {
	os.MkdirAll(appDir(), 0o755)
	b, _ := json.Marshal(sh)
	tmp := shStatePath() + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, shStatePath())
	}
}

func shareDir() string { return strings.TrimSpace(getSetting("shareDir")) }
func shareProject() string { return strings.TrimSpace(getSetting("shareProject")) }

func shMachine() string {
	h, _ := os.Hostname()
	if h == "" {
		h = "PC"
	}
	return h
}

func shCurUser() string {
	if v, ok := shUser.Load().(string); ok && v != "" {
		return v
	}
	if v := strings.TrimSpace(getSetting("lastUser")); v != "" { // قبل الدخول: آخر حساب دخل على الجهاز
		return v
	}
	return userName()
}

func shSafe(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`\/:*?"<>|`, r) || r < 32 {
			b.WriteRune('_')
		} else {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "user"
	}
	return b.String()
}

func shOwnFile() string { return shSafe(shCurUser()) + "@" + shSafe(shMachine()) + ".jsonl" }

// ------------------------------------------------------------------ أنواع الذاكرة اللي بتتشارك

type shKind struct {
	ID    string
	Label string
	snap  func() map[string]string            // مفتاح -> JSON القيمة
	apply func(vals map[string]json.RawMessage) // بيكتب القيم ويحفظ الملف
}

func jstr(v interface{}) string { b, _ := json.Marshal(v); return string(b) }

var shKinds = []shKind{
	{ID: "item.code", Label: "سجل الأصناف — كود صنف (مخازن ومشتريات)", snap: regSnap, apply: regApply},
	{ID: "store.code", Label: "المستودعات — كود صنف",
		snap: func() map[string]string {
			smem.mu.Lock()
			defer smem.mu.Unlock()
			m := map[string]string{}
			for k, v := range smem.Codes {
				m[k] = jstr(v)
			}
			return m
		},
		apply: func(vals map[string]json.RawMessage) {
			smem.mu.Lock()
			for k, raw := range vals {
				var v [2]string
				if json.Unmarshal(raw, &v) == nil {
					smem.Codes[k] = v
				}
			}
			smem.mu.Unlock()
			saveStoreMem()
		}},
	{ID: "store.section", Label: "المستودعات — Task القسم",
		snap: func() map[string]string {
			smem.mu.Lock()
			defer smem.mu.Unlock()
			m := map[string]string{}
			for k, v := range smem.Sections {
				m[k] = jstr(v)
			}
			return m
		},
		apply: func(vals map[string]json.RawMessage) {
			smem.mu.Lock()
			for k, raw := range vals {
				var v string
				if json.Unmarshal(raw, &v) == nil {
					smem.Sections[k] = v
				}
			}
			smem.mu.Unlock()
			saveStoreMem()
		}},
	{ID: "ipc.task", Label: "المستخلصات — Task",
		snap: func() map[string]string {
			mem.mu.Lock()
			defer mem.mu.Unlock()
			m := map[string]string{}
			for k, v := range mem.Task {
				m[k] = jstr(v)
			}
			return m
		},
		apply: func(vals map[string]json.RawMessage) {
			mem.mu.Lock()
			for k, raw := range vals {
				var v string
				if json.Unmarshal(raw, &v) == nil {
					mem.Task[k] = v
				}
			}
			mem.mu.Unlock()
			saveMem()
		}},
	{ID: "ipc.cost", Label: "المستخلصات — Cost",
		snap: func() map[string]string {
			mem.mu.Lock()
			defer mem.mu.Unlock()
			m := map[string]string{}
			for k, v := range mem.Cost {
				m[k] = jstr(v)
			}
			return m
		},
		apply: func(vals map[string]json.RawMessage) {
			mem.mu.Lock()
			for k, raw := range vals {
				var v string
				if json.Unmarshal(raw, &v) == nil {
					mem.Cost[k] = v
				}
			}
			mem.mu.Unlock()
			saveMem()
		}},
	{ID: "fin.account", Label: "المالية — حساب",
		snap: func() map[string]string {
			fmem.mu.Lock()
			defer fmem.mu.Unlock()
			m := map[string]string{}
			for k, v := range fmem.Accounts {
				m[k] = jstr(v)
			}
			return m
		},
		apply: func(vals map[string]json.RawMessage) {
			fmem.mu.Lock()
			for k, raw := range vals {
				var v [2]string
				if json.Unmarshal(raw, &v) == nil {
					fmem.Accounts[k] = v
				}
			}
			fmem.mu.Unlock()
			saveFinMem()
		}},
	{ID: "coding", Label: "Coding — BOQ / Resources",
		snap: func() map[string]string {
			cdMem.Lock()
			defer cdMem.Unlock()
			m := map[string]string{}
			for k, v := range cdMem.M {
				m[k] = jstr(v)
			}
			return m
		},
		apply: func(vals map[string]json.RawMessage) {
			cdMem.Lock()
			for k, raw := range vals {
				var v cdMemEntry
				if json.Unmarshal(raw, &v) == nil {
					cdMem.M[k] = v
				}
			}
			cdMem.Unlock()
			saveCdMem()
		}},
	{ID: "brain", Label: "عقل التكويد — تعليم",
		snap: func() map[string]string {
			m := map[string]string{}
			for _, x := range loadBrUser() {
				if x != nil {
					m[x.F+"|"+normAr(x.X)] = jstr(x)
				}
			}
			return m
		},
		apply: func(vals map[string]json.RawMessage) {
			cur := loadBrUser()
			idx := map[string]int{}
			for i, x := range cur {
				if x != nil {
					idx[x.F+"|"+normAr(x.X)] = i
				}
			}
			for k, raw := range vals {
				var v brEx
				if json.Unmarshal(raw, &v) != nil {
					continue
				}
				if i, ok := idx[k]; ok {
					cur[i] = &v
				} else {
					idx[k] = len(cur)
					cur = append(cur, &v)
				}
			}
			saveBrUser(cur)
		}},
}

func shKindByID(id string) *shKind {
	for i := range shKinds {
		if shKinds[i].ID == id {
			return &shKinds[i]
		}
	}
	return nil
}

// ------------------------------------------------------------------ الإرسال

// shareKick: بيتنادى بعد أي حفظ للذاكرة — الشغل نفسه في الخلفية (بعد ما القفل يتفك)
func shareKick() {
	select {
	case shKick <- struct{}{}:
	default:
	}
}

func shNewID() string {
	n := atomic.AddInt64(&shSeq, 1)
	return fmt.Sprintf("%x-%x-%s", time.Now().UnixNano(), n, shSafe(shMachine()))
}

// shEmitLocked: يقارن الذاكرة بآخر نسخة اتبعتت ويكتب الفرق في ملف الجهاز ده
func shEmitLocked(dir string) error {
	now := time.Now().UnixMilli()
	user, mach, proj, file := shCurUser(), shMachine(), shareProject(), shCurFile()
	names := shStoreNames()
	var evs []shEv
	for _, k := range shKinds {
		cur := k.snap()
		old := sh.Snap[k.ID]
		had := sh.Seeded[k.ID]
		if old == nil {
			old = map[string]string{}
		}
		if sh.Applied[k.ID] == nil {
			sh.Applied[k.ID] = map[string]int64{}
		}
		keys := make([]string, 0, len(cur))
		for key := range cur {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			v := cur[key]
			if ov, ok := old[key]; ok && ov == v {
				continue
			}
			e := shEv{ID: shNewID(), T: now, U: user, M: mach, P: proj, F: file, K: k.ID, Key: key, V: json.RawMessage(v)}
			if k.ID == "store.code" {
				e.N = names[key]
			}
			if ov, ok := old[key]; ok {
				e.Old = json.RawMessage(ov)
			}
			if !had { // أول مرة المشاركة تشتغل: الذاكرة القديمة = بذرة
				e.Seed, e.T = true, shSeedTime(k.ID)
			}
			evs = append(evs, e)
			old[key] = v
			sh.Applied[k.ID][key] = e.T
		}
		sh.Snap[k.ID] = old
		sh.Seeded[k.ID] = true
	}
	if len(evs) == 0 {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, shOwnFile()), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	var buf bytes.Buffer
	for _, e := range evs {
		b, _ := json.Marshal(e)
		buf.Write(b)
		buf.WriteByte('\n')
	}
	_, err = f.Write(buf.Bytes())
	return err
}

func shSeedTime(kind string) int64 {
	p := map[string]string{"store.code": smemPath(), "item.code": regPath(), "store.section": smemPath(), "ipc.task": memPath(), "ipc.cost": memPath(),
		"fin.account": fmemPath(), "coding": cdMemPath(), "brain": brUserPath()}[kind]
	if st, err := os.Stat(p); err == nil {
		return st.ModTime().UnixMilli()
	}
	return 1
}

// اسم الصنف لكل مفتاح كود في شيت المخازن المفتوح (عشان السجل يعرض الاسم مش الكود بس)
func shStoreNames() (out map[string]string) {
	out = map[string]string{}
	defer func() { recover() }()
	if sst == nil {
		return
	}
	for _, x := range sst.parsed {
		if x == nil || x.key == "" || out[x.key] != "" {
			continue
		}
		n := strings.TrimSpace(x.label())
		if x.Code != "" && n != "" && !strings.Contains(n, x.Code) {
			n = x.Code + " · " + n
		}
		out[x.key] = n
	}
	return
}

// اسم الملف اللي المستخدم شغال عليه دلوقتي (للتفاصيل في السجل)
func shCurFile() string {
	defer func() { recover() }()
	if sst != nil && sst.name != "" {
		return sst.name
	}
	return ""
}

// ------------------------------------------------------------------ الاستقبال

// shPullLocked: يقرا ملفات الأجهزة التانية من آخر مكان وقف عنده، ويطبّق آخر تعديل لكل مفتاح
func shPullLocked(dir string) (int, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	own := shOwnFile()
	best := map[string]map[string]shEv{}
	for _, de := range ents {
		n := de.Name()
		if de.IsDir() || !strings.HasSuffix(strings.ToLower(n), ".jsonl") || n == own {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		seen := sh.Seen[n]
		if info.Size() == seen.Size && seen.Off == seen.Size {
			continue
		}
		off := seen.Off
		if info.Size() < off { // الملف اتغيّر من الأول
			off = 0
		}
		f, err := os.Open(filepath.Join(dir, n))
		if err != nil {
			continue
		}
		f.Seek(off, io.SeekStart)
		r := bufio.NewReaderSize(f, 1<<16)
		pos := off
		for {
			line, err := r.ReadBytes('\n')
			if len(line) > 0 && line[len(line)-1] == '\n' {
				pos += int64(len(line))
				var e shEv
				if json.Unmarshal(bytes.TrimSpace(line), &e) == nil && e.K != "" && e.Key != "" && shKindByID(e.K) != nil {
					if best[e.K] == nil {
						best[e.K] = map[string]shEv{}
					}
					if b, ok := best[e.K][e.Key]; !ok || shNewer(e, b) {
						best[e.K][e.Key] = e
					}
				}
			}
			if err != nil {
				break // سطر ناقص (لسه بيتزامن) بيتقرا المرة الجاية
			}
		}
		f.Close()
		sh.Seen[n] = shSeen{Size: info.Size(), Off: pos}
	}
	applied := 0
	for kid, m := range best {
		k := shKindByID(kid)
		if sh.Applied[kid] == nil {
			sh.Applied[kid] = map[string]int64{}
		}
		if sh.Snap[kid] == nil {
			sh.Snap[kid] = map[string]string{}
		}
		cur := k.snap()
		vals := map[string]json.RawMessage{}
		for key, e := range m {
			var cb bytes.Buffer
			v := string(e.V)
			if json.Compact(&cb, e.V) == nil {
				v = cb.String()
			}
			have, exists := cur[key]
			if exists && have == v {
				continue
			}
			at := sh.Applied[kid][key]
			if e.Seed && exists { // البذرة بتكمّل الناقص بس
				continue
			}
			if exists && at >= e.T {
				continue
			}
			vals[key] = json.RawMessage(v)
			sh.Applied[kid][key] = e.T
		}
		if len(vals) > 0 {
			k.apply(vals)
			applied += len(vals)
			after := k.snap() // عشان القيم اللي اتسحبت ماتتبعتش تاني كأنها تعديل من الجهاز ده
			for key := range vals {
				if v, ok := after[key]; ok {
					sh.Snap[kid][key] = v
				}
			}
		}
	}
	return applied, nil
}

func shNewer(a, b shEv) bool {
	if a.Seed != b.Seed {
		return !a.Seed
	}
	if a.T != b.T {
		return a.T > b.T
	}
	return a.ID > b.ID
}

// shareSync: إرسال + استقبال (لو الفولدر متظبط)
func shareSync() (int, error) {
	dir := shareDir()
	if dir == "" {
		return 0, nil
	}
	shMu.Lock()
	defer shMu.Unlock()
	shLoad()
	if sh.Dir != dir { // فولدر جديد: نقرا كل الملفات من الأول
		sh.Dir, sh.Seen = dir, map[string]shSeen{}
		sh.Snap, sh.Seeded = map[string]map[string]string{}, map[string]bool{}
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		sh.LastErr = "الفولدر مش موجود على الجهاز ده: " + dir
		shSave()
		return 0, fmt.Errorf("%s", sh.LastErr)
	}
	n, err := shPullLocked(dir)
	if err2 := shEmitLocked(dir); err == nil {
		err = err2
	}
	sh.LastPull = time.Now().UnixMilli()
	sh.Pulled += n
	sh.LastErr = ""
	if err != nil {
		sh.LastErr = err.Error()
	}
	shSave()
	return n, err
}

// startShare: شغّال في الخلفية — بعد أي حفظ، وكل دقيقتين
func startShare() {
	go func() {
		defer func() { recover() }()
		// 2.35: لو الفولدر متزامن على الجهاز ومش متربط، اربطه لوحده
		if shareDir() == "" && getSetting("shareOff") != "1" {
			if f := shDetect(); len(f) == 1 {
				setSetting("shareDir", f[0])
			}
		}
		shareSync()
		t := time.NewTicker(2 * time.Minute)
		for {
			select {
			case <-shKick:
				time.Sleep(400 * time.Millisecond)
			case <-t.C:
			}
			func() {
				defer func() { recover() }()
				shareSync()
			}()
		}
	}()
}

// shareMiddleware: بيعرف مين المستخدم، وقبل أي شغل فيه تكويد بيسحب آخر ذاكرة
func shareMiddleware(next http.Handler) http.Handler {
	pre := []string{"/api/prepare", "/api/convert", "/api/store/", "/api/ipc/", "/api/ipcgl/", "/api/fin/", "/api/coding/", "/api/brain/"}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u := sessionUser(r); u != "" {
			shUser.Store(u)
		}
		p := r.URL.Path
		for _, x := range pre {
			if strings.HasPrefix(p, x) {
				now := time.Now().Unix()
				if last := atomic.LoadInt64(&shLastReq); now-last >= 20 && shareDir() != "" {
					atomic.StoreInt64(&shLastReq, now)
					func() {
						defer func() { recover() }()
						shareSync()
					}()
				}
				break
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ------------------------------------------------------------------ اكتشاف الفولدر

// shDetect: بيدوّر على فولدر «Actualat Memory» في فولدرات OneDrive / SharePoint المتزامنة
func shDetect() []string {
	// الأسرع: الفولدر على طول جوه OneDrive (ده المكان اللي «Add shortcut to My files» بيحطه فيه)
	var quick []string
	for _, e := range []string{"OneDriveCommercial", "OneDrive"} {
		if v := os.Getenv(e); v != "" {
			p := filepath.Join(v, shareFolderName)
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				quick = append(quick, p)
			}
		}
	}
	if len(quick) > 0 {
		return quick[:1]
	}
	seen := map[string]bool{}
	var out []string
	var walk func(d string, depth int)
	walk = func(d string, depth int) {
		if depth > 4 || seen[d] {
			return
		}
		seen[d] = true
		ents, err := os.ReadDir(d)
		if err != nil {
			return
		}
		for _, e := range ents {
			n := e.Name()
			if !e.IsDir() || strings.HasPrefix(n, ".") || strings.EqualFold(n, "AppData") || strings.EqualFold(n, "node_modules") {
				continue
			}
			p := filepath.Join(d, n)
			// الشورتكت ممكن ياخد اسم زي «Actualat Memory - Ahmed Abdulqader's files» أو يتحط جوه «Shortcuts»
			if strings.Contains(strings.ToLower(n), strings.ToLower(shareFolderName)) {
				out = append(out, p)
				continue
			}
			walk(p, depth+1)
		}
	}
	for _, e := range []string{"OneDriveCommercial", "OneDrive"} {
		if v := os.Getenv(e); v != "" {
			walk(v, 0)
		}
	}
	// فولدرات SharePoint المتزامنة: C:\Users\<اسم>\<اسم الشركة>\<الموقع - Documents>
	if h, err := os.UserHomeDir(); err == nil {
		if ents, err := os.ReadDir(h); err == nil {
			for _, e := range ents {
				p := filepath.Join(h, e.Name())
				if e.IsDir() && (strings.Contains(strings.ToLower(e.Name()), "onedrive") || isSyncRoot(p)) {
					walk(p, 1)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// فولدرات SharePoint المتزامنة بتبقى «اسم الشركة» وجواها «الموقع - Documents»
func isSyncRoot(p string) bool {
	ents, err := os.ReadDir(p)
	if err != nil {
		return false
	}
	for _, e := range ents {
		if e.IsDir() && strings.Contains(e.Name(), " - ") {
			return true
		}
	}
	return false
}

// ------------------------------------------------------------------ السجل

type shLogRow struct {
	shEv
	Label string `json:"label"`
	Own   bool   `json:"own"`
}

func shReadAll(dir string, limit int) ([]shLogRow, map[string]int, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	own := shOwnFile()
	var rows []shLogRow
	files := map[string]int{}
	for _, de := range ents {
		n := de.Name()
		if de.IsDir() || !strings.HasSuffix(strings.ToLower(n), ".jsonl") {
			continue
		}
		f, err := os.Open(filepath.Join(dir, n))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<16), 1<<22)
		c := 0
		for sc.Scan() {
			var e shEv
			if json.Unmarshal(sc.Bytes(), &e) != nil || e.K == "" {
				continue
			}
			c++
			if e.Seed {
				continue
			}
			lbl := e.K
			if k := shKindByID(e.K); k != nil {
				lbl = k.Label
			}
			rows = append(rows, shLogRow{shEv: e, Label: lbl, Own: n == own})
		}
		f.Close()
		files[n] = c
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].T > rows[j].T })
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, files, nil
}

// ------------------------------------------------------------------ API

func registerShare(mux *http.ServeMux) {
	status := func() map[string]interface{} {
		shMu.Lock()
		shLoad()
		st := map[string]interface{}{"dir": shareDir(), "project": shareProject(), "user": shCurUser(), "machine": shMachine(),
			"ownFile": shOwnFile(), "link": shareLink, "lastPull": sh.LastPull, "lastErr": sh.LastErr, "pulled": sh.Pulled, "folderName": shareFolderName}
		shMu.Unlock()
		if d := shareDir(); d != "" {
			if ents, err := os.ReadDir(d); err == nil {
				n := 0
				for _, e := range ents {
					if strings.HasSuffix(strings.ToLower(e.Name()), ".jsonl") {
						n++
					}
				}
				st["devices"] = n
			}
		}
		st["projects"] = shProjects()
		return st
	}
	mux.HandleFunc("/api/share/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, status())
	})
	mux.HandleFunc("/api/share/open-link", func(w http.ResponseWriter, r *http.Request) {
		if err := openURL(shareLink); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]string{"ok": "1"})
	})
	mux.HandleFunc("/api/share/detect", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]interface{}{"found": shDetect()})
	})
	mux.HandleFunc("/api/share/set", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Dir     *string `json:"dir"`
			Project *string `json:"project"`
		}
		json.NewDecoder(r.Body).Decode(&b)
		if b.Project != nil {
			setSetting("shareProject", strings.TrimSpace(*b.Project))
		}
		if b.Dir != nil {
			d := strings.Trim(strings.TrimSpace(*b.Dir), `"`)
			if d != "" {
				if st, err := os.Stat(d); err != nil || !st.IsDir() {
					writeJSON(w, 400, map[string]string{"error": "الفولدر ده مش موجود على الجهاز — اتأكد إن الفولدر متزامن (Sync) من SharePoint الأول"})
					return
				}
				// اتأكد إننا نقدر نكتب فيه
				tp := filepath.Join(d, ".actualat-test")
				if err := os.WriteFile(tp, []byte("ok"), 0o644); err != nil {
					writeJSON(w, 400, map[string]string{"error": "مش قادر أكتب في الفولدر ده — اتأكد إن عندك صلاحية تعديل عليه في SharePoint"})
					return
				}
				os.Remove(tp)
			}
			setSetting("shareDir", d)
			if d == "" {
				setSetting("shareOff", "1")
			} else {
				setSetting("shareOff", "0")
			}
		}
		n, err := shareSync()
		st := status()
		st["applied"] = n
		if err != nil {
			st["error"] = err.Error()
		}
		writeJSON(w, 200, st)
	})
	mux.HandleFunc("/api/share/sync", func(w http.ResponseWriter, r *http.Request) {
		n, err := shareSync()
		st := status()
		st["applied"] = n
		if err != nil {
			st["error"] = err.Error()
		}
		writeJSON(w, 200, st)
	})
	mux.HandleFunc("/api/share/log", func(w http.ResponseWriter, r *http.Request) {
		d := shareDir()
		if d == "" {
			writeJSON(w, 200, map[string]interface{}{"rows": []shLogRow{}})
			return
		}
		rows, files, err := shReadAll(d, 5000)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]interface{}{"rows": rows, "files": files})
	})
}

// المشاريع زي ما هي متسجلة على PCS (آخر سحب، وإلا النسخة اللي جوه البرنامج) + المشروع المختار
func shProjects() []string {
	set := map[string]bool{}
	var out []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p != "" && !set[p] {
			set[p] = true
			out = append(out, p)
		}
	}
	func() {
		defer func() { recover() }()
		if s := curPCSSnap(); s != nil {
			for _, p := range s.Projects {
				add(p)
			}
		}
	}()
	sort.Strings(out)
	if p := shareProject(); p != "" && !set[p] {
		out = append([]string{p}, out...)
	}
	return out
}
