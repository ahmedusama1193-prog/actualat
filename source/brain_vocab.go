package main

// مفردات الموقع لكل كود (معرفة خبير تكويد): الأسماء اللي بتتكتب فعلاً في شيتات المخازن والمستخلصات
// (عامية الموقع في مصر والسعودية + الإنجليزي + الماركات المشهورة).
// بتتضاف للعقل كأمثلة جنب وصف المكتبة — عشان يفهم «بوية جوتن» = دهانات حتى لو عمرها ما اتكوّدت على PCS.
// كل عبارة مفصولة بـ « ، ».

var costVocab = map[string]string{
	"1-002-001": "خرسانة جاهزة، خرسانه مسلحه جاهزه، صبة خرسانة، ردمكس، readymix، ready mix concrete، concrete c30، خرسانة نظافة، مضخة خرسانة صب",
	"1-002-003": "حديد تسليح، حديد اتفاق، حديد سابك، حديد راجحي، حديد 12 مم، حديد 16 مم، سيخ حديد، rebar، steel bar، deformed bar، شبك حديد ملحوم، كانات",
	"1-002-004": "قطاعات حديد، كمرات حديد، زوايا حديد، مدادات حديد، صاج، ألواح حديد، مواسير حديد مربع، steel section، i beam، channel، angle steel، hollow section",
	"1-002-005": "بيسكورس، بسكورس، دبش، بحص، بودرة، كسر، ردم، رمل ردم، تربة احلال، اتربة، زلط، حصمة، aggregate، gravel، subbase، base course، backfill",
	"1-002-006": "اسمنت، أسمنت بورتلاندي، شيكارة اسمنت، اسمنت مقاوم، اسمنت ابيض، رمل، رمل مباني، رمل احمر، رمل ناعم، رمل لياسه، cement، opc، src، sand، building sand",
	"1-002-007": "خشب شدات، خشب موسكي، بونتي، بلي وود، ابلكاش، كونتر، مسامير، تاي رود، اسبيسر، بسكوت خرسانة، دعامات، بلتة، formwork، plywood، timber، tie rod، spacer، shuttering",
	"1-002-009": "بردورة، بردورات، كيرب، curbstone، kerb stone",
	"1-002-010": "انترلوك، إنترلوك، بلاط انترلوك، interlock، paving block، pavers",
	"1-002-011": "مادة معالجة، كيورنج، curing compound، كيمكال معالجة الخرسانة",
	"1-002-012": "مستلزمات موقع، سلك رباط، مسامير، شريط لاصق، فيشر، حبل، شوال، اكياس، نايلون، سليكون، قطاعة، ديسك، curing tape، consumables، binding wire، nails، fischer، anchor bolt",
	"1-004-001": "بلوك، بلك، طوب، طوب احمر، بلوك اسمنتي، بلوك معزول، بلوك ابيض، سيبوركس، ايقوي، hollow block، solid block، aac block، brick، hourdi",
	"1-004-002": "مونة، مونه جاهزة، لياسه، بياض، شبك لياسه، زوايا لياسه، بودرة لياسه، اضافات مونة، plaster، render، mortar، plaster mesh، corner bead، bonding agent، sika",
	"1-004-003": "دهان، دهانات، بوية، بويه، جوتن، الجزيرة، ناشيونال، معجون، برايمر، سيلر، تنر، ورنيش، روبة، دهان بلاستيك، دهان زيت، ايبوكسي دهان، paint، primer، putty، sealer، thinner، emulsion، jotun، jazeera",
	"1-004-004": "سيراميك، بورسلين، بلاط، بلاط ارضيات، بلاط حوائط، ترازو، وزرة، نعلات، غراء سيراميك، لاصق بلاط، ترويبة، ceramic، porcelain، tiles، terrazzo، tile adhesive، grout، skirting",
	"1-004-005": "رخام، جرانيت، رخام كرارة، رخام عماني، مرمر، marble، granite، stone slab",
	"1-004-006": "جبس بورد، جبسم بورد، الواح جبس، قواطع جبس، بلاطات اسقف، اسقف معلقة، كرانيش جبس، قطاعات جبس، gypsum board، drywall، ceiling tiles، metal tiles، stud، runner",
	"1-004-007": "wpc، تكسية خشبية، الواح wpc، wpc cladding",
	"1-004-008": "باب خشب، ابواب خشبية، حلق خشب، مطابخ، دواليب، خزائن، مقابض، مفصلات، كوالين، wooden door، door frame، kitchen cabinet، wardrobe، hinges، lock",
	"1-004-009": "باب حريق، ابواب مقاومة للحريق، باب حديد، fire door، fire rated door، steel door",
	"1-004-010": "المنيوم، ألومنيوم، قطاعات المنيوم، شبابيك المنيوم، زجاج، زجاج سيكوريت، دبل جلاس، aluminium، aluminum profile، glass، tempered glass، double glazing، window",
	"1-004-011": "grc، grp، تكسيات grc، عناصر grc",
	"1-004-012": "عزل، عزل مائي، عزل حراري، ممبرين، رولات بيتومين، بيتومين، فوم، بولي ستيرين، صوف صخري، ستايروفوم، waterproofing، membrane، bitumen، insulation، foam board، xps، eps، rock wool",
	"1-004-013": "اطقم حمامات، مغسلة، كرسي افرنجي، كرسي عربي، خلاط، دش، شطاف، حوض مطبخ، ادوات صحية، sanitary ware، wc، basin، mixer، shower، faucet",
	"1-004-014": "درابزين، درابزين استانلس، هاندريل، handrail، balustrade، stainless steel railing",
	"1-004-015": "كلادينج، الواح كلادينج، acp، alucobond، composite panel",
	"1-004-016": "اثاث، أثاث، كراسي، مكاتب، ستائر، اكسسوارات، furniture، fittings",
	"1-004-101": "عمالة مباني، مبيض، محار، بناء، عمالة لياسه، mason، plasterer",
	"1-004-102": "مبلط، عمالة تبليط، مركب سيراميك، مركب رخام، tile layer، tiler",
	"1-004-103": "نقاش، دهان عمالة، عمالة دهانات، painter",
	"1-006-001": "سلك، اسلاك، كابل، كابلات، كيبل، سلك نحاس، كابل ارضي، سلك 4 مم، سلك 6 مم، الفنار كابل، رياض كابل، cable، wire، armoured cable، cu cable، nyy",
	"1-006-002": "مواسير كهرباء، خرطوم كهرباء، فليكسبل، علب كهرباء، علب حائط، علب سقف، حامل كابلات، كابل تراي، ترنكنج، conduit، pvc conduit، flexible conduit، cable tray، trunking، gi box، junction box",
	"1-006-003": "لوحة توزيع، طبلون، لوحة كهرباء، قاطع، بريكر، قاطع تيار، db، distribution board، mdb، smdb، breaker، mcb، mccb، rccb",
	"1-006-004": "كشاف، اضاءة، لمبة، سبوت لايت، فيشة، مفتاح، برايز، بريزة، افياش، light fitting، led، spot light، switch، socket، downlight",
	"1-006-005": "تكييف مركزي، شيلر، fcu، ahu، chiller، fan coil، air handling unit، مكيف سبليت، وحدة تكييف",
	"1-006-006": "مضخة حريق، مواسير حريق، رشاشات، صندوق حريق، طفاية، sprinkler، fire pump، fire hose cabinet، fire extinguisher",
	"1-006-007": "مضخة مياه، غطاس، خزان مياه، خزان علوي، خزان فايبر، water pump، booster pump، grp tank، water tank",
	"1-006-008": "مصعد، اسانسير، elevator، lift",
	"1-006-009": "تيار خفيف، كاميرات، cctv، انتركم، تلفون، شبكة بيانات، كابل شبكة، cat6، انذار حريق، كاشف دخان، data cable، coaxial، intercom، fire alarm detector",
	"1-007-001": "مواسير، ماسورة، كوع، تيه، جلبة، نبل، مسلوب، وصلة، كوبلر، اداپتر، مواسير صرف، مواسير upvc، مواسير ppr، مواسير ايجا، غراء مواسير، جالي، صفاية، pipe، fittings، elbow، tee، coupler، adaptor، reducer، upvc، ppr، pvc pipe، hdpe، solvent cement",
	"1-007-002": "محبس، محابس، سخان، عوامة، شطاف، تيفلون، بلف، check valve، gate valve، ball valve، water heater، float valve، teflon tape",
	"1-007-003": "دكت، مجاري هواء، صاج دكت، جريلات، فتحات تكييف، شفاط، مروحة شفط، فلتر، duct، grille، diffuser، exhaust fan، damper",
	"2-002-010": "ديزل، سولار، ديزل مولد، وقود مولدات، diesel، fuel for generator",
	"2-002-011": "وايت مياه، مياه، وايت، مياه رش، مياه شرب، water tanker",
	"2-002-012": "خوذة، سيفتي، حذاء سيفتي، جوانتي، قفازات، نظارة، كمامة، سترة عاكسة، حزام امان، لوحات سلامة، ppe، helmet، safety shoes، gloves، vest، harness، safety sign",
	"2-002-013": "حماية بيئية، اكياس مخلفات، براميل مخلفات، waste bins",
	"2-002-014": "عدد يدوية، ادوات موقع، مفك، مفتاح عزم، شاكوش، ميزان، متر قياس، مسطرين، عربية يد، كوريك، جاروف، فرشاة، اسطوانة، hand tools، trowel، wheelbarrow، shovel",
	"2-004-001": "ونش، كرين، رافعة، crane، mobile crane",
	"2-004-002": "حفار، بوكلين، لودر، قلاب، بوبكات، جريدر، هراس، excavator، loader، dump truck، bobcat، roller",
	"2-004-003": "مولد، مولد كهرباء، كمبروسر، generator، compressor",
	"2-004-005": "شدة معدنية، شدات معدنية، دريل، صاروخ، هيلتي، هزاز، عدد كهربائية، power tools، drill، grinder، vibrator، cup lock",
	"2-004-006": "زيت، زيوت، شحم، صيانة معدات، قطع غيار، اطارات، فلاتر معدات، oil، grease، spare parts",
	"2-004-007": "سقالة، سقالات، scaffolding",
	"2-002-003": "سكن، اعاشة، اكل، وجبات، ايجار سكن، تذاكر، accommodation، food، meals",
	"2-002-004": "سيارة، سيارات، بنزين، ايجار سيارة، vehicle، car rental، petrol",
	"2-002-007": "كهرباء الموقع، فاتورة كهرباء، فاتورة مياه، انترنت، electricity bill، internet",
	"2-002-008": "ضيافة، قرطاسية، ادوات مكتبية، طباعة، شاي، قهوة، مياه شرب كراتين، stationery، hospitality",
	"2-002-017": "حراسة، امن، حارس، security guard",
	"2-002-018": "نظافة، تنظيف، ازالة مخلفات، cleaning، waste disposal",
	"2-002-019": "نقل، شحن، نولون، نقل مواد، freight، transport، haulage",
}

