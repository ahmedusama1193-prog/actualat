package main

// 2.43 — قواعد تكويد المشتريات.
// أسماء أصناف أوامر الشراء في PCS إنجليزي غالباً (Steel/GR60/DEFORMED BARS…, UPVC Tee 4 Inch…)، وكود الصنف
// جاي من دليل أصناف الشركة (3.1 حديد، 4 سباكة، 6 كهرباء، 26 سلامة، 31 معدات وتجهيزات موقع…).
// الترتيب: بنود الموقع من الدليل ← اسم الصنف ← صنف معروف ← باقي الدليل ← عقل تكويد المستودعات.

import (
	"strings"
)

type poRule struct {
	words []string // أي كلمة منهم
	not   []string // ومش فيها ولا كلمة من دول
	cost  string
	task  string
}

// بنود الدليل الواضحة (موقع وعدد وشدات…) — بتكسب على الاسم (كشاف برج إنارة مولد مش إنارة مشروع، وتكييف شباك لمكتب الموقع)
var poSiteCat = map[string][2]string{ // بادئة كود الصنف -> Cost, Task
	"11":         {"2-002-003", "2-002-003"}, // أجهزة سكن وإعاشة
	"12":         {"2-002-003", "2-002-003"}, // سراير ومفروشات سكن
	"13":         {"2-004-005", "2-004-003"}, // عدد وأدوات
	"14.6":       {"2-002-008", "2-002-007"}, // أحبار ومهمات مكتبية
	"14":         {"2-002-005", "2-002-005"}, // شبكات وأجهزة مكتب الموقع
	"16":         {"2-002-008", "2-002-007"}, // أدوات مكتبية
	"19.7":       {"2-002-005", "2-002-005"},
	"19.9":       {"2-004-006", "2-004-004"}, // فلاتر معدات
	"20.7":       {"1-002-007", "1-002-006"}, // زيت التانل
	"20":         {"2-004-006", "2-004-004"}, // زيوت وشحوم
	"21.6":       {"2-002-003", "2-002-003"}, // أسطوانة غاز
	"21":         {"2-002-005", "2-002-005"}, // خزانات ديزل وجراكن
	"25.2":       {"2-003-002", "2-003-002"}, // شهادات وتقييم مشغلي المعدات
	"25.3":       {"2-002-005", "2-002-005"},
	"25.1.6":     {"2-002-005", "2-002-005"}, // مظلات ومخازن وتغطيات الموقع
	"31.8.2":     {"2-004-005", "2-004-003"}, // هيلتي هدم
	"3.1.3":      {"1-002-007", "1-002-006"}, // خشب وبلوط الشدات
	"3.1.1.2":    {"1-002-007", "1-002-006"}, // جاكات ودعامات
	"3.1.1.1.12": {"1-004-001", "1-003-001"}, // شبك سلم للبلوك
	"3.1.1.1.13": {"2-002-014", "2-004-003"}, // مسامير
	"3.1.4.1":    {"1-002-010", "1-004-002"}, // إنترلوك وبلاط ممرات
	"3.1.4.2":    {"1-002-009", "1-004-002"}, // بردورات
	"3.1.4.4":    {"1-002-008", "1-002-003"}, // حواجز خرسانية
	"2.1.4.2":    {"1-004-012", "1-002-006"}, // عزل بيتوميني
	"26":         {"2-002-012", "2-002-005"}, // سلامة PPE وطفايات
	"29":         {"2-002-019", "2-002-014"}, // نقل وتغليف
	"30":         {"1-006-009", "1-005-004"}, // كاميرات وانتركم ودش
	"31.1":       {"2-002-012", "2-002-005"},
	"31.2":       {"2-002-004", "2-002-004"}, // سيارات الموقع
	"31.3":       {"2-004-005", "2-004-003"}, // أجهزة مساحة
	"31.4":       {"2-002-005", "2-002-005"}, // تكييف مكاتب الموقع
	"31.5":       {"2-002-005", "2-002-005"}, // لابتوب وطابعات
	"31.6":       {"2-002-005", "2-002-005"}, // أثاث مكتب الموقع
	"31.8":       {"2-004-003", "2-002-005"}, // مولدات وأبراج إنارة
	"31":         {"2-002-005", "2-002-005"}, // كرفانات وكونتينر وتجهيزات
}

