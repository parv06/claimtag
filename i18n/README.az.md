# <picture><source media="(prefers-color-scheme: dark)" srcset="../docs/media/logo-dark.svg"><img src="../docs/media/logo.svg" alt="claimtag" width="360"></picture>

Languages: [English](../README.md) / [Русский](README.ru.md) / [Беларуская](README.be.md) / [Қазақша](README.kk.md) / [Українська](README.uk.md) / [Polski](README.pl.md) / [Deutsch](README.de.md) / [Română](README.ro.md) / [Eesti](README.et.md) / [Latviešu](README.lv.md) / [Lietuvių](README.lt.md) / [ქართული](README.ka.md) / [Հայերեն](README.hy.md) / **Azərbaycanca** / [Кыргызча](README.ky.md) / [Тоҷикӣ](README.tg.md) / [Türkmençe](README.tk.md) / [O‘zbekcha](README.uz.md) / [日本語](README.ja.md) / [Türkçe](README.tr.md)

> Bu, ingiliscə README-nin tərcüməsidir. İki mətnin fərqləndiyi yerdə ingiliscə mətn doğrudur. Bu, maşın tərcüməsidir və onu hələ ana dili Azərbaycan dili olan heç kim oxumayıb: düzəlişlər məmnuniyyətlə qəbul olunur.

