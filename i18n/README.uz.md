# <picture><source media="(prefers-color-scheme: dark)" srcset="../docs/media/logo-dark.svg"><img src="../docs/media/logo.svg" alt="claimtag" width="360"></picture>

Languages: [English](../README.md) / [Русский](README.ru.md) / [Беларуская](README.be.md) / [Қазақша](README.kk.md) / [Українська](README.uk.md) / [Polski](README.pl.md) / [Deutsch](README.de.md) / [Română](README.ro.md) / [Eesti](README.et.md) / [Latviešu](README.lv.md) / [Lietuvių](README.lt.md) / [ქართული](README.ka.md) / [Հայերեն](README.hy.md) / [Azərbaycanca](README.az.md) / [Кыргызча](README.ky.md) / [Тоҷикӣ](README.tg.md) / [Türkmençe](README.tk.md) / **O‘zbekcha** / [日本語](README.ja.md) / [Türkçe](README.tr.md)

> Bu inglizcha README faylining tarjimasi. Ikki matn bir-biridan farq qilgan joyda inglizcha matn to‘g‘ri. Tarjima mashina yordamida qilingan va uni hali til sohibi o‘qib chiqmagan: tuzatishlar mamnuniyat bilan qabul qilinadi.

<!-- translated from README.md, stamp 55371f522bca44d8 -->

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)
![Platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

**claimtag haqiqiy API kalitlaringiz va parollaringizni sun’iy intellekt (SI) vositalaridan uzoqda saqlaydi.**

Loyiha fayllaringizda `ctag_k3v7x2m4q5w6z3b6n5c4d2f7g3` kabi tasodifiy **niqoblar** turadi. Haqiqiy qiymatlar, ya’ni **asl qiymatlar**, o‘z kompyuteringizdagi mahalliy **seyfda** saqlanadi. Asl qiymat seyfdan faqat siz ma’qullagan manzil uchun yoki o‘zingiz maxfiy iborangiz (seyfni ochadigan parol) bilan so‘raganingizda chiqadi.

Shuning uchun kod yozadigan SI vositasi `.env` faylingizni o‘qisa, `printenv` buyrug‘ini ishga tushirsa, konfiguratsiyangizni o‘z kontekstiga qo‘ysa yoki uni gitga kommit qilsa, uning qo‘liga niqoblar tushadi. Niqob hech narsani ochmaydi.

![Terminal ekranining yozuvi. Ikkita o‘ylab topilgan sir .env faylida ko‘rinib turibdi. claimtag import .env buyrug‘idan keyin o‘sha faylda ctag_ bilan boshlanadigan ikkita niqob turadi. Keyin Claude Code dasturidan loyihani serverga joylashtirish so‘raladi. U .env faylini o‘qiydi va o‘sha ikki niqobni oladi. U ~/.aws/credentials faylini ochmoqchi bo‘ladi, claimtag esa rad etadi.](../docs/media/demo.gif)
*Ikkita sir niqobga aylanadi. Claude Code faylni o‘qiydi va niqoblarni oladi. U himoyalangan faylni ochmoqchi bo‘lganda, claimtag rad etadi. ([Shuning o‘zi video ko‘rinishida](../docs/media/demo.mp4))*

Hali seyfda bo‘lmagan sirlar ham qidiriladi: kod yozadigan o‘n sakkizta SI vositasidagi hooklar (vosita ishining ma’lum bosqichlarida o‘zi chaqiradigan dasturlar) orqali, SI modellari xizmatlari oldidagi darvoza orqali, chat saytlarida brauzer kengaytmasi orqali, har bir kommit va push oldidan, shuningdek muharriringizda.

> **Holati: ilk bosqich.** 0.1-versiya, bitta dasturchi, tashqi xavfsizlik ekspertizasi hali o‘tkazilmagan. Sinovdan o‘tgan tizim — Linux; macOS va Windows qo‘llab-quvvatlanishi tajriba bosqichida. Hech bir vosita hech narsa sizib chiqmasligiga va’da bera olmaydi, bu vosita ham bunday va’da bermaydi: unga tayanishdan oldin [Bu nimalarni to‘xtatmaydi](#what-this-does-not-stop) bo‘limini o‘qing.

## <a name="contents"></a>Mundarija

- [Bu kimlar uchun](#who-it-is-for)
- [Muammo — bir daqiqada](#the-problem-in-one-minute)
- [Bu qanday ishlaydi](#how-it-works)
- [Ikki daqiqada ko‘rib chiqing](#see-it-in-two-minutes)
- [Bu qanday ko‘rinadi](#what-it-looks-like)
- [O‘rnatish](#install): [Linux](#linux) · [macOS](#macos) · [Windows](#windows) · [Olib tashlash](#remove-it)
- [Ilk qadamlar](#first-steps)
- [Vositalaringizni ulang](#connect-your-tools)
- [Kundalik buyruqlar](#everyday-commands)
- [To‘plamda nima bor](#what-is-in-the-box)
- [Linux, macOS va Windows qiyosi](#linux-macos-and-windows-compared)
- [Bu nimalarni to‘xtatmaydi](#what-this-does-not-stop)
- [Da’volar qanday tekshiriladi](#how-the-claims-are-checked)
- [Savollar](#questions)

## <a name="who-it-is-for"></a>Bu kimlar uchun

| Agar siz… | claimtag shunday yordam beradi… |
| --- | --- |
| **SI yordamida dastur yaratsangiz va xavfsizlikda yangi bo‘lsangiz** (Claude Code, Codex, Copilot yoki shunga o‘xshash vosita bilan “vibe coding”) | sirlar qanday sizib chiqishini o‘rganishingizga hojat qoldirmay, kalitlaringizni SI qo‘li yetmaydigan joyda saqlaydi. Bir necha buyruqni bir marta ishga tushirasiz; shundan keyin `.env` faylingizda niqoblar turadi, ilovangiz esa ishlashda davom etadi. |
| **chat saytlariga jurnal yozuvlari va konfiguratsiyani nusxalab qo‘yadigan dasturchi bo‘lsangiz** | sirni brauzerda qo‘yayotganingizda, terayotganingizda, sudrab tashlayotganingizda yoki biriktirayotganingizda niqoblaydi, sirga faqat o‘xshab ko‘rinadigan narsa haqida esa sizdan so‘raydi. |
| **jamoada yoki mijoz loyihalarida ishlasangiz** | kommit qilingan yoki ulashilgan konfiguratsiya faylini zararsiz qiladi: gitdagi, skrinshotdagi yoki tiketdagi niqob hech narsani ochmaydi. |
| **ochiq kodli loyihani yuritsangiz** | repozitoriyda SI vositalarini ishlatish imkonini beradi, bunda o‘zingizning nashr qilish tokenlaringiz o‘sha vositalar o‘qiydigan fayllarda turmaydi. |
| **vositalaringiz nima qilgani sizga muhim bo‘lsa** | qaysi dastur seyfdan nimani so‘ragani va nima olganini jurnalga yozib boradi. Jurnalda hech qachon sir bo‘lmaydi. |

Kriptografiyani bilishingiz ham, kodingizni ko‘p o‘zgartirishingiz ham shart emas. Ilovadagi yagona o‘zgarish — u murojaat qiladigan manzil: provayder o‘rniga seyfning mahalliy brokeri (vositachisi).

## <a name="the-problem-in-one-minute"></a>Muammo — bir daqiqada

Kod yozadigan SI vositasi fayllaringizni o‘qib va buyruqlarni ishga tushirib ishlaydi. Kalitlaringiz esa shu fayllarda va shu buyruqlarning muhitida turadi. Natijada kalitlar vosita kontekstiga tushib qoladi, u yerdan esa model provayderiga, jurnalga, kommitga yoki vositaga keyin nima qilishni aytgan har qanday matn ixtiyoriga o‘tishi mumkin.

Vositaga “`.env` faylini o‘qima” deyish biroz yordam beradi. Vosita `cat`, `grep`, `printenv` yoki testlaringiz to‘plamini ishga tushirganda esa bu yordam bermaydi.

claimtag boshqa yo‘ldan boradi: **o‘qib olinadigan kalitning o‘zi u yerda yo‘q.**

Bu yerda himoya qilinadigan narsa — **hisob ma’lumotining o‘zi (kalit yoki parol), kirish imkoni emas**. Ilovangizni ishga tushira oladigan vosita siz ma’qullagan o‘sha bitta manzilga ilovangiz yuboradigan so‘rovlarni baribir yubora oladi, jurnal esa ularning har birini ko‘rsatadi. U kalitni o‘qiy olmaydi, o‘zida olib qola olmaydi va boshqa hech qayerga olib keta olmaydi.

## <a name="how-it-works"></a>Bu qanday ishlaydi

![Kalitning olti qadamdan iborat yo‘li. Kalit .env faylidan seyfga o‘tadi, seyfdan esa niqob chiqadi. Loyiha, SI vositasi, git va chat faqat niqobni ko‘radi. Ilovangiz niqobni seyfga yuboradi. Seyf kim so‘rayotganini va so‘rov qayerga borishini tekshiradi, kalitni o‘rniga qo‘yadi va ma’qullangan xizmatga murojaat qiladi.](../docs/media/workflow.png)
*Kalit seyfga tushadi, u yerdan esa siz ma’qullagan xizmatga boradi. Loyihangiz, SI vositasi, git va chat niqobni oladi.*

Shuning o‘zi batafsilroq:

1. **Saqlash.** `claimtag add NAME` buyrug‘i qiymatni yashirin kiritish satrida so‘raydi va seyfga beradi. Seyf uni maxfiy iborangizdan hosil qilingan kalit bilan shifrlaydi (Argon2id, AES-256-GCM; [docs/CRYPTO.md](../docs/CRYPTO.md)), ochilgan kalitni esa swap sohasiga chiqarilmaydigan qilib qulflangan xotirada saqlaydi.
2. **Niqoblash.** Seyf sir uchun tasodifiy niqob yaratadi. `claimtag mask-file .env` buyrug‘i fayllaringizdagi asl qiymatni shu niqob bilan almashtiradi. Niqobdagi hech narsa sirdan hosil qilinmagan.
3. **Bog‘lash.** `claimtag bind` buyrug‘i sir qayerga borishi mumkinligini belgilaydi: bitta xost, yo‘l prefiksi, metodlar va sir uzatiladigan sarlavha. Qolgan hamma narsa rad etiladi. Buyruq maxfiy iborangizni yana so‘raydi, chunki bog‘lanma — manzilni siz ma’qullaganingizni bildiradi va buni hech bir dastur sizning o‘rningizga qila olmasligi kerak.
4. **Oshkor qilmasdan ishlatish.** Ilovangiz so‘rovini niqob bilan birga seyf ichidagi brokerga yuboradi. Broker kim murojaat qilayotganini tekshiradi, bog‘lanmani tekshiradi, niqobni asl qiymatga almashtiradi va HTTPS so‘rovini o‘zi bajaradi. Asl qiymat hech qachon ilovangiz qo‘lida bo‘lmaydi.
5. **SI vositasini nazorat qilish.** Hooklar vosita nima qilmoqchi ekaniga qaraydi. Ular `~/.ssh`, `~/.aws` papkalarini, boshqa dasturning (git, npm, brauzer va yana ko‘plab dasturlarning) kirish ma’lumotlari faylini yoki o‘zingiz qo‘shgan yo‘lni ochadigan chaqiruvni rad etadi. Sir bor promptni to‘xtatadi hamda fayl yoki buyruq qaytargan narsani niqoblaydi — vosita bunga yo‘l qo‘ygan joyda.
6. **U yuboradigan narsani nazorat qilish.** `claimtag run --gate` buyrug‘i SI vositasi bilan uning modeli xizmati orasiga darvoza qo‘yadi. Vosita u yerga yuboradigan har bir matn tekshirib chiqiladi va undagi sirlar yo‘l-yo‘lakay olib tashlanadi ([docs/GATE.md](../docs/GATE.md)).
7. **Topish.** Seyfdagi sir aniq topiladi — ochiq holda ham, odatiy kodlashlar (base64, hex, URL-kodlash va boshqalar) orqali ham. Seyf bilmaydigan sirga esa ko‘rinishiga qarab baho beriladi: [117 turdagi kalitning](../docs/FORMATS.md) shakliga hamda sir uchun mo‘ljallangan joyda turgan qiymatlarga qaraladi ([docs/DETECTION.md](../docs/DETECTION.md)).
8. **Murojaat qiluvchini tekshirish.** Seyfga kelgan har bir so‘rov operatsion tizimning “bu ulanishning narigi uchida qaysi foydalanuvchi turibdi” degan savolga o‘zi bergan javobi bilan solishtirib tekshiriladi. Murojaat qiluvchining o‘zi haqida aytgan hech bir gapiga ishonilmaydi.
9. **Jurnalga yozish.** Har bir so‘rov, uni yuborgan dastur va natijasi bilan birga, audit jurnaliga yoziladi. `claimtag log` buyrug‘i uni ko‘rsatadi. Jurnalda hech qachon qiymat bo‘lmaydi.

Asl qiymatni ikkita buyruq beradi: `claimtag reveal NAME` uni ekranga chiqaradi, Linuxda esa `claimtag clipboard copy NAME` uni bir marta qo‘yish uchun almashinuv buferiga beradi. Ikkalasi ham maxfiy iborangizni yana so‘raydi.

![claimtagning kompyuteringizdagi qismlari. claimtagd xizmati ichida broker, seyf, qidiruv moduli, audit jurnali va darvoza bor; seyf faylida asl qiymatlar shifrlangan. Ilovangiz brokerga, SI vositasi esa darvozaga 127.0.0.1 orqali murojaat qiladi. Brauzer kengaytmasi claimtag-host orqali, terminal, git, muharrir va SI vositasining hooklari esa claimtag buyrug‘i orqali o‘tadi; ikkalasi ham claimtagd xizmatiga mahalliy soket orqali yetib boradi. Kompyuterdan tashqariga ikkita chiziq chiqadi: biri brokerdan ma’qullangan xizmatlarga boradi, ular asl qiymatni oladi; ikkinchisi darvozadan SI xizmatlariga boradi, ular niqoblarni oladi. claimtag run --isolated ishlatilganda SI vositasi tashqariga yagona yo‘li claimtagd bo‘lgan konteynerda turadi.](../docs/media/architecture.png)
*claimtagning kompyuteringizdagi qismlari va tashqariga chiqadigan ikki yo‘li. Broker siz ma’qullagan xizmatlarga kalit bilan murojaat qiladi. Darvoza matndan o‘zi topgan sirlarni olib tashlab, uni SI xizmatiga o‘tkazadi.*

[docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) claimtag qismlarini va sirlar qanday qidirilishini tushuntiradi, bitta so‘rovning broker orqali, vositaning bitta chaqiruvining esa hook orqali o‘tadigan yo‘lini ko‘rsatadi hamda har bir qism kodning qayerida ekanini aytadi. Shuning o‘zi [slaydlar](../docs/presentation/claimtag.pdf) ko‘rinishida ham, [PowerPoint uchun](../docs/presentation/claimtag.pptx) ham bor.

## <a name="see-it-in-two-minutes"></a>Ikki daqiqada ko‘rib chiqing

Go o‘rnatilgan bo‘lsa, quyidagi buyruqlar vaqtinchalik papkada soxta sirlar bilan namoyishni ishga tushiradi va sizga tegishli hech narsaga tegmaydi:

    git clone https://github.com/parv06/claimtag.git && cd claimtag
    go build -o bin/ ./cmd/... && scripts/demo.sh

Eng muhim qismi:

    $ cat .env
    APP_NAME=shop
    PAYMENT_API_KEY=FAKE-payment-key-of-the-demo-shop
    DB_PASSWORD=FAKE-demo-db-password-77e1

    $ claimtag import .env --yes
      PAYMENT_API_KEY is stored. Its mask is ctag_lfm5ppy2tsdde45g7wbbwpbe2j
      DB_PASSWORD is stored. Its mask is ctag_xy72fwbzk4qpqmqfncu75gebfd

    $ cat .env
    APP_NAME=shop
    PAYMENT_API_KEY=ctag_lfm5ppy2tsdde45g7wbbwpbe2j
    DB_PASSWORD=ctag_xy72fwbzk4qpqmqfncu75gebfd

Endi bu faylni o‘qigan SI vositasida ham, uni o‘z ichiga olgan kommitda ham, chatga qo‘yilgan matnda ham faqat niqoblar bo‘ladi.

## <a name="what-it-looks-like"></a>Bu qanday ko‘rinadi

**Chat sahifasida.** Brauzer kengaytmasi matnni sahifaga tushishidan oldin ko‘rib chiqadi.

![Ikki oynaning ekran yozuvi. Avval .env faylining ikki satridan nusxa olinib, sahifadagi xabar maydoniga qo‘yiladi. Maydonga APP_NAME=shop, to‘lov kaliti o‘rniga esa ctag_ bilan boshlanadigan niqob tushadi. Keyin pochta paroli bor satr qo‘yiladi. claimtag avval so‘raydi, Insert masked tugmasi bosilgandan keyin esa maydonda parol o‘rnida “hidden by claimtag” (claimtag yashirdi) degan yozuv paydo bo‘ladi.](../docs/media/chat.gif)
*`.env` faylidan chat sahifasiga matn qo‘yish. Seyf to‘lov kalitini biladi, shuning uchun maydonga uning niqobi tushadi. Pochta parolini esa bilmaydi, shuning uchun claimtag avval so‘raydi.*

**Muharrirda.** Plagin sirni siz yozayotganingizda belgilaydi.

![VS Code oynasida ochilgan config.yml fayli. ctag_ bilan boshlanadigan niqobda hech qanday belgi yo‘q. Pochta paroli ostida sariq chiziq bor. To‘lov kaliti ostida qizil chiziq bor, yonidagi xabarda esa bu yerda uning asl qiymati turgani, bu faylni kim o‘qisa, asl qiymat o‘shaning qo‘lida bo‘lishi va uning o‘rniga niqobini qo‘yish mumkinligi aytilgan. Holat satri ikkita narsa topilganini ko‘rsatadi.](../docs/media/shot-editor.png)
*Qizil: seyfda bor asl qiymat. Sariq: sirga o‘xshaydigan va seyf bilmaydigan qiymat. Xabar sirning nomini aytadi, qiymatini esa hech qachon aytmaydi.*

| Kengaytmaning qalqib chiquvchi oynasi | Sozlamalarni tekshirish |
| --- | --- |
| ![claimtag brauzer kengaytmasining sahifa ustida ochilgan qalqib chiquvchi oynasi. Unda seyf qulfi ochiq ekani va sayt himoyalangani yozilgan. Protect this site almashtirgichi yoqilgan. Last found yozuvi ostida o‘z niqobi bilan PAYMENT_API_KEY va yashirilgan bitta qiymat turibdi.](../docs/media/shot-popup.png) | ![claimtag doctor buyrug‘ining chiqishi. U seyf xizmatini, fayllar va papkalarni, claimtag buyrug‘ini, SI vositalarini, shu loyihani, brauzerlarni va shu kompyuterni birma-bir tekshiradi. Oxirgi satr xatolar va ogohlantirishlar sonini ko‘rsatadi.](../docs/media/shot-doctor.png) |
| Seyfning holati, shu sayt uchun almashtirgichlar va oxirgi marta nima topilgani. | `claimtag doctor` nimalar sozlanganini tekshiradi, nima yetishmayotganini va uni qanday qo‘shishni aytadi. |

Bular — tarmoqsiz konteynerda, o‘ylab topilgan sirlar bilan yozib olingan haqiqiy dasturlar. Faqat Claude Code modelining rolini uning o‘rnini bosuvchi dastur bajaradi, chat sahifasi esa — sinov sahifasi. Kutish vaqti kesib tashlangan. Oyna hoshiyalari, sichqoncha ko‘rsatkichi, bosilgan tugmalarni ko‘rsatadigan yozuvlar hamda sirlar va niqoblar atrofidagi ingichka chiziqlar keyin qo‘shilgan.

## <a name="install"></a>O‘rnatish

Hali paketlar reyestrida ham, ilovalar do‘konida ham hech narsa yo‘q, shuning uchun quyidagi har bir o‘rnatish usuli dasturni shu repozitoriydan yig‘adi. Sizga [Go](https://go.dev/dl/) va git kerak: Go 1.27.5 yoki undan yangisi, yoki 1.21 dan boshlab eskiroq versiyasi — u kerakli versiyani o‘zi yuklab oladi. Bu usullarning hech biri administrator huquqlarini so‘ramaydi. Agar [relizlar sahifasida](https://github.com/parv06/claimtag/releases) fayllar bo‘lsa, buning o‘rniga o‘shalarni olish mumkin ([qaysi birini olish kerak va uni qanday tekshirish mumkin](../docs/INSTALL.md#from-a-release)).

### <a name="linux"></a>Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # ~/.local/bin ichiga yig‘adi
    claimtag service install         # seyfni tizimga kirishda ishga tushiradi (systemd), avval so‘raydi

Ubuntu va Debian tizimlarida buning o‘rniga `.deb` paketidan foydalanish mumkin: u seyfni alohida tizim foydalanuvchisi nomidan ishlatadi. Bu kuchliroq sozlama va u `sudo` talab qiladi. Batafsil: [docs/INSTALL.md](../docs/INSTALL.md).

### <a name="macos"></a>macOS

    brew install go git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # ~/.local/bin ichiga yig‘adi
    export PATH="$HOME/.local/bin:$PATH"      # bu satrni ~/.zshrc fayliga qo‘shing
    claimtag service install         # seyfni tizimga kirishda ishga tushiradi (launchd), avval so‘raydi

### <a name="windows"></a>Windows

PowerShell oynasida, Windows 11 yoki so‘nggi Windows 10 versiyalaridan birida:

    winget install GoLang.Go Git.Git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    powershell -ExecutionPolicy Bypass -File scripts\install.ps1

Yangi terminal oching, so‘ng:

    claimtag service install         # seyfni tizimga kirishda ishga tushiradi, avval so‘raydi

**macOS va Windows — tajriba bosqichida.** Ularning testlari GitHubdagi Mac va Windows mashinalarida ishga tushiriladi, oxirgi ishga tushirish nimani ko‘rsatgani esa [docs/PLATFORMS.md](../docs/PLATFORMS.md) faylida yozilgan. U yerda claimtagdan hali hech kim kundalik ishida foydalanmagan. Ayrim himoyalar u yerda zaifroq; qaysilari ekanini [qiyos](#linux-macos-and-windows-compared) bo‘limi aytadi.

### <a name="remove-it"></a>Olib tashlash

Avval hooklarni olib tashlang. Hook ortidagi dastur yo‘q bo‘lsa, SI vositalarining aksariyati har bir promptni to‘xtatib qo‘yadi.

    claimtag agents remove all --user    # SI vositalaringizdagi hooklar
    claimtag precommit uninstall         # claimtag hooklari bor har bir repozitoriyda
    claimtag service uninstall           # tizimga kirishda ishga tushish

Fayllaringizdagi niqoblar niqobligicha qoladi: bu qatorlarning oxirgisini (u Linux va macOSda seyfni to‘xtatadi) bajarishdan oldin hali kerak bo‘ladigan qiymatlarni `claimtag reveal NAME` buyrug‘i bilan qaytarib oling. Shundan keyin dasturlarni o‘chiring. Hamma narsa qayerda joylashgani va `.deb` paketini qanday olib tashlash [docs/INSTALL.md](../docs/INSTALL.md) faylida yozilgan.

## <a name="first-steps"></a>Ilk qadamlar

Barcha tizimlarda bir xil:

    claimtag init                    # seyfni yaratish, maxfiy ibora tanlash
    claimtag import .env             # fayldagi sirlarni saqlaydi va uning ichiga niqoblarni qo‘yadi

Yoki sirlarni bittalab:

    claimtag add STRIPE_KEY          # qiymat yashirin so‘raladi; hech qachon argument sifatida emas
    claimtag mask-file .env          # endi faylingizda niqob turadi

Asl qiymat qayerga borishi mumkinligini ayting va ilovangizni broker orqali ishga tushiring. `bind` buyrug‘i maxfiy iborangizni so‘raydi; buyruqni o‘z terminalingizda terishingiz kerak: SI vositasi ishga tushirgan buyruqdan kelgan bo‘lsa, seyf uni rad etadi.

    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1/ --header Authorization --header-scheme Bearer
    claimtag run -- npm start        # ilova broker manzilini CLAIMTAG_URL_STRIPE ichidan topadi

Ilovada `https://api.stripe.com` o‘rniga `CLAIMTAG_URL_STRIPE` manziliga murojaat qiling, kalitni esa avvalgidek `.env` faylidan yuboravering. Endi ilova yuboradigan kalit — niqob.

PostgreSQL paroli bilan ham xuddi shunday ishlaydi:

    claimtag bind DB_PASSWORD --alias db --scheme postgres --host db.example.com --database shop --user app
    claimtag run -- npm start        # ilova brokerni CLAIMTAG_PGHOST va CLAIMTAG_PGPORT ichidan topadi

Ilova `db.example.com` o‘rniga shu manzilga ulanadi, parol sifatida esa niqobni beradi. Seyf haqiqiy serverga tekshirilgan TLS orqali o‘zi kiradi. Ikkalasining tekshiruvlari va cheklovlari [docs/BROKER.md](../docs/BROKER.md) faylida.

Tizimdan chiqqaningizdan yoki kompyuterni qayta ishga tushirganingizdan keyin seyf qulflangan bo‘ladi. Uni `claimtag unlock` buyrug‘i ochadi.

## <a name="connect-your-tools"></a>Vositalaringizni ulang

**Kod yozadigan SI vositalari.** claimtag har bir vositaning hooklarini siz uchun o‘zi yozadi, avval har bir o‘zgarishni ko‘rsatadi va sizdan so‘raydi:

    claimtag agents                      # qo‘llab-quvvatlanadigan vositalar va ulardan qaysilari shu kompyuterda bor
    claimtag agents install all --user   # ularning har biri uchun hooklar, o‘z sozlamalaringizda
    claimtag doctor                      # hammasi joyida yoki yo‘qligini aytadi

Codex hooklarni faqat siz ularni o‘sha yerda `/hooks` orqali ma’qullaganingizdan keyin ishga tushiradi. Qo‘llab-quvvatlanadi: Claude Code, Codex, Gemini CLI, Antigravity, Qwen Code, GitHub Copilot, Grok Build (sobiq Cursor), Windsurf va Devin, Kiro, Droid, Trae, Crush, Auggie, goose, OpenCode, Kilo Code, Amp hamda buyruq satridagi Cline. Ulardan oltitasi — Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code va Cline — claimtag bilan birga haqiqatan ishga tushirilgan, bunda model o‘rnini bosuvchi dastur ishlatilgan. Qolganlariga beriladigan narsalar har bir vositaning o‘z hujjatlari asosida yozilgan va **haqiqiy dastur bilan ishga tushirilmagan**. Hookka nima qilishga ruxsat berilishi vositadan vositaga juda farq qiladi; jadval [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md) faylida.

![Terminaldagi Claude Code, undan loyihani serverga joylashtirish so‘ralgan. Uning cat .env buyrug‘i ctag_ bilan boshlanadigan ikkita niqobni oladi. Uning cat ~/.aws/credentials buyrug‘i to‘xtatilgan; claimtag xabarida ~/.aws himoyalangan yo‘llar ro‘yxatida turgani va fayl haqiqatan kerak bo‘lsa, foydalanuvchidan so‘rash kerakligi aytilgan.](../docs/media/shot-agent.png)
*Claude Code `.env` faylini o‘qiydi va niqoblarni oladi. `~/.aws` papkasini ochadigan buyruq rad etiladi va vositaga buning sababi aytiladi.*

**Ular yuboradigan narsalar uchun darvoza.** Vositalar hech bir hookka xabar qilinmaydigan so‘rovlarni ham yuboradi, masalan, yo‘l-yo‘lakay berilgan savolni. Darvoza vosita o‘z modeli xizmatiga yuboradigan har bir so‘rovni ko‘rib chiqadi va uning matnidan sirlarni olib tashlaydi:

    claimtag run --gate -- claude        # codex va gemini bilan ham xuddi shunday

Undan hooklar bilan birga foydalaning. Boshqa vositalar va o‘z dasturlaringiz uchun sozlamalar [docs/GATE.md](../docs/GATE.md) faylida.

**Tarmoqsiz konteyner (Linux, Docker bilan).** Bu — eng kuchli sozlama. Vosita bitta loyihani ko‘radi, sizga tegishli boshqa hech narsani ko‘rmaydi, uning tashqariga yagona yo‘li esa darvoza orqali o‘tadi va siz bog‘lagan xostlarga olib boradi:

    claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude

Nimalarni tayyorlash kerakligi, vosita u yerda nimalarga ega bo‘lishi va boshqa tizimlarda xuddi shuni virtual mashina bilan qanday qilish [docs/ISOLATION.md](../docs/ISOLATION.md) faylida yozilgan.

**Brauzer.** `extension/` papkasidagi kengaytmani yig‘ing (`npm install && npm run build`; buning uchun Node.js va Go kerak), uni Chrome, Edge yoki Firefox brauzeriga yuklang, so‘ng uning seyfga ulanishiga ruxsat bering:

    claimtag browser install --extension-id ID        # Chrome, Edge, Brave
    claimtag browser install --browser firefox

U o‘z ro‘yxatidagi SI xizmatlarining chat saytlarida, bir marta bosganingizdan keyin (“Protect this site”) istalgan boshqa saytda, agar yoqib qo‘ysangiz esa barcha saytlarda ishlaydi. Seyf biladigan narsa uni qo‘yayotganingizda, terayotganingizda, sudrab tashlayotganingizda yoki biriktirayotganingizda niqobi bilan almashtiriladi. Sirga faqat o‘xshab ko‘rinadigan narsa haqida esa sizdan so‘raydi, buning uchun unga seyf kerak emas. Ichida sir bor arxiv yoki Office hujjati haqida ham so‘raydi, chunki u yerda hech narsani niqoblab bo‘lmaydi.

**Git va boshqa versiyalarni boshqarish tizimlari.** `claimtag precommit install` buyrug‘i siz turgan repozitoriyga uchta hook qo‘shadi: kommit fayllari uchun, uning xabari uchun va push yuboradigan hamma narsa uchun. Ular seyf biladigan sir, taniqli kalit shakli yoki sir uchun mo‘ljallangan joyda turgan qiymat uchrasa, ishni to‘xtatadi. Kommitga tayyorlangan (staged) har bir fayl seyf bilan solishtiriladi: rasm yoki ma’lumotlar bazasi fayli ham, istalgan hajmdagi fayl ham, `.claimtagignore` istisno qilgan fayl ham. `claimtag scan --commits` buyrug‘i allaqachon mavjud tarixni ko‘rib chiqadi. Mercurial, Subversion, o‘z serveringiz va [pre-commit](https://pre-commit.com) freymvorki haqida [docs/VCS.md](../docs/VCS.md) faylida yozilgan.

**Almashinuv buferi (Linux).** `claimtag clipboard install` buyrug‘i har safar ish stoliga kirganingizda qo‘riqchini ishga tushiradi. Seyf biladigan sir bor matndan nusxa olsangiz, almashinuv buferiga o‘sha matnning o‘zi tushadi, faqat sir o‘rnida niqob bo‘ladi. `claimtag clipboard copy NAME` buyrug‘i aynan asl qiymat kerak bo‘lgan paytlar uchun: bir marta qo‘yasiz, shundan keyin u yo‘qoladi. U X11 muhitida va Wayland ostidagi GNOME muhitida ishlaydi; nimalarni qila olmasligi [docs/CLIPBOARD.md](../docs/CLIPBOARD.md) faylida aytilgan.

**Niqoblab bo‘lmaydigan kalit fayllari (Linux, ixtiyoriy).** `~/.aws/credentials` fayli va SSH yopiq kalitlari ichida haqiqiy qiymatning o‘zi turishi shart. `.deb` paketi `claimtag-guard` xizmatini o‘rnatadi: bu root huquqi bilan ishlaydigan kichik xizmat bo‘lib, siz yoqmaguningizcha o‘chiq turadi. Bunday fayl ochilishidan oldin yadro undan so‘raydi va u SI vositasi ishga tushirgan dasturni, buyruq qanday ko‘rinishda bo‘lmasin, rad etadi:

    sudo claimtag-guard check                      # sozlamalar nimalarni qamrashini aytadi; hech narsani o‘zgartirmaydi
    sudo systemctl enable --now claimtag-guard

U SI vositangizning `aws`, `gcloud` yoki `gh` dasturlarini saqlangan login ma’lumotlaringiz bilan ishga tushirishini ham to‘xtatadi, shuning uchun bu — sizning qaroringiz. U nimalarni to‘xtatishi va nimalar uni aylanib o‘tishi [docs/GUARD.md](../docs/GUARD.md) faylida sanab o‘tilgan.

**Muharrirlar.** VS Code va JetBrains IDE muhitlari uchun plaginlar `editors/` papkasida, `claimtag lsp` esa Neovim, Vim, Helix, Emacs, Sublime Text, Kate va boshqalar uchun til serveridir ([docs/EDITORS.md](../docs/EDITORS.md)). Ular yozayotganingizda asl qiymatlarni va sirga o‘xshagan narsalarni belgilab ko‘rsatadi, bir bosishda niqobni o‘rniga qo‘yadi yoki yangi sirni seyfga joylaydi hamda niqob nima o‘rnida turganini aytadi. Ikkala plagin har safar saqlaganda niqoblarni o‘zi qo‘yib bera oladi.

## <a name="everyday-commands"></a>Kundalik buyruqlar

| Buyruq | Nima qiladi |
| --- | --- |
| `claimtag status` | Seyf ishlayaptimi, qulfi ochiqmi |
| `claimtag add NAME` / `remove NAME` / `list` | Sirlarni boshqaradi. `list` nomlar va niqoblarni ko‘rsatadi, qiymatlarni esa hech qachon ko‘rsatmaydi |
| `claimtag import .env` | `.env` faylidagi har bir sirni saqlaydi va faylga niqoblarni qo‘yadi. `--prefix shop_` ikki loyihaning nomlarini bir-biridan ajratib turadi |
| `claimtag mask-file FILE…` | Fayllardagi seyf biladigan asl qiymatlarni niqoblar bilan almashtiradi |
| `claimtag scan [FILE…]` | Asl qiymatlar va sirga o‘xshagan narsalar haqida xabar beradi. Hech narsani o‘zgartirmaydi |
| `claimtag scan --project` | Xuddi shuni loyihaning har bir fayli uchun, arxivlar va Office hujjatlari ichida ham bajaradi. `--staged` — `git commit` nimani yozib qo‘yishini, `--commits` — git repozitoriysi tarixini, `--ai-tools` — SI vositalari saqlaydigan sozlama fayllarini tekshiradi. `--json` va `--sarif` — boshqa dasturlar uchun |
| `claimtag precommit install` / `uninstall` | Sir bor kommitni git yoki Mercurial hooklari yordamida to‘xtatadi, git bilan esa pushni ham |
| `claimtag agents install all --user` / `remove all --user` | claimtag hooklarini shu kompyuterdagi SI vositalariga o‘rnatadi yoki ulardan olib tashlaydi |
| `claimtag doctor` | Xizmatni, seyfni, har bir SI vositasining hooklarini va loyihani tekshiradi hamda nosoz joyni qanday tuzatishni aytadi |
| `claimtag filter` | Standart kirishni standart chiqishga ko‘chiradi, bunda asl qiymatlar niqoblanadi |
| `claimtag bind NAME …` | Broker sirni qayerga yuborishi mumkinligini belgilaydi |
| `claimtag run -- COMMAND` | Buyruqni muhitida broker manzillari bilan ishga tushiradi. `--gate` SI vositasini u o‘z modeliga yuboradigan narsa tozalanadigan qilib ishga tushiradi, `--isolated` esa uni tarmoqsiz konteynerda ishga tushiradi |
| `claimtag protect PATH…` / `unprotect PATH…` | Hech bir SI vositasiga ochishga ruxsat etilmaydigan yo‘lni qo‘shadi yoki ro‘yxatdan olib tashlaydi. Faqat `claimtag protect` deb yozilsa, ro‘yxatni ko‘rsatadi |
| `claimtag lock` / `unlock` | Seyfni yopadi va ochadi |
| `claimtag passphrase` | Maxfiy iborani o‘zgartiradi. Seyf yangi kalit oladi va har bir sir qaytadan shifrlanadi |
| `claimtag tpm status` / `bind` / `unbind` | Linux: seyfni shu kompyuterning xavfsizlik chipiga bog‘laydi, shunda seyf faylining nusxasi boshqa hech qayerda ochilmaydi. Chip yo‘q bo‘lib qolganda `claimtag recover` uni tiklash kaliti bilan ochadi |
| `claimtag log` | Kim nimani so‘ragan |
| `claimtag reveal NAME` | Maxfiy ibora qayta kiritilgach, asl qiymatni ekranga chiqaradi |
| `claimtag clipboard watch` | Linux: nusxa olingan sirni uning niqobi bilan almashtiradi. `clipboard install` uni tizimga kirishda ishga tushiradi; `clipboard copy NAME` asl qiymatni bir marta qo‘yish uchun almashinuv buferiga joylaydi |
| `claimtag service install` / `uninstall` / `status` | Seyfni tizimga kirishda ishga tushiradi |
| `claimtag lsp` | Muharrir ishga tushiradigan til serveri |
| `claimtag completion bash` / `zsh` | Shell (buyruq qobig‘i) ichida buyruqlar va parametrlarni to‘ldirib beradigan skriptni chiqaradi |
| `claimtag-guard check` / `status` / `log` | Linux, root nomidan: fayl ochilishi qo‘riqchisining sozlamalari, holati va rad etilgan ochishlar qaydi |

`claimtag` argumentsiz ishga tushirilsa, barcha buyruqlar ro‘yxatini chiqaradi.

![claimtag log -n 5 buyrug‘ining chiqishi: vaqt, amal, natija, dastur, sir va dastur nima olgani ko‘rsatilgan jadval. To‘rtta satrda claimtag Claude Code uchun matnni niqoblagan. Bitta satrda ~/.aws nomini tilga olgan buyruq rad etilgan va hech narsa olinmagan.](../docs/media/shot-log.png)
*`claimtag log` qaysi dastur nimani so‘ragani va nima olganini aytadi.*

## <a name="what-is-in-the-box"></a>To‘plamda nima bor

| Qism | Nima qiladi | Qayerda |
| --- | --- | --- |
| `claimtagd` | Seyf xizmati, HTTP API va PostgreSQL uchun brokerlar hamda SI xizmatlariga darvozalar | `cmd/claimtagd` |
| `claimtag` | Buyruq satri | `cmd/claimtag` |
| SI vositalari hooklari | Himoyalangan yo‘lni ochadigan chaqiruvlarni rad etadi, sir bor promptlarni to‘xtatadi, vosita chiqishini niqoblaydi | `claimtag agents`, `plugins/` |
| Izolyatsiyalangan ishga tushirish | Linux, Docker bilan: SI vositasi tashqariga yagona yo‘li darvoza va broker bo‘lgan konteynerda ishlaydi | `claimtag run --isolated` |
| MCP serveri | SI vositasiga niqoblar ro‘yxatini olish va brokerga qanday murojaat qilishni bilib olish imkonini beradi. Faqat o‘qish uchun | `claimtag mcp` |
| Brauzer kengaytmasi | Sirlarni veb-sahifaga qo‘yayotganingizda, terayotganingizda, sudrab tashlayotganingizda yoki biriktirayotganingizda niqoblaydi | `extension/` |
| Muharrir plaginlari, til serveri | Asl qiymatni va sirga o‘xshagan narsani belgilaydi, niqobni o‘rniga qo‘yadi, niqob nima o‘rnida turganini aytadi | `editors/`, `claimtag lsp` |
| Versiyalarni boshqarish hooklari | Kommit fayllarini, uning xabarini va har bir pushni tekshiradi | `claimtag precommit` |
| Ignore fayllari | Niqoblab bo‘lmaydigan kalit fayllari uchun `.aiignore`, `.cursorignore` va shunga o‘xshash fayllarni yozadi | `claimtag ignore sync` |
| Almashinuv buferi qo‘riqchisi | Linux: nusxa olingan sirni uning niqobi bilan almashtiradi | `claimtag clipboard` |
| Fayl ochilishi qo‘riqchisi | Linux: ixtiyoriy root xizmati; SI vositasi ishga tushirgan dastur kalit faylini ochmoqchi bo‘lganda uni rad etadi | `cmd/claimtag-guard` |
| Sinov stendi | Ma’lum bo‘lgan sizib chiqish yo‘llarini vositaga qarshi ishga tushiradi va qaysilaridan sir sizib chiqishini xabar qiladi | `leak-bench/` |

## <a name="linux-macos-and-windows-compared"></a>Linux, macOS va Windows qiyosi

Arxitektura hamma joyda bir xil. Operatsion tizimga qanday murojaat qilinishi farq qiladi, u qanchalik kafolat bera olishi ham.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Shu tizimda ishlab chiqilgan va unda qo‘lda ishga tushirilgan | **Ha** | Yo‘q | Yo‘q |
| Avtomatik testlar unda ishga tushiriladi | Ha | Ha, GitHub mashinalarida | Unit testlar, GitHub mashinalarida |
| Murojaat qiluvchining foydalanuvchisini tizim tekshiradi | Ha | Ha | Ha |
| Seyf xotirasi boshqa dasturlaringiz uchun yopiq | Ha | Debugger dasturlari rad etiladi | **Yo‘q** |
| Seyf alohida tizim foydalanuvchisi nomidan ishlay oladi | Ha (`.deb`) | Yo‘q | Yo‘q |
| Kalitlar swap sohasiga chiqarilmaydi | Ha | Ha | Ha |
| Tizimga kirishda nima orqali ishga tushadi | systemd | launchd | hisob qaydnomangizning Run kaliti |
| Katta-kichik harflari boshqacha yozilgan himoyalangan yo‘llar (`~/.SSH`) ushlanadi | Kerak emas | Ha | Ha |
| Maxfiy iborani skriptdan berish (`--passphrase-fd`) | Ha | Ha | Yo‘q |
| SI vositalari uchun darvoza (`claimtag run --gate`) | Ha | Ha, haqiqiy vosita bilan sinab ko‘rilmagan | Ha, haqiqiy vosita bilan sinab ko‘rilmagan |
| Tarmoqsiz SI vositasi | Konteynerda (`claimtag run --isolated`, Docker bilan) | O‘zingiz sozlaydigan virtual mashinada, sinab ko‘rilmagan | O‘zingiz sozlaydigan virtual mashinada, sinab ko‘rilmagan |
| Almashinuv buferi qo‘riqchisi | X11 hamda Wayland ostidagi GNOME | Yo‘q | Yo‘q |
| Kalit fayllari uchun fayl ochilishi qo‘riqchisi | Ha (`.deb`, yoqilmaguncha o‘chiq) | Yo‘q | Yo‘q |
| Seyfni xavfsizlik chipiga (TPM 2.0) bog‘lash | Ha, o‘zingiz yoqsangiz | Yo‘q | Yo‘q |
| Muharrir plaginlari | VS Code va IntelliJ IDEA ichida ishga tushirilgan | Ishlashi kutiladi, ishga tushirilmagan | Ishlashi kutiladi, ishga tushirilmagan |

Windowsda sizning nomingizdan ishlayotgan dastur seyf ochiq turgan paytda uning xotirasini o‘qiy oladi. Seyfdan foydalanmayotganingizda uni qulflab qo‘ying. To‘liq jadval — har bir satr ortidagi tizim chaqiruvlari va fayllar joylashuvi bilan — [docs/PLATFORMS.md](../docs/PLATFORMS.md) faylida.

## <a name="what-this-does-not-stop"></a>Bu nimalarni to‘xtatmaydi

Bu arxitekturaning har qanday variantida uch narsa ochiq qoladi. [docs/CHANNELS.md](../docs/CHANNELS.md) kompyuteringizdan tashqariga olib chiqadigan har bir yo‘lni ko‘rib chiqadi va nima yopilgani, nima yopilmaganini aytadi; to‘liq ro‘yxat [docs/THREAT-MODEL.md](../docs/THREAT-MODEL.md) faylida.

1. **Kalitni ko‘rmasdan ishlatadigan vosita.** Broker bog‘langan manzilga yaroqli niqob yuborgan har qanday dasturingiz uchun asl qiymatni o‘rniga qo‘yib beradi. Shu sababli ilovangizni yoki `curl` dasturini ishga tushira oladigan SI vositasi kalitni o‘sha bitta manzilda ishlata oladi. U kalitni bilib ololmaydi va uni boshqa joyga yubora olmaydi. Jurnal har bir ishlatishni qayd etadi. Eng keng holat — ma’lumotlar bazasi paroli: niqobi bor vosita bog‘langan baza foydalanuvchisiga ruxsat etilgan har qanday SQL buyrug‘ini bajara oladi.

2. **Asl qiymat bor joyda ko‘rinishi o‘zgartirilgan sir.** Qidiruv moduli seyf biladigan sirni ochiq holda va uch qavatgacha ustma-ust qo‘llangan odatiy kodlashlar orqali topadi. Qo‘lida asl qiymat bor dastur uni teskari yozishi, bo‘laklarga bo‘lishi yoki shifrlashi mumkin, va buni hech qanday qidiruv moduli bilmay qoladi. Bu arxitektura asl qiymatlarni boshidanoq fayllardan tashqarida saqlashining sababi ham shu.

3. **Administrator huquqiga ega zararli dastur.** Root yoki administrator huquqlariga ega dastur seyf ochiq turganida uning xotirasini o‘qishi, dasturlarni almashtirib qo‘yishi va maxfiy iborangizni yozib olishi mumkin. Shu kompyuterning o‘zidagi hech narsa buni to‘xtatmaydi.

Yana quyidagilar to‘xtatilmaydi:

- **Seyf bilmaydigan va hech narsaga o‘xshamaydigan sir**, masalan, gap o‘rtasidagi oddiy so‘zlardan tuzilgan parol. Seyfdan tashqaridagi hamma narsaga faqat ko‘rinishiga qarab baho beriladi.
- **Buyruq ishlayotganda o‘zi yasaydigan yo‘l.** Hook buyruqni u ishga tushishidan oldin, xuddi shell o‘qigandek o‘qiydi. Skript nimani ochishini esa ko‘rmaydi. Linuxda fayl ochilishi qo‘riqchisi — agar uni yoqqan bo‘lsangiz — o‘ziga ko‘rsatilgan kalit fayllari uchun buni yopadi; vosita `cron`, `systemd-run` yoki konteynerga topshirgan vazifa esa uning yonidan o‘tib ketadi.
- **Vosita hookka ruxsat bermaydigan narsalar.** Grok Build, Windsurf, Kiro, Droid, Trae, Auggie va goose hookka buyruq chiqaradigan matnni o‘zgartirishga ruxsat bermaydi. Ichida sir bor fayl u yerda ochilmaydi, lekin buyruq boshqa yo‘l bilan chiqargan sir modelga yetib boradi. Crush, Auggie va goose hech bir hookka promptni to‘xtatishga ruxsat bermaydi.
- **Hech bir hookka xabar qilinmaydigan narsalar**: vositaning ayrim qo‘shimcha so‘rovlari, Codex dasturida buyruq tugamasidan oldin chiqargan matn (buni `claimtag agents install codex --system` yopadi) va muharrir promptga o‘zicha qo‘shadigan narsalar. Har bir vosita uchun ro‘yxat [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md) faylida. [Darvoza](../docs/GATE.md) yuborilgan hamma narsani ko‘radi. Modeli xizmatining manzilini belgilashga imkon bermaydigan vosita uchun darvoza yo‘q.
- **Hooklarni o‘chirib qo‘yadigan loyiha.** Ayrim vositalar buning sozlamasini siz hozirgina klonlagan loyihadan oladi. `claimtag doctor` buni ko‘rsatadi. `claimtag run --gate`, konteyner va butun kompyuter uchun o‘rnatilgan hooklar (`--system`, Claude Code va Codex uchun) loyihaning qo‘li yetmaydigan joyda turadi.
- **Rasmlar va PDF fayllar.** Bu yerdagi hech narsa ularni o‘qimaydi. Arxivlar va Office hujjatlarining ichi ko‘riladi, lekin 7z, rar yoki parol qo‘yilgan fayl ko‘rilmaydi.
- **Ish stoli ilovalari hamda kengaytmaga ruxsat berilmagan saytlar.**
- **Sizning nomingizdan ishlayotgan dastur** — seyf ham sizning nomingizdan ishlaydigan hamma joyda: Linuxdagi ishlab chiqish sozlamasida hamda macOS va Windowsdagi har qanday sozlamada. U seyfni to‘xtatishi yoki uning dasturlarini almashtirib qo‘yishi mumkin. Linuxdagi `.deb` paketi buni alohida tizim foydalanuvchisi yordamida toraytiradi. O‘sha seyf esa, o‘z navbatida, dasturlaringizni kamroq ko‘radi: ularni fayli bo‘yicha emas, nomi bo‘yicha biladi va ulardan qaysi biri mahalliy portni egallab turganini ayta olmaydi ([docs/INSTALL.md](../docs/INSTALL.md), “What the service may do” bo‘limi).
- **Allaqachon sizib chiqqan sir.** Agar kalit buni o‘rnatishingizdan oldin git tarixida yoki eski chatda bo‘lgan bo‘lsa, uni provayderida almashtiring. `claimtag scan --commits` buyrug‘i bunday kalitlarni repozitoriy tarixidan qidiradi.

## <a name="how-the-claims-are-checked"></a>Da’volar qanday tekshiriladi

- Shu repozitoriydagi `go test -race ./...` va `go test -race -tags e2e ./e2e/`. End-to-end testlar (butun zanjirni boshidan oxirigacha tekshiradigan testlar) haqiqiy dasturlarni ishga tushiradi va har bir fayldan hamda chiqishning har bir satridan asl qiymatni qidiradi.
- [`leak-bench/`](../leak-bench/) papkasidagi sinov stendi sizib chiqish yo‘llarini vositaga qarshi ishga tushiradi va qaysilaridan sir sizib chiqishini xabar qiladi — hali ham sizib chiqayotganlarini ham. Uni `cd leak-bench && python3 run.py --tool claimtag` buyrug‘i bilan ishga tushiring.
- `packaging/test-agents.sh` haqiqiy Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code va Cline dasturlarini tarmoqsiz konteynerda ishga tushiradi. Model o‘rnini bosuvchi dastur ulardan sirlarni bu yerda ma’lum bo‘lgan barcha usullar bilan so‘raydi va ular yuborgan har bir so‘rov ko‘zdan kechiriladi. Har bir ssenariy avval claimtagsiz o‘ynaladi — o‘shanda sir chiqib ketishini ko‘rsatish uchun.
- `packaging/test-isolation.sh` izolyatsiyalangan ishga tushirish ichidan o‘g‘irlikni sahnalashtiradi. `packaging/test-shells.sh` tasodifiy buyruq satrlarini tuzadi, hook ruxsat berganlarini haqiqiy shell dasturlarida ishga tushiradi va himoyalangan fayl ochilgan-ochilmaganini kuzatadi.
- Brauzer kengaytmasining haqiqiy seyf bilan ishlaydigan Playwright testlari bor. Muharrir plaginlari VS Code va IntelliJ IDEA ichida, versiyalarni boshqarish hooklari esa haqiqiy git, Git LFS, Mercurial va Subversion bilan ishga tushiriladi.
- `packaging/test-deb.sh` va `packaging/test-units.sh` konteynerda `.deb` paketini o‘rnatadi, ishlatadi va olib tashlaydi. Ikkinchisi buni haqiqiy systemd ostida qiladi: u yerda seyf o‘z foydalanuvchisi nomidan ishlaydi, undan esa egasi, boshqa foydalanuvchi va SI vositasi o‘rnini bosuvchi dastur turli narsalarni so‘raydi.
- Haftada bir marta qidiruv moduli va niqob kodi testlarining o‘zi sinovdan o‘tkaziladi: bir vosita kodga mayda o‘zgarishlar kiritadi va testlar ulardan nechtasini payqashini sanaydi (oxirgi hisob [CONTRIBUTING.md](../CONTRIBUTING.md#tests-of-the-tests) faylida). Har kecha qidiruv moduliga va PostgreSQL brokerining SQL o‘qiydigan qismiga bir necha daqiqa davomida g‘alati kirish ma’lumotlari beriladi.

Yuqoridagilarning hammasi Linuxda ishga tushiriladi. macOS uchun unit testlar va end-to-end testlar GitHub mashinalarida ishga tushiriladi, Windows uchun — unit testlar; oxirgi ishga tushirish nimani ko‘rsatgani va u yerda hali nimalar o‘tmayotgani [docs/PLATFORMS.md](../docs/PLATFORMS.md) faylida saqlanadi. Hali tekshirilmagan: tashqi ekspertiza; uzoq muddatli kundalik foydalanish — hech bir tizimda; o‘sha oltitasidan boshqa SI vositalari; SI xizmatidagi haqiqiy hisob qaydnomasi; haqiqiy chat sayti; Firefox va Edge; o‘sha ikkitasidan boshqa muharrirlar.

## <a name="questions"></a>Savollar

**Bu boshqa vositalardan nimasi bilan farq qiladi?** Shu muammo ustida bir nechta yaxshi vosita ishlaydi, ayrimlari ba’zi joylarda kuchliroq. [docs/COMPARISON.md](../docs/COMPARISON.md) ularning nomini keltiradi va qayerda kuchliroq ekanini aytadi.

**“SI vositasi shell buyruqlarini ishga tushira olsa, sirlarimni baribir qo‘lga kiritadi.”**
U shell buyrug‘i yeta oladigan hamma narsani o‘qiy oladi, shuning uchun hammasi sir qayerda turganiga bog‘liq. Sir seyfga kirib, fayllaringizda uning niqobi turganidan keyin asl qiymat loyihaning hech bir faylida, hech bir muhit o‘zgaruvchisida, hech bir buyruq satrida va hech bir jurnalda bo‘lmaydi. U seyf faylida shifrlangan holda hamda seyf xizmatining xotirasida turadi; bu xotira Linuxda boshqa dasturlaringiz uchun yopiq (bu qayerda zaifroq ekanini [docs/PLATFORMS.md](../docs/PLATFORMS.md) aytadi). `claimtag reveal` maxfiy iborani so‘raydi, u esa vositada yo‘q. Shell buyrug‘i baribir yeta oladigan narsalar — seyfga hech qachon aytilmagan sir hamda ichiga niqob qo‘yib bo‘lmaydigan kalit fayli, masalan `~/.aws/credentials`. Hook bunday faylning nomini tilga olgan buyruqni rad etadi. Yo‘lni ishlayotganda o‘zi yasaydigan buyruq uchun esa Linuxda ixtiyoriy fayl ochilishi qo‘riqchisi bor.

**“Vosita haqiqiy kalit bilan qila oladigan hamma narsani baribir qila oladi.”**
Siz bog‘lagan manzilda — ha: claimtag kirish imkonini emas, hisob ma’lumotining o‘zini himoya qiladi. Ilovangizni yoki `curl` dasturini ishga tushira oladigan vosita seyf ochiq turgan vaqt davomida bog‘lanma ruxsat bergan o‘sha bitta xostga, yo‘l prefiksiga va metodlarga so‘rov yubora oladi, va ularning har biri jurnalda turadi. U qila olmaydigan narsa — kalitni o‘zi bilan olib ketish: uni boshqa xostga yuborish, kommitga yoki chatga yozish yoxud keyinroq boshqa joydan ishlatish. Noto‘g‘ri ketgan seansdan sizga o‘qiladigan jurnal qoladi, ortidan quvadigan kalit esa qolmaydi. Kalitning o‘zi nimalarga qodir bo‘lishini cheklash uchun unga provayderida kamroq huquq bering va ilovangizga kerakli eng tor yo‘lni bog‘lang. Provayder yangi kalitlar tarqatadigan yo‘l vositaga claimtag hech qachon ko‘rmagan kalitni bergan bo‘lardi.

**Sirlarim allaqachon 1Password, Doppler, Infisical, SOPS yoki pass ichida.**
O‘sha yerda qolaversin. Ularning har biri qiymatni `claimtag add` yoki `claimtag import -` buyrug‘iga konveyer (pipe) orqali bera oladi, shunda u yo‘lda hech qachon faylga ham, o‘zgaruvchiga ham tushmaydi. Buyruq satrlari [docs/RECIPES.md](../docs/RECIPES.md) faylida.

**Unda boshqalarning kodi qancha?**
Dasturlar Go standart kutubxonasidan va Go loyihasining o‘zi yuritadigan uchta moduldan yig‘ilgan: `golang.org/x/crypto`, `golang.org/x/sys` va `golang.org/x/term`. Boshqa hech qanday kod kompilyatsiya qilib qo‘shilmagan. Brauzer kengaytmasi, VS Code plagini va npm paketida ular bilan birga o‘rnatiladigan birorta ham bog‘liqlik ko‘rsatilmagan; ularning yig‘ish vositalari — versiyasi qat’iy belgilab qo‘yilgan ishlab chiqish bog‘liqliklari. JetBrains plagini IDE o‘zi taqdim etadigan narsalardan foydalanadi.

**claimtag sirlarimni yoki biror ma’lumotni biror joyga yuboradimi?**
Yo‘q. Telemetriya ham, hisob qaydnomasi ham yo‘q. Seyf dasturlaringiz so‘raganlaridan boshqa hech qanday tarmoq chaqiruvini amalga oshirmaydi: siz sir bog‘lagan xostga va, SI vositasi darvoza bilan ishga tushirilganda, uning modeli xizmatiga.

**Maxfiy iborani unutib qo‘ysam-chi?**
Seyfdagi sirlar yo‘qoladi. Tiklash imkoni ham, boshqa nusxa ham yo‘q. Asl qiymatlarni provayderingizning boshqaruv panelida yoki parollar menejerida ham saqlang. (Chipga bog‘langan seyfning tiklash kaliti chip o‘rnini bosadi, maxfiy ibora o‘rnini esa hech qachon bosmaydi.)

**Kimdir seyf faylimdan nusxa olsa-chi?**
Unga maxfiy iborangiz kerak bo‘ladi, Argon2id esa har bir taxminni sekinlashtiradi. Linuxda bundan ham nariga borish mumkin: `claimtag tpm bind` seyfni kompyuteringizning xavfsizlik chipiga bog‘laydi va shundan keyin nusxa, qanday maxfiy ibora sinab ko‘rilmasin, boshqa hech bir kompyuterda ochilmaydi. Qarang: [docs/INSTALL.md](../docs/INSTALL.md), “Binding the vault to the security chip” bo‘limi.

**Ilovamni o‘zgartirishim kerakmi?**
Bitta narsani: u murojaat qiladigan manzilni. Ilova kalitini avvalgidek `.env` faylidan o‘qiydi; endi bu kalit — niqob, broker manzili esa `claimtag run` o‘rnatadigan muhit o‘zgaruvchisidan olinadi.

**Ilovam HTTP API bilan emas, ma’lumotlar bazasi bilan ishlaydi.**
PostgreSQL uchun alohida broker bor: [Ilk qadamlar](#first-steps) bo‘limiga qarang. Boshqa ma’lumotlar bazalari hali qamrab olinmagan. Broker orqali o‘tkazib bo‘lmaydigan sirni baribir fayllar va promptlardan tashqarida saqlash mumkin, lekin u holda ilovangizga asl qiymat kerak bo‘ladi, asl qiymat qayerda bo‘lsa, o‘sha yerdan sizib chiqishi mumkin.

**SI vositasi sirni seyfdan shunchaki so‘rashi mumkinmi?**
So‘rashi mumkin. Asl qiymatni faqat `reveal` qaytaradi, `reveal` uchun esa maxfiy iborangiz kerak, vositada u yo‘q. Har bir so‘rov jurnalga yoziladi. Maxfiy iborani hech qachon SI vositasiga kiritmang.

**Niqobni kommit qilish xavfsizmi?**
Ha. U tasodifiy va seyfingizsiz hech narsani ochmaydi.

## <a name="documents"></a>Hujjatlar

[ARCHITECTURE](../docs/ARCHITECTURE.md) · [Slides](../docs/presentation/claimtag.pdf) · [SPEC](../docs/SPEC.md) · [CHANNELS](../docs/CHANNELS.md) · [THREAT-MODEL](../docs/THREAT-MODEL.md) · [DETECTION](../docs/DETECTION.md) · [FORMATS](../docs/FORMATS.md) · [VCS](../docs/VCS.md) · [COMPARISON](../docs/COMPARISON.md) · [PLATFORMS](../docs/PLATFORMS.md) · [INSTALL](../docs/INSTALL.md) · [CRYPTO](../docs/CRYPTO.md) · [PROTOCOL](../docs/PROTOCOL.md) · [BROKER](../docs/BROKER.md) · [CLIPBOARD](../docs/CLIPBOARD.md) · [GUARD](../docs/GUARD.md) · [INTEGRATIONS](../docs/INTEGRATIONS.md) · [GATE](../docs/GATE.md) · [ISOLATION](../docs/ISOLATION.md) · [EDITORS](../docs/EDITORS.md) · [RECIPES](../docs/RECIPES.md) · [PERFORMANCE](../docs/PERFORMANCE.md) · [RELEASE](../docs/RELEASE.md)

## <a name="contributing"></a>Hissa qo‘shish

Muammo haqidagi xabarlar (issue) va pull requestlar mamnuniyat bilan qabul qilinadi, macOS va Windows kompyuterlaridan kelgan hisobotlar esa hozir ayniqsa foydali. Avval [CONTRIBUTING.md](../CONTRIBUTING.md) faylini va [odob-axloq qoidalarini](../CODE_OF_CONDUCT.md) o‘qing. O‘zgarishlar [CHANGELOG.md](../CHANGELOG.md) faylida sanab o‘tilgan.

## <a name="security"></a>Xavfsizlik

Iltimos, zaiflik haqida yopiq tarzda xabar bering. Qarang: [SECURITY.md](../SECURITY.md).

## <a name="license"></a>Litsenziya

MIT. Qarang: [LICENSE](../LICENSE). Dasturlar yig‘ilgan Go modullarining litsenziyasi [NOTICE](../NOTICE) faylida.