// باقي الدليل — لو الاسم ماقالش حاجة أوضح
var poCat = map[string][2]string{
	"1":         {"1-006-001", "1-005-005"}, // كابلات
	"2.1.8":     {"1-002-011", "1-002-008"}, // معالجة
	"2.1":       {"1-002-007", "1-002-006"}, // شدات وإكسسوارات خرسانة
	"2":         {"1-002-007", "1-002-006"},
	"3.1":       {"1-002-003", "1-002-002"}, // حديد
	"3.2":       {"1-004-002", "1-003-002"}, // كيماويات
	"3.5":       {"2-002-014", "2-004-003"}, // مسامير وصواميل
	"3.6":       {"2-002-014", "2-004-003"},
	"3.9":       {"2-002-014", "2-004-003"},
	"3.11":      {"2-002-014", "2-004-003"},
	"3.8.1.2":   {"1-004-001", "1-003-001"}, // بلوك
	"3.8.1.3.3": {"1-002-007", "1-002-006"}, // فيلر بورد
	"3.8":       {"1-004-012", "1-003-012"}, // عزل
	"3.10":      {"1-002-006", "1-003-001"}, // رمل
	"4.3":       {"1-007-002", "1-006-001"}, // محابس
	"4.5":       {"1-007-002", "1-006-001"}, // صفايات
	"4.9":       {"1-007-002", "1-006-001"}, // سخانات
	"4.15":      {"1-006-007", "1-006-005"}, // خزانات
	"4.16":      {"1-006-007", "1-006-005"}, // طلمبات
	"4.17":      {"1-006-007", "1-006-005"},
	"4":         {"1-007-001", "1-006-001"}, // سباكة
	"5":         {"1-004-013", "1-003-013"}, // صحي
	"6.1":       {"1-006-003", "1-005-003"}, // لوحات
	"6.2":       {"1-006-001", "1-005-005"}, // أسلاك
	"6.4":       {"1-006-004", "1-005-001"}, // إنارة
	"6.9":       {"1-006-009", "1-005-004"},
	"6.13":      {"1-006-009", "1-005-004"},
	"6.14":      {"1-006-004", "1-005-002"},
	"6.17":      {"1-006-001", "1-005-006"}, // تأريض
	"6":         {"1-006-002", "1-005-005"}, // مواسير وعلب كهرباء
	"7.1":       {"1-004-004", "1-003-004"},
	"7.2":       {"1-004-004", "1-003-004"},
	"7":         {"1-004-004", "1-003-004"},
	"8":         {"1-004-009", "1-003-009"},
	"10":        {"1-004-010", "1-003-010"},
	"25.1.4":    {"1-002-007", "1-002-006"},
	"25.1":      {"2-002-005", "2-002-005"}, // مظلات ومخازن الموقع
	"25.5":      {"1-004-010", "1-003-010"},
}

