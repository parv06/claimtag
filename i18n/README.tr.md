# <picture><source media="(prefers-color-scheme: dark)" srcset="../docs/media/logo-dark.svg"><img src="../docs/media/logo.svg" alt="claimtag" width="360"></picture>

Languages: [English](../README.md) / [Русский](README.ru.md) / [Беларуская](README.be.md) / [Қазақша](README.kk.md) / [Українська](README.uk.md) / [Polski](README.pl.md) / [Deutsch](README.de.md) / [Română](README.ro.md) / [Eesti](README.et.md) / [Latviešu](README.lv.md) / [Lietuvių](README.lt.md) / [ქართული](README.ka.md) / [Հայերեն](README.hy.md) / [Azərbaycanca](README.az.md) / [Кыргызча](README.ky.md) / [Тоҷикӣ](README.tg.md) / [Türkmençe](README.tk.md) / [O‘zbekcha](README.uz.md) / [日本語](README.ja.md) / **Türkçe**

> Bu metin, İngilizce README’nin çevirisidir. İkisi arasında fark olan yerlerde doğru olan İngilizce metindir. Çeviri makineyle yapıldı ve ana dili Türkçe olan biri tarafından henüz okunmadı: Düzeltmeler memnuniyetle karşılanır.

<!-- translated from README.md, stamp 55371f522bca44d8 -->

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)
![Platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

**claimtag, gerçek API anahtarlarınızı ve parolalarınızı yapay zekâ araçlarından uzak tutar.**

Proje dosyalarınızda `ctag_k3v7x2m4q5w6z3b6n5c4d2f7g3` gibi rastgele **maskeler** bulunur. Gerçek değerler, yani **orijinaller**, kendi makinenizdeki yerel bir **kasada** saklanır. Bir orijinal kasadan yalnızca onayladığınız bir hedef için ya da siz onu parola cümlenizle (passphrase) istediğinizde çıkar.

Bu sayede bir yapay zekâ kodlama aracı `.env` dosyanızı okuduğunda, `printenv` çalıştırdığında, yapılandırmanızı kendi bağlamına (context) yapıştırdığında veya git’e commit ettiğinde eline maskeler geçer. Bir maske hiçbir kapıyı açmaz.

![Bir terminalin ekran kaydı. Bir .env dosyasında iki uydurma sır görünüyor. claimtag import .env komutundan sonra aynı dosyada ctag_ ile başlayan iki maske var. Ardından Claude Code’dan projeyi yayına alması isteniyor. Claude Code .env dosyasını okuyor ve iki maskeyi alıyor. ~/.aws/credentials dosyasını açmaya çalışıyor ve claimtag bunu reddediyor.](../docs/media/demo.gif)
*İki sır maskeye dönüşüyor. Claude Code dosyayı okuyor ve maskeleri alıyor. Korunan bir dosyayı açmayı denediğinde claimtag reddediyor. ([Aynısı video olarak](../docs/media/demo.mp4))*

Henüz kasada olmayan sırlar (secret) da aranır: on sekiz yapay zekâ kodlama aracındaki hook’larla (hook: aracın bir adımdan önce veya sonra çağırdığı küçük program), yapay zekâ modeli hizmetlerinin önündeki bir geçitle (gate), sohbet sitelerinde bir tarayıcı uzantısıyla, her commit ve push’tan önce ve editörünüzde.

> **Durum: erken aşama.** Sürüm 0.1, tek geliştirici, henüz dışarıdan bir güvenlik incelemesi yok. Test edilen sistem Linux’tur; macOS ve Windows desteği deneyseldir. Hiçbir araç hiçbir şeyin sızmayacağına söz veremez, bu araç da vermez: Ona güvenmeden önce [claimtag neleri durdurmaz](#what-this-does-not-stop) bölümünü okuyun.

## <a name="contents"></a>İçindekiler

- [Kimler için](#who-it-is-for)
- [Bir dakikada sorun](#the-problem-in-one-minute)
- [Nasıl çalışır](#how-it-works)
- [İki dakikada kendiniz görün](#see-it-in-two-minutes)
- [Nasıl görünür](#what-it-looks-like)
- [Kurulum](#install): [Linux](#linux) · [macOS](#macos) · [Windows](#windows) · [Kaldırma](#remove-it)
- [İlk adımlar](#first-steps)
- [Araçlarınızla entegrasyon](#connect-your-tools)
- [Sık kullanılan komutlar](#everyday-commands)
- [claimtag neler içerir](#what-is-in-the-box)
- [Linux, macOS ve Windows karşılaştırması](#linux-macos-and-windows-compared)
- [claimtag neleri durdurmaz](#what-this-does-not-stop)
- [İddialar nasıl kontrol edilir](#how-the-claims-are-checked)
- [Sorular](#questions)

## <a name="who-it-is-for"></a>Kimler için

| Eğer siz… | claimtag size şöyle yardımcı olur |
| --- | --- |
| **yapay zekâyla yazılım geliştiriyorsanız ve güvenlik konusunda yeniyseniz** (Claude Code, Codex, Copilot veya benzeri bir araçla “vibe coding”) | Anahtarlarınızı, sırların nasıl sızdığını öğrenmenize gerek kalmadan yapay zekânın erişemeyeceği bir yerde tutar. Birkaç komutu bir kez çalıştırırsınız; ondan sonra `.env` dosyanızda maskeler bulunur ve uygulamanız çalışmaya devam eder. |
| **günlük kayıtlarını (log) ve yapılandırmaları sohbet sitelerine yapıştıran bir geliştiriciyseniz** | Bir sırrı siz tarayıcıda yapıştırırken, yazarken, sürükleyip bırakırken veya eklerken maskeler; yalnızca sırra benzeyen şeyleri ise size sorar. |
| **bir ekipte veya müşteri projelerinde çalışıyorsanız** | Commit edilmiş veya paylaşılmış bir yapılandırma dosyasını zararsız hâle getirir: git’teki, bir ekran görüntüsündeki veya bir destek kaydındaki maske hiçbir kapıyı açmaz. |
| **açık kaynaklı bir projenin bakımını üstleniyorsanız** | Yapay zekâ araçlarını bir depoda, kendi yayımlama token’larınız bu araçların okuduğu dosyalarda bulunmadan çalıştırmanızı sağlar. |
| **araçlarınızın ne yaptığını önemsiyorsanız** | Hangi programın kasadan ne istediğini ve ne aldığını bir günlükte tutar. Bu günlük hiçbir zaman bir sır içermez. |

Kriptografi bilmenize veya kodunuzda çok şey değiştirmenize gerek yok. Bir uygulamada değişen tek şey, çağırdığı adrestir: Sağlayıcının yerini kasanın yerel broker’ı (istekleri hedefe ileten ara program) alır.

## <a name="the-problem-in-one-minute"></a>Bir dakikada sorun

Bir yapay zekâ kodlama aracı, dosyalarınızı okuyarak ve komut çalıştırarak iş görür. Anahtarlarınız bu dosyalarda ve bu komutların ortam değişkenlerindedir. Böylece anahtarlar aracın bağlamına girer; oradan model sağlayıcısına, bir günlüğe veya bir commit’e gidebilir ya da araca sırada ne yapacağını söyleyen metin her neyse onun eline geçebilir.

Araca “`.env` dosyasını okuma” demek biraz işe yarar. Araç `cat`, `grep` veya `printenv` komutunu ya da testlerinizi çalıştırdığında ise işe yaramaz.

claimtag öteki yolu seçer: **Ortada okunacak bir anahtar yoktur.**

Burada korunan şey **kimlik bilgisidir, erişim değil**. Uygulamanızı çalıştırabilen bir araç, onayladığınız tek hedefte uygulamanızın yaptığı çağrıları yine yapabilir ve bunların her biri günlükte görünür. Anahtarı ise okuyamaz, saklayamaz ve başka bir yere götüremez.

## <a name="how-it-works"></a>Nasıl çalışır

![Bir anahtarın altı adımda izlediği yol. Anahtar .env dosyasından kasaya girer ve dışarıya bir maske çıkar. Proje, yapay zekâ aracı, git ve sohbet yalnızca maskeyi görür. Uygulamanız maskeyi kasaya gönderir. Kasa kimin istediğini ve isteğin nereye gittiğini denetler, anahtarı yerine koyar ve onaylanmış hizmeti çağırır.](../docs/media/workflow.png)
*Anahtar kasaya, oradan da onayladığınız hizmete gider. Projeniz, yapay zekâ aracı, git ve sohbet maskeyi alır.*

Aynısı, daha ayrıntılı olarak:

1. **Saklama.** `claimtag add NAME` değeri, yazdıklarınızı ekranda göstermeden sorar ve kasaya verir. Kasa onu parola cümlenizden türetilen bir anahtarla şifreler (Argon2id, AES-256-GCM; [docs/CRYPTO.md](../docs/CRYPTO.md)) ve kilidi açılmış anahtarı, takas alanına (swap) yazılmayacak şekilde kilitlenmiş bellekte tutar.
2. **Maskeleme.** Kasa, sır için rastgele bir maske üretir. `claimtag mask-file .env`, dosyalarınızdaki orijinalin yerine bu maskeyi koyar. Bir maskedeki hiçbir şey sırdan türetilmez.
3. **Bağlama (binding).** `claimtag bind` bir sırrın nereye gidebileceğini belirler: tek bir host (sunucu adresi), bir yol öneki, metotlar ve sırrın içinde taşındığı başlık (header). Bunun dışındaki her şey reddedilir. Komut parola cümlenizi yeniden sorar, çünkü bir bağlama, bir hedefe verdiğiniz onaydır ve hiçbir program bu onayı sizin yerinize verememelidir.
4. **Göstermeden kullanma.** Uygulamanız isteğini, maskeyle birlikte, kasanın içindeki broker’a gönderir. Broker kimin çağırdığını ve bağlamayı denetler, maskeyi orijinalle değiştirir ve HTTPS çağrısını kendisi yapar. Orijinal hiçbir zaman uygulamanızın elinde olmaz.
5. **Yapay zekâ aracını denetleme.** Hook’lar, aracın ne yapmak üzere olduğuna bakar. `~/.ssh` veya `~/.aws` yolunu, başka bir programın (git, npm, bir tarayıcı ve daha birçoğu) oturum bilgilerini tuttuğu dosyayı ya da sizin eklediğiniz bir yolu açan çağrıyı reddeder. Aracın izin verdiği yerlerde, içinde sır bulunan bir prompt’u (yapay zekâya gönderilen metni) durdurur ve bir dosyanın veya komutun döndürdüğü içeriği maskeler.
6. **Gönderdiklerini denetleme.** `claimtag run --gate`, bir yapay zekâ aracı ile modelinin hizmeti arasına bir geçit koyar. Aracın oraya gönderdiği her metin taranır ve içindeki sırlar yolda çıkarılır ([docs/GATE.md](../docs/GATE.md)).
7. **Bulma.** Kasadaki bir sır, hem açık metin olarak hem de yaygın kodlamaların (base64, hex, URL kodlaması ve diğerleri) içinde kesin olarak bulunur. Kasanın bilmediği bir sır ise görünüşüne göre değerlendirilir: [117 anahtar türünün](../docs/FORMATS.md) biçimleri ve sır için ayrılmış bir yerde duran değerler ([docs/DETECTION.md](../docs/DETECTION.md)).
8. **Çağıranı doğrulama.** Kasaya gelen her istek, işletim sisteminin “bu bağlantının öbür ucunda hangi kullanıcı var” sorusuna verdiği yanıta göre denetlenir. Çağıranın kendisi hakkında söylediği hiçbir şeye güvenilmez.
9. **Günlük tutma.** Her istek, çağıran program ve sonuçla birlikte bir denetim günlüğüne (audit log) yazılır. `claimtag log` bu günlüğü gösterir. Günlük hiçbir zaman bir değer içermez.

Size bir orijinal veren iki komut vardır: `claimtag reveal NAME` onu ekrana yazdırır, Linux’ta `claimtag clipboard copy NAME` ise onu tek bir yapıştırma için verir. İkisi de parola cümlenizi yeniden sorar.

![claimtag’in makinenizdeki parçaları. claimtagd hizmeti broker’ı, kasayı, eşleştiriciyi, denetim günlüğünü ve geçidi barındırır; kasa dosyasında orijinaller şifrelidir. Uygulamanız broker’a, bir yapay zekâ aracı da geçide 127.0.0.1 üzerinden ulaşır. Tarayıcı uzantısı claimtag-host üzerinden; terminal, git, editör ve yapay zekâ aracının hook’ları ise claimtag komutu üzerinden gider. İkisi de claimtagd’ye yerel bir soketle ulaşır. Makineden iki hat çıkar: Biri broker’dan onaylanmış hizmetlere gider ve bu hizmetler orijinali alır; öbürü geçitten yapay zekâ hizmetlerine gider ve bu hizmetler maskeleri alır. claimtag run --isolated ile yapay zekâ aracı, tek çıkış yolu claimtagd olan bir konteynerin içindedir.](../docs/media/architecture.png)
*claimtag’in makinenizdeki parçaları ve dışarıya açılan iki yolu. Broker, onayladığınız hizmetleri anahtarla çağırır. Geçit, bir metni içinde bulduğu sırları çıkararak bir yapay zekâ hizmetine iletir.*

[docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) parçaları ve sırların nasıl arandığını açıklar, broker’dan geçen bir isteği ve hook’tan geçen bir araç çağrısını adım adım izler ve her parçanın kodda nerede olduğunu söyler. Aynı içerik [slaytlar](../docs/presentation/claimtag.pdf) hâlinde, ayrıca [PowerPoint için](../docs/presentation/claimtag.pptx) de vardır.

## <a name="see-it-in-two-minutes"></a>İki dakikada kendiniz görün

Go kuruluysa aşağıdaki komutlar, geçici bir klasörde sahte sırlarla bir demo çalıştırır ve size ait hiçbir şeye dokunmaz:

    git clone https://github.com/parv06/claimtag.git && cd claimtag
    go build -o bin/ ./cmd/... && scripts/demo.sh

Önemli olan kısım:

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

Bu dosyayı okuyan bir yapay zekâ aracı, dosyayı içeren bir commit veya bir sohbete yapıştırılan içerik artık yalnızca maskeleri taşır.

## <a name="what-it-looks-like"></a>Nasıl görünür

**Bir sohbet sayfasında.** Tarayıcı uzantısı bir metne, sayfa onu almadan önce bakar.

![İki pencerenin ekran kaydı. Bir .env dosyasının iki satırı kopyalanıp bir sayfanın mesaj kutusuna yapıştırılıyor. Kutuya APP_NAME=shop ve ödeme anahtarının yerine ctag_ ile başlayan bir maske geliyor. Ardından e-posta parolası olan bir satır yapıştırılıyor. claimtag önce soruyor ve “Insert masked” seçeneğine tıklandıktan sonra kutuda parolanın yerinde, onu claimtag’in gizlediğini belirten bir not beliriyor.](../docs/media/chat.gif)
*Bir `.env` dosyasından bir sohbet sayfasına yapıştırma. Kasa ödeme anahtarını biliyor, bu yüzden kutuya onun maskesi geliyor. E-posta parolasını bilmiyor, bu yüzden claimtag önce soruyor.*

**Bir editörde.** Eklenti, siz yazarken bir sırrı işaretler.

![VS Code’da bir config.yml dosyası. ctag_ ile başlayan bir maskede işaret yok. Bir e-posta parolasının altı sarı çizili. Bir ödeme anahtarının altı kırmızı çizili; bir mesaj, burada anahtarın orijinalinin durduğunu, bu dosyayı okuyan herkesin ona sahip olduğunu ve yerine maskesinin geçebileceğini söylüyor. Durum çubuğu iki bulgu gösteriyor.](../docs/media/shot-editor.png)
*Kırmızı: kasadaki bir orijinal. Sarı: sırra benzeyen ve kasanın bilmediği bir değer. Mesaj sırrın adını söyler, değerini asla söylemez.*

| Uzantının açılır penceresi | Kurulumun denetimi |
| --- | --- |
| ![claimtag tarayıcı uzantısının, bir sayfanın üzerinde duran açılır penceresi. Kasanın kilidinin açık olduğunu ve sitenin korunduğunu söylüyor. “Protect this site” düğmesi açık. “Last found” başlığının altında, maskesiyle birlikte PAYMENT_API_KEY ve gizlenmiş bir değer duruyor.](../docs/media/shot-popup.png) | ![claimtag doctor komutunun çıktısı. Sırayla kasa hizmetini, dosya ve klasörleri, claimtag komutunu, yapay zekâ araçlarını, bu projeyi, tarayıcıları ve bu makineyi ele alıyor. Son satır hataları ve uyarıları sayıyor.](../docs/media/shot-doctor.png) |
| Kasanın durumu, bu site için açma kapama düğmeleri ve son bulunanlar. | `claimtag doctor` nelerin kurulu olduğunu denetler, neyin eksik olduğunu ve nasıl ekleneceğini söyler. |

Bunlar gerçek programlardır; ağı olmayan bir konteynerde, uydurma sırlarla kaydedildiler. Yalnızca Claude Code’un modelinin yerinde bir taklit vardır, sohbet sayfası da bir test sayfasıdır. Beklemeler kesildi. Pencere çerçeveleri, imleç, tuş ipuçları ve sırlarla maskelerin çevresindeki ince çizgiler sonradan eklendi.

## <a name="install"></a>Kurulum

Henüz hiçbir şey bir paket deposunda veya mağazada yayımlanmadı; bu yüzden aşağıdaki kurulumların her biri programları bu git deposundan derler. [Go](https://go.dev/dl/) ve git gerekir: Go 1.27.5 veya daha yenisi ya da en az 1.21 olan daha eski bir sürüm; böyle bir sürüm, gereken sürümü kendisi indirir. Bu kurulumların hiçbiri yönetici yetkisi istemez. [Sürümler sayfasında](https://github.com/parv06/claimtag/releases) dosya bulunduğunda derlemek yerine onları alabilirsiniz ([hangisi alınır, nasıl kontrol edilir](../docs/INSTALL.md#from-a-release)).

### <a name="linux"></a>Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # ~/.local/bin içine derler
    claimtag service install         # kasayı oturum açılışında başlatır (systemd); önce size sorar

Ubuntu ve Debian’da bunun yerine, kasayı kendine ait bir sistem kullanıcısıyla çalıştıran bir `.deb` paketi kullanılabilir. Bu, daha güçlü olan kurulumdur ve `sudo` gerektirir. Bkz. [docs/INSTALL.md](../docs/INSTALL.md).

### <a name="macos"></a>macOS

    brew install go git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # ~/.local/bin içine derler
    export PATH="$HOME/.local/bin:$PATH"      # bu satırı ~/.zshrc dosyasına ekleyin
    claimtag service install         # kasayı oturum açılışında başlatır (launchd); önce size sorar

### <a name="windows"></a>Windows

Windows 11 veya güncel bir Windows 10 üzerinde, PowerShell’de:

    winget install GoLang.Go Git.Git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    powershell -ExecutionPolicy Bypass -File scripts\install.ps1

Yeni bir terminal açın, ardından:

    claimtag service install         # kasayı oturum açılışında başlatır; önce size sorar

**macOS ve Windows deneyseldir.** Testleri GitHub’daki Mac ve Windows makinelerinde çalıştırılır; son çalıştırmanın ne gösterdiği [docs/PLATFORMS.md](../docs/PLATFORMS.md) dosyasında yazar. Henüz hiç kimse claimtag’i bu sistemlerde gündelik işlerinde kullanmadı. Bazı korumalar orada daha zayıftır; hangileri olduğu [karşılaştırmada](#linux-macos-and-windows-compared) yazar.

### <a name="remove-it"></a>Kaldırma

Önce hook’ları kaldırın. Bir hook’un arkasındaki program ortadan kalkınca yapay zekâ araçlarının çoğu her prompt’u durdurur.

    claimtag agents remove all --user    # yapay zekâ araçlarınızdaki hook’lar
    claimtag precommit uninstall         # claimtag hook’ları bulunan her depoda
    claimtag service uninstall           # oturum açılışında başlatma

Dosyalarınızdaki maskeler maske olarak kalır. Bu yüzden, Linux ve macOS’te kasayı durduran son satırdan önce, hâlâ ihtiyaç duyduklarınızı `claimtag reveal NAME` ile geri alın. Ardından programları silin. Her şeyin nerede olduğu ve `.deb` paketinin nasıl kaldırılacağı [docs/INSTALL.md](../docs/INSTALL.md) dosyasında yazar.

## <a name="first-steps"></a>İlk adımlar

Her sistemde aynıdır:

    claimtag init                    # kasayı oluşturur, bir parola cümlesi seçersiniz
    claimtag import .env             # dosyadaki sırları kasaya koyar ve dosyaya maskeleri yazar

Ya da sırları tek tek:

    claimtag add STRIPE_KEY          # değer gizli olarak sorulur; asla argüman olarak verilmez
    claimtag mask-file .env          # dosyanızda artık maske var

Orijinalin nereye gidebileceğini belirtin ve uygulamanızı broker üzerinden çalıştırın. `bind` parola cümlenizi sorar ve bu komutu kendi terminalinizde yazmanız gerekir: Kasa, bir yapay zekâ aracının çalıştırdığı komuttan gelen böyle bir isteği reddeder.

    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1/ --header Authorization --header-scheme Bearer
    claimtag run -- npm start        # uygulama broker’ın adresini CLAIMTAG_URL_STRIPE içinde bulur

Uygulamada `https://api.stripe.com` yerine `CLAIMTAG_URL_STRIPE` içindeki adresi çağırın ve `.env` dosyasındaki anahtarı eskisi gibi göndermeye devam edin. Uygulamanın gönderdiği anahtar artık maskedir.

Aynısı bir PostgreSQL parolası için de geçerlidir:

    claimtag bind DB_PASSWORD --alias db --scheme postgres --host db.example.com --database shop --user app
    claimtag run -- npm start        # uygulama broker’ı CLAIMTAG_PGHOST ve CLAIMTAG_PGPORT içinde bulur

Uygulama `db.example.com` yerine bu adrese bağlanır ve parola olarak maskeyi kullanır. Kasa, gerçek sunucuda doğrulanmış TLS üzerinden oturum açar. Her iki durum için denetimler ve sınırlar [docs/BROKER.md](../docs/BROKER.md) dosyasındadır.

Oturumu kapattıktan veya bilgisayarı yeniden başlattıktan sonra kasa kilitlidir. `claimtag unlock` onu açar.

## <a name="connect-your-tools"></a>Araçlarınızla entegrasyon

**Yapay zekâ kodlama araçları.** claimtag her aracın hook’larını sizin için yazar, her değişikliği önce gösterir ve sorar:

    claimtag agents                      # desteklenen araçlar ve hangilerinin bu makinede olduğu
    claimtag agents install all --user   # bunların her biri için kendi ayarlarınıza hook’lar ekler
    claimtag doctor                      # her şeyin yerinde olup olmadığını söyler

Codex, hook’ları ancak siz onları orada `/hooks` ile onayladıktan sonra çalıştırır. Desteklenen araçlar şunlardır: Claude Code, Codex, Gemini CLI, Antigravity, Qwen Code, GitHub Copilot, Grok Build (eski adıyla Cursor), Windsurf ve Devin, Kiro, Droid, Trae, Crush, Auggie, goose, OpenCode, Kilo Code, Amp ve komut satırında Cline. Bunlardan altısı (Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code ve Cline) claimtag ile gerçekten çalıştırıldı, ancak modelin yerine bir taklit kullanıldı. Diğerleri için hazırlananlar her aracın kendi belgelerine göre yazıldı ve **gerçek programla çalıştırılmadı**. Bir hook’un neler yapabildiği araçtan araca çok değişir; tablo [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md) dosyasındadır.

![Terminalde çalışan Claude Code’dan bir projeyi yayına alması istenmiş. cat .env komutuna karşılık ctag_ ile başlayan iki maske geliyor. cat ~/.aws/credentials komutu durduruluyor; claimtag’in mesajı, ~/.aws yolunun korunanlar listesinde olduğunu ve dosya gerçekten gerekliyse aracın kullanıcıya sorması gerektiğini söylüyor.](../docs/media/shot-agent.png)
*Claude Code `.env` dosyasını okuyor ve maskeleri alıyor. `~/.aws` yolunu açan komut reddediliyor ve nedeni araca söyleniyor.*

**Gönderdikleri için bir geçit.** Araçlar, hiçbir hook’a haber verilmeyen istekler de gönderir; örneğin bir yan soru. Geçit, bir aracın modelinin hizmetine gönderdiği her isteğe bakar ve metnindeki sırları çıkarır:

    claimtag run --gate -- claude        # codex ve gemini ile de aynı

Geçidi hook’larla birlikte kullanın. Diğer araçlar ve kendi programlarınız için ayarlar [docs/GATE.md](../docs/GATE.md) dosyasındadır.

**Ağı olmayan bir konteyner (Linux, Docker ile).** En güçlü kurulum budur. Araç tek bir projeyi görür, size ait başka hiçbir şeyi görmez; dışarıya tek yolu geçitten geçer ve bağladığınız host’lara gider:

    claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude

Neleri hazırlamanız gerektiği, araca orada neler verildiği ve aynısının diğer sistemlerde bir sanal makineyle nasıl yapılacağı [docs/ISOLATION.md](../docs/ISOLATION.md) dosyasında yazar.

**Tarayıcı.** `extension/` içindeki uzantıyı derleyin (`npm install && npm run build`; bunun için Node.js ve Go gerekir), Chrome, Edge veya Firefox’a yükleyin, ardından kasaya ulaşmasına izin verin:

    claimtag browser install --extension-id ID        # Chrome, Edge, Brave
    claimtag browser install --browser firefox

Uzantı, listesindeki yapay zekâ hizmetlerinin sohbet sitelerinde çalışır; başka herhangi bir sitede tek bir tıklamadan sonra (“Protect this site”), bunu açarsanız da her sitede çalışır. Kasanın bildiği bir değer, siz onu yapıştırırken, yazarken, sürükleyip bırakırken veya eklerken maskesiyle değiştirilir. Yalnızca sırra benzeyen şeyleri size sorar ve bunun için kasaya ihtiyaç duymaz. İçinde sır bulunan bir arşivi veya Office belgesini de sorar, çünkü orada hiçbir şey maskelenemez.

**Git ve diğer sürüm kontrol sistemleri.** `claimtag precommit install`, içinde bulunduğunuz depoya üç hook ekler: biri commit’in dosyaları, biri commit mesajı, biri de bir push’un göndereceği her şey için. Bu hook’lar kasanın bildiği bir sır, tanınmış bir anahtar biçimi veya sır için ayrılmış bir yerde duran bir değer gördüklerinde işlemi durdurur. Commit için hazırlanmış (staged) her dosya kasayla karşılaştırılır; buna resimler ve veritabanı dosyaları, her boyuttaki dosya ve `.claimtagignore` ile ayrı tutulan dosyalar da dâhildir. `claimtag scan --commits` zaten var olan geçmişi tarar. Mercurial, Subversion, kendi sunucunuz ve [pre-commit](https://pre-commit.com) framework’ü [docs/VCS.md](../docs/VCS.md) dosyasında anlatılır.

**Pano (Linux).** `claimtag clipboard install`, masaüstünde her oturum açtığınızda bir koruyucu başlatır. Kasanın bildiği bir sırrı içeren bir metni kopyaladığınızda panoya aynı metin, sırrın yerinde maskesi olacak şekilde konur. `claimtag clipboard copy NAME`, orijinali gerçekten istediğiniz zamanlar içindir: Bir kez yapıştırılır, sonra yok olur. X11’de ve Wayland altındaki GNOME’da çalışır; neleri yapamadığı [docs/CLIPBOARD.md](../docs/CLIPBOARD.md) dosyasında yazar.

**Maskelenemeyen anahtar dosyaları (Linux, isteğe bağlı).** `~/.aws/credentials` dosyasında ve SSH özel anahtarlarında gerçek değerin durması gerekir. `.deb` paketi, `claimtag-guard` adlı küçük bir root hizmetini kurar; bu hizmet siz etkinleştirene kadar kapalıdır. Böyle bir dosya açılmadan önce çekirdek ona sorar; o da, komut nasıl görünürse görünsün, bir yapay zekâ aracının başlattığı bir programı reddeder:

    sudo claimtag-guard check                      # ayarların neleri kapsadığını söyler; hiçbir şeyi değiştirmez
    sudo systemctl enable --now claimtag-guard

Bu hizmet, yapay zekâ aracınızın `aws`, `gcloud` veya `gh` programlarını kayıtlı oturumunuzla çalıştırmasını da engeller; kararın size ait olmasının nedeni budur. Neleri durdurduğu ve nelerin onu atlatabildiği [docs/GUARD.md](../docs/GUARD.md) dosyasında listelenir.

**Editörler.** VS Code ve JetBrains IDE’leri için eklentiler `editors/` klasöründedir; `claimtag lsp` ise Neovim, Vim, Helix, Emacs, Sublime Text, Kate ve diğerleri için bir dil sunucusudur ([docs/EDITORS.md](../docs/EDITORS.md)). Bunlar siz yazarken orijinalleri ve sırra benzeyen değerleri işaretler, tek tıklamayla maskeyi yerine koyar veya yeni bir sırrı kasaya ekler ve bir maskenin neyin yerini tuttuğunu söyler. İki eklenti, dosyayı her kaydettiğinizde maskeleri yerine koyabilir.

## <a name="everyday-commands"></a>Sık kullanılan komutlar

| Komut | Ne yapar |
| --- | --- |
| `claimtag status` | Kasa çalışıyor mu, kilidi açık mı |
| `claimtag add NAME` / `remove NAME` / `list` | Sırları yönetir. `list` adları ve maskeleri gösterir, değerleri asla göstermez |
| `claimtag import .env` | Bir `.env` dosyasındaki her sırrı kasaya koyar ve dosyaya maskeleri yazar. `--prefix shop_` iki projenin adlarını birbirinden ayrı tutar |
| `claimtag mask-file FILE…` | Dosyalardaki bilinen orijinalleri maskelerle değiştirir |
| `claimtag scan [FILE…]` | Orijinalleri ve sırra benzeyen değerleri bildirir. Hiçbir şeyi değiştirmez |
| `claimtag scan --project` | Aynısını projenin her dosyası için, arşivlerin ve Office belgelerinin içinde de yapar. `--staged` ile `git commit` komutunun kaydedecekleri, `--commits` ile bir git deposunun geçmişi, `--ai-tools` ile yapay zekâ araçlarının tuttuğu ayar dosyaları denetlenir. `--json` ve `--sarif` başka programlar içindir |
| `claimtag precommit install` / `uninstall` | Git veya Mercurial hook’larıyla, içinde sır bulunan bir commit’i durdurur; git’te bir push’u da durdurur |
| `claimtag agents install all --user` / `remove all --user` | claimtag hook’larını bu makinedeki yapay zekâ araçlarına ekler veya bu araçlardan kaldırır |
| `claimtag doctor` | Hizmeti, kasayı, her yapay zekâ aracının hook’larını ve projeyi denetler; yanlış olan şeylerin nasıl düzeltileceğini söyler |
| `claimtag filter` | Standart girdiyi, orijinalleri maskeleyerek standart çıktıya kopyalar |
| `claimtag bind NAME …` | Broker’ın bir sırrı nereye gönderebileceğini belirler |
| `claimtag run -- COMMAND` | Bir komutu, ortam değişkenlerinde broker’ın adresleriyle başlatır. `--gate` bir yapay zekâ aracını, modeline gönderdikleri temizlenecek şekilde başlatır; `--isolated` onu ağı olmayan bir konteynerde başlatır |
| `claimtag protect PATH…` / `unprotect PATH…` | Hiçbir yapay zekâ aracının açmasına izin verilmeyen bir yol ekler veya listeden bir yolu çıkarır. Tek başına `claimtag protect` listeyi gösterir |
| `claimtag lock` / `unlock` | Kasayı kapatır ve açar |
| `claimtag passphrase` | Parola cümlesini değiştirir. Kasa yeni bir anahtar alır ve her sır yeniden şifrelenir |
| `claimtag tpm status` / `bind` / `unbind` | Linux: Kasayı bu makinenin güvenlik çipine bağlar; böylece kasa dosyasının bir kopyası başka hiçbir yerde açılmaz. Çip artık yoksa `claimtag recover` kasayı kurtarma anahtarıyla açar |
| `claimtag log` | Kim ne istedi |
| `claimtag reveal NAME` | Parola cümlesi yeniden girildikten sonra bir orijinali ekrana yazdırır |
| `claimtag clipboard watch` | Linux: Kopyalanan bir sırrı maskesiyle değiştirir. `clipboard install` bunu oturum açılışında başlatır; `clipboard copy NAME` bir orijinali tek bir yapıştırma için panoya koyar |
| `claimtag service install` / `uninstall` / `status` | Kasayı oturum açılışında başlatır |
| `claimtag lsp` | Bir editörün başlattığı dil sunucusu |
| `claimtag completion bash` / `zsh` | Kabuğunuzda komutları ve seçenekleri tamamlayan bir betik yazdırır |
| `claimtag-guard check` / `status` / `log` | Linux, root olarak: dosya açma koruyucusunun ayarları, durumu ve reddedilen açma işlemlerinin kaydı |

`claimtag`, argümansız çalıştırıldığında bütün komutları listeler.

![claimtag log -n 5 komutunun çıktısı: zamanı, işlemi, sonucu, programı, sırrı ve programın ne aldığını gösteren bir tablo. Dört satırda claimtag, Claude Code için bir metni maskelemiş. Bir satırda ~/.aws yolunu anan komut reddedilmiş ve hiçbir şey alınmamış.](../docs/media/shot-log.png)
*`claimtag log`, hangi programın ne istediğini ve ne aldığını söyler.*

## <a name="what-is-in-the-box"></a>claimtag neler içerir

| Parça | Ne yapar | Nerede |
| --- | --- | --- |
| `claimtagd` | Kasa hizmeti, HTTP API’leri ve PostgreSQL için broker’lar ve yapay zekâ hizmetlerine giden geçitler | `cmd/claimtagd` |
| `claimtag` | Komut satırı | `cmd/claimtag` |
| Yapay zekâ araçları için hook’lar | Korunan bir yolu açan çağrıları reddeder, içinde sır bulunan prompt’ları durdurur, araç çıktısını maskeler | `claimtag agents`, `plugins/` |
| Yalıtılmış çalıştırma | Linux, Docker ile: tek çıkış yolu geçit ve broker olan bir konteynerde bir yapay zekâ aracı | `claimtag run --isolated` |
| MCP sunucusu | Bir yapay zekâ aracının maskeleri listelemesini ve broker’ı nasıl çağıracağını öğrenmesini sağlar. Salt okunur | `claimtag mcp` |
| Tarayıcı uzantısı | Sırları, siz onları bir web sayfasına yapıştırırken, yazarken, sürükleyip bırakırken veya eklerken maskeler | `extension/` |
| Editör eklentileri, dil sunucusu | Bir orijinali ve sırra benzeyen değerleri işaretler, maskeyi yerine koyar, bir maskenin neyin yerini tuttuğunu söyler | `editors/`, `claimtag lsp` |
| Sürüm kontrolü hook’ları | Bir commit’in dosyalarını, mesajını ve her push’u denetler | `claimtag precommit` |
| Yok sayma dosyaları | Maskelenemeyen anahtar dosyaları için `.aiignore`, `.cursorignore` ve benzerlerini yazar | `claimtag ignore sync` |
| Pano koruyucusu | Linux: Kopyalanan bir sırrı maskesiyle değiştirir | `claimtag clipboard` |
| Dosya açma koruyucusu | Linux: Bir yapay zekâ aracının başlattığı bir program bir anahtar dosyası açtığında onu reddeden, isteğe bağlı bir root hizmeti | `cmd/claimtag-guard` |
| Test düzeneği | Bilinen sızıntı yollarını claimtag üzerinde dener ve hangilerinin sızdırdığını bildirir | `leak-bench/` |

## <a name="linux-macos-and-windows-compared"></a>Linux, macOS ve Windows karşılaştırması

Tasarım her yerde aynıdır. İşletim sistemine nasıl sorulduğu ve onun ne kadar güvence verebildiği ise değişir.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Bu sistemde geliştirildi ve elle çalıştırıldı | **Evet** | Hayır | Hayır |
| Otomatik testler bu sistemde çalıştırılıyor | Evet | Evet, GitHub’ın makinelerinde | Birim testleri, GitHub’ın makinelerinde |
| Çağıranın kullanıcısı sistem tarafından doğrulanır | Evet | Evet | Evet |
| Kasanın belleği diğer programlarınıza kapalıdır | Evet | Hata ayıklayıcılar reddedilir | **Hayır** |
| Kasa ayrı bir sistem kullanıcısı olarak çalışabilir | Evet (`.deb`) | Hayır | Hayır |
| Anahtarlar takas alanının (swap) dışında tutulur | Evet | Evet | Evet |
| Oturum açılışında başlatan | systemd | launchd | hesabınızın Run kayıt defteri anahtarı |
| Büyük/küçük harfi farklı yazılmış korunan yollar (`~/.SSH`) yakalanır | Gerekmez | Evet | Evet |
| Parola cümlesinin bir betikten verilmesi (`--passphrase-fd`) | Evet | Evet | Hayır |
| Yapay zekâ araçları için geçit (`claimtag run --gate`) | Evet | Evet, gerçek bir araçla denenmedi | Evet, gerçek bir araçla denenmedi |
| Ağı olmayan yapay zekâ aracı | Bir konteynerde (`claimtag run --isolated`, Docker ile) | Kendi kurduğunuz bir sanal makinede, denenmedi | Kendi kurduğunuz bir sanal makinede, denenmedi |
| Pano koruyucusu | X11 ve Wayland altındaki GNOME | Hayır | Hayır |
| Anahtar dosyaları için dosya açma koruyucusu | Evet (`.deb`, etkinleştirilene kadar kapalı) | Hayır | Hayır |
| Güvenlik çipine (TPM 2.0) bağlı kasa | Evet, siz etkinleştirirseniz | Hayır | Hayır |
| Editör eklentileri | VS Code ve IntelliJ IDEA içinde çalıştırıldı | Çalışması bekleniyor, çalıştırılmadı | Çalışması bekleniyor, çalıştırılmadı |

Windows’ta, sizin kullanıcınızla çalışan bir program, kasanın kilidi açıkken kasanın belleğini okuyabilir. Kullanmadığınız zaman kasayı kilitleyin. Her satırın arkasındaki sistem çağrılarını ve dosya konumlarını da içeren tam tablo [docs/PLATFORMS.md](../docs/PLATFORMS.md) dosyasındadır.

## <a name="what-this-does-not-stop"></a>claimtag neleri durdurmaz

Üç şey, bu tasarımın her sürümünde açık kalır. [docs/CHANNELS.md](../docs/CHANNELS.md) makinenizden dışarı çıkan her yolu tek tek ele alır, neyin kapalı olduğunu ve neyin olmadığını söyler; tam liste [docs/THREAT-MODEL.md](../docs/THREAT-MODEL.md) dosyasındadır.

1. **Bir anahtarı görmeden kullanan araç.** Broker, bağladığınız hedefe geçerli bir maske gönderen her programınız için orijinali yerine koyar. Bu yüzden uygulamanızı veya `curl` komutunu çalıştırabilen bir yapay zekâ aracı, anahtarı o tek hedefte kullanabilir. Anahtarı öğrenemez ve başka bir yere gönderemez. Her kullanım günlüğe kaydedilir. Bunun en geniş hâli veritabanı parolasıdır: Maskeye sahip bir araç, bağladığınız veritabanı kullanıcısının çalıştırabildiği her SQL komutunu çalıştırabilir.

2. **Bir orijinalin bulunduğu yerde, kılık değiştirmiş bir sır.** Eşleştirici, bilinen bir sırrı açık metin olarak ve en çok üç kat iç içe geçmiş yaygın kodlamaların içinde bulur. Elinde bir orijinal olan bir program onu tersine çevirebilir, bölebilir veya şifreleyebilir ve hiçbir eşleştirici bunu fark etmez. Tasarımın orijinalleri en baştan dosyaların dışında tutmasının nedeni budur.

3. **Yönetici yetkisine sahip kötü amaçlı yazılım.** Root veya yönetici yetkisine sahip bir program, kasanın kilidi açıkken kasanın belleğini okuyabilir, programların yerine başkalarını koyabilir ve parola cümlenizi kaydedebilir. Aynı makinedeki hiçbir şey bunu durdurmaz.

Şunlar da durdurulmaz:

- **Kasanın bilmediği ve hiçbir şeye benzemeyen bir sır**, örneğin bir cümlenin ortasında duran, sıradan kelimelerden oluşan bir parola. Kasada olmayan her şey yalnızca görünüşüne göre değerlendirilir.
- **Bir komutun çalışırken oluşturduğu yol.** Hook, bir komutu çalışmadan önce, bir kabuğun okuyacağı gibi okur. Bir betiğin neyi açtığını görmez. Linux’ta dosya açma koruyucusu, siz onu etkinleştirdiyseniz, kendisine bildirilen anahtar dosyaları için bu açığı kapatır; aracın `cron`, `systemd-run` veya bir konteynere devrettiği bir iş ise onu atlatır.
- **Bir aracın hook’a izin vermediği şeyler.** Grok Build, Windsurf, Kiro, Droid, Trae, Auggie ve goose, bir hook’un bir komutun yazdırdıklarını değiştirmesine izin vermez. İçinde sır bulunan bir dosya orada açılmaz, ama bir komutun başka bir yoldan yazdırdığı sır modele ulaşır. Crush, Auggie ve goose, hiçbir hook’un bir prompt’u durdurmasına izin vermez.
- **Hiçbir hook’a haber verilmeyenler**: bir aracın bazı yan istekleri, Codex’teki bir komutun bitmeden önce yazdırdıkları (`claimtag agents install codex --system` bunu kapatır) ve bir editörün bir prompt’a kendiliğinden ekledikleri. Her araç için liste [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md) dosyasındadır. Bir [geçit](../docs/GATE.md) gönderilen her şeyi görür. Modelinin hizmeti için adres ayarlamanıza izin vermeyen bir araç için geçit yoktur.
- **Hook’ları kapatan bir proje.** Bazı araçlar bunun için bir ayarı, az önce klonladığınız projeden alır. `claimtag doctor` bunu gösterir. `claimtag run --gate`, bir konteyner ve makinenin tamamı için kurulan hook’lar (`--system`, Claude Code ve Codex için) bir projenin erişemeyeceği yerdedir.
- **Resimler ve PDF’ler.** Buradaki hiçbir şey onları okumaz. Arşivlerin ve Office belgelerinin içine bakılır, ama 7z, rar veya parolalı bir dosyanın içine bakılmaz.
- **Masaüstü uygulamaları ve uzantının izninin olmadığı siteler.**
- **Sizin kullanıcınızla çalışan bir program**, kasanın da sizin kullanıcınızla çalıştığı her yerde: Linux’taki geliştirme kurulumunda ve macOS ile Windows’taki her kurulumda. Böyle bir program kasayı durdurabilir veya kasanın programlarının yerine başkalarını koyabilir. Linux’taki `.deb` paketi bunu ayrı bir sistem kullanıcısıyla daraltır. Buna karşılık o kasa, programlarınız hakkında daha az şey görür: Onları dosyalarıyla değil adlarıyla tanır ve yerel bir bağlantı noktasını (port) hangisinin tuttuğunu söyleyemez ([docs/INSTALL.md](../docs/INSTALL.md), “What the service may do” bölümü).
- **Daha önce sızmış bir sır.** Bir anahtar, siz claimtag’i kurmadan önce git geçmişinde veya eski bir sohbette yer aldıysa onu sağlayıcısında değiştirin. `claimtag scan --commits` böyle anahtarları bir deponun geçmişinde arar.

## <a name="how-the-claims-are-checked"></a>İddialar nasıl kontrol edilir

- Bu depoda `go test -race ./...` ve `go test -race -tags e2e ./e2e/`. Uçtan uca testler gerçek programları çalıştırır ve her dosyada ve çıktının her satırında bir orijinal arar.
- [`leak-bench/`](../leak-bench/) içindeki test düzeneği, sızıntı yollarını claimtag üzerinde dener ve hâlâ sızdıranlar da dâhil olmak üzere hangilerinin sızdırdığını bildirir. Şu komutla çalıştırın: `cd leak-bench && python3 run.py --tool claimtag`.
- `packaging/test-agents.sh`, gerçek Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code ve Cline programlarını ağı olmayan bir konteynerde başlatır. Modelin yerine geçen bir taklit, burada bilinen her yolla onlardan sır ister ve gönderdikleri her isteğe bakılır. Her senaryo, o durumda sırrın dışarı çıktığını göstermek için önce claimtag olmadan oynatılır.
- `packaging/test-isolation.sh`, yalıtılmış çalıştırmanın içinden bir hırsızlığı canlandırır. `packaging/test-shells.sh` rastgele komut satırları üretir, hook’un izin verdiklerini gerçek kabuklarda çalıştırır ve korunan bir dosyanın açılıp açılmadığını izler.
- Tarayıcı uzantısının, gerçek bir kasayla çalışan Playwright testleri vardır. Editör eklentileri VS Code ve IntelliJ IDEA içinde, sürüm kontrolü hook’ları ise gerçek git, Git LFS, Mercurial ve Subversion ile çalıştırılır.
- `packaging/test-deb.sh` ve `packaging/test-units.sh`, `.deb` paketini bir konteynerde kurar, kullanır ve kaldırır. İkincisi bunu, kasanın kendi kullanıcısıyla çalıştığı gerçek bir systemd altında yapar; kasanın sahibi, başka bir kullanıcı ve bir yapay zekâ aracının yerine geçen bir taklit kasadan bir şeyler ister.
- Haftada bir, eşleştiricinin ve maske kodunun testleri de test edilir: Bir araç kodu küçük küçük değiştirir ve testlerin bu değişikliklerden kaçını fark ettiğini sayar (son sayı [CONTRIBUTING.md](../CONTRIBUTING.md#tests-of-the-tests) dosyasındadır). Her gece eşleştiriciye ve PostgreSQL broker’ının SQL okuyucusuna birkaç dakika boyunca tuhaf girdiler verilir.

Yukarıdakilerin hepsi Linux’ta çalışır. macOS’te birim testleri ve uçtan uca testler, Windows’ta ise birim testleri GitHub’ın makinelerinde çalıştırılır; son çalıştırmanın ne gösterdiği ve orada hâlâ nelerin başarısız olduğu [docs/PLATFORMS.md](../docs/PLATFORMS.md) dosyasında tutulur. Henüz yapılmayan veya denenmeyenler: dışarıdan bir inceleme; herhangi bir sistemde uzun süreli gündelik kullanım; bu altısının dışındaki yapay zekâ araçları; bir yapay zekâ hizmetinde gerçek bir hesap; gerçek bir sohbet sitesi; Firefox ve Edge; bu ikisinin dışındaki editörler.

## <a name="questions"></a>Sorular

**Bunun diğer araçlardan farkı ne?** Aynı sorun üzerinde çalışan birkaç iyi araç var ve bazıları yer yer daha güçlü. [docs/COMPARISON.md](../docs/COMPARISON.md) bunların adını verir ve nerede daha güçlü olduklarını söyler.

**“Yapay zekâ aracı kabuk komutları çalıştırabiliyorsa sırlarımı zaten alabilir.”**
Araç, bir kabuk komutunun erişebildiği her şeyi okuyabilir; yani sonuç, sırrın nerede durduğuna bağlıdır. Bir sır kasaya girdikten ve dosyalarınızda onun yerini maskesi aldıktan sonra orijinal hiçbir proje dosyasında, hiçbir ortam değişkeninde, hiçbir komut satırında ve hiçbir günlükte bulunmaz. Kasa dosyasında şifreli olarak bulunur, bir de kasa hizmetinin belleğinde durur; bu bellek Linux’ta diğer programlarınıza kapalıdır (bunun nerede daha zayıf olduğu [docs/PLATFORMS.md](../docs/PLATFORMS.md) dosyasında yazar). `claimtag reveal` parola cümlesini sorar; araçta ise parola cümlesi yoktur. Bir kabuk komutu hâlâ şunlara erişebilir: kasaya hiç bildirilmemiş bir sır ve `~/.aws/credentials` gibi, içinde maske bulunamayacak bir anahtar dosyası. Hook, böyle bir dosyanın adını anan bir komutu reddeder. Yolu çalışırken oluşturan bir komut için Linux’ta isteğe bağlı dosya açma koruyucusu vardır.

**“Araç, gerçek anahtarla yapabileceği her şeyi yine de yapabilir.”**
Bağladığınız hedefte, evet: claimtag kimlik bilgisini korur, erişimi değil. Uygulamanızı veya `curl` komutunu çalıştırabilen bir araç, kasanın kilidi açık olduğu sürece, bağlamanın izin verdiği tek host’a, izin verilen yol öneki ve metotlarla istek gönderebilir ve bunların her biri günlükte yer alır. Yapamadığı şey, anahtarı yanında götürmektir: Onu başka bir host’a gönderemez, bir commit’e veya sohbete yazamaz, daha sonra başka bir yerden kullanamaz. Kötü giden bir oturumun ardından size okunacak bir günlük kalır, peşine düşülecek bir anahtar değil. Anahtarın kendisinin yapabileceklerini sınırlamak için sağlayıcısında ona daha az yetki verin ve uygulamanızın ihtiyaç duyduğu en dar yolu bağlayın. Sağlayıcının yeni anahtarlar dağıttığı bir yolu bağlarsanız araç, claimtag’in hiç görmediği bir anahtar elde eder.

**Sırlarım zaten 1Password, Doppler, Infisical, SOPS veya pass içinde.**
Orada kalsınlar. Bunların her biri bir değeri bir pipe üzerinden `claimtag add` veya `claimtag import -` komutuna verebilir; böylece değer yolda hiçbir zaman bir dosyada veya değişkende bulunmaz. Gereken komut satırları [docs/RECIPES.md](../docs/RECIPES.md) dosyasındadır.

**İçinde başkalarının ne kadar kodu var?**
Programlar, Go standart kitaplığından ve Go projesinin kendisinin bakımını yaptığı üç modülden derlenir: `golang.org/x/crypto`, `golang.org/x/sys` ve `golang.org/x/term`. Derlemeye başka hiçbir kod girmez. Tarayıcı uzantısı, VS Code eklentisi ve npm paketi, kendileriyle birlikte kurulan hiçbir bağımlılık listelemez; derleme araçları, sürümleri sabitlenmiş geliştirme bağımlılıklarıdır. JetBrains eklentisi, IDE’nin sağladıklarını kullanır.

**claimtag sırlarımı veya herhangi bir veriyi bir yere gönderiyor mu?**
Hayır. Telemetri yok, hesap yok. Kasa, programlarınızın ondan istedikleri dışında hiçbir ağ çağrısı yapmaz: Bunlar, bir sırrı bağladığınız host’a ve bir yapay zekâ aracı geçitle başlatıldığında o aracın modelinin hizmetine yapılan çağrılardır.

**Parola cümlesini unutursam ne olur?**
Kasadaki sırlar kaybolur. Kurtarma yolu ve başka bir kopya yoktur. Orijinalleri sağlayıcınızın panelinde veya bir parola yöneticisinde de tutun. (Çipe bağlı bir kasanın kurtarma anahtarı çipin yerine geçer, parola cümlesinin yerine asla geçmez.)

**Biri kasa dosyamı kopyalarsa ne olur?**
Parola cümlenize ihtiyacı olur ve Argon2id her tahmini yavaşlatır. Linux’ta daha ileri gidebilirsiniz: `claimtag tpm bind` kasayı makinenizin güvenlik çipine bağlar; o zaman kopya, hangi parola cümlesi denenirse denensin başka hiçbir makinede açılmaz. Bkz. [docs/INSTALL.md](../docs/INSTALL.md), “Binding the vault to the security chip” bölümü.

**Uygulamamı değiştirmem gerekiyor mu?**
Tek bir şeyi: çağırdığı adresi. Uygulama, anahtarını `.env` dosyasından okumaya devam eder; bu anahtar artık bir maskedir ve broker’ın adresi, `claimtag run` komutunun ayarladığı bir ortam değişkeninden gelir.

**Uygulamam bir HTTP API’siyle değil, bir veritabanıyla konuşuyor.**
PostgreSQL’in kendi broker’ı vardır: bkz. [İlk adımlar](#first-steps). Diğer veritabanları henüz desteklenmiyor. Bir broker üzerinden yönlendiremediğiniz bir sır yine de dosyaların ve prompt’ların dışında tutulabilir, ama o zaman uygulamanızın orijinale ihtiyacı olur ve bir orijinal nerede bulunuyorsa oradan sızabilir.

**Yapay zekâ aracı sırrı doğrudan kasadan isteyemez mi?**
İsteyebilir. Bir orijinali yalnızca `reveal` döndürür ve `reveal` parola cümlenizi ister; araçta ise bu yoktur. Her istek günlüğe kaydedilir. Parola cümlesini asla bir yapay zekâ aracına yazmayın.

**Bir maskeyi commit etmek güvenli mi?**
Evet. Rastgeledir ve kasanız olmadan hiçbir kapıyı açmaz.

## <a name="documents"></a>Belgeler

[ARCHITECTURE](../docs/ARCHITECTURE.md) · [Slides](../docs/presentation/claimtag.pdf) · [SPEC](../docs/SPEC.md) · [CHANNELS](../docs/CHANNELS.md) · [THREAT-MODEL](../docs/THREAT-MODEL.md) · [DETECTION](../docs/DETECTION.md) · [FORMATS](../docs/FORMATS.md) · [VCS](../docs/VCS.md) · [COMPARISON](../docs/COMPARISON.md) · [PLATFORMS](../docs/PLATFORMS.md) · [INSTALL](../docs/INSTALL.md) · [CRYPTO](../docs/CRYPTO.md) · [PROTOCOL](../docs/PROTOCOL.md) · [BROKER](../docs/BROKER.md) · [CLIPBOARD](../docs/CLIPBOARD.md) · [GUARD](../docs/GUARD.md) · [INTEGRATIONS](../docs/INTEGRATIONS.md) · [GATE](../docs/GATE.md) · [ISOLATION](../docs/ISOLATION.md) · [EDITORS](../docs/EDITORS.md) · [RECIPES](../docs/RECIPES.md) · [PERFORMANCE](../docs/PERFORMANCE.md) · [RELEASE](../docs/RELEASE.md)

## <a name="contributing"></a>Katkıda bulunma

Issue’lar ve pull request’ler memnuniyetle karşılanır; macOS ve Windows makinelerinden gelen bildirimler şu anda özellikle yararlıdır. Önce [CONTRIBUTING.md](../CONTRIBUTING.md) dosyasını ve [davranış kurallarını](../CODE_OF_CONDUCT.md) okuyun. Değişiklikler [CHANGELOG.md](../CHANGELOG.md) dosyasında listelenir.

## <a name="security"></a>Güvenlik

Lütfen bir güvenlik açığını herkese açık olarak değil, özel olarak bildirin. Bkz. [SECURITY.md](../SECURITY.md).

## <a name="license"></a>Lisans

MIT. Bkz. [LICENSE](../LICENSE). Programların derlenmesinde kullanılan Go modüllerinin lisansı [NOTICE](../NOTICE) dosyasındadır.