var taskVocab = map[string]string{
	"1-001-001": "حفر، حفريات، excavation",
	"1-001-002": "ردم، دفان، احلال، backfill",
	"1-002-001": "خرسانة عادية، نظافة، pcc، blinding",
	"1-002-002": "خرسانة مسلحة، اسقف، اعمدة، كمرات، سقف، بلاطات، rcc، slab، column، beam",
	"1-002-006": "شدات، شدة خشبية، عزل اساسات، formwork",
	"1-002-007": "اساسات، قواعد، ميدات، لبشة، footing، raft، foundation",
	"1-003-001": "مباني، بلوك، طوب، بناء، blockwork، masonry",
	"1-003-002": "لياسه، بياض، محارة، plaster",
	"1-003-003": "دهانات، دهان، بوية، paint، painting",
	"1-003-004": "سيراميك، بورسلين، بلاط، tiles، ceramic، porcelain",
	"1-003-005": "رخام، جرانيت، marble، granite",
	"1-003-006": "جبس، جبس بورد، اسقف معلقة، gypsum، ceiling",
	"1-003-008": "ابواب خشب، نجارة، wooden doors",
	"1-003-009": "ابواب حديد، ابواب معدنية، شيش، metal doors، shutters",
	"1-003-010": "المنيوم، زجاج، واجهات، aluminium، glass",
	"1-003-012": "عزل، عزل اسطح، عزل مائي، waterproofing، insulation",
	"1-003-013": "اطقم صحية، اجهزة صحية، sanitary",
	"1-003-014": "درابزين، handrail",
	"1-003-015": "مصاعد، elevator",
	"1-003-017": "مشغولات معدنية، حدادة، metal works",
	"1-003-028": "مطابخ، وحدات مغاسل، دواليب، kitchen، vanity",
	"1-004-001": "لاندسكيب، زراعة، تنسيق، landscape",
	"1-004-002": "انترلوك، بردورة، interlock، kerb",
	"1-004-003": "اسفلت، asphalt",
	"1-004-004": "سور، اسوار، بوابة، fence، boundary wall",
	"1-005-001": "انارة، اضاءة، lighting",
	"1-005-002": "برايز، افياش، قوى، sockets، power",
	"1-005-003": "لوحات كهرباء، طبلون، panels",
	"1-005-004": "تيار خفيف، كاميرات، انذار، low current",
	"1-005-005": "كابلات، مسارات كابلات، cables",
	"1-005-006": "تأريض، صواعق، earthing",
	"1-006-001": "سباكة، صرف صحي، plumbing، drainage",
	"1-006-002": "تغذية مياه، مياه، water supply",
	"1-006-003": "تكييف، تهوية، hvac، ac",
	"1-006-004": "حريق، مكافحة حريق، fire fighting",
	"1-006-005": "مضخات، خزانات، pumps، tanks",
	"2-002-010": "سلامة، امن صناعي، safety، hse",
	"2-002-013": "نظافة، مخلفات، cleaning",
	"2-002-014": "نقل، شحن، freight",
	"2-004-001": "معدات ثقيلة، ونش، حفار، heavy equipment",
	"2-004-003": "عدد وادوات، ادوات موقع، small tools، consumables",
	"2-004-004": "وقود معدات، صيانة معدات، زيوت، fuel، maintenance",
}

