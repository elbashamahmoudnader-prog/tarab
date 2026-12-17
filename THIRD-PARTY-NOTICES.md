# حقوق الأصوات والمكتبات / Third-party notices

البرنامج: طرب 1.1. الملف ده بيذكر مصادر وتراخيص كل مادة خارجية جوه البرنامج. نصوص رخص المكتبات في فولدر `third-party/licenses`.

## ترخيص البرنامج
البرنامج كله — الكود والوثائق وعينات الصوت المضمّنة — بيُوزّع تحت GNU GPL الإصدار 3.0 (النص الكامل في `LICENSE`). كل المواد الخارجية تحت رخص متوافقة مع GPL-3.0: CC0، وCC BY، وCC BY-SA 4.0 (متوافقة مع GPLv3 باتجاه واحد). الجدول ده بيحفظ النسب اللي بتشترطه رخص CC BY.

## أصوات مضمّنة في البرنامج

العينات دي اتقطّعت من التسجيلات الأصلية، واتحوّلت لملفات خام أحادية (int16، ٤٤١٠٠ هرتز)، واتظبطت درجتها على النغمات المضبوطة، وبيتغيّر pitch بتاعها وقت العزف (لضبط المقام وأرباع الأصوات). الملفات الخام في `src/engine/data/samp`.

| الاستخدام | الملف الأصلي | صاحب التسجيل | الرخصة |
|---|---|---|---|
| عود (١٦ نغمة) | oud.wav — https://freesound.org/people/xserra/sounds/115399/ | xserra | CC BY 4.0 (https://creativecommons.org/licenses/by/4.0/) |
| قانون (١٠ نغمات) | kanun_moderate_Chromatic_moreIsolated — https://freesound.org/people/barisbozkurt/sounds/211133/ | barisbozkurt | CC0 1.0 (https://creativecommons.org/publicdomain/zero/1.0/) |
| كمان وأوتار | G, D, A and E on violin.ogg | Mutatis mutandis | CC BY 2.5 (https://creativecommons.org/licenses/by/2.5/) |
| أكورديون | Plein jeu (trois voix).ogg | Levieuxtoby | CC BY-SA 4.0 (https://creativecommons.org/licenses/by-sa/4.0/) |
| دربكة (دم، تك) | Derbake Grave.ogg، Derbake Agudo.ogg | ZappaMidiPF | CC BY-SA 4.0 |
| دربكة (كا) | Darbuka.ogg | Cassa342 | CC BY-SA 4.0 |
| رق | Riq demo.ogg | Derbake | CC BY-SA 4.0 |
| طبلة بلدي | Tabl Davul.ogg | Derbake | CC BY-SA 4.0 |

الملفات اللي مصدرها Wikimedia Commons (الكمان والأكورديون والدربكة والرق والطبلة): صفحة كل ملف على `https://commons.wikimedia.org/wiki/File:` + اسم الملف (المسافات تتحول لـ _).

**التغيير على العينات:** كل عينة اتقصّت من مقطع معزول، اتشال الصمت، اتظبطت درجتها، واتوحّد مستواها. عينات العود (CC BY 4.0) والقانون (CC0) اتضافت في 1.1 بدل عينات قديمة كانت من Wikimedia Commons واتشالت من المشروع.

## عينات CC0 (من غير شروط، بنذكرها للأمانة)
- `src/freesounds`: FreePats "World percussion" (https://github.com/freepats/world-percussion، Xavimart وGonzalo وRoberto) وVersilian Community Sample Library "VCSL" (https://github.com/sgossner/VCSL، Versilian Studios LLC / Sam Gossner). التفاصيل في `SOURCES-CC0.txt`.
- عينات كيت الدرامز (كيك، سنير، ريم، هاي هات، كراش، سقفة، صاجات، تمبورين، دف، تومز) من VCSL. CC0: https://creativecommons.org/publicdomain/zero/1.0/

## مكتبات (مرتبطة جوه الـ exe)
| المكتبة | الرخصة | الملف |
|---|---|---|
| github.com/ebitengine/oto/v3 | Apache-2.0 | third-party/licenses/oto-Apache-2.0.txt |
| github.com/lxn/walk | BSD-3-Clause | third-party/licenses/walk-BSD-3-Clause.txt |
| github.com/lxn/win | BSD-3-Clause | third-party/licenses/win-BSD-3-Clause.txt |
| golang.org/x/sys | BSD-3-Clause | third-party/licenses/golang-x-sys-BSD-3-Clause.txt |
| gopkg.in/Knetic/govaluate.v3 | MIT | third-party/licenses/govaluate-MIT.txt |
| مكتبة Go القياسية | BSD-3-Clause | third-party/licenses/go-BSD-3-Clause.txt |

## NVDA Controller Client (ملف منفصل جنب الـ exe)
- `nvdaControllerClient.dll` من NV Access، رخصة GNU LGPL 2.1: https://github.com/nvaccess/nvda/blob/master/extras/controllerClient/license.txt
- المصدر: https://github.com/nvaccess/nvda/tree/master/extras/controllerClient
- البرنامج بيحمّله كـ DLL منفصل، وتقدر تستبدله بنسخة تانية بنفس الاسم. من غيره البرنامج بيشتغل والنطق بيروح لشريط الحالة بس.
- نص الرخصة: third-party/licenses/NVDA-controller-client-LGPL-2.1.txt
