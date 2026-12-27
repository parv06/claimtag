# <picture><source media="(prefers-color-scheme: dark)" srcset="../docs/media/logo-dark.svg"><img src="../docs/media/logo.svg" alt="claimtag" width="360"></picture>

Languages: [English](../README.md) / [Русский](README.ru.md) / [Беларуская](README.be.md) / [Қазақша](README.kk.md) / [Українська](README.uk.md) / [Polski](README.pl.md) / [Deutsch](README.de.md) / [Română](README.ro.md) / [Eesti](README.et.md) / **Latviešu** / [Lietuvių](README.lt.md) / [ქართული](README.ka.md) / [Հայերեն](README.hy.md) / [Azərbaycanca](README.az.md) / [Кыргызча](README.ky.md) / [Тоҷикӣ](README.tg.md) / [Türkmençe](README.tk.md) / [O‘zbekcha](README.uz.md) / [日本語](README.ja.md) / [Türkçe](README.tr.md)

> Šis ir angļu valodas README tulkojums. Ja teksti atšķiras, pareizs ir angļu teksts. Tulkojumu veidoja mašīna, un neviens, kam latviešu valoda ir dzimtā, to vēl nav lasījis: labojumi ir laipni gaidīti.

<!-- translated from README.md, stamp 55371f522bca44d8 -->

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)
![Platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

**claimtag tur jūsu īstās API atslēgas un paroles atstatu no mākslīgā intelekta (MI) rīkiem.**

Jūsu projekta failos ir nejauši ģenerētas **maskas**, piemēram, `ctag_k3v7x2m4q5w6z3b6n5c4d2f7g3`. Īstās vērtības – **oriģināli** – atrodas vietējā **glabātavā** (angl. *vault*) jūsu pašu datorā. Oriģināls atstāj glabātavu tikai ceļā uz galamērķi, kuru apstiprinājāt, vai tad, kad to pieprasāt jūs, ievadot savu paroles frāzi (angl. *passphrase*).

Tāpēc tad, kad MI programmēšanas rīks lasa jūsu `.env`, palaiž `printenv`, ielīmē jūsu konfigurāciju savā kontekstā vai ieraksta to git komitā (angl. *commit*), tas saņem maskas. Maska neko neatver.

![Termināļa ekrāna ieraksts. Failā .env redzami divi izdomāti noslēpumi. Pēc komandas claimtag import .env tajā pašā failā ir divas maskas, kas sākas ar ctag_. Tad Claude Code tiek lūgts izvietot projektu. Tas nolasa .env un saņem abas maskas. Tas mēģina atvērt ~/.aws/credentials, un claimtag to neļauj.](../docs/media/demo.gif)
*Divi noslēpumi kļūst par maskām. Claude Code nolasa failu un saņem maskas. Kad tas mēģina atvērt aizsargātu failu, claimtag to neļauj. ([Tas pats video formātā](../docs/media/demo.mp4))*

Tiek meklēti arī noslēpumi, kuru glabātavā vēl nav. Tos meklē āķi astoņpadsmit MI programmēšanas rīkos (āķis, angl. *hook*, ir vieta, kurā rīks pirms vai pēc kāda soļa izsauc citu programmu), vārteja (angl. *gate*) MI modeļu pakalpojumu priekšā un pārlūka paplašinājums tērzēšanas vietnēs. Tos meklē arī pirms katra komita, pirms katras nosūtīšanas (angl. *push*) un jūsu redaktorā.

> **Statuss: agrīna stadija.** Versija 0.1, viens izstrādātājs, ārējas drošības pārbaudes vēl nav bijis. Pārbaudītā sistēma ir Linux; macOS un Windows atbalsts ir eksperimentāls. Neviens rīks nevar apsolīt, ka nekas nenoplūdīs, un arī šis to nesola: pirms uz to paļaujaties, izlasiet sadaļu [Ko tas neaptur](#what-this-does-not-stop).

## <a name="contents"></a>Saturs

- [Kam tas paredzēts](#who-it-is-for)
- [Problēma vienā minūtē](#the-problem-in-one-minute)
- [Kā tas darbojas](#how-it-works)
- [Apskatiet to divās minūtēs](#see-it-in-two-minutes)
- [Kā tas izskatās](#what-it-looks-like)
- [Instalēšana](#install): [Linux](#linux) · [macOS](#macos) · [Windows](#windows) · [Noņemšana](#remove-it)
- [Pirmie soļi](#first-steps)
- [Pievienojiet savus rīkus](#connect-your-tools)
- [Ikdienas komandas](#everyday-commands)
- [Kas ir komplektā](#what-is-in-the-box)
- [Linux, macOS un Windows salīdzinājums](#linux-macos-and-windows-compared)
- [Ko tas neaptur](#what-this-does-not-stop)
- [Kā apgalvojumi tiek pārbaudīti](#how-the-claims-are-checked)
- [Jautājumi](#questions)

## <a name="who-it-is-for"></a>Kam tas paredzēts

| Ja jūs… | claimtag palīdz, jo tas… |
| --- | --- |
| **veidojat programmas ar MI, un drošība jums ir jauna joma** („vibe coding” ar Claude Code, Codex, Copilot vai līdzīgu rīku) | tur jūsu atslēgas MI neaizsniedzamā vietā, un jums nav jāmācās, kā noslēpumi noplūst. Dažas komandas jāizpilda vienu reizi; pēc tam jūsu `.env` failā ir maskas, un jūsu lietotne joprojām darbojas. |
| **esat izstrādātājs, kas tērzēšanas vietnēs ielīmē žurnālfailu saturu un konfigurāciju** | pārlūkā aizstāj noslēpumu ar masku, kad to ielīmējat, rakstāt, ievelkat vai pievienojat, un pajautā jums par to, kas tikai izskatās pēc noslēpuma. |
| **strādājat komandā vai pie klientu projektiem** | padara nekaitīgu konfigurācijas failu, kas nonācis komitā vai kopīgots ar citiem: maska git repozitorijā, ekrānuzņēmumā vai problēmas pieteikumā neko neatver. |
| **uzturat atvērtā pirmkoda projektu** | ļauj repozitorijā lietot MI rīkus tā, ka jūsu pašu publicēšanas pilnvaras (angl. *tokens*) neatrodas failos, kurus šie rīki lasa. |
| **vēlaties zināt, ko darījuši jūsu rīki** | reģistrē žurnālā, kura programma ko prasīja glabātavai un ko saņēma. Žurnālā nekad nav noslēpuma. |

Jums nav jāpārzina kriptogrāfija, un kods nav daudz jāmaina. Vienīgā izmaiņa lietotnē ir adrese, kuru tā izsauc: pakalpojuma sniedzēja vietā tas ir glabātavas vietējais starpnieks (angl. *broker*).

## <a name="the-problem-in-one-minute"></a>Problēma vienā minūtē

MI programmēšanas rīks strādā, lasot jūsu failus un izpildot komandas. Jūsu atslēgas ir šajos failos un šo komandu vidē. Tāpēc atslēgas nonāk rīka kontekstā, un no turienes tās var nonākt pie modeļa pakalpojuma sniedzēja, žurnālā, komitā vai jebkura tāda teksta rokās, kas rīkam pateicis, ko darīt tālāk.

Pateikt rīkam „nelasi `.env`” mazliet palīdz. Tas nepalīdz, ja rīks palaiž `cat`, `grep`, `printenv` vai jūsu testu komplektu.

claimtag iet citu ceļu: **atslēgas tur nav, tāpēc to nevar nolasīt.**

Tas aizsargā **akreditācijas datus, nevis piekļuvi**. Rīks, kas var palaist jūsu lietotni, joprojām var veikt jūsu lietotnes izsaukumus uz to vienu galamērķi, kuru apstiprinājāt, un žurnālā ir redzams katrs no tiem. Atslēgu tas nevar ne nolasīt, ne paturēt, ne aiznest kaut kur citur.

## <a name="how-it-works"></a>Kā tas darbojas

![Atslēgas ceļš sešos soļos. Atslēga no faila .env nonāk glabātavā, un no tās iznāk maska. Projekts, MI rīks, git un tērzēšana redz tikai masku. Jūsu lietotne nosūta masku glabātavai. Glabātava pārbauda, kas prasa un uz kurieni dodas pieprasījums, ieliek tajā atslēgu un izsauc apstiprināto pakalpojumu.](../docs/media/workflow.png)
*Atslēga nonāk glabātavā un no turienes – pakalpojumā, kuru apstiprinājāt. Jūsu projekts, MI rīks, git un tērzēšana saņem masku.*

Tas pats sīkāk:

1. **Noglabāt.** `claimtag add NAME` pajautā vērtību, ievadi ekrānā nerādot, un nodod to glabātavai. Glabātava to šifrē ar atslēgu, kas atvasināta no jūsu paroles frāzes (Argon2id, AES-256-GCM; [docs/CRYPTO.md](../docs/CRYPTO.md)), un, kamēr glabātava ir atslēgta, tur atslēgu atmiņā, kurai liegts nonākt maiņvietā diskā (angl. *swap*).
2. **Maskēt.** Glabātava izveido noslēpumam nejaušu masku. `claimtag mask-file .env` jūsu failos aizstāj oriģinālu ar šo masku. Nekas maskā nav atvasināts no noslēpuma.
3. **Piesaistīt.** `claimtag bind` nosaka, uz kurieni noslēpums drīkst doties: viens resursdators, ceļa prefikss, metodes un galvene, kurā tas tiek sūtīts. Viss pārējais tiek noraidīts. Komanda vēlreiz prasa jūsu paroles frāzi, jo piesaiste (angl. *binding*) ir jūsu dots galamērķa apstiprinājums, un nevienai programmai nevajadzētu spēt to dot jūsu vietā.
4. **Lietot, neatklājot.** Jūsu lietotne nosūta pieprasījumu ar masku starpniekam, kas atrodas glabātavā. Starpnieks pārbauda, kas to izsauc, pārbauda piesaisti, apmaina masku pret oriģinālu un pats veic HTTPS izsaukumu. Jūsu lietotnes rīcībā oriģināls nekad nenonāk.
5. **Uzraudzīt MI rīku.** Āķi skatās, ko rīks gatavojas darīt. Tie noraida izsaukumu, kas atver `~/.ssh`, `~/.aws`, failu ar citas programmas (git, npm, pārlūka un daudzu citu) pierakstīšanās datiem vai ceļu, kuru pievienojat jūs. Tie aptur uzvedni (angl. *prompt*), kurā ir noslēpums, un maskē to, ko atdod fails vai komanda, ja rīks to atļauj.
6. **Uzraudzīt to, ko tas sūta.** `claimtag run --gate` novieto vārteju starp MI rīku un tā modeļa pakalpojumu. Katrs teksts, ko rīks turp sūta, tiek pārmeklēts, un tajā esošie noslēpumi pa ceļam tiek izņemti ([docs/GATE.md](../docs/GATE.md)).
7. **Atrast.** Noslēpums, kas ir glabātavā, tiek atrasts noteikti – gan atklātā tekstā, gan parastos kodējumos (base64, hex, URL kodējums un citi). Noslēpumu, kuru glabātava nepazīst, vērtē pēc izskata: pēc [117 atslēgu veidu](../docs/FORMATS.md) formas un pēc vērtībām vietā, kas paredzēta noslēpumam ([docs/DETECTION.md](../docs/DETECTION.md)).
8. **Pārbaudīt izsaucēju.** Katrs pieprasījums glabātavai tiek pārbaudīts pēc pašas operētājsistēmas atbildes uz jautājumu „kurš lietotājs ir šī savienojuma otrā galā”. Nekam, ko izsaucējs saka pats par sevi, netiek ticēts.
9. **Reģistrēt.** Katrs pieprasījums kopā ar izsaucošo programmu un rezultātu tiek ierakstīts audita žurnālā. To parāda `claimtag log`. Žurnālā nekad nav vērtības.

Oriģinālu jums dod divas komandas: `claimtag reveal NAME` to izvada, bet Linux sistēmā `claimtag clipboard copy NAME` to nodod vienai ielīmēšanai. Abas vēlreiz prasa jūsu paroles frāzi.

![claimtag daļas jūsu datorā. Pakalpojumā claimtagd ir starpnieks, glabātava, noslēpumu meklētājs, audita žurnāls un vārteja; glabātavas failā oriģināli ir šifrēti. Jūsu lietotne sasniedz starpnieku, bet MI rīks – vārteju, abi caur 127.0.0.1. Pārlūka paplašinājums iet caur claimtag-host; terminālis, git, redaktors un MI rīka āķi iet caur komandu claimtag; abi sasniedz claimtagd caur vietējo ligzdu. No datora ārā ved divas līnijas: no starpnieka uz apstiprinātajiem pakalpojumiem, kas saņem oriģinālu, un no vārtejas uz MI pakalpojumiem, kas saņem maskas. Ar claimtag run --isolated MI rīks ir konteinerā, no kura vienīgā izeja ir claimtagd.](../docs/media/architecture.png)
*claimtag daļas jūsu datorā un divi ceļi, kas no tā ved ārā. Starpnieks ar atslēgu izsauc pakalpojumus, kurus apstiprinājāt. Vārteja nodod tekstu tālāk MI pakalpojumam bez tiem noslēpumiem, kurus tā atrada.*

[docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) izskaidro šīs daļas un noslēpumu meklēšanu, izseko viena pieprasījuma ceļam caur starpnieku un viena rīka izsaukuma ceļam caur āķi un pasaka, kurā koda vietā ir katra daļa. Tas pats ir pieejams [slaidos](../docs/presentation/claimtag.pdf), arī [PowerPoint formātā](../docs/presentation/claimtag.pptx).

## <a name="see-it-in-two-minutes"></a>Apskatiet to divās minūtēs

Ja ir instalēts Go, šīs komandas pagaidu mapē palaiž demonstrāciju ar izdomātiem noslēpumiem un neaiztiek neko, kas pieder jums:

    git clone https://github.com/parv06/claimtag.git && cd claimtag
    go build -o bin/ ./cmd/... && scripts/demo.sh

Svarīgākā daļa:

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

Tagad gan MI rīks, kas lasa šo failu, gan komits, kurā tas iekļauts, gan tērzēšanā ielīmēts tā saturs nes līdzi tikai maskas.

## <a name="what-it-looks-like"></a>Kā tas izskatās

**Tērzēšanas lapā.** Pārlūka paplašinājums apskata tekstu, pirms to saņem lapa.

![Ekrāna ieraksts ar diviem logiem. Divas .env faila rindas tiek nokopētas un ielīmētas lapas ziņojuma laukā. Laukā nonāk APP_NAME=shop un maksājumu atslēgas vietā – maska, kas sākas ar ctag_. Tad tiek ielīmēta rinda ar pasta paroli. claimtag vispirms pajautā, un pēc klikšķa uz Insert masked laukā paroles vietā parādās piezīme „hidden by claimtag” (claimtag paslēpts).](../docs/media/chat.gif)
*Ielīmēšana no `.env` tērzēšanas lapā. Glabātava pazīst maksājumu atslēgu, tāpēc laukā nonāk tās maska. Pasta paroli glabātava nepazīst, tāpēc claimtag vispirms pajautā.*

**Redaktorā.** Spraudnis atzīmē noslēpumu, kamēr rakstāt.

![VS Code ar failu config.yml. Maska, kas sākas ar ctag_, nav atzīmēta. Pasta parole ir pasvītrota ar dzeltenu līniju. Maksājumu atslēga ir pasvītrota ar sarkanu līniju, un pie tās ir ziņojums, ka šeit atrodas tās oriģināls, ka tas ir ikvienam, kas lasa šo failu, un ka tā vietā var likt masku. Statusa joslā norādīti divi atradumi.](../docs/media/shot-editor.png)
*Sarkans: oriģināls no glabātavas. Dzeltens: vērtība, kas izskatās pēc noslēpuma un kuru glabātava nepazīst. Ziņojumā ir noslēpuma nosaukums, bet nekad ne tā vērtība.*

| Paplašinājuma uznirstošais logs | Iestatījumu pārbaude |
| --- | --- |
| ![claimtag pārlūka paplašinājuma uznirstošais logs, atvērts kādā lapā. Tajā teikts, ka glabātava ir atslēgta un ka vietne ir aizsargāta. Slēdzis Protect this site ir ieslēgts. Zem Last found ir PAYMENT_API_KEY ar savu masku un vērtība, kas tika paslēpta.](../docs/media/shot-popup.png) | ![Komandas claimtag doctor izvade. Tā iziet cauri glabātavas pakalpojumam, failiem un mapēm, komandai claimtag, MI rīkiem, šim projektam, pārlūkiem un šim datoram. Pēdējā rindā saskaitītas kļūmes un brīdinājumi.](../docs/media/shot-doctor.png) |
| Glabātavas stāvoklis, šīs vietnes slēdži un pēdējie atradumi. | `claimtag doctor` pārbauda, kas ir iestatīts, un pasaka, kas iztrūkst un kā to pievienot. |

Tās ir īstās programmas, ierakstītas konteinerā bez tīkla, ar izdomātiem noslēpumiem. Tikai Claude Code modeļa vietā ir aizstājējs, un tērzēšanas lapa ir testa lapa. Gaidīšana ir izgriezta. Logu rāmji, peles rādītājs, taustiņu norādes un plānās līnijas ap noslēpumiem un maskām tika pievienotas pēc tam.

## <a name="install"></a>Instalēšana

Pagaidām nekas nav pieejams ne pakotņu reģistros, ne veikalos, tāpēc visos turpmāk aprakstītajos instalēšanas veidos programmas tiek būvētas no šī repozitorija. Jums vajag [Go](https://go.dev/dl/) un git: Go 1.27.5 vai jaunāku versiju, vai arī vecāku, sākot no 1.21, kas vajadzīgo versiju lejupielādē pati. Neviens no šiem veidiem neprasa administratora tiesības. Ja [laidienu lapā](https://github.com/parv06/claimtag/releases) ir faili, būvēšanas vietā varat izmantot tos ([kuru ņemt un kā to pārbaudīt](../docs/INSTALL.md#from-a-release)).

### <a name="linux"></a>Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # uzbūvē un ieliek mapē ~/.local/bin
    claimtag service install         # palaiž glabātavu, kad pierakstāties (systemd); vispirms pajautā

Ubuntu un Debian sistēmās tā vietā var izmantot `.deb` pakotni, kas glabātavu darbina ar atsevišķu sistēmas lietotāju; šis variants ir drošāks, un tam vajag `sudo`. Sk. [docs/INSTALL.md](../docs/INSTALL.md).

### <a name="macos"></a>macOS

    brew install go git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # uzbūvē un ieliek mapē ~/.local/bin
    export PATH="$HOME/.local/bin:$PATH"      # ierakstiet šo rindu failā ~/.zshrc
    claimtag service install         # palaiž glabātavu, kad pierakstāties (launchd); vispirms pajautā

### <a name="windows"></a>Windows

PowerShell logā, sistēmā Windows 11 vai nesenā Windows 10 versijā:

    winget install GoLang.Go Git.Git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    powershell -ExecutionPolicy Bypass -File scripts\install.ps1

Atveriet jaunu termināli un tad:

    claimtag service install         # palaiž glabātavu, kad pierakstāties; vispirms pajautā

**macOS un Windows atbalsts ir eksperimentāls.** Testi šīm sistēmām tiek palaisti GitHub Mac un Windows datoros, un [docs/PLATFORMS.md](../docs/PLATFORMS.md) norāda, ko parādīja pēdējā palaišana. Neviens cilvēks tur claimtag ikdienā vēl nav lietojis. Daži aizsardzības pasākumi tur ir vājāki; kuri – to parāda [salīdzinājums](#linux-macos-and-windows-compared).

### <a name="remove-it"></a>Noņemšana

Vispirms izņemiet āķus. Lielākā daļa MI rīku aptur katru uzvedni, ja programmas, ko izsauc āķis, vairs nav.

    claimtag agents remove all --user    # āķi jūsu MI rīkos
    claimtag precommit uninstall         # katrā repozitorijā, kurā ir claimtag āķi
    claimtag service uninstall           # palaišana, kad pierakstāties

Maskas jūsu failos paliek maskas: pirms pēdējās no šīm rindām, kas Linux un macOS sistēmās aptur glabātavu, ar `claimtag reveal NAME` atgūstiet to, kas jums vēl vajadzīgs. Pēc tam izdzēsiet programmas. [docs/INSTALL.md](../docs/INSTALL.md) norāda, kur kas atrodas un kā noņemt `.deb` pakotni.

## <a name="first-steps"></a>Pirmie soļi

Visās sistēmās vienādi:

    claimtag init                    # izveidojiet glabātavu, izvēlieties paroles frāzi
    claimtag import .env             # saglabā faila noslēpumus un ieliek failā maskas

Vai pa vienam noslēpumam:

    claimtag add STRIPE_KEY          # vērtību pajautā, to nerādot; tā nekad nav arguments
    claimtag mask-file .env          # tagad jūsu failā ir maska

Norādiet, uz kurieni oriģināls drīkst doties, un palaidiet savu lietotni caur starpnieku. `bind` prasa jūsu paroles frāzi, un šī komanda jāraksta jūsu pašu terminālī: glabātava to noraida, ja tā nāk no komandas, ko izpilda MI rīks.

    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1/ --header Authorization --header-scheme Bearer
    claimtag run -- npm start        # lietotne atrod starpnieka adresi mainīgajā CLAIMTAG_URL_STRIPE

Lietotnē `https://api.stripe.com` vietā izsauciet `CLAIMTAG_URL_STRIPE` un turpiniet sūtīt atslēgu no `.env` tāpat kā iepriekš. Atslēga, ko lietotne sūta, tagad ir maska.

Tas pats darbojas ar PostgreSQL paroli:

    claimtag bind DB_PASSWORD --alias db --scheme postgres --host db.example.com --database shop --user app
    claimtag run -- npm start        # lietotne atrod starpnieku mainīgajos CLAIMTAG_PGHOST un CLAIMTAG_PGPORT

Lietotne pieslēdzas šai adresei, nevis `db.example.com`, un tās parole ir maska. Īstajā serverī glabātava piesakās caur pārbaudītu TLS savienojumu. Abu variantu pārbaudes un ierobežojumi ir aprakstīti dokumentā [docs/BROKER.md](../docs/BROKER.md).

Pēc izrakstīšanās no sistēmas vai datora restartēšanas glabātava ir aizslēgta. To atver `claimtag unlock`.

## <a name="connect-your-tools"></a>Pievienojiet savus rīkus

**MI programmēšanas rīki.** claimtag jūsu vietā ieraksta āķus katrā rīkā, vispirms parāda katru izmaiņu un pajautā:

    claimtag agents                      # atbalstītie rīki un kuri no tiem ir šajā datorā
    claimtag agents install all --user   # āķi katram no tiem, jūsu pašu iestatījumos
    claimtag doctor                      # pasaka, vai viss ir savā vietā

Codex izpilda āķus tikai pēc tam, kad jūs tos tur apstiprinājāt ar `/hooks`. Tiek atbalstīti Claude Code, Codex, Gemini CLI, Antigravity, Qwen Code, GitHub Copilot, Grok Build (agrāk Cursor), Windsurf un Devin, Kiro, Droid, Trae, Crush, Auggie, goose, OpenCode, Kilo Code, Amp, kā arī Cline komandrindā. Seši no tiem tika pa īstam palaisti kopā ar claimtag, modeļa vietā liekot aizstājēju: Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code un Cline. Tas, ko saņem pārējie, ir uzrakstīts pēc katra rīka paša dokumentācijas un **ar īsto programmu nav palaists**. Tas, ko āķis drīkst darīt, dažādos rīkos ļoti atšķiras; tabula ir dokumentā [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md).

![Claude Code terminālī; tam lūgts izvietot projektu. Tā komanda cat .env saņem divas maskas, kas sākas ar ctag_. Tā komanda cat ~/.aws/credentials tiek apturēta ar claimtag ziņojumu, ka ~/.aws ir aizsargāto ceļu sarakstā un ka rīkam jāpajautā lietotājam, ja fails tiešām ir vajadzīgs.](../docs/media/shot-agent.png)
*Claude Code nolasa `.env` un saņem maskas. Komanda, kas atver `~/.aws`, tiek noraidīta, un rīkam tiek pateikts, kāpēc.*

**Vārteja tam, ko tie sūta.** Rīki veic arī pieprasījumus, par kuriem neviens āķis netiek informēts, piemēram, kad tiek uzdots blakus jautājums. Vārteja apskata katru pieprasījumu, ko rīks sūta sava modeļa pakalpojumam, un izņem noslēpumus no tā teksta:

    claimtag run --gate -- claude        # tāpat ar codex un gemini

Lietojiet to kopā ar āķiem. Iestatījumi citiem rīkiem un jūsu pašu programmām ir dokumentā [docs/GATE.md](../docs/GATE.md).

**Konteiners bez tīkla (Linux, ar Docker).** Šis ir drošākais variants. Rīks redz vienu projektu un neko citu, kas pieder jums, un vienīgais ceļš ārā tam ved caur vārteju un uz resursdatoriem, kurus piesaistījāt:

    claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude

[docs/ISOLATION.md](../docs/ISOLATION.md) apraksta, kas jāsagatavo, ko rīks tur saņem un kā to pašu izdarīt ar virtuālo mašīnu citās sistēmās.

**Pārlūks.** Uzbūvējiet paplašinājumu mapē `extension/` (`npm install && npm run build`; tam vajag Node.js un Go), ielādējiet to pārlūkā Chrome, Edge vai Firefox un tad ļaujiet tam sasniegt glabātavu:

    claimtag browser install --extension-id ID        # Chrome, Edge, Brave
    claimtag browser install --browser firefox

Tas darbojas to MI pakalpojumu tērzēšanas vietnēs, kuri ir tā sarakstā, jebkurā citā vietnē – pēc viena klikšķa („Protect this site”), bet visās vietnēs – ja to ieslēdzat. To, ko glabātava pazīst, tas aizstāj ar masku, kad to ielīmējat, rakstāt, ievelkat vai pievienojat. Par to, kas tikai izskatās pēc noslēpuma, tas pajautā jums, un glabātava tam nav vajadzīga. Tas pajautā arī par arhīvu vai Office dokumentu, kurā ir noslēpums, jo tur neko nevar aizstāt ar masku.

**Git un citas versiju kontroles sistēmas.** `claimtag precommit install` repozitorijam, kurā atrodaties, pievieno trīs āķus: komita failiem, tā ziņojumam un visam, kas tiktu nosūtīts ar *push*. Tie aptur darbību, ja atrod noslēpumu, kuru glabātava pazīst, labi zināma veida atslēgas formu vai vērtību vietā, kas paredzēta noslēpumam. Katrs komitam sagatavots fails (angl. *staged*) tiek salīdzināts ar glabātavu: arī attēls vai datubāzes fails, jebkura izmēra fails un fails, ko `.claimtagignore` atliek malā. `claimtag scan --commits` pārmeklē jau esošo vēsturi. Mercurial, Subversion, jūsu pašu serveris un [pre-commit](https://pre-commit.com) ietvars ir aprakstīti dokumentā [docs/VCS.md](../docs/VCS.md).

**Starpliktuve (Linux).** Pēc `claimtag clipboard install` katru reizi, kad pierakstāties darbvirsmas vidē, tiek palaists sargs. Kad kopējat tekstu, kurā ir glabātavai zināms noslēpums, starpliktuvē nonāk tas pats teksts ar masku. `claimtag clipboard copy NAME` ir tām reizēm, kad oriģināls jums tiešām vajadzīgs: viena ielīmēšana, un tā vairs nav. Tas darbojas ar X11 un ar GNOME Wayland vidē; [docs/CLIPBOARD.md](../docs/CLIPBOARD.md) norāda, ko tas nespēj.

**Atslēgu faili, kurus nevar maskēt (Linux, pēc izvēles).** Failā `~/.aws/credentials` un SSH privāto atslēgu failos jābūt īstajai vērtībai. `.deb` pakotne instalē `claimtag-guard` – nelielu root pakalpojumu, kas ir izslēgts, līdz to ieslēdzat. Pirms šāda faila atvēršanas kodols jautā šim pakalpojumam, un tas atsaka programmai, kuru palaidis MI rīks, lai kā izskatītos komanda:

    sudo claimtag-guard check                      # pasaka, ko iestatījumi aptver; neko nemaina
    sudo systemctl enable --now claimtag-guard

Tas arī neļauj jūsu MI rīkam palaist `aws`, `gcloud` vai `gh` ar jūsu saglabātajiem pierakstīšanās datiem, tāpēc lēmums ir jūsu ziņā. [docs/GUARD.md](../docs/GUARD.md) uzskaita, ko tas aptur un kas tiek tam garām.

**Redaktori.** VS Code un JetBrains IDE spraudņi ir mapē `editors/`, un `claimtag lsp` ir valodas serveris redaktoriem Neovim, Vim, Helix, Emacs, Sublime Text, Kate un citiem ([docs/EDITORS.md](../docs/EDITORS.md)). Tie rakstīšanas laikā atzīmē oriģinālus un to, kas izskatās pēc noslēpuma, ar vienu klikšķi ieliek tekstā masku vai jaunu noslēpumu glabātavā un pasaka, ko maska apzīmē. Abi spraudņi var ielikt maskas katrā saglabāšanas reizē.

## <a name="everyday-commands"></a>Ikdienas komandas

| Komanda | Ko tā dara |
| --- | --- |
| `claimtag status` | Vai glabātava darbojas, vai tā ir atslēgta |
| `claimtag add NAME` / `remove NAME` / `list` | Pārvalda noslēpumus. `list` rāda nosaukumus un maskas, nekad vērtības |
| `claimtag import .env` | Saglabā visus `.env` faila noslēpumus un ieliek failā maskas. `--prefix shop_` ļauj nošķirt divu projektu nosaukumus |
| `claimtag mask-file FILE…` | Failos aizstāj zināmus oriģinālus ar maskām |
| `claimtag scan [FILE…]` | Ziņo par oriģināliem un par to, kas izskatās pēc noslēpuma. Neko nemaina |
| `claimtag scan --project` | Tas pats katram projekta failam, arī arhīvos un Office dokumentos. `--staged` pārbauda to, ko ierakstītu `git commit`, `--commits` – git repozitorija vēsturi, `--ai-tools` – iestatījumu failus, ko glabā MI rīki. `--json` un `--sarif` ir citām programmām |
| `claimtag precommit install` / `uninstall` | Ar git vai Mercurial āķiem aptur komitu, kurā ir noslēpums, un git gadījumā arī nosūtīšanu |
| `claimtag agents install all --user` / `remove all --user` | Ieliek claimtag āķus šī datora MI rīkos vai izņem tos |
| `claimtag doctor` | Pārbauda pakalpojumu, glabātavu, katra MI rīka āķus un projektu un pasaka, kā salabot to, kas nav kārtībā |
| `claimtag filter` | Kopē standarta ievadi uz standarta izvadi, oriģinālus aizstājot ar maskām |
| `claimtag bind NAME …` | Nosaka, uz kurieni starpnieks drīkst sūtīt noslēpumu |
| `claimtag run -- COMMAND` | Palaiž komandu, kuras vidē ir starpnieka adreses. `--gate` palaiž MI rīku tā, ka tiek attīrīts tas, ko rīks sūta savam modelim, `--isolated` palaiž to konteinerā bez tīkla |
| `claimtag protect PATH…` / `unprotect PATH…` | Pievieno ceļu, kuru nedrīkst atvērt neviens MI rīks, vai izņem ceļu no saraksta. `claimtag protect` bez argumentiem parāda sarakstu |
| `claimtag lock` / `unlock` | Aizslēdz un atslēdz glabātavu |
| `claimtag passphrase` | Maina paroles frāzi. Glabātava saņem jaunu atslēgu, un katrs noslēpums tiek šifrēts no jauna |
| `claimtag tpm status` / `bind` / `unbind` | Linux: piesaista glabātavu šī datora drošības mikroshēmai, lai glabātavas faila kopija neatvērtos nekur citur. `claimtag recover` atver glabātavu ar atkopšanas atslēgu, ja mikroshēmas vairs nav |
| `claimtag log` | Kas ko prasīja |
| `claimtag reveal NAME` | Izvada oriģinālu pēc tam, kad paroles frāze ir ievadīta vēlreiz |
| `claimtag clipboard watch` | Linux: aizstāj nokopētu noslēpumu ar tā masku. `clipboard install` to palaiž, kad pierakstāties; `clipboard copy NAME` ieliek oriģinālu starpliktuvē vienai ielīmēšanai |
| `claimtag service install` / `uninstall` / `status` | Palaiž glabātavu, kad pierakstāties sistēmā |
| `claimtag lsp` | Valodas serveris, ko palaiž redaktors |
| `claimtag completion bash` / `zsh` | Izvada skriptu, kas jūsu čaulā automātiski pabeidz komandas un opcijas |
| `claimtag-guard check` / `status` / `log` | Linux, ar root tiesībām: failu atvēršanas sarga iestatījumi, stāvoklis un atteikto atvēršanas mēģinājumu ieraksti |

`claimtag` bez argumentiem uzskaita visas komandas.

![Komandas claimtag log -n 5 izvade: tabula ar laiku, darbību, rezultātu, programmu, noslēpumu un to, ko programma saņēma. Četrās rindās claimtag maskēja tekstu programmai Claude Code. Vienā rindā komanda, kurā minēts ~/.aws, tika noraidīta, un nekas netika saņemts.](../docs/media/shot-log.png)
*`claimtag log` parāda, kura programma ko prasīja un ko tā saņēma.*

## <a name="what-is-in-the-box"></a>Kas ir komplektā

| Daļa | Ko tā dara | Kur |
| --- | --- | --- |
| `claimtagd` | Glabātavas pakalpojums, starpnieki HTTP API un PostgreSQL vajadzībām un vārtejas uz MI pakalpojumiem | `cmd/claimtagd` |
| `claimtag` | Komandrindas programma | `cmd/claimtag` |
| MI rīku āķi | Noraida izsaukumus, kas atver aizsargātu ceļu, aptur uzvednes, kurās ir noslēpums, maskē rīku izvadi | `claimtag agents`, `plugins/` |
| Izolēta palaišana | Linux, ar Docker: MI rīks konteinerā, no kura vienīgā izeja ir vārteja un starpnieks | `claimtag run --isolated` |
| MCP serveris | Ļauj MI rīkam iegūt masku sarakstu un uzzināt, kā izsaukt starpnieku. Tikai lasīšanai | `claimtag mcp` |
| Pārlūka paplašinājums | Aizstāj noslēpumus ar maskām, kad tos ielīmējat, rakstāt, ievelkat vai pievienojat tīmekļa lapā | `extension/` |
| Redaktoru spraudņi, valodas serveris | Atzīmē oriģinālu un to, kas izskatās pēc noslēpuma, ieliek masku, pasaka, ko maska apzīmē | `editors/`, `claimtag lsp` |
| Versiju kontroles āķi | Pārbauda komita failus, tā ziņojumu un katru nosūtīšanu | `claimtag precommit` |
| Ignorēšanas faili | Raksta `.aiignore`, `.cursorignore` un līdzīgus failus tiem atslēgu failiem, kurus nevar maskēt | `claimtag ignore sync` |
| Starpliktuves sargs | Linux: aizstāj nokopētu noslēpumu ar tā masku | `claimtag clipboard` |
| Failu atvēršanas sargs | Linux: neobligāts root pakalpojums, kas atsaka MI rīka palaistai programmai, kad tā atver atslēgas failu | `cmd/claimtag-guard` |
| Testu stends | Pārbauda rīku ar zināmiem noplūdes ceļiem un ziņo, pa kuriem no tiem noslēpumi noplūst | `leak-bench/` |

## <a name="linux-macos-and-windows-compared"></a>Linux, macOS un Windows salīdzinājums

Uzbūve visur ir vienāda. Atšķiras tas, kā tiek jautāts operētājsistēmai, un arī tas, cik daudz tā var solīt.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Šajā sistēmā izstrādāts un palaists ar roku | **Jā** | Nē | Nē |
| Šajā sistēmā tiek palaisti automātiskie testi | Jā | Jā, GitHub datoros | Vienībtesti, GitHub datoros |
| Izsaucēja lietotāju pārbauda sistēma | Jā | Jā | Jā |
| Glabātavas atmiņa ir slēgta citām jūsu programmām | Jā | Atkļūdotājiem piekļuve tiek atteikta | **Nē** |
| Glabātava var darboties ar atsevišķu sistēmas lietotāju | Jā (`.deb`) | Nē | Nē |
| Atslēgas nenonāk maiņvietā | Jā | Jā | Jā |
| Palaišanu, kad pierakstāties, nodrošina | systemd | launchd | jūsu konta reģistra atslēga Run |
| Aizsargātie ceļi, kas rakstīti ar citiem lielajiem un mazajiem burtiem (`~/.SSH`), tiek pamanīti | Nav vajadzīgs | Jā | Jā |
| Paroles frāze no skripta (`--passphrase-fd`) | Jā | Jā | Nē |
| Vārteja MI rīkiem (`claimtag run --gate`) | Jā | Jā, bet nav izmēģināta ar īstu rīku | Jā, bet nav izmēģināta ar īstu rīku |
| MI rīks bez tīkla | Konteinerā (`claimtag run --isolated`, ar Docker) | Virtuālajā mašīnā, kuru iestatāt jūs; nav izmēģināts | Virtuālajā mašīnā, kuru iestatāt jūs; nav izmēģināts |
| Starpliktuves sargs | X11 un GNOME Wayland vidē | Nē | Nē |
| Failu atvēršanas sargs atslēgu failiem | Jā (`.deb`; izslēgts, līdz to ieslēdz) | Nē | Nē |
| Glabātava, kas piesaistīta drošības mikroshēmai (TPM 2.0) | Jā, ja to ieslēdzat | Nē | Nē |
| Redaktoru spraudņi | Palaisti programmās VS Code un IntelliJ IDEA | Paredzams, ka darbosies, bet nav palaisti | Paredzams, ka darbosies, bet nav palaisti |

Windows sistēmā programma, kas darbojas ar jūsu lietotāja kontu, var lasīt glabātavas atmiņu, kamēr glabātava ir atslēgta. Aizslēdziet glabātavu, kad to nelietojat. Pilnā tabula ar sistēmas izsaukumiem, uz kuriem balstās katra rinda, un ar failu atrašanās vietām ir dokumentā [docs/PLATFORMS.md](../docs/PLATFORMS.md).

## <a name="what-this-does-not-stop"></a>Ko tas neaptur

Trīs robi paliek atvērti jebkurā šīs uzbūves versijā. [docs/CHANNELS.md](../docs/CHANNELS.md) aplūko katru ceļu, kas ved ārā no jūsu datora, un pasaka, kas ir slēgts un kas nav; pilnais saraksts ir dokumentā [docs/THREAT-MODEL.md](../docs/THREAT-MODEL.md).

1. **Rīks, kas lieto atslēgu, to neredzot.** Starpnieks ieliek oriģinālu jebkurai jūsu programmai, kas sūta derīgu masku uz piesaistīto galamērķi. Tāpēc MI rīks, kas var palaist jūsu lietotni vai `curl`, var izmantot atslēgu šajā vienā galamērķī. Tas nevar atslēgu uzzināt vai nosūtīt citur. Žurnālā tiek ierakstīta katra izmantošanas reize. Plašākais gadījums ir datubāzes parole: rīks, kuram ir maska, var izpildīt jebkuru SQL komandu, ko drīkst izpildīt piesaistītais datubāzes lietotājs.

2. **Pārveidots noslēpums tur, kur ir oriģināls.** Noslēpumu meklētājs atrod zināmu noslēpumu atklātā tekstā un parastos kodējumos līdz trim kārtām dziļi. Programma, kuras rīcībā ir oriģināls, var to apgriezt otrādi, sadalīt vai šifrēt, un neviens meklētājs to nepamanīs. Tieši tāpēc šī uzbūve jau pašā pamatā tur oriģinālus ārpus failiem.

3. **Ļaunprogrammatūra ar administratora tiesībām.** Programma ar root vai administratora tiesībām var lasīt glabātavas atmiņu, kamēr glabātava ir atslēgta, aizstāt programmas un ierakstīt jūsu paroles frāzi, kad to ievadāt. Nekas tajā pašā datorā to neaptur.

Netiek apturēts arī šis:

- **Noslēpums, kuru glabātava nepazīst un kurš ne ar ko neizceļas**, piemēram, parole no parastiem vārdiem teikuma vidū. Viss, kas nav glabātavā, tiek vērtēts tikai pēc izskata.
- **Ceļš, ko komanda saliek izpildes laikā.** Āķis lasa komandu tā, kā to lasītu čaula, pirms tā tiek izpildīta. Ko atver skripts, to āķis neredz. Linux sistēmā failu atvēršanas sargs to novērš tiem atslēgu failiem, kuri tam ir norādīti, ja sargs ir ieslēgts; uzdevums, ko rīks nodod `cron`, `systemd-run` vai konteineram, tiek tam garām.
- **Tas, ko rīks neļauj darīt āķim.** Grok Build, Windsurf, Kiro, Droid, Trae, Auggie un goose neļauj āķim mainīt to, ko izvada komanda. Fails, kurā ir noslēpums, tur netiek atvērts, bet noslēpums, ko komanda izvada citā veidā, nonāk pie modeļa. Crush, Auggie un goose neļauj nevienam āķim apturēt uzvedni.
- **Tas, par ko neviens āķis netiek informēts**: daži rīka blakus pieprasījumi, tas, ko komanda rīkā Codex izvada, pirms tā ir beigusies (to novērš `claimtag agents install codex --system`), un tas, ko redaktors pats pievieno uzvednei. Saraksts katram rīkam ir dokumentā [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md). [Vārteja](../docs/GATE.md) redz visu, kas tiek sūtīts. Rīkam, kurā nevar iestatīt tā modeļa pakalpojuma adresi, vārtejas nav.
- **Projekts, kas izslēdz āķus.** Daži rīki šādu iestatījumu ņem no projekta, kuru tikko klonējāt. To parāda `claimtag doctor`. `claimtag run --gate`, konteiners un āķi visam datoram (`--system`, rīkiem Claude Code un Codex) projektam nav aizsniedzami.
- **Attēli un PDF faili.** Nekas no šeit aprakstītā tos nelasa. Arhīvi un Office dokumenti tiek pārbaudīti arī no iekšpuses, bet 7z, rar un faili ar paroli – ne.
- **Darbvirsmas lietotnes un vietnes, kurām paplašinājumam nav atļaujas.**
- **Programma, kas darbojas ar jūsu lietotāja kontu**, visur, kur ar to pašu kontu darbojas arī glabātava: tas ir izstrādes variants Linux sistēmā un jebkurš variants macOS un Windows sistēmās. Tā var apturēt glabātavu vai aizstāt tās programmas. Linux `.deb` pakotne šo iespēju sašaurina ar atsevišķu sistēmas lietotāju. Savukārt šāda glabātava par jūsu programmām redz mazāk: tā tās pazīst pēc nosaukuma, nevis pēc faila, un nevar pateikt, kura no tām aizņem vietējo portu ([docs/INSTALL.md](../docs/INSTALL.md), sadaļa „What the service may do”).
- **Noslēpums, kas jau ir noplūdis.** Ja atslēga bija git vēsturē vai vecā tērzēšanā jau pirms claimtag instalēšanas, nomainiet to pie pakalpojuma sniedzēja. `claimtag scan --commits` meklē šādas atslēgas repozitorija vēsturē.

## <a name="how-the-claims-are-checked"></a>Kā apgalvojumi tiek pārbaudīti

- `go test -race ./...` un `go test -race -tags e2e ./e2e/` šajā repozitorijā. Pilna cikla testi (angl. *end-to-end*) palaiž īstās programmas un meklē oriģinālu katrā failā un katrā izvades rindā.
- Testu stends mapē [`leak-bench/`](../leak-bench/) pārbauda rīku ar šiem noplūdes ceļiem un ziņo, pa kuriem noslēpumi noplūst, arī par tiem, pa kuriem tie noplūst joprojām. Palaidiet to ar `cd leak-bench && python3 run.py --tool claimtag`.
- `packaging/test-agents.sh` palaiž īsto Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code un Cline konteinerā bez tīkla. Modeļa aizstājējs prasa tiem noslēpumus visos veidos, kas šeit ir zināmi, un tiek apskatīts katrs pieprasījums, ko tie nosūta. Katrs scenārijs vispirms tiek izspēlēts bez claimtag, lai parādītu, ka tad noslēpums noplūst.
- `packaging/test-isolation.sh` izspēlē zādzību no izolētās palaišanas iekšienes. `packaging/test-shells.sh` veido nejaušas komandrindas, tās, kuras āķis atļauj, izpilda īstās čaulās un vēro, vai tiek atvērts aizsargāts fails.
- Pārlūka paplašinājumam ir Playwright testi ar īstu glabātavu. Redaktoru spraudņi tiek palaisti programmās VS Code un IntelliJ IDEA, bet versiju kontroles āķi – ar īstu git, Git LFS, Mercurial un Subversion.
- `packaging/test-deb.sh` un `packaging/test-units.sh` konteinerā instalē, lieto un noņem `.deb` pakotni. Otrais to dara ar īstu systemd, kur glabātava darbojas ar savu lietotāju, un liek īpašniekam, citam lietotājam un MI rīka aizstājējam tai kaut ko prasīt.
- Reizi nedēļā tiek pārbaudīti arī paši noslēpumu meklētāja un masku koda testi: rīks kodā ievieš sīkas izmaiņas un skaita, cik no tām testi pamana (pēdējais rezultāts ir failā [CONTRIBUTING.md](../CONTRIBUTING.md#tests-of-the-tests)). Katru nakti noslēpumu meklētājam un PostgreSQL starpnieka SQL lasītājam dažas minūtes tiek doti neparasti ievaddati.

Viss iepriekš minētais tiek palaists Linux sistēmā. macOS sistēmā GitHub datoros tiek palaisti vienībtesti un pilna cikla testi, Windows sistēmā – vienībtesti; [docs/PLATFORMS.md](../docs/PLATFORMS.md) norāda, ko parādīja pēdējā palaišana un kas tur joprojām neizdodas. Vēl nav veikts vai pārbaudīts: ārējs izvērtējums; ilgstoša ikdienas lietošana (nevienā sistēmā); MI rīki, izņemot šos sešus; īsts konts MI pakalpojumā; īsta tērzēšanas vietne; Firefox un Edge; redaktori, izņemot šos divus.

## <a name="questions"></a>Jautājumi

**Ar ko tas atšķiras no citiem rīkiem?** Ar to pašu problēmu strādā vairāki labi rīki, un daži vietām ir spēcīgāki. [docs/COMPARISON.md](../docs/COMPARISON.md) tos nosauc un pasaka, kur.

**„Ja MI rīks var izpildīt čaulas komandas, tas manus noslēpumus tik un tā var dabūt.”**
Tas var nolasīt visu, ko var sasniegt čaulas komanda, tāpēc viss ir atkarīgs no tā, kur noslēpums atrodas. Kad noslēpums ir glabātavā un jūsu failos ir tā maska, oriģināla nav nevienā projekta failā, nevienā vides mainīgajā, nevienā komandrindā un nevienā žurnālā. Tas ir glabātavas failā, šifrēts, un glabātavas pakalpojuma atmiņā, kas Linux sistēmā ir slēgta citām jūsu programmām ([docs/PLATFORMS.md](../docs/PLATFORMS.md) norāda, kur tas ir vājāk). `claimtag reveal` prasa paroles frāzi, kuras rīkam nav. Čaulas komanda joprojām var sasniegt noslēpumu, par kuru glabātavai nekad nav pateikts, un atslēgas failu, kurā nevar būt maska, piemēram, `~/.aws/credentials`. Āķis noraida komandu, kurā šāds fails ir minēts. Komandai, kas ceļu saliek izpildes laikā, Linux sistēmā ir paredzēts neobligātais failu atvēršanas sargs.

**„Rīks joprojām var darīt visu, ko tas varētu ar īsto atslēgu.”**
Galamērķī, kuru piesaistījāt, – jā: claimtag aizsargā akreditācijas datus, nevis piekļuvi. Rīks, kas var palaist jūsu lietotni vai `curl`, var sūtīt pieprasījumus uz to vienu resursdatoru, ar to ceļa prefiksu un tām metodēm, ko atļauj piesaiste, kamēr vien glabātava ir atslēgta, un katrs no tiem ir žurnālā. Taču atslēgu tas nevar paņemt līdzi: nosūtīt citam resursdatoram, ierakstīt komitā vai tērzēšanā vai vēlāk izmantot no citas vietas. Pēc sesijas, kas nogājusi greizi, jums paliek žurnāls, ko izlasīt, nevis atslēga, kas jāmeklē. Lai ierobežotu to, ko drīkst pati atslēga, dodiet tai mazāk tiesību pie pakalpojuma sniedzēja un piesaistiet šaurāko ceļu, kas jūsu lietotnei vajadzīgs. Ceļš, pa kuru pakalpojuma sniedzējs izsniedz jaunas atslēgas, dotu rīkam atslēgu, ko claimtag nekad nav redzējis.

**Mani noslēpumi jau ir 1Password, Doppler, Infisical, SOPS vai pass.**
Lai tie tur arī paliek. Katrs no šiem rīkiem var nodot vērtību komandai `claimtag add` vai `claimtag import -` caur konveijeru (angl. *pipe*), tā ka pa ceļam tā nekad nav ne failā, ne mainīgajā. Vajadzīgās rindas ir dokumentā [docs/RECIPES.md](../docs/RECIPES.md).

**Cik daudz tajā ir citu cilvēku koda?**
Programmas ir būvētas no Go standarta bibliotēkas un trim moduļiem, ko uztur pats Go projekts: `golang.org/x/crypto`, `golang.org/x/sys` un `golang.org/x/term`. Nekāds cits kods tajās netiek iekompilēts. Pārlūka paplašinājums, VS Code spraudnis un npm pakotne nenorāda nevienu atkarību, kas tiktu instalēta kopā ar tiem; to būvēšanas rīki ir izstrādes atkarības ar fiksētām versijām. JetBrains spraudnis izmanto to, ko nodrošina IDE.

**Vai claimtag kaut kur sūta manus noslēpumus vai jebkādus datus?**
Nē. Nav ne telemetrijas, ne konta. Glabātava neveic nekādus citus tīkla izsaukumus kā tikai tos, ko tai prasa jūsu programmas: uz resursdatoru, kuram piesaistījāt noslēpumu, un, ja MI rīks ir palaists ar vārteju, uz tā modeļa pakalpojumu.

**Kas notiek, ja aizmirstu paroles frāzi?**
Noslēpumi glabātavā ir zaudēti. Atkopt tos nevar, un citas kopijas nav. Glabājiet oriģinālus arī sava pakalpojuma sniedzēja vadības panelī vai paroļu pārvaldniekā. (Mikroshēmai piesaistītas glabātavas atkopšanas atslēga aizstāj mikroshēmu, bet nekad ne paroles frāzi.)

**Kas notiek, ja kāds nokopē manu glabātavas failu?**
Viņam vajadzīga jūsu paroles frāze, un Argon2id katru minēšanas mēģinājumu padara lēnu. Linux sistēmā varat iet tālāk: `claimtag tpm bind` piesaista glabātavu jūsu datora drošības mikroshēmai, un tad kopija neatveras nevienā citā datorā, lai kādu paroles frāzi izmēģinātu. Sk. [docs/INSTALL.md](../docs/INSTALL.md), sadaļu „Binding the vault to the security chip”.

**Vai man jāmaina sava lietotne?**
Viena lieta: adrese, kuru tā izsauc. Lietotne joprojām lasa savu atslēgu no `.env`; šī atslēga tagad ir maska, un starpnieka adrese nāk no vides mainīgā, ko iestata `claimtag run`.

**Mana lietotne sazinās ar datubāzi, nevis ar HTTP API.**
PostgreSQL datubāzei ir savs starpnieks: sk. sadaļu [Pirmie soļi](#first-steps). Citas datubāzes vēl netiek atbalstītas. Noslēpumu, ko nevar laist caur starpnieku, joprojām var turēt ārpus failiem un uzvednēm, bet tad jūsu lietotnei vajag oriģinālu, un, lai kur oriģināls būtu, tas var noplūst.

**Vai MI rīks nevar vienkārši paprasīt noslēpumu glabātavai?**
Paprasīt tas var. Oriģinālu atdod tikai `reveal`, un `reveal` prasa jūsu paroles frāzi, kuras rīkam nav. Katrs pieprasījums tiek ierakstīts žurnālā. Nekad neievadiet paroles frāzi MI rīkā.

**Vai masku ir droši iekļaut komitā?**
Jā. Tā ir nejauša un bez jūsu glabātavas neko neatver.

## <a name="documents"></a>Dokumenti

[ARCHITECTURE](../docs/ARCHITECTURE.md) · [Slides](../docs/presentation/claimtag.pdf) · [SPEC](../docs/SPEC.md) · [CHANNELS](../docs/CHANNELS.md) · [THREAT-MODEL](../docs/THREAT-MODEL.md) · [DETECTION](../docs/DETECTION.md) · [FORMATS](../docs/FORMATS.md) · [VCS](../docs/VCS.md) · [COMPARISON](../docs/COMPARISON.md) · [PLATFORMS](../docs/PLATFORMS.md) · [INSTALL](../docs/INSTALL.md) · [CRYPTO](../docs/CRYPTO.md) · [PROTOCOL](../docs/PROTOCOL.md) · [BROKER](../docs/BROKER.md) · [CLIPBOARD](../docs/CLIPBOARD.md) · [GUARD](../docs/GUARD.md) · [INTEGRATIONS](../docs/INTEGRATIONS.md) · [GATE](../docs/GATE.md) · [ISOLATION](../docs/ISOLATION.md) · [EDITORS](../docs/EDITORS.md) · [RECIPES](../docs/RECIPES.md) · [PERFORMANCE](../docs/PERFORMANCE.md) · [RELEASE](../docs/RELEASE.md)

## <a name="contributing"></a>Līdzdalība

Problēmu pieteikumi (angl. *issues*) un izmaiņu pieprasījumi (angl. *pull requests*) ir laipni gaidīti, un šobrīd īpaši noder ziņojumi no macOS un Windows datoriem. Vispirms izlasiet [CONTRIBUTING.md](../CONTRIBUTING.md) un [rīcības kodeksu](../CODE_OF_CONDUCT.md). Izmaiņas ir uzskaitītas failā [CHANGELOG.md](../CHANGELOG.md).

## <a name="security"></a>Drošība

Lūdzu, par ievainojamībām ziņojiet privāti. Sk. [SECURITY.md](../SECURITY.md).

## <a name="license"></a>Licence

MIT. Sk. [LICENSE](../LICENSE). Failā [NOTICE](../NOTICE) ir to Go moduļu licence, ar kuriem ir būvētas programmas.
