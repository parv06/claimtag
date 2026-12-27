# <picture><source media="(prefers-color-scheme: dark)" srcset="../docs/media/logo-dark.svg"><img src="../docs/media/logo.svg" alt="claimtag" width="360"></picture>

Languages: [English](../README.md) / [Русский](README.ru.md) / [Беларуская](README.be.md) / [Қазақша](README.kk.md) / [Українська](README.uk.md) / [Polski](README.pl.md) / [Deutsch](README.de.md) / [Română](README.ro.md) / [Eesti](README.et.md) / [Latviešu](README.lv.md) / [Lietuvių](README.lt.md) / [ქართული](README.ka.md) / [Հայերեն](README.hy.md) / [Azərbaycanca](README.az.md) / [Кыргызча](README.ky.md) / [Тоҷикӣ](README.tg.md) / **Türkmençe** / [O‘zbekcha](README.uz.md) / [日本語](README.ja.md) / [Türkçe](README.tr.md)

> Bu iňlisçe README faýlynyň terjimesidir. Iki tekstiň tapawutlanýan ýerlerinde iňlisçe tekst dogrudyr. Terjime maşyn arkaly edildi we ony heniz ene dili türkmen dili bolan adam okap görmedi: düzedişler hoş garşylanýar.

<!-- translated from README.md, stamp 55371f522bca44d8 -->

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)
![Platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

**claimtag hakyky API açarlaryňyzy we parollaryňyzy emeli aň (AI) gurallaryndan uzakda saklaýar.**

Taslamaňyzyň faýllarynda `ctag_k3v7x2m4q5w6z3b6n5c4d2f7g3` ýaly tötänleýin döredilen **maskalar** durýar. Hakyky bahalar (açarlaryň we parollaryň özi), ýagny **asyl nusgalar**, öz kompýuteriňizdäki ýerli **seýfde** (vault) saklanýar. Asyl nusga seýfden diňe iki ýagdaýda çykýar: siziň tassyklan ýeriňize iberilende ýa-da ony parol jümläňiz (passphrase, seýfi açýan parol) bilen özüňiz soranyňyzda.

Şonuň üçin kod ýazýan AI guraly `.env` faýlyňyzy okasa, `printenv` buýrugyny ýerine ýetirse, konfigurasiýaňyzy öz kontekstine goýsa ýa-da ony git-e commit etse, onuň eline maskalar düşýär. Maska hiç zady açmaýar.

![Terminalyň ekran ýazgysy. .env faýlynda iki ýasama syr görünýär. claimtag import .env buýrugyndan soň şol faýlda ctag_ bilen başlanýan iki maska durýar. Soňra Claude Code-a taslamany işe goýbermek (deploy) tabşyrylýar. Ol .env faýlyny okaýar we iki maskany alýar. Ol ~/.aws/credentials faýlyny açmaga synanyşýar, claimtag bolsa rugsat bermeýär.](../docs/media/demo.gif)
*Iki syr maska öwrülýär. Claude Code faýly okaýar we maskalary alýar. Ol goralýan faýly açmaga synanyşanda, claimtag rugsat bermeýär. ([Şonuň özi wideo görnüşinde](../docs/media/demo.mp4))*

Heniz seýfde ýok syrlar hem gözlenýär: kod ýazýan on sekiz AI guralynda hooklar (guralyň öz işiniň belli pursatlarynda çagyrýan programmalary) arkaly, AI modelleriniň hyzmatlarynyň öňündäki derweze (gate) arkaly, çat saýtlarynda brauzer giňeltmesi arkaly, her bir commit we push edilmezden öň, şeýle hem redaktoryňyzda.

> **Ýagdaýy: irki tapgyr.** 0.1 wersiýasy, bir programmist, daşarky howpsuzlyk barlagy heniz geçirilmedi. Synagdan geçirilen ulgam — Linux; macOS we Windows üçin goldaw eksperimental. Hiç bir gural hiç zadyň syzmajakdygyna söz berip bilmez, bu gural hem şeýle söz bermeýär: oňa bil baglamazdan öň [claimtag nämeleriň öňüni almaýar](#what-this-does-not-stop) bölümini okaň.

## <a name="contents"></a>Mazmuny

- [Bu kimler üçin](#who-it-is-for)
- [Mesele — bir minutda](#the-problem-in-one-minute)
- [Bu nähili işleýär](#how-it-works)
- [Iki minutda özüňiz görüň](#see-it-in-two-minutes)
- [Bu nähili görünýär](#what-it-looks-like)
- [Gurnamak](#install): [Linux](#linux) · [macOS](#macos) · [Windows](#windows) · [Aýyrmak](#remove-it)
- [Ilkinji ädimler](#first-steps)
- [Gurallaryňyzy birikdiriň](#connect-your-tools)
- [Gündelik buýruklar](#everyday-commands)
- [Toplumda näme bar](#what-is-in-the-box)
- [Linux, macOS we Windows deňeşdirmesi](#linux-macos-and-windows-compared)
- [claimtag nämeleriň öňüni almaýar](#what-this-does-not-stop)
- [Aýdylanlar nähili barlanýar](#how-the-claims-are-checked)
- [Soraglar](#questions)

## <a name="who-it-is-for"></a>Bu kimler üçin

| Eger siz… | claimtag şeýle kömek edýär… |
| --- | --- |
| **AI kömegi bilen programma döredýän we howpsuzlyk meselelerinde täze bolsaňyz** (Claude Code, Codex, Copilot ýa-da şolara meňzeş gural bilen “vibe coding”) | syrlaryň nähili syzýandygyny öwrenmegiňizi talap etmezden, açarlaryňyzy AI gurallarynyň eli ýetmeýän ýerde saklaýar. Birnäçe buýrugy bir gezek ýerine ýetirýärsiňiz; şondan soň `.env` faýlyňyzda maskalar durýar, goşundyňyz bolsa işlemegini dowam etdirýär. |
| **çat saýtlaryna žurnal ýazgylaryny we konfigurasiýany goýýan programmist bolsaňyz** | siz brauzerde syry goýanyňyzda, ýazanyňyzda, süýräp getireniňizde ýa-da faýl edip berkideniňizde, ony maskalaýar; diňe syra meňzeýän zat barada bolsa sizden soraýar. |
| **toparda ýa-da müşderileriň taslamalarynda işleýän bolsaňyz** | commit edilen ýa-da paýlaşylan konfigurasiýa faýlyny zyýansyz edýär: git-däki, ekran suratyndaky ýa-da tiketdäki maska hiç zady açmaýar. |
| **açyk kodly taslamany alyp barýan bolsaňyz** | repozitoriýde AI gurallaryny işletmäge mümkinçilik berýär, şonda siziň öz neşir ediş tokenleriňiz ol gurallaryň okaýan faýllarynda durmaýar. |
| **gurallaryňyzyň näme edendigi siz üçin möhüm bolsa** | haýsy programmanyň seýfden näme sorandygyny we näme alandygyny žurnala ýazyp barýar. Žurnalda hiç haçan syr bolmaýar. |

Kriptografiýany bilmegiňiz ýa-da koduňyzy köp üýtgetmegiňiz gerek däl. Goşundydaky ýeke-täk üýtgeşme — onuň ýüz tutýan salgysy: üpjün edijiniň (açary beren hyzmatyň) ýerine seýfiň ýerli brokeri (araçysy).

## <a name="the-problem-in-one-minute"></a>Mesele — bir minutda

Kod ýazýan AI guraly faýllaryňyzy okap we buýruklary ýerine ýetirip işleýär. Açarlaryňyz şol faýllarda we şol buýruklaryň gurşawynda durýar. Netijede açarlar guralyň kontekstine düşýär, ol ýerden bolsa modeliň üpjün edijisine, žurnala, commite ýa-da gurala indi näme etmelidigini aýdan islendik tekstiň eline geçip biler.

Gurala “`.env` faýlyny okama” diýmek biraz kömek edýär. Gural `cat`, `grep`, `printenv` ýa-da testler toplumyňyzy işledende welin, bu kömek etmeýär.

claimtag başga ýoldan gidýär: **okar ýaly açar ol ýerde ýok.**

Bu ýerde goralýan zat — **giriş mümkinçiligi däl-de, giriş maglumatynyň özi (açar ýa-da parol)**. Goşundyňyzy işledip bilýän gural siziň tassyklan ýeke-täk ýeriňize goşundyňyzyň iberýän haýyşlaryny barybir iberip bilýär, žurnal bolsa olaryň her birini görkezýär. Ol açary okap bilmez, özünde saklap bilmez we başga hiç ýere äkidip bilmez.

## <a name="how-it-works"></a>Bu nähili işleýär

![Açaryň geçýän ýoly, alty ädimde. Açar .env faýlyndan seýfe geçýär, ondan maska çykýar. Taslama, AI guraly, git we çat diňe maskany görýär. Goşundyňyz maskany seýfe iberýär. Seýf kimiň soraýandygyny we haýyşyň nirä barýandygyny barlaýar, maskanyň ýerine açary goýýar we tassyklanan hyzmata ýüz tutýar.](../docs/media/workflow.png)
*Açar seýfe, ondan bolsa siziň tassyklan hyzmatyňyza gidýär. Taslamaňyz, AI guraly, git we çat maskany alýar.*

Şonuň özi has jikme-jik:

1. **Saklamak.** `claimtag add NAME` bahany gizlin girizilýän setirde soraýar we seýfe berýär. Seýf ony parol jümläňizden alnan açar bilen şifrleýär (Argon2id, AES-256-GCM; [docs/CRYPTO.md](../docs/CRYPTO.md)), gulpy açylan açary bolsa swapa (ýadyň diske göçürilýän bölegine) düşmez ýaly edilip berkidilen ýatda saklaýar.
2. **Maskalamak.** Seýf syr üçin tötänleýin maska döredýär. `claimtag mask-file .env` faýllaryňyzdaky asyl nusgany şol maska bilen çalyşýar. Maskadaky hiç zat syrdan alynmandyr.
3. **Baglamak.** `claimtag bind` syryň nirä gidip biljekdigini kesgitleýär: bir host, ýol prefiksi, metodlar we syryň geçirilýän sözbaşysy (header). Galan ähli zat ret edilýär. Bu buýruk parol jümläňizi täzeden soraýar, sebäbi baglama (binding) — syryň barjak ýerini siziň tassyklamagyňyz, muny bolsa hiç bir programma siziň ýeriňize edip bilmeli däl.
4. **Açyp görkezmezden ulanmak.** Goşundyňyz haýyşyny maska bilen bile seýfiň içindäki brokere iberýär. Broker kimiň ýüz tutýandygyny barlaýar, baglamany barlaýar, maskany asyl nusga bilen çalyşýar we HTTPS haýyşyny özi iberýär. Asyl nusga hiç haçan goşundyňyzyň elinde bolmaýar.
5. **AI guralyny gözegçilikde saklamak.** Hooklar guralyň näme etjek bolýandygyna seredýär. Olar `~/.ssh`, `~/.aws` bukjalaryny, başga programmanyň (git, npm, brauzer we başga-da köp programmanyň) giriş maglumatlary saklanýan faýlyny ýa-da özüňiziň goşan ýoluňyzy açýan çagyryşy ret edýär. Olar içinde syr bolan prompty (gurala ýazylýan tabşyrygy) togtadýar, faýlyň ýa-da buýrugyň gaýtarýan zadyny bolsa maskalaýar — guralyň muňa ýol berýän ýerinde.
6. **Onuň iberýän zadyny gözegçilikde saklamak.** `claimtag run --gate` AI guraly bilen onuň modeliniň hyzmatynyň arasynda derweze goýýar. Guralyň ol ýere iberýän her bir teksti gözden geçirilýär we içindäki syrlar ýolda aýrylýar ([docs/GATE.md](../docs/GATE.md)).
7. **Tapmak.** Seýfdäki syr anyk tapylýar: açyk görnüşde-de, adaty kodlamalarda-da (base64, hex, URL kodlamasy we beýlekiler). Seýfiň bilmeýän syry bolsa daş görnüşine görä kesgitlenýär: [açarlaryň 117 görnüşiniň](../docs/FORMATS.md) şekilleri we syr üçin niýetlenen ýerde duran bahalar ([docs/DETECTION.md](../docs/DETECTION.md)).
8. **Ýüz tutany barlamak.** Seýfe gelen her bir haýyş operasion ulgamyň “bu baglanyşygyň beýleki ujunda haýsy ulanyjy bar” diýen soraga berýän öz jogaby boýunça barlanýar. Ýüz tutanyň özi barada aýdýan hiç bir zadyna ynanylmaýar.
9. **Žurnal.** Her bir haýyş, ýüz tutan programma we netije bilen bile, audit žurnalyna ýazylýar. Ony `claimtag log` görkezýär. Žurnala syryň bahasy hiç haçan ýazylmaýar.

Asyl nusgany size iki buýruk berýär: `claimtag reveal NAME` ony ekrana çykarýar, Linux-da bolsa `claimtag clipboard copy NAME` ony bir gezek goýmak (paste) üçin berýär. Ikisi hem parol jümläňizi täzeden soraýar.

![claimtag-yň kompýuteriňizdäki bölekleri. claimtagd hyzmatynyň içinde broker, seýf, gözleýji (matcher), audit žurnaly we derweze bar; seýf faýlynda asyl nusgalar şifrlenen. Goşundyňyz brokere, AI guraly bolsa derwezä 127.0.0.1 arkaly ýüz tutýar. Brauzer giňeltmesi claimtag-host arkaly geçýär; terminal, git, redaktor we AI guralynyň hooklary claimtag buýrugy arkaly geçýär; ikisi hem claimtagd hyzmatyna ýerli soket arkaly baglanýar. Kompýuterden iki çyzyk çykýar: brokerden asyl nusgany alýan tassyklanan hyzmatlara we derwezeden maskalary alýan AI hyzmatlaryna. claimtag run --isolated ulanylanda AI guraly ýeke-täk çykalgasy claimtagd bolan konteýnerde durýar.](../docs/media/architecture.png)
*claimtag-yň kompýuteriňizdäki bölekleri we onuň daşary çykýan iki ýoly. Broker siziň tassyklan hyzmatlaryňyza açar bilen ýüz tutýar. Derweze teksti AI hyzmatyna geçirýär, özüniň tapan syrlaryny bolsa ondan aýyrýar.*

[docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) bölekleri we syrlaryň gözlenişini düşündirýär, bir haýyşyň brokerden we guralyň bir çagyryşynyň hookdan geçişini yzarlaýar hem-de her bölegiň kodda nirededigini aýdýar. Şonuň özi [slaýdlar](../docs/presentation/claimtag.pdf) görnüşinde-de bar, şeýle hem [PowerPoint üçin](../docs/presentation/claimtag.pptx).

## <a name="see-it-in-two-minutes"></a>Iki minutda özüňiz görüň

Go gurnalan bolsa, aşakdaky buýruklar wagtlaýyn bukjada ýasama syrlar bilen demony işledýär we siziň hiç bir zadyňyza degmeýär:

    git clone https://github.com/parv06/claimtag.git && cd claimtag
    go build -o bin/ ./cmd/... && scripts/demo.sh

Iň möhüm ýeri:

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

Indi AI guraly bu faýly okasa, faýl commite girse ýa-da çata goýulsa, diňe maskalar gidýär.

## <a name="what-it-looks-like"></a>Bu nähili görünýär

**Çat sahypasynda.** Brauzer giňeltmesi tekste sahypa ony almazdan öň seredýär.

![Iki penjiräniň ekran ýazgysy. .env faýlynyň iki setiri göçürilip, sahypanyň habar ýazylýan meýdançasyna goýulýar. Meýdançada APP_NAME=shop we töleg açarynyň ýerinde ctag_ bilen başlanýan maska peýda bolýar. Soňra poçta paroly bolan setir goýulýar. claimtag ilki soraýar we “Insert masked” düwmesine basylandan soň meýdançada parolyň ýerinde “hidden by claimtag” (claimtag gizledi) diýen bellik peýda bolýar.](../docs/media/chat.gif)
*`.env` faýlyndan çat sahypasyna goýmak. Seýf töleg açaryny bilýär, şonuň üçin meýdançada onuň maskasy peýda bolýar. Poçta parolyny ol bilmeýär, şonuň üçin claimtag ilki soraýar.*

**Redaktorda.** Plagin siz ýazýarkaňyz syry belläp görkezýär.

![VS Code-da config.yml faýly. ctag_ bilen başlanýan maskada hiç hili bellik ýok. Poçta parolynyň aşagynda sary çyzyk bar. Töleg açarynyň aşagynda gyzyl çyzyk we şeýle habar bar: bu ýerde onuň asyl nusgasy dur, bu faýly okan her kim ony alýar, onuň ýerine maskasyny goýup bolýar. Ýagdaý setiri tapylan iki zady sanaýar.](../docs/media/shot-editor.png)
*Gyzyl: seýfdäki asyl nusga. Sary: syra meňzeýän, ýöne seýfiň bilmeýän bahasy. Habar syryň adyny aýdýar, bahasyny hiç haçan aýtmaýar.*

| Giňeltmäniň açylýan penjiresi | Sazlamanyň barlagy |
| --- | --- |
| ![claimtag brauzer giňeltmesiniň sahypanyň üstünde açylan penjiresi. Onda seýfiň açykdygy we saýtyň goralýandygy ýazylan. “Protect this site” açyp-öçürgiji açyk. “Last found” diýen ýazgynyň aşagynda öz maskasy bilen PAYMENT_API_KEY we gizlenen bir baha dur.](../docs/media/shot-popup.png) | ![claimtag doctor buýrugynyň çykaran ýazgysy. Ol seýf hyzmatyny, faýllary we bukjalary, claimtag buýrugyny, AI gurallaryny, şu taslamany, brauzerleri we şu kompýuteri birin-birin barlaýar. Iň soňky setir ýalňyşlyklary we duýduryşlary sanaýar.](../docs/media/shot-doctor.png) |
| Seýfiň ýagdaýy, şu saýt üçin açyp-öçürgiçler we iň soňky tapylan zatlar. | `claimtag doctor` nämeleriň sazlanandygyny barlaýar, nämäniň ýetmeýändigini we ony nähili goşmalydygyny aýdýar. |

Bular hakyky programmalar; olar torsuz konteýnerde, ýasama syrlar bilen ýazga alyndy. Diňe Claude Code-yň modeli hakyky däl, onuň ornuny başga programma tutýar, çat sahypasy bolsa synag sahypasydyr. Garaşylýan wagt kesilip aýryldy. Penjire çarçuwalary, syçanjyk görkezijisi, basylýan düwmeleriň ýazgylary we syrlaryň hem maskalaryň daşyndaky inçe çyzyklar soňundan goşuldy.

## <a name="install"></a>Gurnamak

Heniz hiç zat paket registrinde (registry) ýa-da programma dükanynda (store) ýok, şonuň üçin aşakdaky gurnamalaryň her biri programmany şu repozitoriýden ýygnaýar (build). Size [Go](https://go.dev/dl/) we git gerek: Go 1.27.5 ýa-da ondan täzesi, ýa-da 1.21-den başlap has köne wersiýa — ol gerekli wersiýany özi ýükleýär. Bu gurnamalaryň hiç biri administrator hukuklaryny soramaýar. [Çykarylyşlar sahypasynda](https://github.com/parv06/claimtag/releases) faýllar bolanda, munuň ýerine şolary alyp bilersiňiz ([haýsysyny almaly we ony nähili barlamaly](../docs/INSTALL.md#from-a-release)).

### <a name="linux"></a>Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # ~/.local/bin bukjasyna ýygnaýar
    claimtag service install         # ulgama girilende seýfi işe girizýär (systemd), ilki sizden soraýar

Ubuntu-da we Debian-da munuň ýerine seýfi öz aýratyn ulgam ulanyjysynyň adyndan işledýän `.deb` paketini ulanyp bolýar; bu has berk gurnama bolup, oňa `sudo` gerek. [docs/INSTALL.md](../docs/INSTALL.md) faýlyna serediň.

### <a name="macos"></a>macOS

    brew install go git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # ~/.local/bin bukjasyna ýygnaýar
    export PATH="$HOME/.local/bin:$PATH"      # bu setiri ~/.zshrc faýlyna goşuň
    claimtag service install         # ulgama girilende seýfi işe girizýär (launchd), ilki sizden soraýar

### <a name="windows"></a>Windows

PowerShell-de, Windows 11-de ýa-da täze neşirli Windows 10-da:

    winget install GoLang.Go Git.Git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    powershell -ExecutionPolicy Bypass -File scripts\install.ps1

Täze terminal açyň, soňra:

    claimtag service install         # ulgama girilende seýfi işe girizýär, ilki sizden soraýar

**macOS we Windows üçin goldaw eksperimental.** Olaryň testleri GitHub-yň Mac we Windows kompýuterlerinde işledilýär, soňky işledilişiň näme görkezendigini [docs/PLATFORMS.md](../docs/PLATFORMS.md) aýdýar. Heniz hiç kim claimtag-y ol ulgamlarda gündelik ulanmady. Käbir goraglar ol ýerde gowşagrak; haýsylarynyň gowşakdygyny [deňeşdirme](#linux-macos-and-windows-compared) aýdýar.

### <a name="remove-it"></a>Aýyrmak

Ilki hooklary aýryň. Hookuň çagyrýan programmasy ýok bolsa, AI gurallarynyň köpüsi her bir prompty togtadýar.

    claimtag agents remove all --user    # AI gurallaryňyzdaky hooklar
    claimtag precommit uninstall         # claimtag hooklary bolan her bir repozitoriýde
    claimtag service uninstall           # ulgama girilende awtomatik işe girmek

Faýllaryňyzdaky maskalar maska bolup galýar: şu setirleriň iň soňkusyndan öň (ol Linux-da we macOS-da seýfi togtadýar) özüňize heniz gerek zatlary `claimtag reveal NAME` bilen yzyna alyň. Soňra programmalary pozuň. [docs/INSTALL.md](../docs/INSTALL.md) hemme zadyň nirededigini we `.deb` paketini nähili aýyrmalydygyny aýdýar.

## <a name="first-steps"></a>Ilkinji ädimler

Ähli ulgamlarda birmeňzeş:

    claimtag init                    # seýfi dörediň, parol jümlesini saýlaň
    claimtag import .env             # faýlyň syrlaryny seýfe salýar we faýla maskalary goýýar

Ýa-da syrlary birin-birin:

    claimtag add STRIPE_KEY          # baha gizlin soralýar; ol hiç haçan argument bolmaýar
    claimtag mask-file .env          # indi faýlyňyzda maska dur

Asyl nusganyň nirä gidip biljekdigini görkeziň we goşundyňyzy broker arkaly işlediň. `bind` parol jümläňizi soraýar, bu buýrugyň özüni bolsa öz terminalyňyzda ýazmaly: AI guralynyň işledýän buýrugyndan gelse, seýf ony ret edýär.

    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1/ --header Authorization --header-scheme Bearer
    claimtag run -- npm start        # goşundy brokeriň salgysyny CLAIMTAG_URL_STRIPE üýtgeýäninden tapýar

Goşundyda `https://api.stripe.com` salgysynyň ýerine `CLAIMTAG_URL_STRIPE` üýtgeýänindäki salga ýüz tutuň we `.env` faýlyndaky açary öňküsi ýaly ibermegi dowam etdiriň. Onuň iberýän açary indi maskadyr.

PostgreSQL paroly bilen hem şeýle işleýär:

    claimtag bind DB_PASSWORD --alias db --scheme postgres --host db.example.com --database shop --user app
    claimtag run -- npm start        # goşundy brokeri CLAIMTAG_PGHOST we CLAIMTAG_PGPORT üýtgeýänlerinden tapýar

Goşundy `db.example.com` ýerine şol salga baglanýar we parol hökmünde maskany ulanýar. Seýf hakyky serwere barlanan TLS arkaly girýär. Ikisiniň hem barlaglary we çäklendirmeleri [docs/BROKER.md](../docs/BROKER.md) faýlynda.

Ulgamdan çykanyňyzdan ýa-da kompýuteri täzeden işe girizeniňizden soň seýf gulply bolýar. Ony `claimtag unlock` açýar.

## <a name="connect-your-tools"></a>Gurallaryňyzy birikdiriň

**Kod ýazýan AI gurallary.** claimtag her guralyň hooklaryny siziň üçin ýazýar, her bir üýtgeşmäni ilki görkezýär we rugsat soraýar:

    claimtag agents                      # goldanýan gurallar we olardan haýsylarynyň şu kompýuterde bardygy
    claimtag agents install all --user   # şolaryň her biri üçin hooklar, öz sazlamalaryňyzda
    claimtag doctor                      # hemme zat ýerindemi, şony aýdýar

Codex hooklary diňe siz olary onuň özünde `/hooks` bilen tassyklanyňyzdan soň işledýär. Goldanýan gurallar: Claude Code, Codex, Gemini CLI, Antigravity, Qwen Code, GitHub Copilot, Grok Build (öňki ady Cursor), Windsurf we Devin, Kiro, Droid, Trae, Crush, Auggie, goose, OpenCode, Kilo Code, Amp we buýruk setirinde Cline. Olaryň altysy — Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code we Cline — claimtag bilen hakykatdan işledilip görüldi, ýöne modeliň ornuny başga programma tutdy. Beýlekileriň alýan zady her guralyň öz resminamalaryna görä ýazyldy we **hakyky programma bilen işledilip görülmedi**. Hookuň näme edip biljekdigi guraldan gurala örän tapawutlanýar; tablisa [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md) faýlynda.

![Terminalda Claude Code; oňa taslamany işe goýbermek (deploy) tabşyryldy. Onuň cat .env buýrugy ctag_ bilen başlanýan iki maskany alýar. Onuň cat ~/.aws/credentials buýrugy bolsa togtadylýar we claimtag şeýle habar berýär: ~/.aws goralýan ýollaryň sanawynda dur, faýl hakykatdan gerek bolsa, gural muny ulanyjydan soramaly.](../docs/media/shot-agent.png)
*Claude Code `.env` faýlyny okaýar we maskalary alýar. `~/.aws` bukjasyny açýan buýruk ret edilýär we gurala munuň sebäbi aýdylýar.*

**Olaryň iberýän zady üçin derweze.** Gurallar hiç bir hooka habar berilmeýän haýyşlary hem iberýär, mysal üçin, goşmaça soraglary. Derweze guralyň öz modeliniň hyzmatyna iberýän her bir haýyşyna seredýär we onuň tekstinden syrlary aýyrýar:

    claimtag run --gate -- claude        # codex we gemini bilen hem şeýle

Ony hooklar bilen bile ulanyň. Beýleki gurallar we öz programmalaryňyz üçin sazlamalar [docs/GATE.md](../docs/GATE.md) faýlynda.

**Torsuz konteýner (Linux, Docker bilen).** Bu iň berk gurnama. Gural bir taslamany görýär we siziň başga hiç bir zadyňyzy görmeýär, onuň daşary çykýan ýeke-täk ýoly bolsa derwezeden geçýär we siziň baglan hostlaryňyza barýar:

    claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude

[docs/ISOLATION.md](../docs/ISOLATION.md) nämeleri taýýarlamalydygyny, guralyň ol ýerde näme alýandygyny we beýleki ulgamlarda şonuň özüni wirtual maşyn bilen nähili etmelidigini aýdýar.

**Brauzer.** `extension/` bukjasyndaky giňeltmäni ýygnaň (`npm install && npm run build`, munuň üçin Node.js we Go gerek), ony Chrome, Edge ýa-da Firefox brauzerine ýükläň, soňra onuň seýfe baglanmagyna rugsat beriň:

    claimtag browser install --extension-id ID        # Chrome, Edge, Brave
    claimtag browser install --browser firefox

Ol öz sanawyndaky AI hyzmatlarynyň çat saýtlarynda, bir gezek basanyňyzdan soň (“Protect this site”) islendik başga saýtda, muny açyp goýsaňyz bolsa ähli saýtlarda işleýär. Seýfiň bilýän zady siz ony goýanyňyzda, ýazanyňyzda, süýräp getireniňizde ýa-da berkideniňizde öz maskasy bilen çalşylýar. Diňe syra meňzeýän zat barada ol sizden soraýar we munuň üçin oňa seýf gerek däl. Içinde syr bolan arhiw ýa-da Office resminamasy barada hem soraýar, sebäbi olaryň içinde hiç zady maskalap bolmaýar.

**Git we beýleki wersiýa gözegçiligi ulgamlary.** `claimtag precommit install` siziň duran repozitoriýiňize üç hook goşýar: commitiň faýllary üçin, onuň habary üçin we push edilende iberiljek ähli zat üçin. Olar seýfiň bilýän syryny, giňden belli açaryň şekilini ýa-da syr üçin niýetlenen ýerde duran bahany tapanda işi togtadýar. Commite taýýarlanan (staged) her bir faýl seýf bilen deňeşdirilýär: surat ýa-da maglumatlar bazasynyň faýly hem, islendik ölçegdäki faýl hem, `.claimtagignore` arkaly kenarda goýlan faýl hem. `claimtag scan --commits` eýýäm bar bolan taryhy gözden geçirýär. Mercurial, Subversion, öz serweriňiz we [pre-commit](https://pre-commit.com) freýmworky barada [docs/VCS.md](../docs/VCS.md) faýlynda ýazylan.

**Alyş-çalyş buferi (clipboard, Linux).** `claimtag clipboard install` iş stoluna her gezek gireniňizde garawuly işe girizýär. Içinde seýfiň bilýän syry bolan teksti göçüreniňizde, bufere şol tekstiň maskaly görnüşi düşýär. `claimtag clipboard copy NAME` asyl nusganyň özi gerek bolan halatlar üçin: bir gezek goýýarsyňyz, soň ol ýok bolýar. Bu X11-de we Wayland astyndaky GNOME-da işleýär; onuň näme edip bilmeýändigini [docs/CLIPBOARD.md](../docs/CLIPBOARD.md) aýdýar.

**Maskalap bolmaýan açar faýllary (Linux, islege görä).** `~/.aws/credentials` faýlynda we SSH gizlin açarlarynda hakyky zadyň özi durmaly. `.deb` paketi `claimtag-guard` atly kiçijik root hyzmatyny gurnaýar; siz ony işe girizýänçäňiz ol öçük durýar. Şeýle faýl açylmazdan öň ulgamyň ýadrosy (kernel) ondan soraýar we ol AI guralynyň işe girizen programmasyny, buýrugyň nähili görnendigine garamazdan, ret edýär:

    sudo claimtag-guard check                      # sazlamalaryň nämäni öz içine alýandygyny aýdýar; hiç zady üýtgetmeýär
    sudo systemctl enable --now claimtag-guard

Ol AI guralyňyzyň `aws`, `gcloud` ýa-da `gh` programmasyny siziň saklanan giriş maglumatlaryňyz bilen işletmegini hem togtadýar, şonuň üçin karary siz kabul edýärsiňiz. [docs/GUARD.md](../docs/GUARD.md) onuň nämeleri togtadýandygyny we nämeleriň ondan aýlanyp geçýändigini sanap görkezýär.

**Redaktorlar.** VS Code we JetBrains IDE-leri üçin plaginler `editors/` bukjasynda, `claimtag lsp` bolsa Neovim, Vim, Helix, Emacs, Sublime Text, Kate we beýlekiler üçin dil serweridir ([docs/EDITORS.md](../docs/EDITORS.md)). Olar siz ýazýarkaňyz asyl nusgalary we syra meňzeýän zatlary belläp görkezýär, bir gezek basmak bilen maskany ýerine goýýar ýa-da täze syry seýfe salýar we maskanyň haýsy syry aňladýandygyny aýdýar. Bu iki plagin faýl her gezek saklananda maskalary goýup bilýär.

## <a name="everyday-commands"></a>Gündelik buýruklar

| Buýruk | Näme edýär |
| --- | --- |
| `claimtag status` | Seýf işleýärmi, ol açykmy |
| `claimtag add NAME` / `remove NAME` / `list` | Syrlary dolandyrýar. `list` atlary we maskalary görkezýär, bahalaryny hiç haçan görkezmeýär |
| `claimtag import .env` | `.env` faýlynyň ähli syrlaryny seýfe salýar we faýla maskalary goýýar. `--prefix shop_` iki taslamanyň atlaryny biri-birinden aýry saklaýar |
| `claimtag mask-file FILE…` | Faýllardaky belli asyl nusgalary maskalar bilen çalyşýar |
| `claimtag scan [FILE…]` | Asyl nusgalar we syra meňzeýän zatlar barada habar berýär. Hiç zady üýtgetmeýär |
| `claimtag scan --project` | Şonuň özi taslamanyň her bir faýly üçin, arhiwleriň we Office resminamalarynyň içinde-de. `--staged` — `git commit` buýrugynyň ýazjak zadyny, `--commits` — git repozitoriýiniň taryhyny, `--ai-tools` — AI gurallarynyň saklaýan sazlama faýllaryny barlaýar. `--json` we `--sarif` başga programmalar üçin |
| `claimtag precommit install` / `uninstall` | Içinde syr bolan commiti git ýa-da Mercurial hooklary bilen togtadýar, git-de bolsa push edilmegini hem |
| `claimtag agents install all --user` / `remove all --user` | claimtag hooklaryny şu kompýuterdäki AI gurallaryna goýýar ýa-da olardan aýyrýar |
| `claimtag doctor` | Hyzmaty, seýfi, her AI guralynyň hooklaryny we taslamany barlaýar, nädogry zadyň nähili düzedilýändigini aýdýar |
| `claimtag filter` | Standart girişi standart çykyşa göçürýär, asyl nusgalary maskalaýar |
| `claimtag bind NAME …` | Brokeriň syry nirä iberip biljekdigini kesgitleýär |
| `claimtag run -- COMMAND` | Buýrugy gurşawynda brokeriň salgylary bilen işe girizýär. `--gate` AI guralyny onuň modeline iberýän zady arassalanar ýaly edip işe girizýär, `--isolated` ony torsuz konteýnerde işe girizýär |
| `claimtag protect PATH…` / `unprotect PATH…` | Hiç bir AI guralyna açmaga rugsat berilmeýän ýoly goşýar ýa-da ýoly sanawdan aýyrýar. Diňe `claimtag protect` ýazylsa, sanaw görkezilýär |
| `claimtag lock` / `unlock` | Seýfi gulplaýar we açýar |
| `claimtag passphrase` | Parol jümlesini çalyşýar. Seýf täze açar alýar we her bir syr täzeden şifrlenýär |
| `claimtag tpm status` / `bind` / `unbind` | Linux: seýf faýlynyň göçürmesi başga hiç ýerde açylmaz ýaly, seýfi şu kompýuteriň howpsuzlyk çipine baglaýar. Çip ýok bolanda `claimtag recover` ony dikeldiş açary bilen açýar |
| `claimtag log` | Kim näme sorady |
| `claimtag reveal NAME` | Parol jümlesi täzeden girizilenden soň asyl nusgany ekrana çykarýar |
| `claimtag clipboard watch` | Linux: göçürilen syry onuň maskasy bilen çalyşýar. `clipboard install` ony ulgama girilende işe girizýär; `clipboard copy NAME` asyl nusgany bir gezek goýmak üçin bufere salýar |
| `claimtag service install` / `uninstall` / `status` | Seýfi ulgama girilende işe girizýär |
| `claimtag lsp` | Redaktoryň işe girizýän dil serweri |
| `claimtag completion bash` / `zsh` | Shelliňizde buýruklaryň we opsiýalaryň üstüni doldurýan skripti ekrana çykarýar |
| `claimtag-guard check` / `status` / `log` | Linux, root hökmünde: faýl açylyşynyň garawulynyň sazlamalary, ýagdaýy we ret edilen açyşlaryň ýazgysy |

Argumentsiz `claimtag` ähli buýruklary sanap görkezýär.

![claimtag log -n 5 buýrugynyň çykaran ýazgysy: wagt, amal, netije, programma, syr we programmanyň alan zady görkezilen tablisa. Dört setirde claimtag Claude Code üçin teksti maskalady. Bir setirde ~/.aws ady agzalan buýruk ret edildi we hiç zat alynmady.](../docs/media/shot-log.png)
*`claimtag log` haýsy programmanyň näme sorandygyny we näme alandygyny aýdýar.*

## <a name="what-is-in-the-box"></a>Toplumda näme bar

| Bölek | Näme edýär | Nirede |
| --- | --- | --- |
| `claimtagd` | Seýf hyzmaty, HTTP API-leri we PostgreSQL üçin brokerler hem-de AI hyzmatlaryna barýan derwezeler | `cmd/claimtagd` |
| `claimtag` | Buýruk setiri | `cmd/claimtag` |
| AI gurallarynyň hooklary | Goralýan ýoly açýan çagyryşlary ret edýär, içinde syr bolan promptlary togtadýar, guralyň çykaran ýazgysyny maskalaýar | `claimtag agents`, `plugins/` |
| Üzňe işletmek | Linux, Docker bilen: ýeke-täk çykalgasy derweze we broker bolan konteýnerdäki AI guraly | `claimtag run --isolated` |
| MCP serweri | AI guralyna maskalaryň sanawyny görmäge we brokere nähili ýüz tutmalydygyny öwrenmäge mümkinçilik berýär. Diňe okamak üçin | `claimtag mcp` |
| Brauzer giňeltmesi | Syrlary web sahypasynda goýanyňyzda, ýazanyňyzda, süýräp getireniňizde ýa-da berkideniňizde maskalaýar | `extension/` |
| Redaktor plaginleri, dil serweri | Asyl nusgany we syra meňzeýän zady belläp görkezýär, maskany ýerine goýýar, maskanyň haýsy syry aňladýandygyny aýdýar | `editors/`, `claimtag lsp` |
| Wersiýa gözegçiliginiň hooklary | Commitiň faýllaryny, onuň habaryny we her bir push edilýän zady barlaýar | `claimtag precommit` |
| Ignore faýllary | Maskalap bolmaýan açar faýllary üçin `.aiignore`, `.cursorignore` we şolara meňzeş faýllary ýazýar | `claimtag ignore sync` |
| Bufer garawuly | Linux: göçürilen syry onuň maskasy bilen çalyşýar | `claimtag clipboard` |
| Faýl açylyşynyň garawuly | Linux: islege görä ulanylýan root hyzmaty; AI guralynyň işe girizen programmasy açar faýlyny açjak bolanda, ony ret edýär | `cmd/claimtag-guard` |
| Synag meýdançasy | Belli syzma ýollaryny gurala garşy işledip görýär we haýsylarynyň syzdyrýandygyny habar berýär | `leak-bench/` |

## <a name="linux-macos-and-windows-compared"></a>Linux, macOS we Windows deňeşdirmesi

Gurluşy hemme ýerde birmeňzeş. Operasion ulgamdan soramagyň usuly tapawutlanýar, onuň näçeräk zada söz berip bilýändigi hem tapawutlanýar.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Şu ulgamda işlenip düzüldi we elde işledilip görüldi | **Hawa** | Ýok | Ýok |
| Şu ulgamda awtomatik testler işledilýär | Hawa | Hawa, GitHub-yň kompýuterlerinde | Unit testler, GitHub-yň kompýuterlerinde |
| Ýüz tutanyň haýsy ulanyjydygyny ulgam barlaýar | Hawa | Hawa | Hawa |
| Seýfiň ýady beýleki programmalaryňyz üçin ýapyk | Hawa | Debuggerler ret edilýär | **Ýok** |
| Seýf aýratyn ulgam ulanyjysynyň adyndan işläp bilýär | Hawa (`.deb`) | Ýok | Ýok |
| Açarlar swapa düşürilmeýär | Hawa | Hawa | Hawa |
| Ulgama girilende şunuň arkaly işe girýär | systemd | launchd | hasabyňyzyň Run açary (registr) |
| Baş ýa-da setir harplary başgaça ýazylan goralýan ýollar (`~/.SSH`) tutulýar | Gerek däl | Hawa | Hawa |
| Parol jümlesini skriptden bermek (`--passphrase-fd`) | Hawa | Hawa | Ýok |
| AI gurallary üçin derweze (`claimtag run --gate`) | Hawa | Hawa, hakyky gural bilen synalyp görülmedi | Hawa, hakyky gural bilen synalyp görülmedi |
| Torsuz AI guraly | Konteýnerde (`claimtag run --isolated`, Docker bilen) | Özüňiziň gurnaýan wirtual maşynyňyzda, synalyp görülmedi | Özüňiziň gurnaýan wirtual maşynyňyzda, synalyp görülmedi |
| Bufer garawuly | X11 we Wayland astyndaky GNOME | Ýok | Ýok |
| Açar faýllary üçin faýl açylyşynyň garawuly | Hawa (`.deb`, işe girizilýänçä öçük) | Ýok | Ýok |
| Howpsuzlyk çipine (TPM 2.0) baglanan seýf | Hawa, siz muny işe girizeniňizde | Ýok | Ýok |
| Redaktor plaginleri | VS Code-da we IntelliJ IDEA-da işledilip görüldi | Işlemegine garaşylýar, işledilip görülmedi | Işlemegine garaşylýar, işledilip görülmedi |

Windows-da siziň adyňyzdan işleýän programma seýf açyk durka onuň ýadyny okap bilýär. Seýfi ulanmaýan wagtyňyz gulplaň. Her setiriň aňyrsyndaky ulgam çagyryşlary we faýllaryň ýerleşýän ýerleri görkezilen doly tablisa [docs/PLATFORMS.md](../docs/PLATFORMS.md) faýlynda.

## <a name="what-this-does-not-stop"></a>claimtag nämeleriň öňüni almaýar

Şu gurluşyň her bir wersiýasynda üç zat açyk galýar. [docs/CHANNELS.md](../docs/CHANNELS.md) kompýuteriňizden daşary çykýan ähli ýollary birin-birin gözden geçirýär we nämäniň ýapykdygyny, nämäniň ýapyk däldigini aýdýar; doly sanaw [docs/THREAT-MODEL.md](../docs/THREAT-MODEL.md) faýlynda.

1. **Açary görmezden ulanýan gural.** Baglanan ýere dogry maskany iberýän islendik programmaňyz üçin broker maskanyň ýerine asyl nusgany goýýar. Şonuň üçin goşundyňyzy ýa-da `curl` programmasyny işledip bilýän AI guraly açary şol ýeke-täk ýerde ulanyp bilýär. Ol açaryň nämedigini bilip bilmez we ony başga ýere iberip bilmez. Žurnal her bir ulanylyşy ýazga alýar. Iň giň ýagdaý — maglumatlar bazasynyň paroly: maskasy bar bolan gural baglanan baza ulanyjysynyň ýerine ýetirmäge haky bolan islendik SQL buýrugyny ýerine ýetirip bilýär.

2. **Asyl nusga bar ýerde görnüşi üýtgedilen syr.** Gözleýji (matcher) belli syry açyk görnüşde we üç gata çenli adaty kodlamalaryň içinden tapýar. Elinde asyl nusga bolan programma ony tersine öwrüp biler, böleklere bölüp biler ýa-da şifrläp biler, muny hiç bir gözleýji bilmez. Hut şonuň üçin bu gurluş asyl nusgalary ilkibaşdan faýllardan daşarda saklaýar.

3. **Administrator hukukly zyýanly programma.** Root ýa-da administrator hukuklary bolan programma seýf açyk durka onuň ýadyny okap biler, programmalary çalşyp biler we parol jümläňizi ýazyp alyp biler. Şol bir kompýuterdäki hiç zat munuň öňüni almaýar.

Şularyň hem öňi alynmaýar:

- **Seýfiň bilmeýän we hiç zada meňzemeýän syry**, mysal üçin sözlemiň ortasynda ýönekeý sözlerden düzülen parol. Seýfden daşardaky ähli zat diňe daş görnüşine görä kesgitlenýär.
- **Buýrugyň işleýän wagty düzýän ýoly.** Hook buýrugy ol ýerine ýetirilmezden öň, shelliň okaýşy ýaly okaýar. Skriptiň näme açýandygyny ol görmeýär. Linux-da faýl açylyşynyň garawuly, siz ony işe girizen bolsaňyz, özüne aýdylan açar faýllary üçin muny ýapýar; guralyň `cron`, `systemd-run` ýa-da konteýnere tabşyran işi ondan sypyp geçýär.
- **Guralyň hooka rugsat bermeýän zady.** Grok Build, Windsurf, Kiro, Droid, Trae, Auggie we goose buýrugyň çykarýan ýazgysyny üýtgetmäge hooka rugsat bermeýär. Içinde syr bolan faýl ol ýerde açylmaýar, ýöne buýrugyň başga ýol bilen çykaran syry modele baryp ýetýär. Crush, Auggie we goose prompty togtatmaga hiç bir hooka rugsat bermeýär.
- **Hiç bir hooka habar berilmeýän zat**: guralyň käbir goşmaça haýyşlary, Codex-de buýrugyň heniz gutarmanka çykarýan ýazgysy (muny `claimtag agents install codex --system` ýapýar) we redaktoryň prompta öz-özünden goşýan zady. Her gural üçin sanaw [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md) faýlynda. [Derweze](../docs/GATE.md) iberilýän ähli zady görýär. Modeliniň hyzmaty üçin salgy bellemäge mümkinçilik bermeýän guralyň derwezesi ýok.
- **Hooklary öçürýän taslama.** Käbir gurallar munuň üçin sazlamany siziň ýaňy klonlan taslamaňyzdan alýar. Muny `claimtag doctor` görkezýär. `claimtag run --gate`, konteýner we tutuş kompýuter üçin hooklar (`--system`, Claude Code we Codex üçin) taslamanyň eli ýetmeýän ýerde.
- **Suratlar we PDF faýllary.** claimtag-daky hiç zat olary okamaýar. Arhiwleriň we Office resminamalarynyň içine seredilýär, ýöne 7z, rar ýa-da parolly faýlyň içine seredilmeýär.
- **Kompýuter (desktop) goşundylary we giňeltmäniň rugsady ýok saýtlar.**
- **Siziň adyňyzdan işleýän programma**, seýf hem siziň adyňyzdan işleýän hemme ýerde: Linux-da işläp düzmek üçin gurnamada, macOS-da we Windows-da bolsa islendik gurnamada. Ol seýfi togtadyp biler ýa-da onuň programmalaryny çalşyp biler. Linux üçin `.deb` paketi muny aýratyn ulgam ulanyjysy arkaly daraldýar. Öz gezeginde, şol seýf programmalaryňyz barada azrak zat görýär: olary faýly boýunça däl-de, ady boýunça tanaýar we ýerli porty olaryň haýsysynyň eýeleýändigini aýdyp bilmeýär ([docs/INSTALL.md](../docs/INSTALL.md), “What the service may do” bölümi).
- **Eýýäm syzan syr.** claimtag-y gurnamazyňyzdan öň açar git taryhynda ýa-da köne çatda bolan bolsa, ony üpjün edijisinde çalşyň. `claimtag scan --commits` şeýle açarlary repozitoriýiň taryhynda gözleýär.

## <a name="how-the-claims-are-checked"></a>Aýdylanlar nähili barlanýar

- Şu repozitoriýde `go test -race ./...` we `go test -race -tags e2e ./e2e/`. Başdan-aýak (end-to-end) testler hakyky programmalary işledýär we her bir faýlda hem çykarylan ýazgynyň her bir setirinde asyl nusga gözleýär.
- [`leak-bench/`](../leak-bench/) bukjasyndaky synag meýdançasy syzma ýollaryny gurala garşy işledip görýär we haýsylarynyň syzdyrýandygyny, şol sanda heniz hem syzdyrýanlaryny habar berýär. Ony `cd leak-bench && python3 run.py --tool claimtag` bilen işlediň.
- `packaging/test-agents.sh` hakyky Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code we Cline gurallaryny torsuz konteýnerde işe girizýär. Modeliň ornuny tutýan programma olardan syrlary bu ýerde belli bolan ähli usullar bilen soraýar we olaryň iberýän her bir haýyşyna seredilýär. Her bir ssenariý ilki claimtag-syz oýnalýar, bu şonda syryň çykyp gidýändigini görkezmek üçin edilýär.
- `packaging/test-isolation.sh` üzňe işledilýän konteýneriň içinden ogurlygy oýnap görkezýär. `packaging/test-shells.sh` tötänleýin buýruk setirlerini düzýär, hookuň rugsat berenlerini hakyky shellerde ýerine ýetirýär we goralýan faýlyň açylýandygyna ýa-da açylmaýandygyna syn edýär.
- Brauzer giňeltmesiniň hakyky seýf bilen geçirilýän Playwright testleri bar. Redaktor plaginleri VS Code-yň we IntelliJ IDEA-nyň içinde, wersiýa gözegçiliginiň hooklary bolsa hakyky git, Git LFS, Mercurial we Subversion bilen işledilýär.
- `packaging/test-deb.sh` we `packaging/test-units.sh` `.deb` paketini konteýnerde gurnaýar, ulanýar we aýyrýar. Ikinjisi muny hakyky systemd astynda edýär: şonda seýf öz aýratyn ulanyjysynyň adyndan işleýär, ondan bolsa eýesi, başga ulanyjy we AI guralynyň ornuny tutýan programma dürli zatlary soraýar.
- Hepdede bir gezek gözleýjiniň we maska kodunyň testleriniň özi hem synalýar: bir gural koda ownuk üýtgeşmeler girizýär we testleriň näçe üýtgeşmäni duýýandygyny sanaýar (soňky san [CONTRIBUTING.md](../CONTRIBUTING.md#tests-of-the-tests) faýlynda). Her gije gözleýjä we PostgreSQL brokeriniň SQL okaýan bölegine birnäçe minutlap adaty bolmadyk maglumatlar berilýär.

Ýokardakylaryň hemmesi Linux-da işledilýär. macOS-da unit testler we başdan-aýak testler, Windows-da bolsa unit testler GitHub-yň kompýuterlerinde işledilýär; soňky işledilişiň näme görkezendigi we ol ýerde heniz nämeleriň şowsuz gutarýandygy [docs/PLATFORMS.md](../docs/PLATFORMS.md) faýlynda saklanýar. Heniz geçirilmedik ýa-da barlanmadyk zatlar: daşarky barlag; islendik ulgamda uzak wagtlap gündelik ulanylyş; şol altysyndan başga AI gurallary; AI hyzmatyndaky hakyky hasap; hakyky çat saýty; Firefox we Edge; şol ikisinden başga redaktorlar.

## <a name="questions"></a>Soraglar

**Bu beýleki gurallardan nämesi bilen tapawutlanýar?** Şol bir meseläniň üstünde birnäçe gowy gural işleýär we käbirleri käbir ýerlerde has güýçli. [docs/COMPARISON.md](../docs/COMPARISON.md) olaryň adyny tutýar we nirede güýçlüdigini aýdýar.

**“AI guraly shell buýruklaryny ýerine ýetirip bilýän bolsa, syrlarymy barybir alyp biler.”**
Ol shell buýrugynyň ýetip bilýän ähli zadyny okap bilýär, şonuň üçin hemme zat syryň nirede durýandygyna bagly. Syr seýfe salnyp, faýllaryňyzda onuň maskasy goýlandan soň, asyl nusga hiç bir taslama faýlynda, hiç bir gurşaw üýtgeýäninde (environment variable), hiç bir buýruk setirinde we hiç bir žurnalda bolmaýar. Ol seýf faýlynda, şifrlenen görnüşde, we seýf hyzmatynyň ýadynda durýar; ol ýat bolsa Linux-da beýleki programmalaryňyz üçin ýapyk (munuň nirede gowşagrakdygyny [docs/PLATFORMS.md](../docs/PLATFORMS.md) aýdýar). `claimtag reveal` parol jümlesini soraýar, ol bolsa guralda ýok. Shell buýrugynyň heniz hem ýetip bilýän zady — seýfe hiç haçan aýdylmadyk syr we maska saklap bilmeýän açar faýly, mysal üçin `~/.aws/credentials`. Hook şeýle faýlyň adyny tutýan buýrugy ret edýär. Ýoly işleýän wagty düzýän buýruk üçin bolsa Linux-da islege görä ulanylýan faýl açylyşynyň garawuly bar.

**“Gural hakyky açar bilen näme edip bilýän bolsa, şonuň hemmesini barybir edip bilýär.”**
Siziň baglan ýeriňizde — hawa: claimtag giriş mümkinçiligini däl-de, giriş maglumatynyň özüni goraýar. Goşundyňyzy ýa-da `curl` programmasyny işledip bilýän gural, seýf açyk durka, baglamanyň rugsat berýän ýeke-täk hostuna, şol baglamadaky ýol prefiksiniň we metodlaryň çäginde haýyş iberip bilýär we olaryň her biri žurnalda bolýar. Onuň edip bilmeýän zady — açary ýany bilen äkitmek: ony başga hosta ibermek, commite ýa-da çata ýazmak ýa-da soňra başga ýerden ulanmak. Ters giden sessiýadan size okamaly žurnal galýar, yzyna düşüp gözlemeli açar galmaýar. Açaryň özüniň edip biljek zadyny çäklendirmek üçin üpjün edijisinde oňa az hukuk beriň we goşundyňyza gerek bolan iň dar ýoly baglaň. Üpjün edijiniň täze açarlary berýän ýoly baglansa, gural claimtag-yň hiç haçan görmedik açaryny alar.

**Meniň syrlarym eýýäm 1Password, Doppler, Infisical, SOPS ýa-da pass programmasynda dur.**
Olary şol ýerde saklaň. Bularyň her biri bahany `claimtag add` ýa-da `claimtag import -` buýrugyna pipe arkaly berip bilýär, şonuň üçin ol ýolda hiç haçan faýlda ýa-da üýtgeýände bolmaýar. Gerekli setirler [docs/RECIPES.md](../docs/RECIPES.md) faýlynda.

**Onuň içinde başga adamlaryň kody näçe?**
Programmalar Go-nyň standart kitaphanasyndan we Go taslamasynyň özüniň alyp barýan üç modulyndan ýygnalýar: `golang.org/x/crypto`, `golang.org/x/sys` we `golang.org/x/term`. Olara başga hiç hili kod goşulmaýar. Brauzer giňeltmesi, VS Code plagini we npm paketi özleri bilen bile gurnalýan hiç hili baglylygy (dependency) görkezmeýär; olary ýygnamak üçin gurallar wersiýalary berkidilen işläp düzüş baglylyklarydyr (development dependencies). JetBrains plagini IDE-niň berýän zadyny ulanýar.

**claimtag syrlarymy ýa-da haýsydyr bir maglumaty bir ýere iberýärmi?**
Ýok. Telemetriýa hem, hasap hem ýok. Seýf programmalaryňyzyň ondan soraýanlaryndan başga hiç hili tor haýyşyny ibermeýär: olar syry baglan hostuňyza we, AI guraly derweze bilen işe girizilende, onuň modeliniň hyzmatyna gidýär.

**Parol jümlesini ýatdan çykarsam näme bolar?**
Seýfdäki syrlar ýitýär. Dikeltmek mümkinçiligi ýok, başga göçürmesi hem ýok. Asyl nusgalary üpjün edijiňiziň dolandyryş panelinde ýa-da parol dolandyryjysynda hem saklaň. (Çipe baglanan seýfiň dikeldiş açary çipiň ornuny tutýar, parol jümlesiniň ornuny hiç haçan tutmaýar.)

**Biri seýf faýlymy göçürip alsa näme bolar?**
Oňa parol jümläňiz gerek, Argon2id bolsa her bir çaklamany haýalladýar. Linux-da mundan-da aňryk gidip bilersiňiz: `claimtag tpm bind` seýfi kompýuteriňiziň howpsuzlyk çipine baglaýar, şondan soň göçürme, haýsy parol jümlesi synalsa-da, başga hiç bir kompýuterde açylmaýar. [docs/INSTALL.md](../docs/INSTALL.md) faýlynyň “Binding the vault to the security chip” bölümine serediň.

**Goşundymy üýtgetmeli bolarynmy?**
Bir zady: onuň ýüz tutýan salgysyny. Goşundy açaryny öňküsi ýaly `.env` faýlyndan okaýar; ol açar indi maska, brokeriň salgysy bolsa `claimtag run` buýrugynyň belleýän gurşaw üýtgeýäninden gelýär.

**Goşundym HTTP API bilen däl-de, maglumatlar bazasy bilen işleýär.**
PostgreSQL üçin aýratyn broker bar: [Ilkinji ädimler](#first-steps) bölümine serediň. Beýleki maglumatlar bazalary heniz goldanmaýar. Broker arkaly geçirip bolmaýan syry hem faýllardan we promptlardan daşarda saklap bolýar, ýöne onda goşundyňyza asyl nusganyň özi gerek bolýar, asyl nusga bolsa nirede dursa, şol ýerden syzyp biler.

**AI guraly syry seýfiň özünden sorap bilermi?**
Sorap biler. Asyl nusgany diňe `reveal` gaýtarýar, `reveal` üçin bolsa parol jümläňiz gerek, ol guralda ýok. Her bir haýyş žurnala ýazylýar. Parol jümlesini hiç haçan AI guralyna ýazmaň.

**Maskany commit etmek howpsuzmy?**
Hawa. Ol tötänleýin döredilýär we seýfiňiz bolmasa hiç zady açmaýar.

## <a name="documents"></a>Resminamalar

[ARCHITECTURE](../docs/ARCHITECTURE.md) · [Slides](../docs/presentation/claimtag.pdf) · [SPEC](../docs/SPEC.md) · [CHANNELS](../docs/CHANNELS.md) · [THREAT-MODEL](../docs/THREAT-MODEL.md) · [DETECTION](../docs/DETECTION.md) · [FORMATS](../docs/FORMATS.md) · [VCS](../docs/VCS.md) · [COMPARISON](../docs/COMPARISON.md) · [PLATFORMS](../docs/PLATFORMS.md) · [INSTALL](../docs/INSTALL.md) · [CRYPTO](../docs/CRYPTO.md) · [PROTOCOL](../docs/PROTOCOL.md) · [BROKER](../docs/BROKER.md) · [CLIPBOARD](../docs/CLIPBOARD.md) · [GUARD](../docs/GUARD.md) · [INTEGRATIONS](../docs/INTEGRATIONS.md) · [GATE](../docs/GATE.md) · [ISOLATION](../docs/ISOLATION.md) · [EDITORS](../docs/EDITORS.md) · [RECIPES](../docs/RECIPES.md) · [PERFORMANCE](../docs/PERFORMANCE.md) · [RELEASE](../docs/RELEASE.md)

## <a name="contributing"></a>Goşant goşmak

Issue we pull request-ler hoş garşylanýar, macOS we Windows kompýuterlerinden gelýän habarlar bolsa häzir aýratyn peýdaly. Ilki [CONTRIBUTING.md](../CONTRIBUTING.md) faýlyny we [özüňi alyp baryş kadalaryny](../CODE_OF_CONDUCT.md) okaň. Üýtgeşmeleriň sanawy [CHANGELOG.md](../CHANGELOG.md) faýlynda.

## <a name="security"></a>Howpsuzlyk

Gowşak ýer tapsaňyz, bu barada köpçülige açyk däl görnüşde habar bermegiňiz haýyş edilýär. [SECURITY.md](../SECURITY.md) faýlyna serediň.

## <a name="license"></a>Ygtyýarnama

MIT. [LICENSE](../LICENSE) faýlyna serediň. Programmalar ýygnalanda ulanylýan Go modullarynyň ygtyýarnamasy [NOTICE](../NOTICE) faýlynda.
