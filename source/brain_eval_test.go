package main

// اختبار دقة عقل التكويد على بيانات PCS: كل بند بيتجرب وهو مش موجود في التدريب (5 أجزاء حسب النص).
// go test -run TestBrainEval -v   (مش جزء من البرنامج)

import (
	"fmt"
	"math"
	"os"
	"sort"
	"testing"
	"time"
)

func TestBrainEval(t *testing.T) {
	if os.Getenv("BRAIN_EVAL") == "" {
		t.Skip("BRAIN_EVAL=1")
	}
	cl, _ := loadCodeLists()
	c := pcsCorpus(embeddedSnap())
	for _, h := range brHeads {
		for _, e := range c.Ex {
			e.S = "pcs"
		}
		ex := c.Ex
		if os.Getenv("NOVOCAB") == "" {
			ex = append(append([]*brEx{}, c.Ex...), brVocabExamples(cl)...)
		}
		hd := brBuild(ex, cl, h.ID)
		// افصل أمثلة المكتبة (من غير norm) عن أمثلة PCS
		var data, lib []brTrainEx
		for _, e := range hd.ex {
			if e.norm == "" {
				lib = append(lib, e)
			} else {
				data = append(data, e)
			}
		}
		fold := func(n string) int {
			var x uint32 = 2166136261
			for i := 0; i < len(n); i++ {
				x ^= uint32(n[i])
				x *= 16777619
			}
			return int(x % 5)
		}
		var ok, tot, hi, hiok, base float64
		t0 := time.Now()
		for f := 0; f < 5; f++ {
			var tr, te []brTrainEx
			for _, e := range data {
				if fold(e.norm) == f {
					te = append(te, e)
				} else {
					tr = append(tr, e)
				}
			}
			tr = append(tr, lib...)
			m := brTrain(tr, hd.classes, 8)
			mb := brTrain(lib, hd.classes, 8) // المكتبة بس (زي البحث في قايمة PCS)
			for _, e := range te {
				ww := math.Min(e.w, 3)
				ww = 1
				tot += ww
				p := m.scores(e.f, nil)
				if len(p) > 0 && p[0].Code == hd.classes[e.y] {
					ok += ww
				}
				if len(p) > 1 && p[0].P-p[1].P >= 0.3 {
					hi += ww
					if p[0].Code == hd.classes[e.y] {
						hiok += ww
					}
				}
				pb := mb.scores(e.f, nil)
				if len(pb) > 0 && pb[0].Code == hd.classes[e.y] {
					base += ww
				}
			}
		}
		fmt.Printf("%-8s n=%5.0f  new=%5.1f%%  library-only=%5.1f%%  confident=%4.0f%% acc=%5.1f%%  (%s)\n", h.ID, tot, 100*ok/tot, 100*base/tot, 100*hi/tot, 100*hiok/math.Max(hi, 1), time.Since(t0).Round(time.Millisecond))
	}
	_ = sort.Strings
}

// نفس البنود على محركات 2.27 القديمة (من غير ذاكرة أحمد)
func TestOldEngines(t *testing.T) {
	if os.Getenv("BRAIN_EVAL") == "" {
		t.Skip("BRAIN_EVAL=1")
	}
	loadCSIRules()
	cl, _ := loadCodeLists()
	c := pcsCorpus(embeddedSnap())
	smem.Codes = map[string][2]string{}
	s := &storeState{cl: cl}
	a := s.newAutoCoder()
	cs := &codingState{mode: "boq", cl: cl}
	cr := &codingState{mode: "res", cl: cl}
	type acc struct{ ok, n float64 }
	r := map[string]*acc{}
	hit := func(k string, good bool) {
		if r[k] == nil {
			r[k] = &acc{}
		}
		r[k].n++
		if good {
			r[k].ok++
		}
	}
	for _, e := range c.Ex {
		switch e.F {
		case "store":
			x := &sRow{Name: e.X, Unit: e.U}
			x.key = resKey(x)
			tp, _ := a.code(x)
			hit("store:t", tp.Code == e.T)
		case "mat":
			if e.C == "" {
				continue
			}
			x := &sRow{Name: e.X, Unit: e.U}
			x.key = resKey(x)
			_, cp := a.code(x)
			hit("mat:c (stores)", cp.Code == e.C)
			it := &cdItem{Desc: e.X, Unit: e.U, TypeTxt: e.Y, hint: map[string]float64{}}
			cr.classifyOne(it, nil, cl)
			hit("mat:c (Coding/resources)", it.Cost == e.C)
		case "boq":
			it := &cdItem{Desc: e.X, Unit: e.U, hint: map[string]float64{}}
			cs.classifyOne(it, nil, cl)
			hit("boq:t", it.Task == e.T)
		case "sub":
			tp := cl.suggestTask(e.X, "", "")
			hit("sub:t", tp.Code == e.T)
			cp := cl.suggestCost(tp.Code, costKey(e.X, "", ""), e.X)
			hit("sub:c", cp.Code == e.C)
		case "act", "ind":
			tc, cc, _ := cl.finAccount("name:"+normAr(e.X), e.X)
			hit(e.F+":t", tc == e.T)
			hit(e.F+":c", cc == e.C)
		}
	}
	var ks []string
	for k := range r {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		fmt.Printf("OLD %-26s n=%5.0f  acc=%5.1f%%\n", k, r[k].n, 100*r[k].ok/r[k].n)
	}
}