// العبارات -> أمثلة تدريب (وزن أقل من بيانات PCS الحقيقية)
func brVocabExamples(cl *CodeLists) []*brEx {
	var out []*brEx
	add := func(m map[string]string, tgt string, fams []string) {
		for code, s := range m {
			if cl != nil && cl.byT != nil {
				if tgt == "t" && cl.byT[mapCodeSince(code, true, "")] == nil {
					continue
				}
				if tgt == "c" && cl.byC[mapCodeSince(code, false, "")] == nil {
					continue
				}
			}
			for _, p := range splitVocab(s) {
				for _, f := range fams {
					e := &brEx{F: f, X: p, W: 0.7, S: "vocab"}
					if tgt == "t" {
						e.T = mapCodeSince(code, true, "")
					} else {
						e.C = mapCodeSince(code, false, "")
					}
					out = append(out, e)
				}
			}
		}
	}
	add(costVocab, "c", []string{"mat"})
	add(taskVocab, "t", []string{"store", "boq"})
	return out
}

func splitVocab(s string) []string {
	var out []string
	for _, p := range splitAny(s, "،,") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func splitAny(s, seps string) []string {
	var out []string
	cur := []rune{}
	for _, r := range s {
		if containsRune(seps, r) {
			out = append(out, trimSpace(string(cur)))
			cur = cur[:0]
			continue
		}
		cur = append(cur, r)
	}
	out = append(out, trimSpace(string(cur)))
	return out
}

func containsRune(s string, r rune) bool {
	for _, x := range s {
		if x == r {
			return true
		}
	}
	return false
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}
