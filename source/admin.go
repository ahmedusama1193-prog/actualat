package main

// قفل صفحة «عقل التكويد» بباسورد أدمن (2.30)
// الصفحة دي فيها تعليم البرنامج، والسحب من PCS، وتغيير مكتبة الأكواد — فمحدش يدخلها غير أحمد.
// - الباسورد الافتراضي متخزن هنا كـ hash بس (PBKDF2-SHA256، 210,000 لفة) — نفسه على كل الأجهزة.
// - أحمد يقدر يغيّره من الصفحة على جهازه (بيتحفظ في إعدادات الجهاز ويغلب على الافتراضي).
// - الفتح بيفضل لحد ما البرنامج يتقفل أو المستخدم يخرج.
// - عقل التكويد نفسه بيفضل شغال عند الكل في المستودعات والمستخلصات والمالية و Coding — القفل على الصفحة بس.

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
)

const (
	adminSaltDefault = "8c2981302b689b8c344577a6d91d597f"
	adminHashDefault = "1fa8d799738068a99e7d575096483dd8dfeec7867eddae6ee7921cac06d90feb"
)

var adminSess = struct {
	sync.Mutex
	m map[string]bool
}{m: map[string]bool{}}

func adminSaltHash() ([]byte, []byte) {
	s, h := getSetting("adminSalt"), getSetting("adminHash")
	if s == "" || h == "" {
		s, h = adminSaltDefault, adminHashDefault
	}
	sb, _ := hex.DecodeString(s)
	hb, _ := hex.DecodeString(h)
	return sb, hb
}

func adminCheck(pw string) bool {
	salt, want := adminSaltHash()
	return subtle.ConstantTimeCompare(hashPw(pw, salt), want) == 1
}

func isAdmin(r *http.Request) bool {
	c, err := r.Cookie(sessCookie)
	if err != nil {
		return false
	}
	adminSess.Lock()
	defer adminSess.Unlock()
	return adminSess.m[c.Value]
}

// أي API في صفحة عقل التكويد محتاج الأدمن
func adminOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isAdmin(r) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(403)
			json.NewEncoder(w).Encode(map[string]interface{}{"error": "الصفحة دي للأدمن بس — ادخل باسورد الأدمن", "locked": true})
			return
		}
		h(w, r)
	}
}

func registerAdmin(mux *http.ServeMux) {
	mux.HandleFunc("/api/admin/state", func(w http.ResponseWriter, r *http.Request) {
		bJSON(w, map[string]bool{"admin": isAdmin(r), "custom": getSetting("adminHash") != ""})
	})
	mux.HandleFunc("/api/admin/unlock", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Pass string }
		json.NewDecoder(r.Body).Decode(&q)
		c, err := r.Cookie(sessCookie)
		if err != nil || !adminCheck(strings.TrimSpace(q.Pass)) {
			bErr(w, "باسورد الأدمن غلط")
			return
		}
		adminSess.Lock()
		adminSess.m[c.Value] = true
		adminSess.Unlock()
		bJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/admin/lock", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessCookie); err == nil {
			adminSess.Lock()
			delete(adminSess.m, c.Value)
			adminSess.Unlock()
		}
		bJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/admin/change", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Old, New string }
		json.NewDecoder(r.Body).Decode(&q)
		if !adminCheck(strings.TrimSpace(q.Old)) {
			bErr(w, "الباسورد الحالي غلط")
			return
		}
		n := strings.TrimSpace(q.New)
		if len([]rune(n)) < 8 {
			bErr(w, "الباسورد الجديد لازم 8 حروف أو أكتر")
			return
		}
		salt := make([]byte, 16)
		rand.Read(salt)
		setSetting("adminSalt", hex.EncodeToString(salt))
		setSetting("adminHash", hex.EncodeToString(hashPw(n, salt)))
		bJSON(w, map[string]bool{"ok": true})
	}))
}