<!-- translated from README.md, stamp 55371f522bca44d8 -->

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)
![Platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

**claimtag həqiqi API açarlarınızı və parollarınızı süni intellekt (Sİ) alətlərindən uzaq saxlayır.**

Layihə fayllarınızda `ctag_k3v7x2m4q5w6z3b6n5c4d2f7g3` kimi təsadüfi **maskalar** durur. Həqiqi dəyərlər, yəni **orijinallar**, öz kompüterinizdəki yerli **seyfdə** (vault) saxlanılır. Orijinal seyfdən yalnız təsdiqlədiyiniz təyinat ünvanı üçün və ya onu parol ifadənizlə (passphrase: seyfi açan uzun parol) özünüz istəyəndə çıxır.

Ona görə də kod yazan Sİ aləti `.env` faylınızı oxuyanda, `printenv` əmrini işə salanda, konfiqurasiyanızı öz kontekstinə yapışdıranda və ya onu git-ə commit edəndə əlinə maskalar keçir. Maska heç nəyi açmır.

![Terminal ekranının videoçəkilişi. .env faylında iki uydurma sirr görünür. claimtag import .env əmrindən sonra həmin faylda ctag_ ilə başlayan iki maska durur. Sonra Claude Code-a layihəni deploy etmək tapşırılır. O, .env faylını oxuyur və iki maskanı alır. ~/.aws/credentials faylını açmağa çalışır, claimtag isə icazə vermir.](../docs/media/demo.gif)
*İki sirr maskaya çevrilir. Claude Code faylı oxuyur və maskaları alır. Qorunan faylı açmağa cəhd edəndə claimtag icazə vermir. ([Eynisi video şəklində](../docs/media/demo.mp4))*

Hələ seyfdə olmayan sirlər də axtarılır: kod yazan on səkkiz Sİ alətində hook-larla (hook: alətin öz işinin müəyyən anlarında çağırdığı proqram), Sİ modellərinin xidmətləri qarşısında duran şlüzlə (gate), çat saytlarında brauzer genişlənməsi ilə, hər commit və push-dan əvvəl, eləcə də redaktorunuzda.

> **Status: erkən mərhələ.** Versiya 0.1, bir proqramçı, hələ kənar təhlükəsizlik yoxlaması olmayıb. Sınaqdan keçirilən sistem Linux-dur; macOS və Windows dəstəyi eksperimentaldır. Heç bir alət heç nəyin sızmayacağına söz verə bilməz, bu alət də söz vermir: ona güvənməzdən əvvəl [Bu alət nələrin qarşısını almır](#what-this-does-not-stop) bölməsini oxuyun.

## <a name="contents"></a>Mündəricat

- [Kimlər üçündür](#who-it-is-for)
- [Problem bir dəqiqədə](#the-problem-in-one-minute)
- [Necə işləyir](#how-it-works)
- [İki dəqiqədə tanış olun](#see-it-in-two-minutes)
- [Necə görünür](#what-it-looks-like)
- [Quraşdırma](#install): [Linux](#linux) · [macOS](#macos) · [Windows](#windows) · [Silmək](#remove-it)
- [İlk addımlar](#first-steps)
- [Alətlərinizi qoşun](#connect-your-tools)
- [Gündəlik əmrlər](#everyday-commands)
- [Dəstdə nələr var](#what-is-in-the-box)
- [Linux, macOS və Windows müqayisəsi](#linux-macos-and-windows-compared)
- [Bu alət nələrin qarşısını almır](#what-this-does-not-stop)
- [İddialar necə yoxlanılır](#how-the-claims-are-checked)
- [Suallar](#questions)

## <a name="who-it-is-for"></a>Kimlər üçündür

| Əgər siz… | claimtag belə kömək edir… |
| --- | --- |
| **Sİ ilə proqram yaradırsınızsa və təhlükəsizlik sahəsində yenisinizsə** (Claude Code, Codex, Copilot və ya onlara bənzər alətlə “vibe coding”) | sirlərin necə sızdığını öyrənməyinizə ehtiyac qalmadan açarlarınızı Sİ-nin əli çatmayan yerdə saxlayır. Bir neçə əmri bir dəfə işə salırsınız; bundan sonra `.env` faylınızda maskalar durur, tətbiqiniz isə yenə işləyir. |
| **çat saytlarına jurnal yazıları və konfiqurasiya yapışdıran proqramçısınızsa** | siz sirri yapışdıranda, yazanda, sürükləyib buraxanda və ya qoşma kimi əlavə edəndə onu brauzerdə maskalayır, sirrə yalnız bənzəyən şey barədə isə sizdən soruşur. |
| **komandada və ya müştəri layihələrində işləyirsinizsə** | commit edilmiş və ya paylaşılmış konfiqurasiya faylını zərərsiz edir: git-dəki, ekran görüntüsündəki və ya tiketdəki maska heç nəyi açmır. |
| **açıq mənbəli layihə aparırsınızsa** | repozitoriyada Sİ alətlərini işlətməyə imkan verir, öz dərc (publish) tokenləriniz isə həmin alətlərin oxuduğu fayllarda durmur. |
| **alətlərinizin nə etdiyinə əhəmiyyət verirsinizsə** | hansı proqramın seyfdən nə istədiyini və nə aldığını jurnala yazır. Jurnalda heç vaxt sirr olmur. |

Kriptoqrafiyanı bilməyinizə və ya kodunuzu çox dəyişməyinizə ehtiyac yoxdur. Tətbiqdə yeganə dəyişiklik onun müraciət etdiyi ünvandır: provayderin yerinə seyfin yerli brokeri (sorğuda maskanı orijinalla əvəz edən vasitəçi).

## <a name="the-problem-in-one-minute"></a>Problem bir dəqiqədə

Kod yazan Sİ aləti fayllarınızı oxumaqla və əmrləri işə salmaqla işləyir. Açarlarınız həmin fayllarda və həmin əmrlərin mühitindədir. Beləcə açarlar alətin kontekstinə düşür, oradan isə model provayderinə, jurnala, commit-ə və ya alətə bundan sonra nə edəcəyini deyən istənilən mətnin ixtiyarına keçə bilər.

Alətə “`.env` faylını oxuma” demək bir az kömək edir. Alət `cat`, `grep`, `printenv` və ya testlərinizi işə salanda isə bu kömək etmir.

claimtag başqa yolla gedir: **açar orada yoxdur ki, oxunsun.**

claimtag-in qoruduğu **giriş məlumatıdır (açar və ya parol), giriş imkanı deyil**. Tətbiqinizi işə sala bilən alət təsdiqlədiyiniz həmin bir ünvana tətbiqinizin sorğularını yenə də göndərə bilər və jurnal onların hər birini göstərir. Açarı oxuya, özündə saxlaya və ya başqa yerə apara bilməz.

## <a name="how-it-works"></a>Necə işləyir

![Açarın yolu altı addımda. Açar .env faylından seyfə keçir, oradan isə maska çıxır. Layihə, Sİ aləti, git və çat yalnız maskanı görür. Tətbiqiniz maskanı seyfə göndərir. Seyf kimin müraciət etdiyini və sorğunun hara getdiyini yoxlayır, açarı sorğuya qoyur və təsdiqlənmiş xidmətə müraciət edir.](../docs/media/workflow.png)
*Açar seyfə, oradan isə təsdiqlədiyiniz xidmətə gedir. Layihəniz, Sİ aləti, git və çat maskanı alır.*

Eynisi daha ətraflı:

1. **Saxlamaq.** `claimtag add NAME` dəyəri gizli daxiletmə ilə soruşur (yazdığınız ekranda görünmür) və onu seyfə verir. Seyf onu parol ifadənizdən törədilən açarla şifrələyir (Argon2id, AES-256-GCM; [docs/CRYPTO.md](../docs/CRYPTO.md)) və kilidi açılmış açarı swap-a (diskdəki mübadilə sahəsinə) yazılmayan yaddaşda saxlayır.
2. **Maskalamaq.** Seyf sirr üçün təsadüfi maska yaradır. `claimtag mask-file .env` fayllarınızdakı orijinalı həmin maska ilə əvəz edir. Maskada sirdən törədilən heç nə yoxdur.
3. **Bağlamaq.** `claimtag bind` sirrin hara gedə biləcəyini müəyyən edir: bir host, yol prefiksi, metodlar və sirrin göndərildiyi başlıq (header). Qalan hər şey rədd edilir. Bu əmr parol ifadənizi yenidən soruşur, çünki bağlama (binding) təyinat ünvanına verdiyiniz razılıqdır və heç bir proqram onu sizin əvəzinizə verə bilməməlidir.
4. **Açıqlamadan istifadə etmək.** Tətbiqiniz içində maska olan sorğunu seyfdəki brokerə göndərir. Broker kimin müraciət etdiyini yoxlayır, bağlamanı yoxlayır, maskanı orijinalla əvəz edir və HTTPS sorğusunu özü göndərir. Orijinal heç vaxt tətbiqinizdə olmur.
5. **Sİ alətinə nəzarət etmək.** Hook-lar alətin nə etməyə hazırlaşdığına baxır. Onlar `~/.ssh`, `~/.aws`, başqa proqramın (git, npm, brauzer və bir çox başqalarının) giriş məlumatları faylını və ya sizin əlavə etdiyiniz yolu açan çağırışı rədd edir. Alətin buna imkan verdiyi yerdə içində sirr olan promptu dayandırır, faylın və ya əmrin qaytardığını isə maskalayır.
6. **Göndərdiklərinə nəzarət etmək.** `claimtag run --gate` Sİ aləti ilə onun modelinin xidməti arasına şlüz qoyur. Alətin ora göndərdiyi hər mətn yoxlanılır və içindəki sirlər yolda çıxarılır ([docs/GATE.md](../docs/GATE.md)).
7. **Tapmaq.** Seyfdəki sirr həm açıq şəkildə, həm də adi kodlaşdırmaların (base64, hex, URL kodlaşdırması və başqaları) altında dəqiq tapılır. Seyfin tanımadığı sirr görünüşünə görə qiymətləndirilir: [117 növ açarın](../docs/FORMATS.md) formasına və sirr üçün nəzərdə tutulmuş yerdəki dəyərlərə görə ([docs/DETECTION.md](../docs/DETECTION.md)).
8. **Müraciət edəni yoxlamaq.** Seyfə gələn hər sorğu əməliyyat sisteminin “bu bağlantının o biri ucunda hansı istifadəçi var” sualına verdiyi cavabla tutuşdurulur. Müraciət edənin özü haqqında dediyi heç nəyə inanılmır.
9. **Jurnala yazmaq.** Hər sorğu müraciət edən proqram və nəticə ilə birlikdə audit jurnalına yazılır. Onu `claimtag log` göstərir. Jurnalda heç vaxt sirrin dəyəri olmur.

Orijinalı sizə iki əmr verir: `claimtag reveal NAME` onu ekrana çıxarır, Linux-da isə `claimtag clipboard copy NAME` onu bir dəfə yapışdırmaq üçün verir. Hər ikisi parol ifadənizi yenidən soruşur.

![claimtag-in kompüterinizdəki hissələri. claimtagd xidmətində broker, seyf, axtarış modulu (matcher), audit jurnalı və şlüz var; seyf faylında orijinallar şifrələnib. Tətbiqiniz brokerə, Sİ aləti isə şlüzə 127.0.0.1 üzərindən müraciət edir. Brauzer genişlənməsi claimtag-host vasitəsilə, terminal, git, redaktor və Sİ alətinin hook-ları isə claimtag əmri vasitəsilə işləyir; hər ikisi claimtagd ilə yerli soket üzərindən əlaqə saxlayır. Kompüterdən iki xətt çıxır: brokerdən orijinalı alan təsdiqlənmiş xidmətlərə və şlüzdən maskaları alan Sİ xidmətlərinə. claimtag run --isolated ilə Sİ aləti yeganə çıxış yolu claimtagd olan konteynerdədir.](../docs/media/architecture.png)
*claimtag-in kompüterinizdəki hissələri və onun iki çıxış yolu. Broker təsdiqlədiyiniz xidmətlərə açarla müraciət edir. Şlüz mətni tapdığı sirlər olmadan Sİ xidmətinə ötürür.*

[docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) hissələri və sirlərin axtarışını izah edir, bir sorğunun brokerdən, bir alət çağırışının isə hook-dan keçdiyi yolu izləyir və hər hissənin kodda harada olduğunu göstərir. Eynisi [slaydlar](../docs/presentation/claimtag.pdf) şəklində, həmçinin [PowerPoint üçün](../docs/presentation/claimtag.pptx) var.

## <a name="see-it-in-two-minutes"></a>İki dəqiqədə tanış olun

Go quraşdırılıbsa, bu əmrlər müvəqqəti qovluqda saxta sirlərlə bir nümayiş başladır və sizə aid heç nəyə toxunmur:

    git clone https://github.com/parv06/claimtag.git && cd claimtag
    go build -o bin/ ./cmd/... && scripts/demo.sh

Əsas hissəsi budur:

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

İndi bu faylı oxuyan Sİ aləti, onun daxil olduğu commit və ya çata yapışdırılan mətn yalnız maskaları daşıyır.

## <a name="what-it-looks-like"></a>Necə görünür

**Çat səhifəsində.** Brauzer genişlənməsi mətnə səhifə onu almazdan əvvəl baxır.

![İki pəncərənin videoçəkilişi. .env faylının iki sətri kopyalanıb səhifənin mesaj sahəsinə yapışdırılır. Sahəyə APP_NAME=shop və ödəniş açarının yerinə ctag_ ilə başlayan maska düşür. Sonra poçt parolu olan sətir yapışdırılır. claimtag əvvəlcə soruşur və Insert masked düyməsi basılandan sonra sahədə parolun yerinə “hidden by claimtag” (claimtag gizlədib) qeydi düşür.](../docs/media/chat.gif)
*`.env` faylından kopyalanan mətn çat səhifəsinə yapışdırılır. Seyf ödəniş açarını tanıyır, ona görə də sahəyə onun maskası düşür. Poçt parolunu tanımır, ona görə də claimtag əvvəlcə soruşur.*

**Redaktorda.** Plagin siz yazarkən sirri işarələyir.

![VS Code-da açılmış config.yml faylı. ctag_ ilə başlayan maskada işarə yoxdur. Poçt parolunun altında sarı xətt var. Ödəniş açarının altında qırmızı xətt və belə bir mesaj var: burada onun orijinalı durur, bu faylı oxuyan hər kəs onu əldə edir və onun yerini maskası tuta bilər. Status sətri iki tapıntı göstərir.](../docs/media/shot-editor.png)
*Qırmızı: seyfdəki orijinal. Sarı: sirrə bənzəyən və seyfin tanımadığı dəyər. Mesaj sirrin adını deyir, dəyərini isə heç vaxt.*

| Genişlənmənin açılan pəncərəsi | Quraşdırmanın yoxlanması |
| --- | --- |
| ![claimtag brauzer genişlənməsinin səhifə üzərində açılmış pəncərəsi. Orada seyfin kilidinin açıq olduğu və saytın qorunduğu yazılıb. Protect this site seçimi aktivdir. Last found başlığı altında PAYMENT_API_KEY öz maskası ilə və gizlədilmiş bir dəyər durur.](../docs/media/shot-popup.png) | ![claimtag doctor əmrinin nəticəsi. O, seyf xidmətini, faylları və qovluqları, claimtag əmrini, Sİ alətlərini, bu layihəni, brauzerləri və bu kompüteri bir-bir yoxlayır. Son sətir xətaların və xəbərdarlıqların sayını göstərir.](../docs/media/shot-doctor.png) |
| Seyfin vəziyyəti, bu sayt üçün seçimlər və ən son nəyin tapıldığı. | `claimtag doctor` nəyin qurulduğunu yoxlayır, nəyin çatışmadığını və onu necə əlavə etməyi deyir. |

Bunlar şəbəkəsiz konteynerdə, uydurma sirlərlə çəkilmiş həqiqi proqramlardır. Yalnız Claude Code-un modelinin yerinə onu əvəz edən proqram cavab verir, çat səhifəsi isə test səhifəsidir. Gözləmə anları kəsilib. Pəncərə çərçivələri, göstərici, basılan düymələrin göstərişləri və sirlərlə maskaların ətrafındakı nazik xətlər sonradan əlavə edilib.

## <a name="install"></a>Quraşdırma

Hələ nə paket reyestrində, nə də mağazada heç nə yoxdur, ona görə də aşağıdakı quraşdırma üsullarının hər biri proqramları bu repozitoriyadan yığır. Sizə [Go](https://go.dev/dl/) və git lazımdır: Go 1.27.5 və ya daha yenisi, yaxud 1.21-dən başlayan daha köhnə bir versiya (o, lazım olan versiyanı özü yükləyir). Bu üsulların heç biri administrator hüququ tələb etmir. [Buraxılışlar səhifəsində](https://github.com/parv06/claimtag/releases) fayllar olanda bunun əvəzinə onları götürə bilərsiniz ([hansını götürməli və necə yoxlamalı](../docs/INSTALL.md#from-a-release)).

### <a name="linux"></a>Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # ~/.local/bin qovluğuna yığır
    claimtag service install         # sizdən soruşur, sonra seyfi sistemə hər girişdə işə salır (systemd)

Ubuntu və Debian-da bunun əvəzinə seyfi ayrıca sistem istifadəçisi kimi işlədən `.deb` paketindən istifadə etmək olar; bu, daha güclü variantdır və `sudo` tələb edir. Bax: [docs/INSTALL.md](../docs/INSTALL.md).

### <a name="macos"></a>macOS

    brew install go git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # ~/.local/bin qovluğuna yığır
    export PATH="$HOME/.local/bin:$PATH"      # bu sətri ~/.zshrc faylına yazın
    claimtag service install         # sizdən soruşur, sonra seyfi sistemə hər girişdə işə salır (launchd)

### <a name="windows"></a>Windows

Windows 11-də və ya Windows 10-un yeni versiyasında, PowerShell-də:

    winget install GoLang.Go Git.Git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    powershell -ExecutionPolicy Bypass -File scripts\install.ps1

Yeni terminal açın, sonra:

    claimtag service install         # sizdən soruşur, sonra seyfi sistemə hər girişdə işə salır

**macOS və Windows dəstəyi eksperimentaldır.** Onların testləri GitHub-dakı Mac və Windows kompüterlərində işə salınır, testlərin son icrasının nə göstərdiyi isə [docs/PLATFORMS.md](../docs/PLATFORMS.md) sənədində yazılıb. Orada claimtag-dən hələ heç kim gündəlik istifadə etməyib. Bəzi qorumalar orada daha zəifdir; hansıların zəif olduğunu [müqayisə](#linux-macos-and-windows-compared) göstərir.

### <a name="remove-it"></a>Silmək

Əvvəlcə hook-ları çıxarın. Hook-un arxasındakı proqram olmayanda Sİ alətlərinin əksəriyyəti hər promptu dayandırır.

    claimtag agents remove all --user    # Sİ alətlərinizdəki hook-lar
    claimtag precommit uninstall         # claimtag hook-ları olan hər repozitoriyada
    claimtag service uninstall           # seyfin sistemə girişdə işə düşməsi

Fayllarınızdakı maskalar maska olaraq qalır: Linux-da və macOS-da seyfi dayandıran bu sonuncu sətirdən əvvəl hələ sizə lazım olanları `claimtag reveal NAME` ilə geri alın. Sonra proqramları silin. Hər şeyin harada olduğu və `.deb` paketinin necə silindiyi [docs/INSTALL.md](../docs/INSTALL.md) sənədində yazılıb.

## <a name="first-steps"></a>İlk addımlar

Bütün sistemlərdə eynidir:

    claimtag init                    # seyfi yaradın, parol ifadəsi seçin
    claimtag import .env             # fayldakı sirləri seyfdə saxlayır və yerlərinə maskalar qoyur

Və ya sirləri bir-bir:

    claimtag add STRIPE_KEY          # dəyər gizli soruşulur; heç vaxt arqument kimi verilmir
    claimtag mask-file .env          # indi faylınızda maska var

Orijinalın hara gedə biləcəyini göstərin və tətbiqinizi broker vasitəsilə işə salın. `bind` parol ifadənizi soruşur və öz terminalınızda yazılmalıdır: Sİ alətinin işə saldığı əmrdən gələndə seyf onu rədd edir.

    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1/ --header Authorization --header-scheme Bearer
    claimtag run -- npm start        # tətbiq brokerin ünvanını CLAIMTAG_URL_STRIPE dəyişənində tapır

Tətbiqdə `https://api.stripe.com` əvəzinə `CLAIMTAG_URL_STRIPE` dəyişənindəki ünvana müraciət edin və `.env` faylındakı açarı əvvəlki kimi göndərməyə davam edin. Tətbiqin göndərdiyi açar indi maskadır.

Eynisi PostgreSQL parolu üçün də işləyir:

    claimtag bind DB_PASSWORD --alias db --scheme postgres --host db.example.com --database shop --user app
    claimtag run -- npm start        # tətbiq brokeri CLAIMTAG_PGHOST və CLAIMTAG_PGPORT dəyişənlərində tapır

Tətbiq `db.example.com` əvəzinə həmin ünvana qoşulur, parol kimi isə maskanı göndərir. Həqiqi serverə seyf özü, sertifikatı yoxlanılan TLS üzərindən daxil olur. Hər iki halın yoxlamaları və məhdudiyyətləri [docs/BROKER.md](../docs/BROKER.md) sənədindədir.

Sistemdən çıxandan və ya kompüteri yenidən başladandan sonra seyf kilidli olur. Onu `claimtag unlock` açır.

## <a name="connect-your-tools"></a>Alətlərinizi qoşun

**Kod yazan Sİ alətləri.** claimtag hər alətin hook-larını sizin üçün yazır, əvvəlcə hər dəyişikliyi göstərir və razılığınızı soruşur:

    claimtag agents                      # dəstəklənən alətlər və onlardan hansıların bu kompüterdə olduğu
    claimtag agents install all --user   # onların hər biri üçün hook-lar, öz ayarlarınızda
    claimtag doctor                      # hər şeyin yerində olub-olmadığını deyir

Codex hook-ları yalnız siz onları orada `/hooks` ilə təsdiqləyəndən sonra işə salır. Dəstəklənən alətlər bunlardır: Claude Code, Codex, Gemini CLI, Antigravity, Qwen Code, GitHub Copilot, Grok Build (əvvəlki adı Cursor), Windsurf və Devin, Kiro, Droid, Trae, Crush, Auggie, goose, OpenCode, Kilo Code, Amp və əmr sətrində Cline. Onlardan altısı claimtag ilə birlikdə həqiqətən işə salınıb, modelin yerində isə onu əvəz edən proqram olub: Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code və Cline. Qalanlarının aldığı hook-lar hər alətin öz sənədlərinə əsasən yazılıb və **həqiqi proqramla işə salınmayıb**. Hook-un nə edə biləcəyi alətdən alətə çox fərqlənir; cədvəl [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md) sənədindədir.

![Terminalda Claude Code, ona layihəni deploy etmək tapşırılıb. Onun cat .env əmri ctag_ ilə başlayan iki maska alır. cat ~/.aws/credentials əmri isə claimtag-in mesajı ilə dayandırılır: ~/.aws qorunan yolların siyahısındadır və fayl həqiqətən lazımdırsa, alət bunu istifadəçidən soruşmalıdır.](../docs/media/shot-agent.png)
*Claude Code `.env` faylını oxuyur və maskalar alır. `~/.aws` qovluğunu açan əmr rədd edilir və səbəbi alətə bildirilir.*

**Göndərdikləri üçün şlüz.** Alətlər heç bir hook-a bildirilməyən sorğular da göndərir, məsələn, əlavə sual (side question). Şlüz alətin öz modelinin xidmətinə göndərdiyi hər sorğuya baxır və onun mətnindən sirləri çıxarır:

    claimtag run --gate -- claude        # codex və gemini ilə də eynidir

Şlüzdən hook-larla birlikdə istifadə edin. Başqa alətlər və öz proqramlarınız üçün ayarlar [docs/GATE.md](../docs/GATE.md) sənədindədir.

**Şəbəkəsiz konteyner (Linux, Docker ilə).** Ən güclü variant budur. Alət bir layihəni görür, sizə aid başqa heç nəyi görmür, onun yeganə çıxış yolu isə şlüzdən keçir və sirləri bağladığınız hostlara aparır:

    claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude

[docs/ISOLATION.md](../docs/ISOLATION.md) nəyi hazırlamaq lazım olduğunu, alətin orada nə aldığını və başqa sistemlərdə eynisini virtual maşınla necə etməyi izah edir.

**Brauzer.** `extension/` qovluğundakı genişlənməni yığın (`npm install && npm run build`, bunun üçün Node.js və Go lazımdır), onu Chrome, Edge və ya Firefox-a yükləyin, sonra ona seyfə müraciət etmək imkanı verin:

    claimtag browser install --extension-id ID        # Chrome, Edge, Brave
    claimtag browser install --browser firefox

Genişlənmə öz siyahısındakı Sİ xidmətlərinin çat saytlarında, bir klikdən sonra (“Protect this site”) istənilən başqa saytda, bunu aktiv etsəniz isə bütün saytlarda işləyir. Seyfin tanıdığı dəyər siz onu yapışdıranda, yazanda, sürükləyib buraxanda və ya qoşma kimi əlavə edəndə maskası ilə əvəz olunur. Sirrə yalnız bənzəyən şey barədə genişlənmə sizdən soruşur və bunun üçün ona seyf lazım deyil. İçində sirr olan arxiv və ya Office sənədi barədə də soruşur, çünki orada heç nəyi maskalamaq mümkün deyil.

**Git və digər versiya nəzarəti sistemləri.** `claimtag precommit install` olduğunuz repozitoriyaya üç hook əlavə edir: commit-in faylları üçün, onun mesajı üçün və push-un göndərəcəyi hər şey üçün. Onlar seyfin tanıdığı sirri, tanınmış açar növünün formasını və ya sirr üçün nəzərdə tutulmuş yerdəki dəyəri görəndə əməliyyatı dayandırır. Commit-ə hazırlanmış (staged) hər fayl seyflə tutuşdurulur: şəkil və ya verilənlər bazası faylı da, istənilən ölçüdə fayl da, `.claimtagignore` faylının kənara qoyduğu fayl da. `claimtag scan --commits` artıq mövcud olan tarixçəni nəzərdən keçirir. Mercurial, Subversion, öz serveriniz və [pre-commit](https://pre-commit.com) freymvorku [docs/VCS.md](../docs/VCS.md) sənədindədir.

**Mübadilə buferi (Linux).** `claimtag clipboard install` iş masasına hər dəfə daxil olanda bufer qoruyucusunu işə salır. İçində seyfin tanıdığı sirr olan mətni kopyalayanda mübadilə buferinə həmin mətn düşür, amma sirrin yerində maska olur. `claimtag clipboard copy NAME` orijinalın özü lazım olan hallar üçündür: bir dəfə yapışdırırsınız, sonra o, buferdə qalmır. Bu, X11-də və Wayland altında GNOME-da işləyir; nəyi edə bilmədiyi [docs/CLIPBOARD.md](../docs/CLIPBOARD.md) sənədində yazılıb.

**Maskalana bilməyən açar faylları (Linux, istəyə bağlı).** `~/.aws/credentials` və SSH gizli açarları həqiqi dəyəri saxlamalıdır. `.deb` paketi `claimtag-guard` quraşdırır: bu, root hüquqları ilə işləyən və siz aktiv edənə qədər söndürülmüş qalan kiçik xidmətdir. Belə bir fayl açılmazdan əvvəl əməliyyat sisteminin nüvəsi (kernel) ondan soruşur və o, Sİ alətinin başlatdığı proqramı əmrin necə göründüyündən asılı olmayaraq rədd edir:

    sudo claimtag-guard check                      # ayarların nəyi əhatə etdiyini deyir; heç nəyi dəyişmir
    sudo systemctl enable --now claimtag-guard

O, həmçinin Sİ alətinizin `aws`, `gcloud` və ya `gh` proqramını saxlanmış giriş məlumatlarınızla işə salmasının qarşısını alır, ona görə də qərar sizindir. Nələrin qarşısını aldığı və nələrin ondan yan keçdiyi [docs/GUARD.md](../docs/GUARD.md) sənədində sadalanıb.

**Redaktorlar.** VS Code və JetBrains IDE-ləri üçün plaginlər `editors/` qovluğundadır, `claimtag lsp` isə Neovim, Vim, Helix, Emacs, Sublime Text, Kate və başqaları üçün dil serveridir ([docs/EDITORS.md](../docs/EDITORS.md)). Onlar siz yazarkən orijinalları və sirrə bənzəyən dəyərləri işarələyir, bir kliklə maskanı yerinə qoyur və ya yeni sirri seyfə yerləşdirir və maskanın nəyin yerində durduğunu deyir. İki plagin faylı hər dəfə yadda saxlayanda maskaları yerinə qoya bilir.

## <a name="everyday-commands"></a>Gündəlik əmrlər

| Əmr | Nə edir |
| --- | --- |
| `claimtag status` | Seyfin işləyib-işləmədiyini və kilidinin açıq olub-olmadığını göstərir |
| `claimtag add NAME` / `remove NAME` / `list` | Sirləri idarə edir. `list` adları və maskaları göstərir, dəyərləri isə heç vaxt |
| `claimtag import .env` | `.env` faylındakı hər sirri seyfdə saxlayır və fayla maskalar qoyur. `--prefix shop_` iki layihənin adlarını bir-birindən ayrı saxlayır |
| `claimtag mask-file FILE…` | Fayllardakı məlum orijinalları maskalarla əvəz edir |
| `claimtag scan [FILE…]` | Orijinallar və sirrə bənzəyən dəyərlər barədə məlumat verir. Heç nəyi dəyişmir |
| `claimtag scan --project` | Eynisi layihənin hər faylı üçün, arxivlərin və Office sənədlərinin içində də. `--staged` seçimi `git commit` əmrinin yazacağını, `--commits` git repozitoriyasının tarixçəsini, `--ai-tools` isə Sİ alətlərinin saxladığı ayar fayllarını yoxlayır. `--json` və `--sarif` başqa proqramlar üçündür |
| `claimtag precommit install` / `uninstall` | git və ya Mercurial hook-ları ilə içində sirr olan commit-i, git-də isə push-u da dayandırır |
| `claimtag agents install all --user` / `remove all --user` | claimtag hook-larını bu kompüterdəki Sİ alətlərinə qoyur və ya oradan çıxarır |
| `claimtag doctor` | Xidməti, seyfi, hər Sİ alətinin hook-larını və layihəni yoxlayır və düzgün olmayanı necə düzəltməyi deyir |
| `claimtag filter` | Orijinalları maskalayaraq standart girişi standart çıxışa kopyalayır |
| `claimtag bind NAME …` | Brokerin sirri hara göndərə biləcəyini müəyyən edir |
| `claimtag run -- COMMAND` | Mühitinə brokerin ünvanlarını qoyub əmri işə salır. `--gate` Sİ alətini elə işə salır ki, modelinə göndərdikləri təmizlənsin, `--isolated` isə onu şəbəkəsiz konteynerdə işə salır |
| `claimtag protect PATH…` / `unprotect PATH…` | Heç bir Sİ alətinin açmasına icazə verilməyən yolu siyahıya əlavə edir və ya yolu siyahıdan çıxarır. Təkcə `claimtag protect` siyahını göstərir |
| `claimtag lock` / `unlock` | Seyfi kilidləyir və kilidini açır |
| `claimtag passphrase` | Parol ifadəsini dəyişir. Seyf yeni açar alır və hər sirr yenidən şifrələnir |
| `claimtag tpm status` / `bind` / `unbind` | Linux: seyfi bu kompüterin təhlükəsizlik çipinə bağlayır ki, seyf faylının surəti başqa heç yerdə açılmasın. Çip artıq yoxdursa, `claimtag recover` seyfi bərpa açarı ilə açır |
| `claimtag log` | Kimin nə istədiyini göstərir |
| `claimtag reveal NAME` | Parol ifadəsi yenidən daxil ediləndən sonra orijinalı ekrana çıxarır |
| `claimtag clipboard watch` | Linux: kopyalanmış sirri maskası ilə əvəz edir. `clipboard install` bunu sistemə girişdə işə salır; `clipboard copy NAME` orijinalı bir dəfə yapışdırmaq üçün mübadilə buferinə qoyur |
| `claimtag service install` / `uninstall` / `status` | Seyfi sistemə girişdə işə salır |
| `claimtag lsp` | Redaktorun işə saldığı dil serveri |
| `claimtag completion bash` / `zsh` | Shell-inizdə əmrləri və seçimləri tamamlayan skripti ekrana çıxarır |
| `claimtag-guard check` / `status` / `log` | Linux, root kimi: fayl açılışı qoruyucusunun ayarları, vəziyyəti və rədd edilmiş açılışların qeydi |

Arqumentsiz `claimtag` bütün əmrləri sadalayır.

![claimtag log -n 5 əmrinin nəticəsi: vaxtı, əməliyyatı, nəticəni, proqramı, sirri və proqramın nə aldığını göstərən cədvəl. Dörd sətirdə claimtag Claude Code üçün mətni maskalayıb. Bir sətirdə ~/.aws adını çəkən əmr rədd edilib və heç nə alınmayıb.](../docs/media/shot-log.png)
*`claimtag log` hansı proqramın nə istədiyini və nə aldığını göstərir.*

## <a name="what-is-in-the-box"></a>Dəstdə nələr var

| Hissə | Nə edir | Harada |
| --- | --- | --- |
| `claimtagd` | Seyf xidməti, HTTP API-ləri və PostgreSQL üçün brokerlər və Sİ xidmətlərinə aparan şlüzlər | `cmd/claimtagd` |
| `claimtag` | Əmr sətri proqramı | `cmd/claimtag` |
| Sİ alətlərinin hook-ları | Qorunan yolu açan çağırışları rədd edir, içində sirr olan promptları dayandırır, alətin nəticələrini maskalayır | `claimtag agents`, `plugins/` |
| Təcrid olunmuş rejim | Linux, Docker ilə: Sİ aləti yeganə çıxış yolu şlüz və broker olan konteynerdə işləyir | `claimtag run --isolated` |
| MCP serveri | Sİ alətinə maskaların siyahısını almağa və brokerə necə müraciət etməyi öyrənməyə imkan verir. Yalnız oxumaq üçündür | `claimtag mcp` |
| Brauzer genişlənməsi | Siz sirləri veb-səhifədə yapışdıranda, yazanda, sürükləyib buraxanda və ya qoşma kimi əlavə edəndə onları maskalayır | `extension/` |
| Redaktor plaginləri, dil serveri | Orijinalı və sirrə bənzəyən dəyəri işarələyir, maskanı yerinə qoyur, maskanın nəyin yerində durduğunu deyir | `editors/`, `claimtag lsp` |
| Versiya nəzarəti hook-ları | Commit-in fayllarını, onun mesajını və hər push-u yoxlayır | `claimtag precommit` |
| İstisna (ignore) faylları | Maskalana bilməyən açar faylları üçün `.aiignore`, `.cursorignore` və bu kimi faylları yazır | `claimtag ignore sync` |
| Mübadilə buferi qoruyucusu | Linux: kopyalanmış sirri maskası ilə əvəz edir | `claimtag clipboard` |
| Fayl açılışı qoruyucusu | Linux: istəyə bağlı root xidməti; Sİ alətinin başlatdığı proqram açar faylını açanda onu rədd edir | `cmd/claimtag-guard` |
| Sınaq stendi | Məlum sızma yollarını alətə qarşı sınayır və hansılarının sızdırdığını bildirir | `leak-bench/` |

## <a name="linux-macos-and-windows-compared"></a>Linux, macOS və Windows müqayisəsi

Dizayn hər yerdə eynidir. Əməliyyat sistemindən necə soruşulduğu fərqlidir, onun nə qədər söz verə bildiyi də.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Bu sistemdə hazırlanıb və əl ilə işlədilib | **Bəli** | Xeyr | Xeyr |
| Bu sistemdə avtomatik testlər işə salınır | Bəli | Bəli, GitHub-ın kompüterlərində | Unit testlər, GitHub-ın kompüterlərində |
| Müraciət edənin istifadəçisini sistem yoxlayır | Bəli | Bəli | Bəli |
| Seyfin yaddaşı digər proqramlarınıza qapalıdır | Bəli | Sazlayıcılar (debugger) rədd edilir | **Xeyr** |
| Seyf ayrıca sistem istifadəçisi kimi işləyə bilir | Bəli (`.deb`) | Xeyr | Xeyr |
| Açarlar swap-a düşmür | Bəli | Bəli | Bəli |
| Sistemə girişdə nə vasitəsilə işə düşür | systemd | launchd | hesabınızın reyestrdəki Run açarı |
| Böyük-kiçik hərfləri fərqli yazılmış qorunan yollar (`~/.SSH`) tutulur | Lazım deyil | Bəli | Bəli |
| Skriptdən verilən parol ifadəsi (`--passphrase-fd`) | Var | Var | Yoxdur |
| Sİ alətləri üçün şlüz (`claimtag run --gate`) | Var | Var, həqiqi alətlə sınanmayıb | Var, həqiqi alətlə sınanmayıb |
| Şəbəkəsiz Sİ aləti | Konteynerdə (`claimtag run --isolated`, Docker ilə) | Özünüzün qurduğunuz virtual maşında, sınanmayıb | Özünüzün qurduğunuz virtual maşında, sınanmayıb |
| Mübadilə buferi qoruyucusu | X11 və Wayland altında GNOME | Yoxdur | Yoxdur |
| Açar faylları üçün fayl açılışı qoruyucusu | Var (`.deb`, aktiv edilənə qədər söndürülüb) | Yoxdur | Yoxdur |
| Təhlükəsizlik çipinə (TPM 2.0) bağlanmış seyf | Var, siz aktiv edəndə | Yoxdur | Yoxdur |
| Redaktor plaginləri | VS Code və IntelliJ IDEA-da işə salınıb | İşləyəcəyi gözlənilir, işə salınmayıb | İşləyəcəyi gözlənilir, işə salınmayıb |

Windows-da sizin istifadəçi hesabınızla işləyən proqram seyfin kilidi açıq olanda onun yaddaşını oxuya bilər. Seyfdən istifadə etməyəndə onu kilidləyin. Hər sətrin arxasındakı sistem çağırışları və faylların yerləri ilə tam cədvəl [docs/PLATFORMS.md](../docs/PLATFORMS.md) sənədindədir.

## <a name="what-this-does-not-stop"></a>Bu alət nələrin qarşısını almır

Bu dizaynın hər versiyasında üç şey açıq qalır. [docs/CHANNELS.md](../docs/CHANNELS.md) kompüterinizdən çıxan bütün yolları nəzərdən keçirir və nəyin qapalı olduğunu, nəyin olmadığını deyir; tam siyahı [docs/THREAT-MODEL.md](../docs/THREAT-MODEL.md) sənədindədir.

1. **Açarı görmədən ondan istifadə edən alət.** Broker bağlanmış ünvana etibarlı maska göndərən istənilən proqramınız üçün orijinalı yerinə qoyur. Buna görə də tətbiqinizi və ya `curl` proqramını işə sala bilən Sİ aləti açarı həmin bir ünvanda işlədə bilər. Açarı öyrənə və ya başqa yerə göndərə bilməz. Jurnal hər istifadəni qeyd edir. Ən geniş hal verilənlər bazası paroludur: maskası olan alət bağlanmış baza istifadəçisinə icazə verilən istənilən SQL əmrini icra edə bilər.

2. **Orijinalın olduğu yerdə şəkli dəyişdirilmiş sirr.** Axtarış modulu məlum sirri açıq şəkildə və üç qata qədər adi kodlaşdırmanın altında tapır. Əlində orijinal olan proqram onu tərsinə çevirə, hissələrə bölə və ya şifrələyə bilər və heç bir axtarış modulu bunu bilməyəcək. Məhz buna görə bu dizayn orijinalları əvvəldən fayllardan kənarda saxlayır.

3. **Administrator hüquqları olan zərərli proqram.** root və ya administrator hüquqları olan proqram seyfin kilidi açıq olanda onun yaddaşını oxuya, proqramları başqaları ilə əvəz edə və parol ifadənizi qeydə ala bilər. Eyni kompüterdə heç nə bunun qarşısını almır.

Bunların da qarşısı alınmır:

- **Seyfin tanımadığı və heç nəyə bənzəməyən sirr**, məsələn, cümlənin ortasında adi sözlərdən ibarət parol. Seyfdən kənardakı hər şey yalnız görünüşünə görə qiymətləndirilir.
- **Əmrin işləyərkən qurduğu yol.** Hook əmri işə düşməzdən əvvəl, shell-in oxuyacağı kimi oxuyur. Skriptin nəyi açdığını görmür. Linux-da fayl açılışı qoruyucusu ona göstərilən açar faylları üçün bu boşluğu aradan qaldırır, əgər siz onu aktiv etmisinizsə; alətin `cron`, `systemd-run` və ya konteynerə ötürdüyü iş ondan yan keçir.
- **Alətin hook-a icazə vermədiyi işlər.** Grok Build, Windsurf, Kiro, Droid, Trae, Auggie və goose hook-a əmrin ekrana çıxardığını dəyişməyə imkan vermir. İçində sirr olan fayl orada açılmır, amma əmrin başqa yolla ekrana çıxardığı sirr modelə çatır. Crush, Auggie və goose heç bir hook-a promptu dayandırmağa imkan vermir.
- **Heç bir hook-a bildirilməyənlər**: alətin bəzi əlavə sorğuları, Codex-də əmrin bitməzdən əvvəl ekrana çıxardıqları (bunu `claimtag agents install codex --system` aradan qaldırır) və redaktorun prompta özü əlavə etdikləri. Hər alət üçün siyahı [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md) sənədindədir. [Şlüz](../docs/GATE.md) göndərilən hər şeyi görür. Modelinin xidməti üçün ünvan təyin etməyə imkan verməyən alətin şlüzü yoxdur.
- **Hook-ları söndürən layihə.** Bəzi alətlər bunun üçün ayarı yenicə klonladığınız layihədən götürür. `claimtag doctor` bunu göstərir. `claimtag run --gate`, konteyner və bütün kompüter üçün qurulan hook-lar (`--system`, Claude Code və Codex üçün) layihənin əli çatmayan yerdədir.
- **Şəkillər və PDF-lər.** Burada heç nə onları oxumur. Arxivlərin və Office sənədlərinin içinə baxılır, amma 7z, rar və ya parollu faylın içinə baxılmır.
- **Masaüstü tətbiqlər və genişlənmənin icazəsi olmayan saytlar.**
- **Sizin istifadəçi hesabınızla işləyən proqram**, seyfin də sizin hesabınızla işlədiyi hər yerdə: Linux-da inkişaf (development) quraşdırmasında, macOS və Windows-da isə hər quraşdırmada. O, seyfi dayandıra və ya onun proqramlarını başqaları ilə əvəz edə bilər. Linux üçün `.deb` paketi ayrıca sistem istifadəçisi ilə bunu məhdudlaşdırır. Həmin seyf isə öz növbəsində proqramlarınız haqqında daha az şey görür: onları faylına görə deyil, adına görə tanıyır və yerli portu onlardan hansının tutduğunu ayırd edə bilmir ([docs/INSTALL.md](../docs/INSTALL.md), “What the service may do” bölməsi).
- **Artıq sızmış sirr.** Bunu quraşdırmazdan əvvəl açar git tarixçəsində və ya köhnə çatda olubsa, onu provayderində dəyişin. `claimtag scan --commits` belə açarları repozitoriyanın tarixçəsində axtarır.

## <a name="how-the-claims-are-checked"></a>İddialar necə yoxlanılır

- Bu repozitoriyada `go test -race ./...` və `go test -race -tags e2e ./e2e/`. Ucdan-uca (end-to-end) testlər həqiqi proqramları işə salır, hər faylda və çıxışın hər sətrində orijinal axtarır.
- [`leak-bench/`](../leak-bench/) qovluğundakı sınaq stendi sızma yollarını alətə qarşı sınayır və hansılarının sızdırdığını, o cümlədən hələ də sızdıranları bildirir. Onu `cd leak-bench && python3 run.py --tool claimtag` ilə işə salın.
- `packaging/test-agents.sh` həqiqi Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code və Cline proqramlarını şəbəkəsiz konteynerdə işə salır. Modeli əvəz edən proqram onlardan burada məlum olan hər üsulla sirləri istəyir və göndərdikləri hər sorğuya baxılır. Hər ssenari əvvəlcə claimtag olmadan icra edilir ki, sirrin o halda çıxıb getdiyi görünsün.
- `packaging/test-isolation.sh` təcrid olunmuş rejimin içindən oğurluğu təqlid edir. `packaging/test-shells.sh` təsadüfi əmr sətirləri yaradır, onlardan hook-un icazə verdiklərini həqiqi shell-lərdə işə salır və qorunan faylın açılıb-açılmadığını izləyir.
- Brauzer genişlənməsinin həqiqi seyflə işləyən Playwright testləri var. Redaktor plaginləri VS Code və IntelliJ IDEA-nın içində, versiya nəzarəti hook-ları isə həqiqi git, Git LFS, Mercurial və Subversion ilə işə salınır.
- `packaging/test-deb.sh` və `packaging/test-units.sh` `.deb` paketini konteynerdə quraşdırır, işlədir və silir. İkincisi bunu həqiqi systemd altında edir, orada seyf öz istifadəçisi kimi işləyir və ondan həm sahibi, həm başqa istifadəçi, həm də Sİ alətini əvəz edən proqram nəsə istəyir.
- Həftədə bir dəfə axtarış modulunun və maska kodunun testlərinin özləri sınaqdan keçirilir: bir alət kodda kiçik dəyişikliklər edir və testlərin neçə dəyişikliyi sezdiyini sayır (son say [CONTRIBUTING.md](../CONTRIBUTING.md#tests-of-the-tests) faylındadır). Hər gecə axtarış moduluna və PostgreSQL brokerinin SQL oxuyan hissəsinə bir neçə dəqiqə ərzində qəribə giriş verilənləri ötürülür.

Yuxarıdakıların hamısı Linux-da işə salınır. macOS-da GitHub-ın kompüterlərində unit testlər və ucdan-uca testlər, Windows-da isə unit testlər işə salınır; son icranın nə göstərdiyi və orada hələ nəyin uğursuz olduğu [docs/PLATFORMS.md](../docs/PLATFORMS.md) sənədində yazılır. Hələ edilməyən yoxlamalar: kənar ekspertiza; hər hansı sistemdə uzunmüddətli gündəlik istifadə; həmin altısından başqa Sİ alətləri; Sİ xidmətində həqiqi hesab; həqiqi çat saytı; Firefox və Edge; həmin ikisindən başqa redaktorlar.

## <a name="questions"></a>Suallar

**Bu, başqa alətlərdən nə ilə fərqlənir?** Eyni problem üzərində bir neçə yaxşı alət işləyir və bəziləri müəyyən yerlərdə daha güclüdür. [docs/COMPARISON.md](../docs/COMPARISON.md) onların adlarını çəkir və harada güclü olduqlarını deyir.

**“Sİ aləti shell əmrlərini işə sala bilirsə, onsuz da sirlərimi əldə edə bilər.”**
O, shell əmrinin çata bildiyi hər şeyi oxuya bilər, ona görə də bu, sirrin harada olmasından asılıdır. Sirr seyfə qoyulandan və fayllarınızda onun maskası durandan sonra orijinal heç bir layihə faylında, heç bir mühit dəyişənində, heç bir əmr sətrində və heç bir jurnalda yoxdur. O, şifrələnmiş halda seyf faylında, bir də seyf xidmətinin yaddaşındadır; Linux-da bu yaddaş digər proqramlarınıza qapalıdır (bunun harada daha zəif olduğu [docs/PLATFORMS.md](../docs/PLATFORMS.md) sənədində yazılıb). `claimtag reveal` parol ifadəsini soruşur, o isə alətdə yoxdur. Shell əmri hələ də seyfə heç vaxt bildirilməmiş sirrə və `~/.aws/credentials` kimi maska saxlaya bilməyən açar faylına çata bilər. Hook belə bir faylın adını çəkən əmri rədd edir. Yolu işləyərkən quran əmr üçün Linux-da istəyə bağlı fayl açılışı qoruyucusu var.

**“Alət həqiqi açarla edə biləcəyi hər şeyi yenə də edə bilər.”**
Açarı bağladığınız ünvanda, bəli: claimtag giriş məlumatını qoruyur, giriş imkanını yox. Tətbiqinizi və ya `curl` proqramını işə sala bilən alət seyfin kilidi açıq olduğu müddətdə bağlamanın icazə verdiyi bir host, yol prefiksi və metodlar çərçivəsində sorğular göndərə bilər və onların hər biri jurnaldadır. Edə bilmədiyi isə açarı özü ilə aparmaqdır: onu başqa hosta göndərmək, commit-ə və ya çata yazmaq, yaxud sonra başqa yerdən istifadə etmək. Nəyinsə səhv getdiyi sessiyadan sizə oxumalı jurnal qalır, izinə düşməli açar isə yox. Açarın özünün nə edə biləcəyini məhdudlaşdırmaq üçün ona provayderində daha az hüquq verin və onu tətbiqinizə lazım olan ən dar yola bağlayın. Provayderin yeni açarlar verdiyi yola bağlasanız, alət claimtag-in heç vaxt görmədiyi bir açar əldə edər.

**Sirlərim artıq 1Password, Doppler, Infisical, SOPS və ya pass proqramındadır.**
Onları orada saxlayın. Bunların hər biri dəyəri `claimtag add` və ya `claimtag import -` əmrinə pipe vasitəsilə ötürə bilir, beləliklə, dəyər yolda heç vaxt faylda və ya dəyişəndə olmur. Lazım olan sətirlər [docs/RECIPES.md](../docs/RECIPES.md) sənədindədir.

**İçində başqalarının kodu nə qədərdir?**
Proqramlar Go standart kitabxanasından və Go layihəsinin özünün dəstəklədiyi üç moduldan yığılır: `golang.org/x/crypto`, `golang.org/x/sys` və `golang.org/x/term`. Kompilyasiyaya başqa heç bir kod daxil olmur. Brauzer genişlənməsi, VS Code plagini və npm paketi özləri ilə birlikdə quraşdırılan heç bir asılılıq göstərmir; onların yığma alətləri versiyaları sabitlənmiş development asılılıqlarıdır. JetBrains plagini IDE-nin verdiyindən istifadə edir.

**claimtag sirlərimi və ya hər hansı məlumatı harasa göndərirmi?**
Xeyr. Nə telemetriya, nə də hesab var. Seyf proqramlarınızın ondan istədiklərindən başqa heç bir şəbəkə sorğusu göndərmir: sirri bağladığınız hosta və Sİ aləti şlüzlə işə salınanda onun modelinin xidmətinə.

**Parol ifadəsini unutsam nə olar?**
Seyfdəki sirlər itir. Nə bərpa imkanı, nə də başqa surət var. Orijinalları provayderinizin idarəetmə panelində və ya parol menecerində də saxlayın. (Çipə bağlanmış seyfin bərpa açarı çipi əvəz edir, parol ifadəsini isə heç vaxt.)

**Kimsə seyf faylımı kopyalasa nə olar?**
Ona parol ifadəniz lazımdır, Argon2id isə hər təxmin cəhdini yavaşladır. Linux-da daha irəli gedə bilərsiniz: `claimtag tpm bind` seyfi kompüterinizin təhlükəsizlik çipinə bağlayır və onda hansı parol ifadəsi yoxlansa da, surət başqa heç bir kompüterdə açılmır. Bax: [docs/INSTALL.md](../docs/INSTALL.md), “Binding the vault to the security chip” bölməsi.

**Tətbiqimi dəyişməliyəmmi?**
Bir şeyi: onun müraciət etdiyi ünvanı. Tətbiq açarını yenə `.env` faylından oxuyur; həmin açar indi maskadır, brokerin ünvanı isə `claimtag run` əmrinin təyin etdiyi mühit dəyişənindən gəlir.

**Tətbiqim HTTP API ilə yox, verilənlər bazası ilə işləyir.**
PostgreSQL-in öz brokeri var: [İlk addımlar](#first-steps) bölməsinə baxın. Başqa verilənlər bazaları hələ dəstəklənmir. Brokerdən keçirə bilmədiyiniz sirri yenə də fayllardan və promptlardan kənarda saxlamaq olar, amma onda tətbiqinizə orijinal lazımdır, orijinal isə harada varsa, oradan sıza bilər.

**Sİ aləti sirri sadəcə seyfdən istəyə bilərmi?**
İstəyə bilər. Orijinalı yalnız `reveal` qaytarır, `reveal` üçün isə parol ifadəniz lazımdır, o da alətdə yoxdur. Hər sorğu jurnala yazılır. Parol ifadəsini heç vaxt Sİ alətinə yazmayın.

**Maskanı commit etmək təhlükəsizdirmi?**
Bəli. O, təsadüfidir və seyfiniz olmadan heç nəyi açmır.

## <a name="documents"></a>Sənədlər

[ARCHITECTURE](../docs/ARCHITECTURE.md) · [Slides](../docs/presentation/claimtag.pdf) · [SPEC](../docs/SPEC.md) · [CHANNELS](../docs/CHANNELS.md) · [THREAT-MODEL](../docs/THREAT-MODEL.md) · [DETECTION](../docs/DETECTION.md) · [FORMATS](../docs/FORMATS.md) · [VCS](../docs/VCS.md) · [COMPARISON](../docs/COMPARISON.md) · [PLATFORMS](../docs/PLATFORMS.md) · [INSTALL](../docs/INSTALL.md) · [CRYPTO](../docs/CRYPTO.md) · [PROTOCOL](../docs/PROTOCOL.md) · [BROKER](../docs/BROKER.md) · [CLIPBOARD](../docs/CLIPBOARD.md) · [GUARD](../docs/GUARD.md) · [INTEGRATIONS](../docs/INTEGRATIONS.md) · [GATE](../docs/GATE.md) · [ISOLATION](../docs/ISOLATION.md) · [EDITORS](../docs/EDITORS.md) · [RECIPES](../docs/RECIPES.md) · [PERFORMANCE](../docs/PERFORMANCE.md) · [RELEASE](../docs/RELEASE.md)

## <a name="contributing"></a>Layihəyə töhfə

Issue və pull request-lər məmnuniyyətlə qəbul olunur, macOS və Windows kompüterlərindən gələn məlumatlar isə hazırda xüsusilə faydalıdır. Əvvəlcə [CONTRIBUTING.md](../CONTRIBUTING.md) faylını və [davranış qaydalarını](../CODE_OF_CONDUCT.md) oxuyun. Dəyişikliklər [CHANGELOG.md](../CHANGELOG.md) faylında sadalanıb.

## <a name="security"></a>Təhlükəsizlik

Zəif yer tapsanız, zəhmət olmasa, bunu gizli şəkildə bildirin. Bax: [SECURITY.md](../SECURITY.md).

## <a name="license"></a>Lisenziya

MIT. Bax: [LICENSE](../LICENSE). Proqramların yığıldığı Go modullarının lisenziyası [NOTICE](../NOTICE) faylındadır.
