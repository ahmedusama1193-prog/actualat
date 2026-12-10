package main

// 2.44 — سجل الأصناف الموحّد: كود الصنف (Item / Resource Code) واحد بين المخازن والمشتريات،
// فالربط بيبقى بالكود مش بالاسم — من غير ما يفرق عربي ولا إنجليزي.
//
//   item_codes.json   كود الصنف -> الاسم العربي (من المخازن) + الاسم الإنجليزي (من المشتريات) + Cost / Task
//
// درجة الكود (الأعلى بيكسب، والأقل مايغطيش عليه):
//   user  اتغيّر/اتراجع بإيدك (في المخازن أو المشتريات)
//   pcs   جاي متكوّد في الملف نفسه (من PCS) أو من الأصناف المراجعة جوه البرنامج
//   auto  البرنامج اقترحه — بيتسجل عشان الأسماء بس، ومابيتاخدش كمرجع (عشان التخمين مايأكدش نفسه)
//
// السجل واحد لكل المشاريع، وبيتشارك بين الأجهزة مع الذاكرة المشتركة (item.code).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type regItem struct {
	AR   string `json:"ar,omitempty"`
	EN   string `json:"en,omitempty"`
	Unit string `json:"u,omitempty"`
	Cost string `json:"c,omitempty"`
	Task string `json:"t,omitempty"`
	S    string `json:"s,omitempty"` // user | pcs | auto
	Mod  string `json:"m,omitempty"` // آخر قسم كوّده: store | po
	T    int64  `json:"at,omitempty"`
}

var (
	regMu   sync.Mutex
	reg     = map[string]*regItem{}
	regInit bool
)

func regPath() string { return filepath.Join(appDir(), "item_codes.json") }

func regRank(s string) int {
	switch s {
	case "user":
		return 3
	case "pcs":
		return 2
	case "auto":
		return 1
	}
	return 0
}

func regKey(code string) string { return strings.TrimSpace(normAr(code)) }


// أول تحميل: الملف + بذرة من ذاكرة المخازن (أكواد اتراجعت) والأصناف المعروفة جوه البرنامج
func regLoad() {
	regMu.Lock()
	defer regMu.Unlock()
	if regInit {
		return
	}
	regInit = true
	if b, err := os.ReadFile(regPath()); err == nil {
		json.Unmarshal(b, &reg)
	}
	if reg == nil {
		reg = map[string]*regItem{}
	}
	loadKnown()
	for _, k := range knownList {
		if k.C == "" {
			continue
		}
		regSetLocked(k.C, k.T, k.K, "auto", "store", 0) // للأسماء بس — الأصناف المعروفة ليها خطوتها في التكويد
		regNameLocked(k.C, k.N, "")
	}
	smem.mu.Lock()
	for k, v := range smem.Codes {
		if strings.HasPrefix(k, "c:") && v[1] != "" {
			regSetLocked(strings.TrimPrefix(k, "c:"), v[0], v[1], "user", "store", 0)
		}
	}
	smem.mu.Unlock()
}

func regSave() {
	defer shareKick()
	regMu.Lock()
	b, _ := json.Marshal(reg)
	regMu.Unlock()
	os.MkdirAll(appDir(), 0o755)
	tmp := regPath() + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, regPath())
	}
}

func regGetLocked(code string) *regItem {
	k := regKey(code)
	if k == "" {
		return nil
	}
	r := reg[k]
	if r == nil {
		r = &regItem{}
		reg[k] = r
	}
	return r
}

// الكود: بيتكتب لو درجته نفس أو أعلى من اللي موجود
func regSetLocked(code, task, cost, src, mod string, t int64) {
	if regKey(code) == "" || cost == "" {
		return
	}
	r := regGetLocked(code)
	if regRank(src) < regRank(r.S) {
		return
	}
	if regRank(src) == regRank(r.S) && r.Cost == cost && (task == "" || r.Task == task) {
		return
	}
	r.Cost, r.S, r.Mod = cost, src, mod
	if task != "" {
		r.Task = task
	}
	if t == 0 {
		t = time.Now().UnixMilli()
	}
	r.T = t
}

// الاسم: العربي في AR والإنجليزي في EN (حسب الحروف مش حسب القسم)
func regNameLocked(code, name, unit string) {
	name = strings.TrimSpace(name)
	if regKey(code) == "" || name == "" {
		return
	}
	r := regGetLocked(code)
	if hasArabic(name) {
		if r.AR == "" || len([]rune(name)) > len([]rune(r.AR)) {
			r.AR = name
		}
	} else if r.EN == "" || len(name) > len(r.EN) {
		r.EN = name
	}
	if unit != "" && r.Unit == "" {
		r.Unit = unit
	}
}

// regLearn: بيتنادى بعد كل تحويل (المخازن أو المشتريات) — الاسم دايماً، والكود حسب درجته
func regLearn(code, name, unit, task, cost, src, mod string) {
	if !regInit {
		regLoad()
	}
	regMu.Lock()
	defer regMu.Unlock()
	regNameLocked(code, name, unit)
	regSetLocked(code, task, cost, src, mod, 0)
}

// regStrong: كود الصنف ده ليه Cost متأكدين منه (اتراجع بإيدك أو جاي من PCS)؟
func regStrong(code string) *regItem {
	if !regInit {
		regLoad()
	}
	regMu.Lock()
	defer regMu.Unlock()
	r := reg[regKey(code)]
	if r == nil || r.Cost == "" || regRank(r.S) < 2 {
		return nil
	}
	cp := *r
	return &cp
}

func regLookup(code string) *regItem {
	if !regInit {
		regLoad()
	}
	regMu.Lock()
	defer regMu.Unlock()
	r := reg[regKey(code)]
	if r == nil {
		return nil
	}
	cp := *r
	return &cp
}

// مصدر الكود في المخازن/المشتريات -> درجته في السجل
func regSrcRank(src string) string {
	switch src {
	case "user", "memory", "po-memory":
		return "user"
	case "sheet-col", "known":
		return "pcs"
	}
	return "auto"
}

// للذاكرة المشتركة
func regSnap() map[string]string {
	if !regInit {
		regLoad()
	}
	regMu.Lock()
	defer regMu.Unlock()
	m := map[string]string{}
	for k, r := range reg {
		if regRank(r.S) >= 2 || r.AR != "" || r.EN != "" {
			m[k] = jstr(r)
		}
	}
	return m
}

func regApply(vals map[string]json.RawMessage) {
	if !regInit {
		regLoad()
	}
	regMu.Lock()
	for k, raw := range vals {
		var v regItem
		if json.Unmarshal(raw, &v) != nil {
			continue
		}
		r := reg[k]
		if r == nil {
			r = &regItem{}
			reg[k] = r
		}
		if v.AR != "" {
			r.AR = v.AR
		}
		if v.EN != "" {
			r.EN = v.EN
		}
		if v.Unit != "" && r.Unit == "" {
			r.Unit = v.Unit
		}
		if v.Cost != "" && regRank(v.S) >= regRank(r.S) {
			r.Cost, r.S, r.Mod, r.T = v.Cost, v.S, v.Mod, v.T
			if v.Task != "" {
				r.Task = v.Task
			}
		}
	}
	regMu.Unlock()
	regSave()
}