// الترتيب مهم: الأخص الأول
var poRules = []poRule{
	// سلامة
	{words: []string{"fire extinguisher", "extinguisher", "fire blanket", "first aid", "safety", "helmet", "vest", "gloves", "boots", "harness", "goggle", "ear plug", "warning tape", "traffic cone", "reflective", "anemometer", "خوذه", "جوانتي", "طفايه"}, not: []string{"switch", "electrical"}, cost: "2-002-012", task: "2-002-005"},
	// نقل
	{words: []string{"transportation", "freight", "shipping", "packing", "haulage", "نقل"}, not: []string{"transfer pump"}, cost: "2-002-019", task: "2-002-014"},
	// عدد وأدوات
	{words: []string{"cutter", "plier", "hammer", "drill", "grinder", "bender", "vibrator", "ladder", "spirit level", "auto level", "blower", "pressure cleaner", "screwdriver", "wrench", "spanner", " saw ", "trowel", "shovel", "wheelbarrow", "measuring tape", "tape measure", "chisel", "welding machine", "fusion", "grease injector", "cable reel", "total station", "prism", "tripod", "multimeter", "tester", "crimping", "bending spring", "cable spring", "carpenter square", "chalk", "white line", "straight edge", "rail drum", "extension cord"}, cost: "2-004-005", task: "2-004-003"},
	// سباكة (قبل المستهلكات عشان التفلون والغرا)
	{words: []string{"teflon", "solvent", "slovent", "pvc glue", "glue pvc", "glue cpvc", "cleaner"}, not: []string{"pressure cleaner"}, cost: "1-007-001", task: "1-006-001"},
	// مستهلكات موقع
	{words: []string{"spray paint", "duct tape", "ele-tape", "electrical tape", "insulating tape", "rope", "builder line", "nylon", "cable tie", "nail", "screw", "bolt", "nuts", "washer", "anchor", "dowel", "threaded rod", "theareded", "electrode", "marker", "مسمار"}, not: []string{"anchoring grout"}, cost: "2-002-014", task: "2-004-003"},
	// كهرباء
	{words: []string{"panel", "breaker", "mccb", "mcb", "rccb", "meter box", "isolator", "distribution board"}, not: []string{"sandwich panel", "door", "wood"}, cost: "1-006-003", task: "1-005-003"},
	{words: []string{"conduit", "back box", "back-box", " emt ", "junction box", "cable tray", "trunking", "c channel", "unistrut", "electrical box", "flexible pipe"}, cost: "1-006-002", task: "1-005-005"},
	{words: []string{"earthing", "earth rod", "copper clamp", "bare copper", "lightning"}, cost: "1-006-001", task: "1-005-006"},
	{words: []string{"cat6", "cat 6", "coaxial", "coxial", "tv cable", "smoke detector", "heat detector", "cctv", "camera", "nvr", "intercom", "access point", " poe ", "satellite", "lnb", "surveillance"}, cost: "1-006-009", task: "1-005-004"},
	{words: []string{"flood light", "floodlight", "lighting", "light fitting", "spot light", " led ", " lamp ", "area light", "external light"}, not: []string{"light tower", "warning light", "solar warning"}, cost: "1-006-004", task: "1-005-001"},
	{words: []string{"switch", "socket", " plug", "connector", "outlet", "gang"}, not: []string{"float", "pressure", " poe", "network", "drive socket", "wire connector", "socket weld", "drain", "tee", "upvc", "ppr", "pp r", "sealing", "pvc"}, cost: "1-006-004", task: "1-005-002"},
	{words: []string{"cable", "wire", "xlpe", "single core", "single-core", "awg", "كابل", "سلك"}, not: []string{"tie wire", "wire mesh", "welded wire", "wire brush", "barbed", "cable tie", "مسمار", "spacer"}, cost: "1-006-001", task: "1-005-005"},
	{words: []string{"inspection chamber", "manhole", "upvc", "pp r", "ppr", "pp-r", "cpvc", "hdpe", "gully"}, cost: "1-007-001", task: "1-006-001"},
	// طلمبات وخزانات وصحي
	{words: []string{"pump", "float switch", "pressure control", "water tank", "tank"}, not: []string{"diesel", "fuel"}, cost: "1-006-007", task: "1-006-005"},
	{words: []string{"valve", "water heater", "floor drain", "shower drain", "gully", "trap", "بلف", "محبس"}, cost: "1-007-002", task: "1-006-001"},
	{words: []string{"wash basin", "basin", "sink", "toilet", " wc ", "mixer", "shower", "mirror", "vanity", "bathroom cabinet"}, not: []string{"toilet cabin", "portable"}, cost: "1-004-013", task: "1-003-013"},
	// حديد وشدات وخرسانة
	{words: []string{"rebar", "deformed", "deform ed", "gr60", "gr40", "tie wire", "welded wire mesh", "wire mesh", "حديد تسليح"}, not: []string{"cutter", "bender", "safety cap", "spacer"}, cost: "1-002-003", task: "1-002-002"},
	{words: []string{"fence", "fencing", "protection wall"}, cost: "2-002-005", task: "2-001-009"},
	{words: []string{"concrete barrier", "new jersey"}, cost: "1-002-008", task: "1-002-003"},
	{words: []string{"interlock", "paver"}, cost: "1-002-010", task: "1-004-002"},
	{words: []string{"curbstone", "kerb", "بردوره"}, cost: "1-002-009", task: "1-004-002"},
	{words: []string{"curing", " cure "}, cost: "1-002-011", task: "1-002-008"},
	{words: []string{"formwork", "tunnel", "shuttering", "plywood", "tie rod sleeve", "stopper", "form oil", "spacer", "filler board", "jack support", "batten", "timber"}, not: []string{"hinged", "door leaf"}, cost: "1-002-007", task: "1-002-006"},
	{words: []string{"ready mix", "readymix", "ready-mix", "خرسانه جاهزه"}, cost: "1-002-001", task: "1-002-002"},
	{words: []string{"block", "brick", "بلوك", "طوب"}, not: []string{"spacer block"}, cost: "1-004-001", task: "1-003-001"},
	{words: []string{"cement", "sand", "aggregate", "gravel", "اسمنت", "رمل"}, not: []string{"solvent cement", "slovent cement", "sandwich", "sand cure", "sand mold", "waterproof", "bitumin", "asphalt"}, cost: "1-002-006", task: "1-003-001"},
	{words: []string{"marble", "granite", "رخام", "جرانيت"}, cost: "1-004-005", task: "1-003-005"},
	{words: []string{"porcelain", "porcelin", "ceramic", "tile", "سيراميك", "بورسلين"}, cost: "1-004-004", task: "1-003-004"},
	{words: []string{"gypsum", "ceiling", "جبس"}, cost: "1-004-006", task: "1-003-006"},
	{words: []string{"handrail", "railing", "balustrade", "stainless", "درابزين"}, cost: "1-004-014", task: "1-003-014"},
	{words: []string{"wooden door", "wood door"}, cost: "1-004-008", task: "1-003-008"},
	{words: []string{" door", "shutter", "باب"}, cost: "1-004-009", task: "1-003-009"},
	{words: []string{"xps", "insulation", "waterproof", "membrane", "bitumen", "polystyrene", "عزل"}, cost: "1-004-012", task: "1-003-012"},
	{words: []string{"grout", "epoxy", "anchoring", "bonding", "admixture", "sika", "plaster"}, cost: "1-004-002", task: "1-003-002"},
	{words: []string{"steel fabrication", "fabricated"}, cost: "1-002-004", task: "1-002-005"},
	{words: []string{"paint", "primer", "putty", "دهان"}, cost: "1-004-003", task: "1-003-003"},
	{words: []string{"wpc"}, cost: "1-004-007", task: "1-003-007"},
	{words: []string{" shed", "warehouse", "office area", "roof cover", "roofing", "sandwich", "cladding"}, cost: "2-002-005", task: "2-002-005"},
	{words: []string{"aluminum", "aluminium", "louver", "glass", "window", "المونيوم", "زجاج"}, cost: "1-004-010", task: "1-003-010"},
	// تجهيزات الموقع
	{words: []string{" bed ", "bunk bed", "mattress", "blanket", "bed sheet", "refrigerator", "cooker", "washing machine", "drying rack", "water cooler", "gas cylinder"}, cost: "2-002-003", task: "2-002-003"},
	{words: []string{"toner", "paper", "stationery", "ورق"}, cost: "2-002-008", task: "2-002-007"},
	{words: []string{"laptop", "printer", "monitor", "chair", "desk", "workstation", "file cabinet", "container", "cabin", "caravan", "air conditioner", "btu"}, cost: "2-002-005", task: "2-002-005"},
	{words: []string{"generator", "light tower", "compressor", "مولد"}, cost: "2-004-003", task: "2-002-005"},
	{words: []string{"engine oil", "grease", "oil filter", "air filter", "diesel filter", "hydraulic oil"}, cost: "2-004-006", task: "2-004-004"},
	{words: []string{"pickup", " car ", "vehicle", "سياره"}, cost: "2-002-004", task: "2-002-004"},
	{words: []string{"certification", "assessment", "calibration"}, cost: "2-003-002", task: "2-003-002"},
}

