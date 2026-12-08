# اكشوالات · Actualat — الكود

برنامج ويندوز بيحوّل شيتات صرف المخازن ومستخلصات المقاولين (شيت Sub Contractor في الكوست ريبورت) لقوالب PCS.
Go 1.24 + WebView2، وواجهة HTML جوه البرنامج، وقاعدة بيانات bbolt على الجهاز.

## البناء
1. انسخ `updkey.go.example` باسم `updkey.go` وحط فيه مفتاح التحديثات (الملف ده مش بيترفع هنا).
2. على ويندوز:
```
go install github.com/akavel/rsrc@latest
rsrc -ico app.ico -manifest app.manifest -arch amd64 -o rsrc_windows_amd64.syso
set GOOS=windows& set GOARCH=amd64& set CGO_ENABLED=0
go build -trimpath -ldflags "-s -w -H windowsgui" -o Actualat.exe .
```
`Actualat.exe` هو نفسه ملف الـ Setup: أول ما يشتغل بينسخ نفسه لـ `%LOCALAPPDATA%\Programs\Actualat`،
ويعمل اختصار على الديسكتوب وفي Start، ويسجل نفسه في تطبيقات ويندوز، وبعدين يفتح.

## الملفات
| الملف | فيه إيه |
|---|---|
| `main_windows.go` | الشباك، التثبيت، الاختصارات، إلغاء التثبيت، الأيقونة |
| `server.go` | السيرفر المحلي والصفحات |
| `auth.go` | الحسابات وتسجيل الدخول (الـ backend) |
| `store.go` / `ipc.go` / `codes.go` | تحويل المخازن والمستخلصات |
| `autocode.go` + `assets/store_known.json` | تكويد أصناف المخازن تلقائي لما الشيت مافيهوش أكواد |
| `finance.go` + `finance_codes.go` + `web_finance.html` | المالية: شيت GL ← قالب PCS (فلتر الشركة والمشروع والفترة) + Task/Cost لكل حساب |
| `codes_migrate.go` | نقل الأكواد لقوائم PCS الجديدة (2.6) |
| `gl_ipc.go` | المستخلصات من دفتر الشركة (GL): `/api/ipcgl/*` — قيد = مستخلص، اسم المقاول ورقم المستخلص من البيان، والقيود المصدّرة في `ipc_memory.json → glVouchers` |
| `coding.go` + `coding_rules.go` + `web_coding.html` | Coding: تكويد BOQ (CSI MasterFormat 2018 + Task) و Resource List (Cost + CSI) — القواعد في `coding_rules.go`، والتعديلات في `coding_memory.json` |
| `brain.go` + `brain_vocab.go` + `brain_api.go` + `web_brain.html` | **عقل التكويد** (2.28): نموذج بيتعلم Task/Cost من PCS + الذاكرة + مفردات الموقع، 9 رؤوس (`mat:c` `store:t` `boq:t` `sub:t/c` `ind:t/c` `act:t/c`)، بيتدرّب في الخلفية ويتعاد لما ملفات الذاكرة تتغير. اللي أحمد بيعلّمه في `brain_user.json`، والدقة في `brain_stats.json` |
| `pcs_sync.go` + `assets/pcs_snapshot.json.gz` | مزامنة PCS (قراية بس، `/api/data` بجلسة أحمد) ← `pcs_snapshot.json.gz` في فولدر البيانات؛ النسخة اللي جوه البرنامج من 29-11-2026. تقرير أكواد PCS |
| `code_catalog.go` + `code_judge.go` | **كتالوج الأكواد والحَكَم** (2.29): كل كود ↔ MasterFormat 2018 / UNIFORMAT II / NRM2 / نوع AACE + النطاق، والحَكَم (`judgeCode` / `judgePair` / نموذج التعريفات `defOpinion`) — بيقلل وزن أمثلة PCS المخالفة ويراجع الاقتراحات والتقرير |
| `stock.go` | **رصيد المخازن** (2.39): `findStockSheet` بيلاقي شيت «الرصيد» (عمود رصيد + متوسط سعر + كود/اسم)، `stockCompare` بيحسب متوسط سعر الصرف لكل صنف، `applyStockChoice` بيغيّر سعر بنود الصرف لسعر الرصيد وقت التحويل بس (وبيرجّعه)، `buildStockFile` بيطلّع ملف Opening stock + شيت «الرصيد» في المراجعة، و`/api/store/save-stock` بيحفظه ويسجله (Kind=stock) |
| `share.go` | **الذاكرة المشتركة** (2.34): كل جهاز بيكتب تعديلات الأكواد (المستودعات، المستخلصات، المالية، Coding، عقل التكويد) في `<user>@<pc>.jsonl` جوه فولدر «Actualat Memory» على SharePoint/OneDrive، وبيسحب ملفات الباقيين (قبل أي تكويد + كل دقيقتين). آخر تعديل بيكسب، والذاكرة القديمة بتترفع «بذرة» بتكمّل الناقص بس. الحالة في `share_state.json`. الواجهة (2.35): `assets/web/share-bar.js` — شريط في صفحات المستودعات/المستخلصات/المالية/Coding، والربط تلقائي لما الفولدر يتلاقي |
| `admin.go` | قفل صفحة عقل التكويد بباسورد أدمن (2.30): hash افتراضي (PBKDF2) + تغيير محلي في الإعدادات (`adminSalt`/`adminHash`)، و`adminOnly` على كل `/api/brain|pcs|library/*` |
| `codes_library.go` | تغيير مكتبة الأكواد: مقارنة + اقتراح الكود الجديد + نقل الذاكرة والقواعد (`codes_maps.json`) |
| `brain_eval_test.go` / `brain_flow_test.go` | اختبار الدقة (`BRAIN_EVAL=1 go test -run TestBrainEval`) والشغل كله (`BRAIN_FLOW=1`) |
| `ipc_monthly.go` | المستخلصات شهر بشهر (ملف لكل شهر + مراجعة مجمّعة) |
| `db.go` / `analytics.go` | السجل والـ Dashboard |
| `update.go` / `updkey.go` | التحديثات من GitHub |
| `web_*.html`, `ui.html`, `assets/web/` | الواجهة (عربي/English) |
| `logo/` | اللوجو والأيقونات |
