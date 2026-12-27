# <picture><source media="(prefers-color-scheme: dark)" srcset="../docs/media/logo-dark.svg"><img src="../docs/media/logo.svg" alt="claimtag" width="360"></picture>

Languages: [English](../README.md) / [Русский](README.ru.md) / [Беларуская](README.be.md) / [Қазақша](README.kk.md) / [Українська](README.uk.md) / [Polski](README.pl.md) / [Deutsch](README.de.md) / [Română](README.ro.md) / **Eesti** / [Latviešu](README.lv.md) / [Lietuvių](README.lt.md) / [ქართული](README.ka.md) / [Հայերեն](README.hy.md) / [Azərbaycanca](README.az.md) / [Кыргызча](README.ky.md) / [Тоҷикӣ](README.tg.md) / [Türkmençe](README.tk.md) / [O‘zbekcha](README.uz.md) / [日本語](README.ja.md) / [Türkçe](README.tr.md)

> See on ingliskeelse README tõlge. Kui tekstid lähevad lahku, on õige ingliskeelne tekst. Tõlge on tehtud masinaga ja ükski inimene, kelle emakeel on eesti keel, ei ole seda veel lugenud: parandused on teretulnud.

<!-- translated from README.md, stamp 55371f522bca44d8 -->

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)
![Platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

**claimtag hoiab sinu päris API-võtmed ja paroolid tehisintellekti (TI) tööriistadest eemal.**

Sinu projekti failides on juhuslikud **maskid**, näiteks `ctag_k3v7x2m4q5w6z3b6n5c4d2f7g3`. Päris väärtused ehk **originaalid** on kohalikus **seifis** (ingl *vault*) sinu enda arvutis. Originaal läheb seifist välja ainult sihtkohta, mille sa oled heaks kiitnud, või siis, kui sa ise seda oma paroolifraasiga küsid.

Nii et kui koodi kirjutav TI-tööriist loeb sinu faili `.env`, käivitab käsu `printenv`, kleebib sinu konfiguratsiooni oma konteksti või paneb selle gitis commit’i, saab ta maskid. Mask ei ava midagi.

![Terminali ekraanisalvestis. Failis .env on näha kaks väljamõeldud saladust. Pärast käsku claimtag import .env on samas failis kaks maski, mille alguses on ctag_. Seejärel palutakse Claude Code’il projekt juurutada. Claude Code loeb faili .env ja saab need kaks maski. Ta proovib avada faili ~/.aws/credentials ja claimtag keeldub.](../docs/media/demo.gif)
*Kahest saladusest saavad maskid. Claude Code loeb faili ja saab maskid. Kui ta proovib avada kaitstud faili, siis claimtag keeldub. ([Sama videona](../docs/media/demo.mp4))*

Otsitakse ka neid saladusi, mida seifis veel ei ole: konksudega (ingl *hooks*: tööriist kutsub enne või pärast oma sammu välja teise programmi) kaheksateistkümnes koodi kirjutavas TI-tööriistas, väravaga (ingl *gate*) TI-mudelite teenuste ees, brauserilaiendusega vestlussaitidel, enne iga commit’i ja push’i ning sinu redaktoris.

> **Olek: varajases järgus.** Versioon 0.1, üks arendaja, välist turvaülevaatust ei ole veel olnud. Testitud süsteem on Linux; macOS-i ja Windowsi tugi on katseline. Ükski tööriist ei saa lubada, et mitte midagi ei leki, ja ka see siin ei luba seda: loe jaotist [Mida see ei peata](#what-this-does-not-stop), enne kui sa sellele lootma jääd.

## <a name="contents"></a>Sisukord

- [Kellele see on mõeldud](#who-it-is-for)
- [Probleem ühe minutiga lahti seletatud](#the-problem-in-one-minute)
- [Kuidas see töötab](#how-it-works)
- [Proovi järele kahe minutiga](#see-it-in-two-minutes)
- [Milline see välja näeb](#what-it-looks-like)
- [Paigaldamine](#install): [Linux](#linux) · [macOS](#macos) · [Windows](#windows) · [Eemaldamine](#remove-it)
- [Esimesed sammud](#first-steps)
- [Ühenda oma tööriistad](#connect-your-tools)
- [Igapäevased käsud](#everyday-commands)
- [Mis on komplektis](#what-is-in-the-box)
- [Linuxi, macOS-i ja Windowsi võrdlus](#linux-macos-and-windows-compared)
- [Mida see ei peata](#what-this-does-not-stop)
- [Kuidas väiteid kontrollitakse](#how-the-claims-are-checked)
- [Küsimused](#questions)

## <a name="who-it-is-for"></a>Kellele see on mõeldud

| Kui sa… | aitab claimtag sellega, et… |
| --- | --- |
| **ehitad TI abil ja turvalisus on sulle uus teema** („vibe coding“ Claude Code’i, Codexi, Copiloti või muu sarnase tööriistaga) | hoiab sinu võtmed TI käeulatusest väljas, ilma et sa peaksid õppima, kuidas saladused lekivad. Käivitad ühe korra mõned käsud; pärast seda on sinu failis `.env` maskid ja sinu rakendus töötab edasi. |
| **oled arendaja, kes kleebib logisid ja konfiguratsiooni vestlussaitidele** | maskib saladuse brauseris, kui sa selle kleebid, tipid, lohistad või manustad, ja küsib sinult selle kohta, mis ainult näeb saladuse moodi välja. |
| **töötad tiimis või teed kliendiprojekte** | muudab gitti pandud või teistega jagatud konfiguratsioonifaili ohutuks: mask gitis, ekraanipildil või piletis ei ava midagi. |
| **haldad avatud lähtekoodiga projekti** | laseb sul TI-tööriistu repositooriumis kasutada nii, et sinu enda avaldamistokenid ei ole failides, mida need tööriistad loevad. |
| **tahad teada, mida sinu tööriistad tegid** | peab logi selle kohta, milline programm mida seifilt küsis ja mida ta sai. Logis ei ole kunagi ühtegi saladust. |

Sa ei pea tundma krüptograafiat ega oma koodi palju muutma. Rakenduses muutub ainult üks asi, aadress, mille poole see pöördub: teenusepakkuja asemel on seal seifi kohalik vahendaja (ingl *broker*).

## <a name="the-problem-in-one-minute"></a>Probleem ühe minutiga lahti seletatud

Koodi kirjutav TI-tööriist töötab nii, et loeb sinu faile ja käivitab käske. Sinu võtmed on nendes failides ja nende käskude keskkonnas. Nii jõuavad võtmed tööriista konteksti ja sealt võivad need minna mudeli pakkujale, logisse, commit’i või mis tahes teksti kätte, mis tööriistale ütles, mida järgmisena teha.

Kui ütled tööriistale „ära loe faili `.env`“, on sellest natuke abi. Kui tööriist käivitab käsu `cat`, `grep` või `printenv` või sinu testid, siis sellest abi ei ole.

claimtag läheb teist teed: **võtit ei ole seal, kust seda lugeda saaks.**

Kaitstud on **pääsuandmed, mitte juurdepääs**. Tööriist, mis saab sinu rakendust käivitada, saab endiselt teha sinu rakenduse päringuid sellesse ühte sihtkohta, mille sa heaks kiitsid, ja logi näitab neist igaüht. Võtit ei saa ta lugeda, endale jätta ega kuhugi mujale viia.

## <a name="how-it-works"></a>Kuidas see töötab

![Võtme teekond kuues sammus. Võti läheb failist .env seifi ja välja tuleb mask. Projekt, TI-tööriist, git ja vestlus näevad ainult maski. Sinu rakendus saadab maski seifile. Seif kontrollib, kes küsib ja kuhu päring läheb, paneb võtme sisse ja pöördub heakskiidetud teenuse poole.](../docs/media/workflow.png)
*Võti läheb seifi ja sealt teenusele, mille sa heaks kiitsid. Sinu projekt, TI-tööriist, git ja vestlus saavad maski.*

Sama üksikasjalikumalt:

1. **Salvestamine.** `claimtag add NAME` küsib väärtust nii, et seda ei ole tippimisel näha, ja annab selle seifile. Seif krüptib väärtuse võtmega, mis on tuletatud sinu paroolifraasist (Argon2id, AES-256-GCM; [docs/CRYPTO.md](../docs/CRYPTO.md)), ja hoiab lahtilukustatud võtit mälus, mida ei lubata kettale saalealasse (ingl *swap*) kirjutada.
2. **Maskimine.** Seif teeb saladusele juhusliku maski. `claimtag mask-file .env` asendab originaali sinu failides selle maskiga. Maskis ei ole midagi, mis oleks saladusest tuletatud.
3. **Sidumine.** `claimtag bind` määrab, kuhu saladus minna võib: üks host, URL-i tee eesliide, meetodid ja päis, milles see liigub. Kõik muu lükatakse tagasi. Käsk küsib uuesti sinu paroolifraasi, sest seos (ingl *binding*) on sinu heakskiit sihtkohale ja ükski programm ei tohiks saada seda sinu eest anda.
4. **Kasutamine ilma avaldamata.** Sinu rakendus saadab oma päringu koos maskiga vahendajale, mis on seifi sees. Vahendaja kontrollib, kes pöördub, kontrollib seost, vahetab maski originaali vastu ja teeb HTTPS-päringu ise. Originaal ei ole kunagi sinu rakenduse käes.
5. **TI-tööriista valvamine.** Konksud vaatavad, mida tööriist kohe tegema hakkab. Need keelavad kutse, mis avaks kausta `~/.ssh` või `~/.aws`, mõne teise programmi sisselogimisandmete faili (git, npm, brauser ja palju muid) või failitee, mille sa ise lisad. Need peatavad viiba (ingl *prompt*), milles on saladus, ja maskivad selle, mida fail või käsk tagasi annab, seal, kus tööriist seda võimaldab.
6. **Saadetava valvamine.** `claimtag run --gate` paneb TI-tööriista ja selle mudeli teenuse vahele värava. Iga tekst, mille tööriist sinna saadab, otsitakse läbi ja selles olevad saladused võetakse teel välja ([docs/GATE.md](../docs/GATE.md)).
7. **Leidmine.** Seifis olev saladus leitakse kindlalt üles, nii avatekstina kui ka tavaliste kodeeringute seest (base64, hex, URL-kodeering ja teised). Saladust, mida seif ei tunne, hinnatakse välimuse järgi: otsitakse [117 võtmeliigi](../docs/FORMATS.md) kujusid ning väärtusi, mis on saladuse jaoks mõeldud kohas ([docs/DETECTION.md](../docs/DETECTION.md)).
8. **Pöörduja kontrollimine.** Iga seifile tehtud päringut kontrollitakse selle järgi, mida operatsioonisüsteem ise vastab küsimusele „milline kasutaja on selle ühenduse teises otsas“. Mitte midagi sellest, mida pöörduja enda kohta ütleb, ei usaldata.
9. **Logimine.** Iga päring läheb auditilogisse koos programmiga, mis selle tegi, ja tulemusega. `claimtag log` näitab seda. Logis ei ole kunagi ühtegi väärtust.

Originaali annavad sulle kaks käsku: `claimtag reveal NAME` kuvab selle terminalis ja Linuxis annab `claimtag clipboard copy NAME` selle välja üheks kleepimiseks. Mõlemad küsivad uuesti sinu paroolifraasi.

![claimtagi osad sinu arvutis. Teenuses claimtagd on vahendaja, seif, tuvastaja, auditilogi ja värav; seifi failis on originaalid krüptitud. Sinu rakendus pöördub vahendaja ja TI-tööriist värava poole aadressil 127.0.0.1. Brauserilaiendus kasutab programmi claimtag-host; terminal, git, redaktor ja TI-tööriista konksud kasutavad käsku claimtag; mõlemad jõuavad teenuseni claimtagd kohaliku sokli kaudu. Arvutist viib välja kaks joont: vahendajast heakskiidetud teenusteni, mis saavad originaali, ja väravast TI-teenusteni, mis saavad maskid. Käsuga claimtag run --isolated on TI-tööriist konteineris, mille ainus tee välja on claimtagd.](../docs/media/architecture.png)
*claimtagi osad sinu arvutis ja kaks teed sealt välja. Vahendaja pöördub võtmega nende teenuste poole, mille sa heaks kiitsid. Värav annab teksti TI-teenusele edasi ilma nende saladusteta, mille ta leidis.*

[docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) selgitab osi ja saladuste otsimist, jälgib üht päringut läbi vahendaja ja üht tööriista kutset läbi konksu ning ütleb, kus iga osa koodis asub. Sama on olemas [slaididena](../docs/presentation/claimtag.pdf), ka [PowerPointi jaoks](../docs/presentation/claimtag.pptx).

## <a name="see-it-in-two-minutes"></a>Proovi järele kahe minutiga

Kui Go on paigaldatud, käivitavad need käsud ajutises kaustas väljamõeldud saladustega demo ega puutu midagi, mis on sinu oma:

    git clone https://github.com/parv06/claimtag.git && cd claimtag
    go build -o bin/ ./cmd/... && scripts/demo.sh

Kõige olulisem osa:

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

TI-tööriist, mis seda faili loeb, commit, milles see fail on, või vestlusse kleebitud tekst kannab nüüd edasi ainult maske.

## <a name="what-it-looks-like"></a>Milline see välja näeb

**Vestluslehel.** Brauserilaiendus vaatab teksti üle, enne kui leht selle saab.

![Kahe akna ekraanisalvestis. Failist .env kopeeritakse kaks rida ja kleebitakse ühe lehe sõnumikasti. Kasti jõuab APP_NAME=shop ja maksevõtme asemel mask, mille alguses on ctag_. Seejärel kleebitakse rida, milles on meiliparool. claimtag küsib enne üle ja pärast klõpsu nupul Insert masked jõuab kasti parooli asemel märkus, et claimtag on selle peitnud.](../docs/media/chat.gif)
*Kleepimine failist `.env` vestluslehele. Seif tunneb maksevõtit, seega jõuab kasti selle mask. Meiliparooli seif ei tunne, seega küsib claimtag enne üle.*

**Redaktoris.** Plugin märgib saladuse ära kirjutamise ajal.

![VS Code, milles on avatud fail config.yml. Mask, mille alguses on ctag_, on märgistuseta. Meiliparooli all on kollane joon. Maksevõtme all on punane joon ja selle juures teade, et siin on võtme originaal, et see on igaühel, kes seda faili loeb, ja et selle asemele võib panna maski. Olekuriba loendab kaks leidu.](../docs/media/shot-editor.png)
*Punane: originaal seifist. Kollane: väärtus, mis näeb välja nagu saladus ja mida seif ei tunne. Teates on saladuse nimi, mitte kunagi selle väärtus.*

| Laienduse hüpikaken | Seadistuse kontroll |
| --- | --- |
| ![claimtagi brauserilaienduse hüpikaken, mis on avatud ühel lehel. Selles on kirjas, et seif on lukust lahti ja et sait on kaitstud. Lüliti Protect this site on sees. Pealkirja Last found all on PAYMENT_API_KEY koos oma maskiga ja üks väärtus, mis peideti.](../docs/media/shot-popup.png) | ![Käsu claimtag doctor väljund. See käib läbi seifi teenuse, failid ja kaustad, käsu claimtag, TI-tööriistad, selle projekti, brauserid ja selle arvuti. Viimane rida loendab vead ja hoiatused.](../docs/media/shot-doctor.png) |
| Seifi olek, selle saidi lülitid ja see, mis viimati leiti. | `claimtag doctor` kontrollib, mis on seadistatud, ning ütleb, mis on puudu ja kuidas see lisada. |

Need on päris programmid, salvestatud võrguta konteineris ja väljamõeldud saladustega. Ainult Claude Code’i mudelit mängib asendaja ja vestlusleht on testleht. Ooteajad on välja lõigatud. Aknaraamid, hiirekursor, klahvivihjed ning peened jooned saladuste ja maskide ümber on lisatud hiljem.

## <a name="install"></a>Paigaldamine

Üheski paketiregistris ega poes ei ole veel midagi, seega ehitab iga allolev paigaldus programmid sellest repositooriumist. Sul peavad olema [Go](https://go.dev/dl/) ja git: Go 1.27.5 või uuem, või ka vanem alates versioonist 1.21, mis laadib vajaliku versiooni ise alla. Ükski neist paigaldustest ei küsi administraatoriõigusi. Kui [väljalasete lehel](https://github.com/parv06/claimtag/releases) on failid olemas, võid võtta hoopis need ([milline võtta ja kuidas seda kontrollida](../docs/INSTALL.md#from-a-release)).

### <a name="linux"></a>Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # ehitab programmid kausta ~/.local/bin
    claimtag service install         # käivitab seifi sisselogimisel (systemd), küsib enne luba

Ubuntus ja Debianis saab selle asemel kasutada `.deb`-paketti, mille puhul töötab seif eraldi süsteemikasutajana. See on tugevam lahendus ja selleks on vaja `sudo` õigusi. Vaata [docs/INSTALL.md](../docs/INSTALL.md).

### <a name="macos"></a>macOS

    brew install go git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # ehitab programmid kausta ~/.local/bin
    export PATH="$HOME/.local/bin:$PATH"      # pane see rida faili ~/.zshrc
    claimtag service install         # käivitab seifi sisselogimisel (launchd), küsib enne luba

### <a name="windows"></a>Windows

PowerShellis, Windows 11 või Windows 10 hiljutise versiooniga:

    winget install GoLang.Go Git.Git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    powershell -ExecutionPolicy Bypass -File scripts\install.ps1

Ava uus terminal, seejärel:

    claimtag service install         # käivitab seifi sisselogimisel, küsib enne luba

**macOS-i ja Windowsi tugi on katseline.** Nende teste käivitatakse GitHubi Maci ja Windowsi arvutites ning [docs/PLATFORMS.md](../docs/PLATFORMS.md) ütleb, mida viimane testikäivitus näitas. Ükski inimene ei ole claimtagi seal veel igapäevaselt kasutanud. Mõned kaitsed on seal nõrgemad; millised, seda ütleb [võrdlus](#linux-macos-and-windows-compared).

### <a name="remove-it"></a>Eemaldamine

Võta kõigepealt välja konksud. Enamik TI-tööriistu peatab iga viiba, kui konksu taga olevat programmi enam ei ole.

    claimtag agents remove all --user    # sinu TI-tööriistade konksud
    claimtag precommit uninstall         # igas repositooriumis, kus on claimtagi konksud
    claimtag service uninstall           # käivitumine sisselogimisel

Maskid sinu failides jäävad maskideks: enne viimast neist ridadest, mis Linuxis ja macOS-is seifi peatab, võta käsuga `claimtag reveal NAME` tagasi see, mida sul veel vaja on. Seejärel kustuta programmid. [docs/INSTALL.md](../docs/INSTALL.md) ütleb, kus kõik asub ja kuidas `.deb`-paketti eemaldada.

## <a name="first-steps"></a>Esimesed sammud

Igas süsteemis ühtemoodi:

    claimtag init                    # loo seif, vali paroolifraas
    claimtag import .env             # salvestab faili saladused ja paneb faili maskid

Või üks saladus korraga:

    claimtag add STRIPE_KEY          # väärtust küsitakse varjatult; see ei ole kunagi argument
    claimtag mask-file .env          # sinu failis on nüüd mask

Ütle, kuhu originaal minna võib, ja käivita oma rakendus vahendaja kaudu. `bind` küsib sinu paroolifraasi ja selle käsu pead tippima oma enda terminalis: seif ei võta seda vastu käsult, mille käivitab TI-tööriist.

    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1/ --header Authorization --header-scheme Bearer
    claimtag run -- npm start        # rakendus leiab vahendaja aadressi muutujast CLAIMTAG_URL_STRIPE

Rakenduses kasuta aadressi `https://api.stripe.com` asemel muutujat `CLAIMTAG_URL_STRIPE` ja saada failist `.env` loetud võtit nagu varemgi. Võti, mille rakendus saadab, on nüüd mask.

Sama toimib ka PostgreSQL-i parooliga:

    claimtag bind DB_PASSWORD --alias db --scheme postgres --host db.example.com --database shop --user app
    claimtag run -- npm start        # rakendus leiab vahendaja muutujatest CLAIMTAG_PGHOST ja CLAIMTAG_PGPORT

Rakendus loob ühenduse selle aadressiga, mitte hostiga `db.example.com`, ja kasutab paroolina maski. Seif logib päris serverisse sisse kontrollitud TLS-ühenduse kaudu. Mõlema kontrollid ja piirangud on failis [docs/BROKER.md](../docs/BROKER.md).

Pärast väljalogimist või taaskäivitamist on seif lukus. `claimtag unlock` avab selle.

## <a name="connect-your-tools"></a>Ühenda oma tööriistad

**Koodi kirjutavad TI-tööriistad.** claimtag kirjutab iga tööriista konksud sinu eest, näitab iga muudatuse enne ette ja küsib luba:

    claimtag agents                      # toetatud tööriistad ja see, millised neist on selles arvutis
    claimtag agents install all --user   # konksud neile kõigile, sinu enda sätetes
    claimtag doctor                      # ütleb, kas kõik on paigas

Codex käivitab konkse alles pärast seda, kui oled need seal käsuga `/hooks` heaks kiitnud. Toetatud on Claude Code, Codex, Gemini CLI, Antigravity, Qwen Code, GitHub Copilot, Grok Build (varem Cursor), Windsurf ja Devin, Kiro, Droid, Trae, Crush, Auggie, goose, OpenCode, Kilo Code, Amp ning käsureal töötav Cline. Kuus neist on koos claimtagiga päriselt käivitatud, nii et mudeli asemel oli asendaja: Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code ja Cline. See, mille saavad teised, on kirjutatud iga tööriista enda dokumentatsiooni järgi ja seda **ei ole päris programmiga käivitatud**. See, mida konks teha tohib, on tööriistati väga erinev; tabel on failis [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md).

![Claude Code terminalis; tal on palutud projekt juurutada. Tema käsk cat .env saab kaks maski, mille alguses on ctag_. Tema käsk cat ~/.aws/credentials peatatakse claimtagi teatega, et ~/.aws on kaitstud failiteede loendis ja et kui faili on tõesti vaja, tuleb küsida kasutajalt.](../docs/media/shot-agent.png)
*Claude Code loeb faili `.env` ja saab maskid. Käsk, mis avaks kausta `~/.aws`, keelatakse ja tööriistale öeldakse, miks.*

**Värav sellele, mida tööriistad saadavad.** Tööriistad teevad ka päringuid, millest ühelegi konksule ei teatata, näiteks kõrvalküsimuse korral. Värav vaatab läbi iga päringu, mille tööriist saadab oma mudeli teenusele, ja võtab selle tekstist saladused välja:

    claimtag run --gate -- claude        # samamoodi codex ja gemini

Kasuta seda koos konksudega. Teiste tööriistade ja sinu enda programmide sätted on failis [docs/GATE.md](../docs/GATE.md).

**Võrguta konteiner (Linux, koos Dockeriga).** See on kõige tugevam lahendus. Tööriist näeb üht projekti ja mitte midagi muud sinu omast ning selle ainus tee välja viib läbi värava ja nende hostideni, mille sa oled sidunud:

    claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude

[docs/ISOLATION.md](../docs/ISOLATION.md) ütleb, mida ette valmistada, mida tööriist seal sees saab ja kuidas teha teistes süsteemides sama virtuaalmasinaga.

**Brauser.** Ehita laiendus kaustas `extension/` (`npm install && npm run build`, selleks peavad olema Node.js ja Go), laadi see Chrome’i, Edge’i või Firefoxi ja luba sellel seejärel seifiga ühendust võtta:

    claimtag browser install --extension-id ID        # Chrome, Edge, Brave
    claimtag browser install --browser firefox

Laiendus töötab oma loendis olevate TI-teenuste vestlussaitidel, igal muul saidil pärast üht klõpsu („Protect this site“) ja kõigil saitidel, kui sa selle sisse lülitad. See, mida seif tunneb, asendatakse maskiga, kui sa selle kleebid, tipid, lohistad või manustad. Selle kohta, mis ainult näeb saladuse moodi välja, küsib laiendus sinult ja selleks ei ole tal seifi vaja. Ta küsib ka siis, kui saladus on arhiivi või Office’i dokumendi sees, sest seal ei saa midagi maskida.

**Git ja muu versioonihaldus.** `claimtag precommit install` lisab repositooriumile, milles sa parasjagu oled, kolm konksu: commit’i failide jaoks, selle sõnumi jaoks ja kõige jaoks, mille push ära saadaks. Need peatavad töö, kui leiavad saladuse, mida seif tunneb, üldtuntud võtme kuju või väärtuse, mis on saladuse jaoks mõeldud kohas. Iga commit’i jaoks ette valmistatud faili (ingl *staged*) võrreldakse seifiga: ka pilti või andmebaasifaili, mis tahes suurusega faili ja faili, mille `.claimtagignore` kõrvale jätab. `claimtag scan --commits` käib läbi juba olemasoleva ajaloo. Mercuriali, Subversioni, sinu enda serveri ja raamistiku [pre-commit](https://pre-commit.com) kohta loe failist [docs/VCS.md](../docs/VCS.md).

**Lõikelaud (Linux).** `claimtag clipboard install` paneb valvuri käivituma iga kord, kui sa töölauale sisse logid. Kui kopeerid teksti, milles on seifile tuntud saladus, saab lõikelaud sama teksti, milles on saladuse asemel mask. `claimtag clipboard copy NAME` on nendeks kordadeks, kui sa tahad just originaali: üks kleepimine ja siis on see kadunud. See töötab X11 all ja GNOME’is Waylandi all; [docs/CLIPBOARD.md](../docs/CLIPBOARD.md) ütleb, mida see ei suuda.

**Võtmefailid, mida ei saa maskida (Linux, valikuline).** Failis `~/.aws/credentials` ja SSH privaatvõtmetes peab olema päris väärtus. `.deb`-pakett paigaldab programmi `claimtag-guard`, väikese root-õigustes teenuse, mis on välja lülitatud, kuni sa selle sisse lülitad. Enne kui selline fail avatakse, küsib Linuxi tuum sellelt teenuselt luba ja teenus keeldub, kui avaja on programm, mille käivitas TI-tööriist, ükskõik milline käsk välja nägi:

    sudo claimtag-guard check                      # ütleb, mida sätted katavad; ei muuda midagi
    sudo systemctl enable --now claimtag-guard

See ei lase sinu TI-tööriistal käivitada ka käske `aws`, `gcloud` ega `gh` sinu salvestatud sisselogimisega ja seepärast on see sinu otsustada. [docs/GUARD.md](../docs/GUARD.md) loetleb, mille see peatab ja mis sellest mööda pääseb.

**Redaktorid.** VS Code’i ja JetBrainsi IDE-de pluginad on kaustas `editors/` ning `claimtag lsp` on keeleserver Neovimi, Vimi, Helixi, Emacsi, Sublime Texti, Kate’i ja teiste jaoks ([docs/EDITORS.md](../docs/EDITORS.md)). Need märgivad kirjutamise ajal ära originaalid ja selle, mis näeb välja nagu saladus, panevad ühe klõpsuga asemele maski või uue saladuse seifi ning ütlevad, mille asemel mask on. Need kaks pluginat saavad maskid asemele panna igal salvestamisel.

## <a name="everyday-commands"></a>Igapäevased käsud

| Käsk | Mida see teeb |
| --- | --- |
| `claimtag status` | Kas seif töötab, kas see on lukust lahti |
| `claimtag add NAME` / `remove NAME` / `list` | Saladuste haldamine. `list` näitab nimesid ja maske, mitte kunagi väärtusi |
| `claimtag import .env` | Salvestab kõik `.env`-faili saladused ja paneb faili maskid. `--prefix shop_` hoiab kahe projekti nimed lahus |
| `claimtag mask-file FILE…` | Asendab failides teadaolevad originaalid maskidega |
| `claimtag scan [FILE…]` | Teatab originaalidest ja sellest, mis näeb välja nagu saladus. Ei muuda midagi |
| `claimtag scan --project` | Sama, kuid projekti iga faili kohta, ka arhiivide ja Office’i dokumentide sees. `--staged` kontrollib seda, mille `git commit` salvestaks, `--commits` giti repositooriumi ajalugu, `--ai-tools` sättefaile, mida TI-tööriistad hoiavad. `--json` ja `--sarif` on teiste programmide jaoks |
| `claimtag precommit install` / `uninstall` | Peatab giti või Mercuriali konksudega commit’i, milles on saladus, ja giti puhul ka push’i |
| `claimtag agents install all --user` / `remove all --user` | Paneb claimtagi konksud selle arvuti TI-tööriistadesse või võtab need välja |
| `claimtag doctor` | Kontrollib teenust, seifi, iga TI-tööriista konkse ja projekti ning ütleb, kuidas parandada seda, mis on valesti |
| `claimtag filter` | Kopeerib standardsisendi standardväljundisse nii, et originaalid on maskitud |
| `claimtag bind NAME …` | Määrab, kuhu vahendaja võib saladuse saata |
| `claimtag run -- COMMAND` | Käivitab käsu nii, et selle keskkonnas on vahendaja aadressid. `--gate` käivitab TI-tööriista nii, et see, mida ta oma mudelile saadab, puhastatakse, `--isolated` käivitab selle võrguta konteineris |
| `claimtag protect PATH…` / `unprotect PATH…` | Lisab failitee, mida ükski TI-tööriist avada ei tohi, või võtab selle loendist maha. `claimtag protect` üksi näitab loendit |
| `claimtag lock` / `unlock` | Paneb seifi lukku ja avab selle |
| `claimtag passphrase` | Vahetab paroolifraasi. Seif saab uue võtme ja iga saladus krüptitakse uuesti |
| `claimtag tpm status` / `bind` / `unbind` | Linux: seob seifi selle arvuti turvakiibiga, nii et seifi faili koopia ei avane kusagil mujal. `claimtag recover` avab selle taastevõtmega, kui kiipi enam ei ole |
| `claimtag log` | Kes mida küsis |
| `claimtag reveal NAME` | Kuvab originaali, kui paroolifraas on uuesti sisestatud |
| `claimtag clipboard watch` | Linux: vahetab kopeeritud saladuse selle maski vastu. `clipboard install` paneb selle sisselogimisel käivituma; `clipboard copy NAME` paneb originaali lõikelauale üheks kleepimiseks |
| `claimtag service install` / `uninstall` / `status` | Käivitab seifi sisselogimisel |
| `claimtag lsp` | Keeleserver, mille käivitab redaktor |
| `claimtag completion bash` / `zsh` | Väljastab skripti, mis täiendab sinu kestas (ingl *shell*) käske ja valikuid |
| `claimtag-guard check` / `status` / `log` | Linux, root-õigustes: failiavamise valvuri sätted, olek ja keelatud avamiste logi |

`claimtag` ilma argumentideta loetleb kõik käsud.

![Käsu claimtag log -n 5 väljund: tabel, milles on aeg, toiming, tulemus, programm, saladus ja see, mida programm sai. Neljal real maskis claimtag teksti Claude Code’i jaoks. Ühel real keelati käsk, milles on nimetatud ~/.aws, ja midagi ei saadud.](../docs/media/shot-log.png)
*`claimtag log` ütleb, milline programm mida küsis ja mida ta sai.*

## <a name="what-is-in-the-box"></a>Mis on komplektis

| Osa | Mida see teeb | Kus |
| --- | --- | --- |
| `claimtagd` | Seifi teenus, HTTP API-de ja PostgreSQL-i vahendajad ning väravad TI-teenuste juurde | `cmd/claimtagd` |
| `claimtag` | Käsurida | `cmd/claimtag` |
| TI-tööriistade konksud | Keelavad kutsed, mis avaksid kaitstud failitee, peatavad viibad, milles on saladus, maskivad tööriista väljundi | `claimtag agents`, `plugins/` |
| Isoleeritud käivitus | Linux, koos Dockeriga: TI-tööriist konteineris, mille ainus tee välja on värav ja vahendaja | `claimtag run --isolated` |
| MCP-server | Laseb TI-tööriistal maske loetleda ja teada saada, kuidas vahendaja poole pöörduda. Ainult lugemiseks | `claimtag mcp` |
| Brauserilaiendus | Maskib saladused, kui sa need veebilehele kleebid, tipid, lohistad või manustad | `extension/` |
| Redaktoripluginad, keeleserver | Märgivad ära originaali ja selle, mis näeb välja nagu saladus, panevad asemele maski, ütlevad, mille asemel mask on | `editors/`, `claimtag lsp` |
| Versioonihalduse konksud | Kontrollivad commit’i faile, selle sõnumit ja iga push’i | `claimtag precommit` |
| Ignoreerimisfailid | Kirjutab `.aiignore`, `.cursorignore` ja muud sellised failid nende võtmefailide jaoks, mida ei saa maskida | `claimtag ignore sync` |
| Lõikelaua valvur | Linux: vahetab kopeeritud saladuse selle maski vastu | `claimtag clipboard` |
| Failiavamise valvur | Linux: valikuline root-õigustes teenus, mis ei lase TI-tööriista käivitatud programmil võtmefaili avada | `cmd/claimtag-guard` |
| Testistend | Proovib tööriista peal läbi teadaolevad lekketeed ja teatab, millised neist lekivad | `leak-bench/` |

## <a name="linux-macos-and-windows-compared"></a>Linuxi, macOS-i ja Windowsi võrdlus

Ülesehitus on kõikjal sama. Erinev on see, kuidas operatsioonisüsteemilt küsitakse, ja ka see, kui palju süsteem lubada saab.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Arendatud selles süsteemis ja seal käsitsi käivitatud | **Jah** | Ei | Ei |
| Automaattestid käivad selles süsteemis | Jah | Jah, GitHubi arvutites | Ühiktestid, GitHubi arvutites |
| Pöörduja kasutajat kontrollib süsteem | Jah | Jah | Jah |
| Seifi mälu on sinu teistele programmidele suletud | Jah | Silureid ei lasta ligi | **Ei** |
| Seif saab töötada eraldi süsteemikasutajana | Jah (`.deb`) | Ei | Ei |
| Võtmed hoitakse saalealast väljas | Jah | Jah | Jah |
| Sisselogimisel käivitab seifi | systemd | launchd | sinu konto registrivõti Run |
| Kaitstud failitee püütakse kinni ka siis, kui suur- ja väiketähed on teised (`~/.SSH`) | Ei ole vaja | Jah | Jah |
| Paroolifraas skriptist (`--passphrase-fd`) | Jah | Jah | Ei |
| TI-tööriistade värav (`claimtag run --gate`) | Jah | Jah, päris tööriistaga ei ole proovitud | Jah, päris tööriistaga ei ole proovitud |
| TI-tööriist ilma võrguta | Konteineris (`claimtag run --isolated`, koos Dockeriga) | Virtuaalmasinas, mille sa ise üles sead, ei ole proovitud | Virtuaalmasinas, mille sa ise üles sead, ei ole proovitud |
| Lõikelaua valvur | X11 ning GNOME Waylandi all | Ei | Ei |
| Võtmefailide avamise valvur | Jah (`.deb`, välja lülitatud, kuni sa selle sisse lülitad) | Ei | Ei |
| Seif on seotud turvakiibiga (TPM 2.0) | Jah, kui sa selle sisse lülitad | Ei | Ei |
| Redaktoripluginad | Käivitatud VS Code’is ja IntelliJ IDEA-s | Eeldatavasti töötavad, ei ole käivitatud | Eeldatavasti töötavad, ei ole käivitatud |

Windowsis saab programm, mis töötab sinu kasutajana, lugeda seifi mälu, kui seif on lukust lahti. Pane seif lukku, kui sa seda ei kasuta. Täielik tabel koos iga rea taga olevate süsteemikutsete ja failide asukohtadega on failis [docs/PLATFORMS.md](../docs/PLATFORMS.md).

## <a name="what-this-does-not-stop"></a>Mida see ei peata

Kolm asja jäävad selle ülesehituse igas versioonis lahtiseks. [docs/CHANNELS.md](../docs/CHANNELS.md) käib läbi kõik teed sinu arvutist välja ja ütleb, mis on suletud ja mis mitte; täielik loetelu on failis [docs/THREAT-MODEL.md](../docs/THREAT-MODEL.md).

1. **Tööriist, mis kasutab võtit seda nägemata.** Vahendaja paneb originaali sisse igale sinu programmile, mis saadab seotud sihtkohta kehtiva maski. TI-tööriist, mis saab käivitada sinu rakenduse või programmi `curl`, saab seega võtit selles ühes sihtkohas kasutada. Võtit ennast ta teada ei saa ega saa seda ka mujale saata. Logisse läheb iga kasutus. Kõige laiem on see andmebaasi parooli puhul: tööriist, millel on mask, saab käivitada iga SQL-lause, mida seotud andmebaasikasutaja käivitada tohib.

2. **Moondatud saladus seal, kus originaal on olemas.** Tuvastaja (ingl *matcher*) leiab teadaoleva saladuse avatekstina ja tavaliste kodeeringute seest, kuni kolm kihti sügavalt. Programm, mille käes on originaal, saab selle tagurpidi pöörata, tükeldada või krüptida ja ükski tuvastaja ei saa sellest teada. Just seepärast hoiab see ülesehitus originaalid juba algusest peale failidest väljas.

3. **Administraatoriõigustega pahavara.** Programm, millel on root- või administraatoriõigused, saab lugeda seifi mälu, kui seif on lukust lahti, programme välja vahetada ja sinu paroolifraasi salvestada. Miski samas arvutis seda ei peata.

Samuti ei peatata järgmist:

- **Saladus, mida seif ei tunne ja mis ei näe millegi moodi välja**, näiteks tavalistest sõnadest koosnev parool keset lauset. Kõike, mis on väljaspool seifi, hinnatakse ainult välimuse järgi.
- **Failitee, mille käsk paneb kokku alles töötamise ajal.** Konks loeb käsku nii, nagu seda loeks kest, enne kui käsk käivitub. Seda, mille skript avab, ta ei näe. Linuxis sulgeb failiavamise valvur selle augu nende võtmefailide puhul, millest talle on öeldud, kui sa oled valvuri sisse lülitanud; töö, mille tööriist annab edasi programmile `cron` või `systemd-run` või konteinerile, pääseb sellest mööda.
- **See, mida tööriist konksul teha ei luba.** Grok Build, Windsurf, Kiro, Droid, Trae, Auggie ja goose ei luba konksul muuta seda, mida käsk väljastab. Faili, milles on saladus, seal ei avata, aga saladus, mille käsk väljastab muul viisil, jõuab mudelini. Crush, Auggie ja goose ei luba ühelgi konksul viipa peatada.
- **See, millest ühelegi konksule ei teatata**: mõned tööriista kõrvalpäringud, see, mida käsk Codexis väljastab enne oma lõppu (`claimtag agents install codex --system` sulgeb selle), ja see, mida redaktor ise viibale lisab. Loetelu iga tööriista kohta on failis [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md). [Värav](../docs/GATE.md) näeb kõike, mis saadetakse. Tööriistal, mis ei lase sul oma mudeli teenuse aadressi määrata, ei ole väravat.
- **Projekt, mis lülitab konksud välja.** Mõned tööriistad võtavad sellise sätte projektist, mille sa äsja kloonisid. `claimtag doctor` näitab seda. `claimtag run --gate`, konteiner ja kogu arvuti jaoks paigaldatud konksud (`--system`, Claude Code’i ja Codexi puhul) on projekti käeulatusest väljas.
- **Pildid ja PDF-failid.** Miski siin neid ei loe. Arhiividesse ja Office’i dokumentidesse vaadatakse sisse, aga mitte 7z- ega rar-arhiividesse ega parooliga failidesse.
- **Töölauarakendused ja saidid, mille jaoks laiendusel luba ei ole.**
- **Programm, mis töötab sinu kasutajana**, kõikjal, kus ka seif töötab sinu kasutajana: arenduspaigalduses Linuxis ning igas paigalduses macOS-is ja Windowsis. See saab seifi peatada või selle programmid välja vahetada. Linuxi `.deb`-pakett kitsendab seda eraldi süsteemikasutajaga. See seif omakorda näeb sinu programmidest vähem: ta tunneb neid nime, mitte faili järgi ega oska öelda, milline neist hoiab kohalikku porti ([docs/INSTALL.md](../docs/INSTALL.md), „What the service may do“).
- **Saladus, mis on juba lekkinud.** Kui võti oli giti ajaloos või vanas vestluses enne, kui sa selle tööriista paigaldasid, vaheta võti teenusepakkuja juures välja. `claimtag scan --commits` otsib selliseid võtmeid repositooriumi ajaloost.

## <a name="how-the-claims-are-checked"></a>Kuidas väiteid kontrollitakse

- `go test -race ./...` ja `go test -race -tags e2e ./e2e/` selles repositooriumis. Läbivtestid (ingl *end-to-end*) käivitavad päris programmid ning otsivad originaali igast failist ja väljundi igalt realt.
- Testistend kaustas [`leak-bench/`](../leak-bench/) proovib tööriista peal läbi lekketeed ja teatab, millised neist lekivad, sealhulgas need, mis lekivad endiselt. Käivita see käsuga `cd leak-bench && python3 run.py --tool claimtag`.
- `packaging/test-agents.sh` käivitab võrguta konteineris päris Claude Code’i, Codexi, Gemini CLI, OpenCode’i, Kilo Code’i ja Cline’i. Mudeli asendaja küsib neilt saladusi kõigil viisidel, mida siin teatakse, ja iga päring, mille need saadavad, vaadatakse läbi. Iga stsenaarium mängitakse kõigepealt läbi ilma claimtagita, et näidata, et siis läheb saladus välja.
- `packaging/test-isolation.sh` mängib läbi varguse isoleeritud käivituse seest. `packaging/test-shells.sh` koostab juhuslikke käsuridu, käivitab need, mida konks lubab, päris kestades ja jälgib, kas mõni kaitstud fail avatakse.
- Brauserilaiendusel on Playwrighti testid päris seifi vastu. Redaktoripluginaid käivitatakse VS Code’i ja IntelliJ IDEA sees ning versioonihalduse konkse päris giti, Git LFS-i, Mercuriali ja Subversioniga.
- `packaging/test-deb.sh` ja `packaging/test-units.sh` paigaldavad, kasutavad ja eemaldavad konteineris `.deb`-paketi. Teine neist teeb seda päris systemd all, kus seif töötab omaette kasutajana, ning laseb omanikul, teisel kasutajal ja TI-tööriista asendajal seifilt asju küsida.
- Kord nädalas testitakse tuvastaja ja maskikoodi teste endid: tööriist teeb koodis väikesi muudatusi ja loendab, kui palju neist testid märkavad (viimane tulemus on failis [CONTRIBUTING.md](../CONTRIBUTING.md#tests-of-the-tests)). Igal ööl söödetakse tuvastajale ja PostgreSQL-i vahendaja SQL-i lugejale mõni minut veidrat sisendit.

Kõike eelnevat käivitatakse Linuxis. macOS-is käivitatakse GitHubi arvutites ühiktestid ja läbivtestid, Windowsis ühiktestid; [docs/PLATFORMS.md](../docs/PLATFORMS.md) hoiab kirjas, mida viimane testikäivitus näitas ja mis seal veel ebaõnnestub. Seni tegemata või kontrollimata: väline ülevaatus; pikaajaline igapäevane kasutamine, mitte üheski süsteemis; teised TI-tööriistad peale nende kuue; päris konto TI-teenuses; päris vestlussait; Firefox ja Edge; teised redaktorid peale nende kahe.

## <a name="questions"></a>Küsimused

**Mille poolest see teistest tööriistadest erineb?** Sama probleemi kallal töötab mitu head tööriista ja mõned neist on kohati tugevamad. [docs/COMPARISON.md](../docs/COMPARISON.md) nimetab need ja ütleb, kus.

**„Kui TI-tööriist saab käivitada kesta käske, saab ta mu saladused niikuinii kätte.“**
Ta saab lugeda kõike, milleni kesta käsk ulatub, seega oleneb see sellest, kus saladus on. Kui saladus on seifis ja sinu failides on selle mask, ei ole originaali üheski projekti failis, üheski keskkonnamuutujas, ühelgi käsureal ega üheski logis. See on krüptitult seifi failis ja seifi teenuse mälus, mis on Linuxis sinu teistele programmidele suletud ([docs/PLATFORMS.md](../docs/PLATFORMS.md) ütleb, kus see on nõrgem). `claimtag reveal` küsib paroolifraasi, mida tööriistal ei ole. Kesta käsk ulatub endiselt saladuseni, millest seifile ei ole kunagi räägitud, ja võtmefailini, milles ei saa maski hoida, näiteks `~/.aws/credentials`. Konks keelab käsu, milles selline fail on nimetatud. Käsu jaoks, mis paneb failitee kokku alles töötamise ajal, on Linuxis valikuline failiavamise valvur.

**„Tööriist saab ikka teha kõike, mida ta saaks teha päris võtmega.“**
Sihtkohas, mille sa sidusid, jah: claimtag kaitseb pääsuandmeid, mitte juurdepääsu. Tööriist, mis saab käivitada sinu rakenduse või programmi `curl`, saab saata päringuid sellele ühele hostile, selle tee eesliitega ja nende meetoditega, mida seos lubab, nii kaua, kui seif on lukust lahti, ja igaüks neist on logis. Võtit kaasa võtta ta ei saa: ei saa saata seda teisele hostile, kirjutada seda commit’i või vestlusse ega kasutada seda hiljem kusagil mujal. Viltu läinud seansist jääb sulle logi, mida lugeda, mitte võti, mida taga ajada. Et piirata seda, mida võti ise teha tohib, anna sellele teenusepakkuja juures vähem õigusi ja seo saladus kõige kitsama teega, mida sinu rakendus vajab. Tee, mille kaudu teenusepakkuja väljastab uusi võtmeid, annaks tööriistale võtme, mida claimtag ei ole kunagi näinud.

**Minu saladused on juba 1Passwordis, Doppleris, Infisicalis, SOPS-is või programmis pass.**
Jäta need sinna. Igaüks neist oskab anda väärtuse toru (ingl *pipe*) kaudu käsule `claimtag add` või `claimtag import -`, nii et see ei ole teel kunagi failis ega muutujas. Vajalikud käsuread on failis [docs/RECIPES.md](../docs/RECIPES.md).

**Kui palju on selles teiste inimeste koodi?**
Programmid on ehitatud Go standardteegist ja kolmest moodulist, mida haldab Go projekt ise: `golang.org/x/crypto`, `golang.org/x/sys` ja `golang.org/x/term`. Muud koodi sisse ei kompileerita. Brauserilaiendus, VS Code’i plugin ja npm-i pakett ei loetle ühtegi sõltuvust, mis koos nendega paigaldataks; nende ehitustööriistad on arendussõltuvused, mille versioonid on fikseeritud. JetBrainsi plugin kasutab seda, mida pakub IDE.

**Kas claimtag saadab minu saladusi või mingeid andmeid kuhugi?**
Ei. Telemeetriat ei ole ja kontot ei ole. Seif ei tee ühtegi võrgupäringut peale nende, mida sinu programmid temalt paluvad: hostile, millega sa saladuse sidusid, ja kui TI-tööriist on käivitatud väravaga, siis selle mudeli teenusele.

**Mis saab siis, kui ma unustan paroolifraasi?**
Seifis olevad saladused on kadunud. Taastada neid ei saa ja teist koopiat ei ole. Hoia originaale ka teenusepakkuja juhtpaneelis või paroolihalduris. (Kiibiga seotud seifi taastevõti asendab kiipi, mitte kunagi paroolifraasi.)

**Mis saab siis, kui keegi kopeerib minu seifi faili?**
Tal on vaja sinu paroolifraasi ja Argon2id teeb iga arvamiskatse aeglaseks. Linuxis saad minna kaugemale: `claimtag tpm bind` seob seifi sinu arvuti turvakiibiga ja siis ei avane koopia üheski teises arvutis, ükskõik millist paroolifraasi proovitakse. Vaata [docs/INSTALL.md](../docs/INSTALL.md), „Binding the vault to the security chip“.

**Kas ma pean oma rakendust muutma?**
Üht asja: aadressi, mille poole see pöördub. Rakendus loeb oma võtit endiselt failist `.env`; see võti on nüüd mask ja vahendaja aadress tuleb keskkonnamuutujast, mille määrab `claimtag run`.

**Minu rakendus suhtleb andmebaasiga, mitte HTTP API-ga.**
PostgreSQL-il on oma vahendaja: vaata jaotist [Esimesed sammud](#first-steps). Teised andmebaasid ei ole veel kaetud. Saladust, mida sa ei saa vahendaja kaudu suunata, saab ikkagi hoida failidest ja viipadest väljas, aga siis vajab sinu rakendus originaali, ja kõikjal, kus originaal on, võib see lekkida.

**Kas TI-tööriist saab saladust lihtsalt seifilt küsida?**
Küsida saab. Originaali annab ainult `reveal` ja `reveal` nõuab sinu paroolifraasi, mida tööriistal ei ole. Iga päring läheb logisse. Ära kunagi tipi paroolifraasi TI-tööriista.

**Kas maski võib julgelt commit’i panna?**
Jah. See on juhuslik ega ava ilma sinu seifita midagi.

## <a name="documents"></a>Dokumendid

[ARCHITECTURE](../docs/ARCHITECTURE.md) · [Slides](../docs/presentation/claimtag.pdf) · [SPEC](../docs/SPEC.md) · [CHANNELS](../docs/CHANNELS.md) · [THREAT-MODEL](../docs/THREAT-MODEL.md) · [DETECTION](../docs/DETECTION.md) · [FORMATS](../docs/FORMATS.md) · [VCS](../docs/VCS.md) · [COMPARISON](../docs/COMPARISON.md) · [PLATFORMS](../docs/PLATFORMS.md) · [INSTALL](../docs/INSTALL.md) · [CRYPTO](../docs/CRYPTO.md) · [PROTOCOL](../docs/PROTOCOL.md) · [BROKER](../docs/BROKER.md) · [CLIPBOARD](../docs/CLIPBOARD.md) · [GUARD](../docs/GUARD.md) · [INTEGRATIONS](../docs/INTEGRATIONS.md) · [GATE](../docs/GATE.md) · [ISOLATION](../docs/ISOLATION.md) · [EDITORS](../docs/EDITORS.md) · [RECIPES](../docs/RECIPES.md) · [PERFORMANCE](../docs/PERFORMANCE.md) · [RELEASE](../docs/RELEASE.md)

## <a name="contributing"></a>Kaastöö

Veateated (issues) ja pull request’id on teretulnud ning praegu on eriti kasulikud teated macOS-i ja Windowsi arvutitest. Loe enne läbi [CONTRIBUTING.md](../CONTRIBUTING.md) ja [käitumisjuhend](../CODE_OF_CONDUCT.md). Muudatused on loetletud failis [CHANGELOG.md](../CHANGELOG.md).

## <a name="security"></a>Turvalisus

Palun teata turvanõrkusest privaatselt. Vaata [SECURITY.md](../SECURITY.md).

## <a name="license"></a>Litsents

MIT. Vaata [LICENSE](../LICENSE). Failis [NOTICE](../NOTICE) on nende Go moodulite litsents, millega programmid on ehitatud.