func poText(s string) string {
	s = strings.ToLower(normAr(s))
	s = strings.NewReplacer("/", " ", ",", " ", "(", " ", ")", " ", "–", " ", "-", " ", "_", " ", "×", " x ", "*", " x ", ":", " ", ".", " ", "\"", " ").Replace(s)
	return " " + strings.Join(strings.Fields(s), " ") + " "
}

// الكلمة لازم تبدأ من أول كلمة في الاسم (approved مش ppr، وoutdoor مش door)،
// ولو مكتوبة بمسافة في الآخر (" car ") لازم تبقى كلمة كاملة
func poHas(t string, ws []string) bool {
	for _, w := range ws {
		core := strings.TrimSpace(poText(w))
		if core == "" {
			continue
		}
		pat := " " + core
		if strings.HasSuffix(w, " ") {
			pat += " "
		}
		if strings.Contains(t, pat) {
			return true
		}
	}
	return false
}

func poRuleMatch(name string) (poRule, bool) {
	t := poText(name)
	for _, r := range poRules {
		if poHas(t, r.words) && !poHas(t, r.not) {
			return r, true
		}
	}
	return poRule{}, false
}

// أطول بادئة من كود الصنف موجودة في الدليل (3.8.1.2 قبل 3.8 قبل 3)
func poCatMatch(m map[string][2]string, code string) ([2]string, bool) {
	segs := strings.Split(strings.TrimSpace(code), ".")
	for n := len(segs); n >= 1; n-- {
		if v, ok := m[strings.Join(segs[:n], ".")]; ok {
			return v, true
		}
	}
	return [2]string{}, false
}
