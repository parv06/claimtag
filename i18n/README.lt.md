# <picture><source media="(prefers-color-scheme: dark)" srcset="../docs/media/logo-dark.svg"><img src="../docs/media/logo.svg" alt="claimtag" width="360"></picture>

Languages: [English](../README.md) / [Русский](README.ru.md) / [Беларуская](README.be.md) / [Қазақша](README.kk.md) / [Українська](README.uk.md) / [Polski](README.pl.md) / [Deutsch](README.de.md) / [Română](README.ro.md) / [Eesti](README.et.md) / [Latviešu](README.lv.md) / **Lietuvių** / [ქართული](README.ka.md) / [Հայերեն](README.hy.md) / [Azərbaycanca](README.az.md) / [Кыргызча](README.ky.md) / [Тоҷикӣ](README.tg.md) / [Türkmençe](README.tk.md) / [O‘zbekcha](README.uz.md) / [日本語](README.ja.md) / [Türkçe](README.tr.md)

> Tai angliško README vertimas. Jei tekstai skiriasi, teisingas yra angliškasis. Vertimas atliktas mašininiu būdu, ir gimtakalbis jo dar neskaitė: pataisymai laukiami.

<!-- translated from README.md, stamp 55371f522bca44d8 -->

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)
![Platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

**claimtag laiko jūsų tikruosius API raktus ir slaptažodžius atokiau nuo dirbtinio intelekto (DI) įrankių.**

Jūsų projekto failuose yra atsitiktinės **kaukės**, pavyzdžiui, `ctag_k3v7x2m4q5w6z3b6n5c4d2f7g3`. Tikrosios reikšmės – **originalai** – laikomos vietinėje **saugykloje** (angl. *vault*) jūsų pačių kompiuteryje. Originalas iš saugyklos iškeliauja tik į paskirties vietą, kurią patvirtinote, arba tada, kai patys jo paprašote ir įvedate savo slaptafrazę.

Todėl kai DI programavimo įrankis perskaito jūsų `.env`, paleidžia `printenv`, įklijuoja jūsų konfigūraciją į savo kontekstą ar įrašo ją į git, jis gauna kaukes. Kaukė nieko neatrakina.

![Terminalo ekrano įrašas. Faile .env matyti dvi išgalvotos paslaptys. Po komandos claimtag import .env tame pačiame faile yra dvi kaukės, prasidedančios simboliais ctag_. Tada Claude Code paprašoma įdiegti projektą serveryje. Jis perskaito .env ir gauna abi kaukes. Jis bando atverti ~/.aws/credentials, bet claimtag neleidžia.](../docs/media/demo.gif)
*Dvi paslaptys virsta kaukėmis. Claude Code perskaito failą ir gauna kaukes. Kai jis bando atverti saugomą failą, claimtag neleidžia. ([Tas pats vaizdo įraše](../docs/media/demo.mp4))*

Ieškoma ir tų paslapčių, kurių saugykloje dar nėra: jų ieško kabliukai (angl. *hooks*) aštuoniolikoje DI programavimo įrankių, vartai (angl. *gate*) priešais DI modelių paslaugas, naršyklės plėtinys pokalbių svetainėse; jų ieškoma prieš kiekvieną komitą (angl. *commit*) ir siuntimą (*push*), taip pat jūsų redaktoriuje.

> **Būsena: ankstyva.** 0.1 versija, vienas kūrėjas, išorinės saugumo peržiūros dar nebuvo. Testuota sistema – Linux; macOS ir Windows palaikymas eksperimentinis. Joks įrankis negali pažadėti, kad niekas nenutekės, ir šis to nežada: prieš juo pasikliaudami perskaitykite [Ko tai nesustabdo](#what-this-does-not-stop).

## <a name="contents"></a>Turinys

- [Kam jis skirtas](#who-it-is-for)
- [Problema per vieną minutę](#the-problem-in-one-minute)
- [Kaip tai veikia](#how-it-works)
- [Pamatykite per dvi minutes](#see-it-in-two-minutes)
- [Kaip tai atrodo](#what-it-looks-like)
- [Diegimas](#install): [Linux](#linux) · [macOS](#macos) · [Windows](#windows) · [Pašalinimas](#remove-it)
- [Pirmieji žingsniai](#first-steps)
- [Prijunkite savo įrankius](#connect-your-tools)
- [Kasdienės komandos](#everyday-commands)
- [Kas įeina į komplektą](#what-is-in-the-box)
- [Linux, macOS ir Windows palyginimas](#linux-macos-and-windows-compared)
- [Ko tai nesustabdo](#what-this-does-not-stop)
- [Kaip tikrinami teiginiai](#how-the-claims-are-checked)
- [Klausimai](#questions)

## <a name="who-it-is-for"></a>Kam jis skirtas

| Jei… | claimtag padeda tuo, kad… |
| --- | --- |
| **kuriate su DI, o saugumas jums – nauja sritis** („vibe coding“ su Claude Code, Codex, Copilot ar panašiu įrankiu) | laiko jūsų raktus ten, kur DI jų nepasiekia, ir jums nereikia mokytis, kaip nuteka paslaptys. Vieną kartą paleidžiate kelias komandas; po to jūsų `.env` faile yra kaukės, o jūsų programa tebeveikia. |
| **esate programuotojas, klijuojantis žurnalus ir konfigūraciją į pokalbių svetaines** | naršyklėje pakeičia paslaptį kauke, kai ją įklijuojate, surenkate, įtempiate ar pridedate, o apie tai, kas tik atrodo kaip paslaptis, paklausia jūsų. |
| **dirbate komandoje ar su klientų projektais** | padaro nekenksmingą konfigūracijos failą, patekusį į komitą ar perduotą kitiems: kaukė git repozitorijoje, ekrano nuotraukoje ar užduoties apraše nieko neatrakina. |
| **prižiūrite atvirojo kodo projektą** | leidžia naudoti DI įrankius repozitorijoje taip, kad jūsų pačių publikavimo prieigos raktai negulėtų failuose, kuriuos tie įrankiai skaito. |
| **jums rūpi, ką padarė jūsų įrankiai** | veda žurnalą, kuri programa ko prašė saugyklos ir ką gavo. Žurnale niekada nebūna paslapties. |

Jums nereikia išmanyti kriptografijos ar daug keisti savo kodo. Vienintelis pakeitimas programoje – adresas, į kurį ji kreipiasi: vietinis saugyklos tarpininkas (angl. *broker*) vietoj teikėjo.

## <a name="the-problem-in-one-minute"></a>Problema per vieną minutę

DI programavimo įrankis dirba skaitydamas jūsų failus ir vykdydamas komandas. Jūsų raktai yra tuose failuose ir tų komandų aplinkoje. Todėl raktai atsiduria įrankio kontekste, o iš ten gali patekti pas modelio teikėją, į žurnalą, į komitą arba į rankas bet kokiam tekstui, kuris nurodė įrankiui, ką daryti toliau.

Pasakyti įrankiui „neskaityk `.env`“ šiek tiek padeda. Tai nepadeda, kai įrankis paleidžia `cat`, `grep`, `printenv` ar jūsų testų rinkinį.

claimtag renkasi kitą kelią: **rakto ten nėra, tad nėra ko perskaityti.**

Taip apsaugomi **prisijungimo duomenys, o ne prieiga**. Įrankis, galintis paleisti jūsų programą, vis tiek gali siųsti jūsų programos užklausas į tą vieną paskirties vietą, kurią patvirtinote, ir žurnalas parodo kiekvieną iš jų. Jis negali rakto perskaityti, pasilikti ar nunešti kur nors kitur.

## <a name="how-it-works"></a>Kaip tai veikia

![Rakto kelias šešiais žingsniais. Raktas iš failo .env patenka į saugyklą, o iš jos išeina kaukė. Projektas, DI įrankis, git ir pokalbis mato tik kaukę. Jūsų programa siunčia kaukę saugyklai. Saugykla patikrina, kas kreipiasi ir kur siunčiama užklausa, įstato raktą ir kreipiasi į patvirtintą paslaugą.](../docs/media/workflow.png)
*Raktas patenka į saugyklą, o iš jos – į paslaugą, kurią patvirtinote. Jūsų projektas, DI įrankis, git ir pokalbis gauna kaukę.*

Tas pats išsamiau:

1. **Saugojimas.** `claimtag add NAME` paprašo įvesti reikšmę, kuri ekrane nerodoma, ir perduoda ją saugyklai. Saugykla užšifruoja ją raktu, išvestu iš jūsų slaptafrazės (Argon2id, AES-256-GCM; [docs/CRYPTO.md](../docs/CRYPTO.md)), o atrakintą raktą laiko atmintyje, kuriai uždrausta patekti į mainų sritį (*swap*).
2. **Keitimas kauke.** Saugykla paslapčiai sukuria atsitiktinę kaukę. `claimtag mask-file .env` jūsų failuose pakeičia originalą ta kauke. Jokia kaukės dalis nėra išvesta iš paslapties.
3. **Susiejimas.** `claimtag bind` nurodo, kur paslaptis gali keliauti: vienas serveris, kelio priešdėlis, metodai ir antraštė, kurioje ji keliauja. Visa kita atmetama. Komanda vėl paprašo slaptafrazės, nes susiejimas yra jūsų pritarimas paskirties vietai, ir jokia programa neturėtų galėti jo duoti už jus.
4. **Naudojimas neatskleidžiant.** Jūsų programa siunčia savo užklausą su kauke tarpininkui, esančiam saugykloje. Tarpininkas patikrina, kas kreipiasi, patikrina susiejimą, pakeičia kaukę originalu ir pats atlieka HTTPS užklausą. Jūsų programa originalo niekada neturi.
5. **DI įrankio priežiūra.** Kabliukai žiūri, ką įrankis ketina daryti. Jie atmeta iškvietimą, kuris atveria `~/.ssh`, `~/.aws`, kitos programos prisijungimo duomenų failą (git, npm, naršyklės ir daugelio kitų) arba kelią, kurį pridedate patys. Jie sustabdo raginimą (angl. *prompt*), kuriame yra paslaptis, ir ten, kur įrankis leidžia, pakeičia kaukėmis paslaptis tame, ką grąžina failas ar komanda.
6. **Siunčiamo turinio priežiūra.** `claimtag run --gate` pastato vartus tarp DI įrankio ir jo modelio paslaugos. Kiekviename tekste, kurį įrankis ten siunčia, ieškoma paslapčių, ir pakeliui jos iš jo išimamos ([docs/GATE.md](../docs/GATE.md)).
7. **Paieška.** Saugykloje esanti paslaptis randama užtikrintai: atviru tekstu ir užkoduota įprastais būdais (base64, hex, URL kodavimas ir kiti). Apie paslaptį, kurios saugykla nežino, sprendžiama iš išvaizdos: pagal [117 rūšių raktų](../docs/FORMATS.md) pavidalus ir pagal reikšmes vietose, skirtose paslapčiai ([docs/DETECTION.md](../docs/DETECTION.md)).
8. **Besikreipiančios programos patikra.** Kiekviena užklausa saugyklai sutikrinama su pačios operacinės sistemos atsakymu į klausimą „kuris naudotojas yra kitame šio ryšio gale“. Niekuo, ką besikreipianti programa sako apie save, nepasitikima.
9. **Žurnalas.** Kiekviena užklausa kartu su besikreipiančia programa ir rezultatu patenka į audito žurnalą. Jį parodo `claimtag log`. Paslapties reikšmės žurnale niekada nebūna.

Originalą jums duoda dvi komandos: `claimtag reveal NAME` jį išspausdina, o Linux sistemoje `claimtag clipboard copy NAME` atiduoda jį vienam įklijavimui. Abi vėl paprašo slaptafrazės.

![claimtag dalys jūsų kompiuteryje. Tarnyboje claimtagd yra tarpininkas, saugykla, atpažintuvas, audito žurnalas ir vartai; saugyklos faile originalai užšifruoti. Jūsų programa pasiekia tarpininką per 127.0.0.1, o DI įrankis tuo pačiu būdu pasiekia vartus. Naršyklės plėtinys jungiasi per claimtag-host; terminalas, git, redaktorius ir DI įrankio kabliukai – per komandą claimtag; ir claimtag-host, ir komanda claimtag pasiekia claimtagd per vietinį lizdą (angl. socket). Iš kompiuterio išeina dvi linijos: iš tarpininko – į patvirtintas paslaugas, kurios gauna originalą, o iš vartų – į DI paslaugas, kurios gauna kaukes. Su claimtag run --isolated DI įrankis yra konteineryje, iš kurio vienintelis kelias į išorę yra claimtagd.](../docs/media/architecture.png)
*claimtag dalys jūsų kompiuteryje ir du keliai, kuriais claimtag kreipiasi į išorę. Tarpininkas su raktu kreipiasi į paslaugas, kurias patvirtinote. Vartai perduoda tekstą DI paslaugai be tų paslapčių, kurias jame rado.*

Dokumente [docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) paaiškintos dalys ir paslapčių paieška, aprašytas vienos užklausos kelias per tarpininką ir vieno įrankio iškvietimo kelias per kabliuką ir nurodyta, kurioje kodo vietoje yra kiekviena dalis. Tas pats pateikta ir [skaidrėse](../docs/presentation/claimtag.pdf), taip pat [PowerPoint formatu](../docs/presentation/claimtag.pptx).

## <a name="see-it-in-two-minutes"></a>Pamatykite per dvi minutes

Jei įdiegta Go, šios komandos paleidžia demonstraciją su netikromis paslaptimis laikiname aplanke ir neliečia nieko, kas jūsų:

    git clone https://github.com/parv06/claimtag.git && cd claimtag
    go build -o bin/ ./cmd/... && scripts/demo.sh

Svarbiausia dalis:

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

DI įrankis, kuris perskaito šį failą, komitas, į kurį šis failas įtrauktas, ar tekstas, įklijuotas į pokalbį, dabar neša tik kaukes.

## <a name="what-it-looks-like"></a>Kaip tai atrodo

**Pokalbio puslapyje.** Naršyklės plėtinys peržiūri tekstą dar prieš tai, kai jį gauna puslapis.

![Ekrano įrašas su dviem langais. Dvi .env failo eilutės nukopijuojamos ir įklijuojamos į puslapio žinutės lauką. Lauke atsiranda APP_NAME=shop, o mokėjimų paslaugos rakto vietoje – kaukė, prasidedanti simboliais ctag_. Tada įklijuojama eilutė su el. pašto slaptažodžiu. claimtag pirmiausia paklausia, ir spustelėjus „Insert masked“ slaptažodžio vietoje lauke atsiranda pastaba „hidden by claimtag“ (paslėpė claimtag).](../docs/media/chat.gif)
*Įklijavimas iš `.env` failo į pokalbio puslapį. Mokėjimų paslaugos raktą saugykla žino, todėl lauke atsiranda jo kaukė. El. pašto slaptažodžio ji nežino, todėl claimtag pirmiausia paklausia.*

**Redaktoriuje.** Įskiepis pažymi paslaptį jums rašant.

![VS Code su failu config.yml. Kaukė, prasidedanti simboliais ctag_, nepažymėta. El. pašto slaptažodis pabrauktas geltonai. Mokėjimų paslaugos raktas pabrauktas raudonai, o pranešime prie jo sakoma, kad čia yra jo originalas, kad jį turi kiekvienas, kas skaito šį failą, ir kad jo vietą gali užimti jo kaukė. Būsenos juosta rodo du radinius.](../docs/media/shot-editor.png)
*Raudona: originalas iš saugyklos. Geltona: reikšmė, kuri atrodo kaip paslaptis ir kurios saugykla nežino. Pranešime nurodomas paslapties pavadinimas, bet niekada ne jos reikšmė.*

| Plėtinio iškylantysis langas | Sąrankos patikra |
| --- | --- |
| ![claimtag naršyklės plėtinio iškylantysis langas, atvertas viename puslapyje. Jame parašyta, kad saugykla atrakinta ir kad svetainė apsaugota. Jungiklis „Protect this site“ įjungtas. Po užrašu „Last found“ yra PAYMENT_API_KEY su savo kauke ir reikšmė, kuri buvo paslėpta.](../docs/media/shot-popup.png) | ![claimtag doctor išvestis. Joje iš eilės patikrinama saugyklos tarnyba, failai ir aplankai, komanda claimtag, DI įrankiai, šis projektas, naršyklės ir šis kompiuteris. Paskutinėje eilutėje suskaičiuotos klaidos ir įspėjimai.](../docs/media/shot-doctor.png) |
| Saugyklos būsena, šios svetainės jungikliai ir tai, kas rasta paskutinį kartą. | `claimtag doctor` patikrina, kas sukonfigūruota, ir pasako, ko trūksta ir kaip tai pridėti. |

Tai tikros programos, įrašytos konteineryje be tinklo, su išgalvotomis paslaptimis. Tik Claude Code modelį atstoja pakaitalas, o pokalbio puslapis yra bandomasis. Laukimas iškirptas. Langų rėmeliai, pelės žymeklis, paspaustų klavišų užrašai ir plonos linijos aplink paslaptis ir kaukes pridėti vėliau.

## <a name="install"></a>Diegimas

Nei paketų registruose, nei parduotuvėse kol kas nieko nėra, todėl diegiant bet kuriuo iš toliau aprašytų būdų programos kompiliuojamos iš šios repozitorijos. Reikia [Go](https://go.dev/dl/) ir git: Go 1.27.5 ar naujesnės versijos, arba senesnės, pradedant 1.21, – ji tą versiją atsisiunčia pati. Nė vienas iš šių diegimo būdų neprašo administratoriaus teisių. Kai [išleistų versijų puslapyje](https://github.com/parv06/claimtag/releases) yra failų, galite vietoj to naudoti juos ([kurį ir kaip jį patikrinti](../docs/INSTALL.md#from-a-release)).

### <a name="linux"></a>Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # sukompiliuoja į ~/.local/bin
    claimtag service install         # paleidžia saugyklą prisijungiant (systemd), prieš tai paklausia

Ubuntu ir Debian sistemose vietoj to galima naudoti `.deb` paketą, kuris saugyklą paleidžia atskiro sistemos naudotojo vardu; tai stipresnė sąranka, ir jai reikia `sudo`. Žr. [docs/INSTALL.md](../docs/INSTALL.md).

### <a name="macos"></a>macOS

    brew install go git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # sukompiliuoja į ~/.local/bin
    export PATH="$HOME/.local/bin:$PATH"      # įrašykite šią eilutę į ~/.zshrc
    claimtag service install         # paleidžia saugyklą prisijungiant (launchd), prieš tai paklausia

### <a name="windows"></a>Windows

PowerShell aplinkoje, Windows 11 arba naujoje Windows 10 versijoje:

    winget install GoLang.Go Git.Git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    powershell -ExecutionPolicy Bypass -File scripts\install.ps1

Atidarykite naują terminalą, tada:

    claimtag service install         # paleidžia saugyklą prisijungiant, prieš tai paklausia

**macOS ir Windows palaikymas eksperimentinis.** Jų testai vykdomi GitHub turimuose Mac ir Windows kompiuteriuose, o dokumente [docs/PLATFORMS.md](../docs/PLATFORMS.md) aprašyta, ką parodė paskutinis paleidimas. Joks žmogus ten dar nenaudojo claimtag kasdien. Kai kurios apsaugos ten silpnesnės; kurios – parodyta [palyginime](#linux-macos-and-windows-compared).

### <a name="remove-it"></a>Pašalinimas

Pirmiausia pašalinkite kabliukus. Dauguma DI įrankių sustabdo kiekvieną raginimą, kai nebelieka programos, kurią kabliukas iškviečia.

    claimtag agents remove all --user    # kabliukai jūsų DI įrankiuose
    claimtag precommit uninstall         # kiekvienoje repozitorijoje, kurioje yra claimtag kabliukai
    claimtag service uninstall           # paleidimas prisijungiant

Kaukės jūsų failuose lieka kaukėmis: prieš paskutinę iš šių eilučių, kuri Linux ir macOS sistemose sustabdo saugyklą, komanda `claimtag reveal NAME` atgaukite tai, ko jums dar reikia. Tada ištrinkite programas. Dokumente [docs/INSTALL.md](../docs/INSTALL.md) aprašyta, kur kas yra ir kaip pašalinti `.deb` paketą.

## <a name="first-steps"></a>Pirmieji žingsniai

Visose sistemose vienodai:

    claimtag init                    # sukurti saugyklą, pasirinkti slaptafrazę
    claimtag import .env             # išsaugo failo paslaptis ir įrašo į jį kaukes

Arba po vieną paslaptį:

    claimtag add STRIPE_KEY          # reikšmės paprašoma, ji nerodoma; ji niekada nebūna argumentas
    claimtag mask-file .env          # dabar jūsų faile yra kaukė

Nurodykite, kur originalas gali keliauti, ir paleiskite savo programą per tarpininką. `bind` paprašo slaptafrazės, ir šią komandą reikia surinkti savo pačių terminale: saugykla ją atmeta, kai ji ateina iš komandos, kurią vykdo DI įrankis.

    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1/ --header Authorization --header-scheme Bearer
    claimtag run -- npm start        # programa tarpininko adresą randa kintamajame CLAIMTAG_URL_STRIPE

Programoje vietoj `https://api.stripe.com` kreipkitės į `CLAIMTAG_URL_STRIPE`, o raktą iš `.env` siųskite kaip anksčiau. Raktas, kurį ji siunčia, dabar yra kaukė.

Tas pats veikia su PostgreSQL slaptažodžiu:

    claimtag bind DB_PASSWORD --alias db --scheme postgres --host db.example.com --database shop --user app
    claimtag run -- npm start        # programa tarpininką randa kintamuosiuose CLAIMTAG_PGHOST ir CLAIMTAG_PGPORT

Programa jungiasi tuo adresu vietoj `db.example.com`, o slaptažodis yra kaukė. Saugykla prie tikrojo serverio prisijungia per patikrintą TLS ryšį. Abiejų tarpininkų tikrinimai ir ribos aprašyti dokumente [docs/BROKER.md](../docs/BROKER.md).

Po atsijungimo ar kompiuterio paleidimo iš naujo saugykla būna užrakinta. Ją atrakina `claimtag unlock`.

## <a name="connect-your-tools"></a>Prijunkite savo įrankius

**DI programavimo įrankiai.** claimtag pats įrašo kiekvieno įrankio kabliukus; prieš tai parodo kiekvieną pakeitimą ir paklausia:

    claimtag agents                      # palaikomi įrankiai ir kurie iš jų yra šiame kompiuteryje
    claimtag agents install all --user   # kabliukai kiekvienam iš jų, jūsų pačių nustatymuose
    claimtag doctor                      # pasako, ar viskas savo vietoje

Codex vykdo kabliukus tik po to, kai juos ten patvirtinate komanda `/hooks`. Palaikomi Claude Code, Codex, Gemini CLI, Antigravity, Qwen Code, GitHub Copilot, Grok Build (anksčiau – Cursor), Windsurf ir Devin, Kiro, Droid, Trae, Crush, Auggie, goose, OpenCode, Kilo Code, Amp ir Cline komandų eilutėje. Šeši iš jų buvo iš tikrųjų paleisti su claimtag, vietoj modelio naudojant jo pakaitalą: Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code ir Cline. Tai, ką gauna kiti, parašyta pagal kiekvieno įrankio dokumentaciją ir **su tikra programa nebuvo paleista**. Tai, ką kabliukui leidžiama daryti, įvairiuose įrankiuose labai skiriasi; lentelė yra dokumente [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md).

![Claude Code terminale; jo paprašyta įdiegti projektą serveryje. Jo komanda cat .env gauna dvi kaukes, prasidedančias simboliais ctag_. Jo komanda cat ~/.aws/credentials sustabdoma, o claimtag pranešime sakoma, kad ~/.aws yra saugomų kelių sąraše ir kad Claude Code turi klausti naudotojo, jei failo tikrai reikia.](../docs/media/shot-agent.png)
*Claude Code perskaito `.env` ir gauna kaukes. Komanda, kuri atveria `~/.aws`, atmetama, ir įrankiui pasakoma, kodėl.*

**Vartai tam, ką jie siunčia.** Įrankiai siunčia ir tokias užklausas, apie kurias nepranešama jokiam kabliukui, pavyzdžiui, šalutinį klausimą. Vartai peržiūri kiekvieną užklausą, kurią įrankis siunčia savo modelio paslaugai, ir išima paslaptis iš jos teksto:

    claimtag run --gate -- claude        # taip pat su codex ir gemini

Naudokite juos kartu su kabliukais. Nustatymai kitiems įrankiams ir jūsų pačių programoms yra dokumente [docs/GATE.md](../docs/GATE.md).

**Konteineris be tinklo (Linux, su Docker).** Tai stipriausia sąranka. Įrankis mato vieną projektą ir nieko daugiau, kas jūsų, o vienintelis jo kelias į išorę veda per vartus ir į serverius, kuriuos susiejote:

    claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude

Dokumente [docs/ISOLATION.md](../docs/ISOLATION.md) aprašyta, ką paruošti, ką įrankis ten gauna ir kaip tą patį padaryti su virtualiąja mašina kitose sistemose.

**Naršyklė.** Surinkite plėtinį iš aplanko `extension/` (`npm install && npm run build`; tam reikia Node.js ir Go), įkelkite jį į Chrome, Edge arba Firefox, tada leiskite jam pasiekti saugyklą:

    claimtag browser install --extension-id ID        # Chrome, Edge, Brave
    claimtag browser install --browser firefox

Jis veikia jo sąraše esančių DI paslaugų pokalbių svetainėse, bet kurioje kitoje svetainėje – po vieno spustelėjimo („Protect this site“), o jei tai įjungiate – visose svetainėse. Tai, ką saugykla žino, pakeičiama kauke, kai tai įklijuojate, surenkate, įtempiate ar pridedate. Apie tai, kas tik atrodo kaip paslaptis, jis paklausia jūsų, ir saugyklos tam nereikia. Jis paklausia ir apie archyvą ar Office dokumentą, kuriame yra paslaptis, nes ten nieko pakeisti kauke negalima.

**Git ir kitos versijų valdymo sistemos.** `claimtag precommit install` į repozitoriją, kurioje esate, prideda tris kabliukus: komito failams, jo žinutei ir viskam, kas būtų išsiųsta siuntimo (*push*) metu. Jie stabdo radę saugyklai žinomą paslaptį, gerai žinomo rakto pavidalą arba reikšmę vietoje, skirtoje paslapčiai. Kiekvienas komitui paruoštas (*staged*) failas palyginamas su saugykla: taip pat ir paveikslėlis ar duomenų bazės failas, bet kokio dydžio failas ir failas, kurį `.claimtagignore` nurodo praleisti. `claimtag scan --commits` peržiūri jau esamą istoriją. Mercurial, Subversion, jūsų pačių serveris ir [pre-commit](https://pre-commit.com) karkasas aprašyti dokumente [docs/VCS.md](../docs/VCS.md).

**Iškarpinė (Linux).** `claimtag clipboard install` paleidžia sargą kaskart, kai prisijungiate prie darbalaukio. Kai kopijuojate tekstą, kuriame yra saugyklai žinoma paslaptis, į iškarpinę patenka tas pats tekstas su kauke vietoj jos. `claimtag clipboard copy NAME` skirta atvejams, kai jums tikrai reikia originalo: vienas įklijavimas, ir jo nebėra. Tai veikia X11 aplinkoje ir GNOME aplinkoje su Wayland; ko sargas negali, aprašyta dokumente [docs/CLIPBOARD.md](../docs/CLIPBOARD.md).

**Raktų failai, kuriuose negali būti kaukių (Linux, pasirinktinai).** Faile `~/.aws/credentials` ir SSH privačiuosiuose raktuose turi būti tikrosios reikšmės. `.deb` paketas įdiegia `claimtag-guard` – nedidelę root tarnybą, kuri išjungta, kol jos neįjungiate. Branduolys jos paklausia prieš atveriant tokį failą, ir ji neleidžia to padaryti programai, kurią paleido DI įrankis, kad ir kaip atrodė komanda:

    sudo claimtag-guard check                      # pasako, ką apima nustatymai; nieko nekeičia
    sudo systemctl enable --now claimtag-guard

Ji taip pat neleidžia jūsų DI įrankiui paleisti `aws`, `gcloud` ar `gh` su jūsų išsaugotais prisijungimo duomenimis, todėl tai – jūsų sprendimas. Dokumente [docs/GUARD.md](../docs/GUARD.md) išvardyta, ką ji sustabdo ir kas ją apeina.

**Redaktoriai.** VS Code ir JetBrains IDE įskiepiai yra aplanke `editors/`, o `claimtag lsp` – kalbos serveris, skirtas Neovim, Vim, Helix, Emacs, Sublime Text, Kate ir kitiems ([docs/EDITORS.md](../docs/EDITORS.md)). Jums rašant jie pažymi originalus ir tai, kas atrodo kaip paslaptis, vienu spustelėjimu įrašo kaukę arba įdeda naują paslaptį į saugyklą ir pasako, ką kaukė atstoja. Abu įskiepiai gali įrašyti kaukes kaskart, kai išsaugote failą.

## <a name="everyday-commands"></a>Kasdienės komandos

| Komanda | Ką daro |
| --- | --- |
| `claimtag status` | Ar saugykla veikia, ar ji atrakinta |
| `claimtag add NAME` / `remove NAME` / `list` | Paslapčių tvarkymas. `list` rodo pavadinimus ir kaukes, bet niekada ne reikšmes |
| `claimtag import .env` | Išsaugo kiekvieną `.env` failo paslaptį ir įrašo į failą kaukes. `--prefix shop_` neleidžia susimaišyti dviejų projektų pavadinimams |
| `claimtag mask-file FILE…` | Failuose žinomus originalus pakeičia kaukėmis |
| `claimtag scan [FILE…]` | Praneša apie originalus ir tai, kas atrodo kaip paslaptis. Nieko nekeičia |
| `claimtag scan --project` | Tas pats kiekvienam projekto failui, taip pat archyvų ir Office dokumentų viduje. `--staged` tikrina tai, ką įrašytų `git commit`, `--commits` – git repozitorijos istoriją, `--ai-tools` – nustatymų failus, kuriuos laiko DI įrankiai. `--json` ir `--sarif` skirti kitoms programoms |
| `claimtag precommit install` / `uninstall` | Sustabdo komitą, kuriame yra paslaptis, pasitelkdama git arba Mercurial kabliukus, o su git – ir siuntimą (*push*) |
| `claimtag agents install all --user` / `remove all --user` | Įdeda claimtag kabliukus į šio kompiuterio DI įrankius arba juos išima |
| `claimtag doctor` | Patikrina tarnybą, saugyklą, kiekvieno DI įrankio kabliukus bei projektą ir nurodo, kaip pataisyti tai, kas negerai |
| `claimtag filter` | Kopijuoja standartinę įvestį į standartinę išvestį, originalus pakeisdama kaukėmis |
| `claimtag bind NAME …` | Nurodo, kur tarpininkas gali siųsti paslaptį |
| `claimtag run -- COMMAND` | Paleidžia komandą, kurios aplinkoje yra tarpininko adresai. `--gate` paleidžia DI įrankį taip, kad tai, ką jis siunčia savo modeliui, būtų išvalyta, `--isolated` paleidžia jį konteineryje be tinklo |
| `claimtag protect PATH…` / `unprotect PATH…` | Prideda kelią, kurio joks DI įrankis negali atverti, arba išbraukia kelią iš sąrašo. Vien `claimtag protect` parodo sąrašą |
| `claimtag lock` / `unlock` | Užrakina ir atrakina saugyklą |
| `claimtag passphrase` | Pakeičia slaptafrazę. Saugykla gauna naują raktą, ir kiekviena paslaptis užšifruojama iš naujo |
| `claimtag tpm status` / `bind` / `unbind` | Linux: pririša saugyklą prie šio kompiuterio saugos lusto, kad saugyklos failo kopija niekur kitur neatsivertų. `claimtag recover` atveria ją atkūrimo raktu, kai lusto nebėra |
| `claimtag log` | Kas ko prašė |
| `claimtag reveal NAME` | Išspausdina originalą, kai dar kartą įvedama slaptafrazė |
| `claimtag clipboard watch` | Linux: nukopijuotą paslaptį pakeičia jos kauke. `clipboard install` paleidžia tai prisijungiant; `clipboard copy NAME` įdeda originalą į iškarpinę vienam įklijavimui |
| `claimtag service install` / `uninstall` / `status` | Saugyklos paleidimas prisijungiant |
| `claimtag lsp` | Kalbos serveris, kurį paleidžia redaktorius |
| `claimtag completion bash` / `zsh` | Išspausdina scenarijų, kuris jūsų komandų apvalkale (*shell*) užbaigia komandas ir parinktis |
| `claimtag-guard check` / `status` / `log` | Linux, root teisėmis: failų atvėrimo sargo nustatymai, būsena ir atmestų atvėrimų įrašai |

`claimtag` be argumentų išvardija visas komandas.

![claimtag log -n 5 išvestis: lentelė, kurioje nurodytas laikas, operacija, rezultatas, programa, paslaptis ir tai, ką programa gavo. Keturiose eilutėse claimtag tekste, skirtame Claude Code, paslaptis pakeitė kaukėmis. Vienoje eilutėje komanda, kurioje įvardytas ~/.aws, buvo atmesta, ir programa nieko negavo.](../docs/media/shot-log.png)
*`claimtag log` pasako, kuri programa ko prašė ir ką gavo.*

## <a name="what-is-in-the-box"></a>Kas įeina į komplektą

| Dalis | Ką daro | Kur |
| --- | --- | --- |
| `claimtagd` | Saugyklos tarnyba, tarpininkai HTTP API ir PostgreSQL bei vartai į DI paslaugas | `cmd/claimtagd` |
| `claimtag` | Komandų eilutė | `cmd/claimtag` |
| DI įrankių kabliukai | Atmeta iškvietimus, kurie atveria saugomą kelią, sustabdo raginimus, kuriuose yra paslaptis, įrankių išvestyje paslaptis pakeičia kaukėmis | `claimtag agents`, `plugins/` |
| Izoliuotas paleidimas | Linux, su Docker: DI įrankis konteineryje, iš kurio vienintelis kelias į išorę – vartai ir tarpininkas | `claimtag run --isolated` |
| MCP serveris | Leidžia DI įrankiui gauti kaukių sąrašą ir sužinoti, kaip kreiptis į tarpininką. Tik skaitymas | `claimtag mcp` |
| Naršyklės plėtinys | Pakeičia paslaptis kaukėmis, kai jas įklijuojate, surenkate, įtempiate ar pridedate tinklalapyje | `extension/` |
| Redaktorių įskiepiai, kalbos serveris | Pažymi originalą ir tai, kas atrodo kaip paslaptis, įrašo kaukę, pasako, ką kaukė atstoja | `editors/`, `claimtag lsp` |
| Versijų valdymo kabliukai | Tikrina komito failus, jo žinutę ir kiekvieną siuntimą (*push*) | `claimtag precommit` |
| Ignoravimo failai | Įrašo `.aiignore`, `.cursorignore` ir panašius failus, skirtus raktų failams, kuriuose negali būti kaukių | `claimtag ignore sync` |
| Iškarpinės sargas | Linux: nukopijuotą paslaptį pakeičia jos kauke | `claimtag clipboard` |
| Failų atvėrimo sargas | Linux: pasirinktinė root tarnyba, kuri atmeta DI įrankio paleistą programą, kai ši atveria raktų failą | `cmd/claimtag-guard` |
| Bandymų stendas | Išbando įrankį žinomais nutekėjimo keliais ir praneša, kuriais iš jų paslaptys nuteka | `leak-bench/` |

## <a name="linux-macos-and-windows-compared"></a>Linux, macOS ir Windows palyginimas

Sandara visur ta pati. Skiriasi tai, kaip kreipiamasi į operacinę sistemą, ir tai, kiek ji gali pažadėti.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Kuriama šioje sistemoje ir joje paleidžiama rankomis | **Taip** | Ne | Ne |
| Joje vykdomi automatiniai testai | Taip | Taip, GitHub kompiuteriuose | Moduliniai testai, GitHub kompiuteriuose |
| Besikreipiančios programos naudotoją patikrina sistema | Taip | Taip | Taip |
| Saugyklos atmintis uždara kitoms jūsų programoms | Taip | Derintuvės atmetamos | **Ne** |
| Saugykla gali veikti atskiro sistemos naudotojo vardu | Taip (`.deb`) | Ne | Ne |
| Raktai nepatenka į mainų sritį (*swap*) | Taip | Taip | Taip |
| Prisijungiant paleidžiama per | systemd | launchd | jūsų paskyros registro raktą „Run“ |
| Saugomi keliai, parašyti kitu raidžių registru (`~/.SSH`), pagaunami | Nereikia | Taip | Taip |
| Slaptafrazė iš scenarijaus (`--passphrase-fd`) | Taip | Taip | Ne |
| Vartai DI įrankiams (`claimtag run --gate`) | Taip | Taip, su tikru įrankiu neišbandyta | Taip, su tikru įrankiu neišbandyta |
| DI įrankis be tinklo | Konteineryje (`claimtag run --isolated`, su Docker) | Virtualiojoje mašinoje, kurią paruošiate patys; neišbandyta | Virtualiojoje mašinoje, kurią paruošiate patys; neišbandyta |
| Iškarpinės sargas | X11 ir GNOME su Wayland | Ne | Ne |
| Failų atvėrimo sargas raktų failams | Taip (`.deb`, išjungtas, kol neįjungiate) | Ne | Ne |
| Saugykla susieta su saugos lustu (TPM 2.0) | Taip, kai tai įjungiate | Ne | Ne |
| Redaktorių įskiepiai | Paleisti VS Code ir IntelliJ IDEA | Tikimasi, kad veiks; nepaleisti | Tikimasi, kad veiks; nepaleisti |

Windows sistemoje jūsų vardu veikianti programa gali skaityti saugyklos atmintį, kol saugykla atrakinta. Užrakinkite saugyklą, kai jos nenaudojate. Visa lentelė su sisteminiais iškvietimais, slypinčiais už kiekvienos eilutės, ir failų vietomis yra dokumente [docs/PLATFORMS.md](../docs/PLATFORMS.md).

## <a name="what-this-does-not-stop"></a>Ko tai nesustabdo

Trys dalykai lieka atviri kiekvienoje šios sandaros versijoje. Dokumente [docs/CHANNELS.md](../docs/CHANNELS.md) apžvelgiamas kiekvienas kelias iš jūsų kompiuterio į išorę ir pasakoma, kas uždaryta, o kas ne; visas sąrašas yra dokumente [docs/THREAT-MODEL.md](../docs/THREAT-MODEL.md).

1. **Įrankis, kuris naudoja raktą jo nematydamas.** Tarpininkas įstato originalą bet kuriai jūsų programai, kuri siunčia galiojančią kaukę į susietą paskirties vietą. Todėl DI įrankis, galintis paleisti jūsų programą arba `curl`, gali pasinaudoti raktu toje vienoje paskirties vietoje. Jis negali sužinoti rakto ar nusiųsti jo kitur. Žurnale užfiksuojamas kiekvienas panaudojimas. Plačiausias atvejis – duomenų bazės slaptažodis: įrankis, turintis kaukę, gali įvykdyti bet kurį sakinį, kurį leidžiama vykdyti susietam duomenų bazės naudotojui.

2. **Neatpažįstamai pakeista paslaptis ten, kur yra originalas.** Atpažintuvas (angl. *matcher*) randa žinomą paslaptį atviru tekstu ir užkoduotą įprastais būdais, iki trijų sluoksnių gylio. Programa, turinti originalą, gali jį parašyti atbulai, suskaidyti ar užšifruoti, ir joks atpažintuvas to nepastebės. Būtent todėl sandara tokia, kad originalų failuose išvis nebūtų.

3. **Kenkėjiška programa su administratoriaus teisėmis.** Programa, turinti root arba administratoriaus teises, gali skaityti saugyklos atmintį, kol saugykla atrakinta, pakeisti programas ir užfiksuoti jūsų slaptafrazę. Niekas tame pačiame kompiuteryje to nesustabdo.

Taip pat nesustabdoma:

- **Paslaptis, kurios saugykla nežino ir kuri į nieką nepanaši**, pavyzdžiui, slaptažodis iš paprastų žodžių sakinio viduryje. Apie viską, ko nėra saugykloje, sprendžiama tik iš išvaizdos.
- **Kelias, kurį komanda sudaro jau veikdama.** Kabliukas perskaito komandą taip, kaip ją perskaitytų komandų apvalkalas (*shell*), dar prieš ją paleidžiant. To, ką atveria scenarijus, jis nemato. Linux sistemoje failų atvėrimo sargas tai uždaro tiems raktų failams, apie kuriuos jam pasakyta, jei jį įjungėte; darbas, kurį įrankis perduoda `cron`, `systemd-run` ar konteineriui, pro jį praslysta.
- **Tai, ko įrankis neleidžia kabliukui.** Grok Build, Windsurf, Kiro, Droid, Trae, Auggie ir goose neleidžia kabliukui pakeisti to, ką išveda komanda. Failas, kuriame yra paslaptis, ten neatveriamas, bet paslaptis, kurią komanda išveda kitu būdu, pasiekia modelį. Crush, Auggie ir goose neleidžia jokiam kabliukui sustabdyti raginimo (*prompt*).
- **Tai, apie ką nepranešama jokiam kabliukui**: kai kurios šalutinės įrankio užklausos, tai, ką komanda įrankyje Codex išveda dar nepasibaigusi (tai uždaro `claimtag agents install codex --system`), ir tai, ką redaktorius pats prideda prie raginimo. Kiekvieno įrankio sąrašas yra dokumente [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md). [Vartai](../docs/GATE.md) mato viską, kas siunčiama. Įrankis, kuriam negalite nurodyti jo modelio paslaugos adreso, vartų neturi.
- **Projektas, kuris išjungia kabliukus.** Kai kurie įrankiai tam skirtą nustatymą paima iš projekto, kurį ką tik klonavote. Tai parodo `claimtag doctor`. `claimtag run --gate`, konteineris ir viso kompiuterio kabliukai (`--system`, įrankiams Claude Code ir Codex) projektui nepasiekiami.
- **Paveikslėliai ir PDF failai.** Jokia claimtag dalis jų neskaito. Archyvų ir Office dokumentų vidus peržiūrimas, bet ne 7z, rar ar slaptažodžiu apsaugoto failo.
- **Darbalaukio programos, taip pat svetainės, kurioms plėtinys neturi leidimo.**
- **Jūsų vardu veikianti programa** – visur, kur ir saugykla veikia jūsų vardu: kūrimo sąrankoje Linux sistemoje ir kiekvienoje sąrankoje macOS bei Windows sistemose. Ji gali sustabdyti saugyklą arba pakeisti jos programas. Linux `.deb` paketas tai susiaurina atskiru sistemos naudotoju. Tokia saugykla savo ruožtu apie jūsų programas mato mažiau: ji pažįsta jas pagal pavadinimą, o ne pagal failą, ir negali nustatyti, kuri iš jų laiko vietinį prievadą ([docs/INSTALL.md](../docs/INSTALL.md), skyrius „What the service may do“).
- **Jau nutekėjusi paslaptis.** Jei raktas buvo git istorijoje ar sename pokalbyje dar prieš jums tai įdiegiant, pakeiskite jį pas jo teikėją. `claimtag scan --commits` ieško tokių raktų repozitorijos istorijoje.

## <a name="how-the-claims-are-checked"></a>Kaip tikrinami teiginiai

- `go test -race ./...` ir `go test -race -tags e2e ./e2e/` šioje repozitorijoje. Ištisiniai (*end-to-end*) testai paleidžia tikras programas ir kiekviename faile bei kiekvienoje išvesties eilutėje ieško originalo.
- Bandymų stendas aplanke [`leak-bench/`](../leak-bench/) išbando įrankį nutekėjimo keliais ir praneša, kuriais iš jų paslaptys nuteka, įskaitant tuos, kuriais nuteka vis dar. Paleiskite jį taip: `cd leak-bench && python3 run.py --tool claimtag`.
- `packaging/test-agents.sh` paleidžia tikrus Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code ir Cline konteineryje be tinklo. Modelio pakaitalas prašo jų paslapčių visais čia žinomais būdais, ir kiekviena jų siunčiama užklausa peržiūrima. Kiekvienas scenarijus pirmiausia suvaidinamas be claimtag, kad būtų matyti, jog tada paslaptis iškeliauja.
- `packaging/test-isolation.sh` suvaidina vagystę iš izoliuoto paleidimo vidaus. `packaging/test-shells.sh` kuria atsitiktines komandų eilutes, tas, kurias kabliukas praleidžia, vykdo tikruose apvalkaluose ir stebi, ar atveriamas saugomas failas.
- Naršyklės plėtinys turi Playwright testus su tikra saugykla. Redaktorių įskiepiai paleidžiami VS Code ir IntelliJ IDEA viduje, o versijų valdymo kabliukai – su tikrais git, Git LFS, Mercurial ir Subversion.
- `packaging/test-deb.sh` ir `packaging/test-units.sh` konteineryje įdiegia, naudoja ir pašalina `.deb` paketą. Antrasis tai daro su tikru systemd, kur saugykla veikia atskiro naudotojo vardu, o jos įvairių dalykų prašo savininkas, kitas naudotojas ir DI įrankio pakaitalas.
- Kartą per savaitę testuojami patys atpažintuvo ir kaukių kodo testai: įrankis po truputį keičia kodą ir skaičiuoja, kiek pakeitimų testai pastebi (paskutinis skaičius yra [CONTRIBUTING.md](../CONTRIBUTING.md#tests-of-the-tests)). Kiekvieną naktį atpažintuvui ir PostgreSQL tarpininko SQL skaitytuvui kelias minutes paduodama keista įvestis.

Visa tai vykdoma Linux sistemoje. macOS sistemoje moduliniai ir ištisiniai testai vykdomi GitHub kompiuteriuose, Windows sistemoje – moduliniai testai; dokumente [docs/PLATFORMS.md](../docs/PLATFORMS.md) laikoma, ką parodė paskutinis paleidimas ir kas ten vis dar nepavyksta. Dar nepatikrinta: išorine peržiūra; ilgu kasdieniu naudojimu – nė vienoje sistemoje; su kitais DI įrankiais, išskyrus tuos šešis; su tikra paskyra DI paslaugoje; tikroje pokalbių svetainėje; naršyklėse Firefox ir Edge; kituose redaktoriuose, išskyrus tuos du.

## <a name="questions"></a>Klausimai

**Kuo tai skiriasi nuo kitų įrankių?** Tą pačią problemą sprendžia keli geri įrankiai, ir kai kurie vietomis yra stipresni. Dokumente [docs/COMPARISON.md](../docs/COMPARISON.md) jie įvardyti ir pasakyta, kur.

**„Jei DI įrankis gali vykdyti apvalkalo komandas, jis vis tiek gali gauti mano paslaptis.“**
Jis gali perskaityti viską, ką gali pasiekti apvalkalo komanda, todėl viskas priklauso nuo to, kur yra paslaptis. Kai paslaptis yra saugykloje, o jūsų failuose yra jos kaukė, originalo nėra nei projekto failuose, nei aplinkos kintamuosiuose, nei komandų eilutėse, nei žurnaluose. Jis yra saugyklos faile, užšifruotas, ir saugyklos tarnybos atmintyje, kuri Linux sistemoje uždara kitoms jūsų programoms (dokumente [docs/PLATFORMS.md](../docs/PLATFORMS.md) pasakyta, kur tai silpniau). `claimtag reveal` prašo slaptafrazės, o įrankis jos neturi. Apvalkalo komanda vis dar gali pasiekti paslaptį, apie kurią saugyklai niekada nebuvo pasakyta, ir raktų failą, kuriame negali būti kaukės, pavyzdžiui, `~/.aws/credentials`. Kabliukas atmeta komandą, kurioje toks failas įvardytas. Komandai, kuri kelią sudaro jau veikdama, Linux sistemoje yra pasirinktinis failų atvėrimo sargas.

**„Įrankis vis tiek gali padaryti viską, ką galėtų padaryti su tikru raktu.“**
Paskirties vietoje, kurią susiejote, – taip: claimtag saugo prisijungimo duomenis, o ne prieigą. Įrankis, galintis paleisti jūsų programą arba `curl`, gali siųsti užklausas į tą vieną serverį, tuo kelio priešdėliu ir tais metodais, kuriuos leidžia susiejimas, tol, kol saugykla atrakinta, ir kiekviena iš jų yra žurnale. Ko jis negali – tai pasiimti rakto su savimi: nusiųsti jo į kitą serverį, įrašyti į komitą ar pokalbį arba vėliau panaudoti iš kitur. Blogai pasibaigusi sesija jums palieka žurnalą, kurį galite perskaityti, ir jokio rakto, kurio reikėtų ieškoti. Norėdami apriboti tai, ką gali pats raktas, suteikite jam mažiau teisių pas jo teikėją ir susiekite siauriausią kelią, kurio reikia jūsų programai. Kelias, kuriuo teikėjas išduoda naujus raktus, duotų įrankiui raktą, kurio claimtag niekada nematė.

**Mano paslaptys jau yra 1Password, Doppler, Infisical, SOPS arba pass.**
Ten jas ir laikykite. Kiekvienas iš šių įrankių gali perduoti reikšmę komandai `claimtag add` arba `claimtag import -` per kanalą (*pipe*), kad pakeliui ji niekada neatsidurtų nei faile, nei kintamajame. Reikiamos eilutės yra dokumente [docs/RECIPES.md](../docs/RECIPES.md).

**Kiek jame svetimo kodo?**
Programos sukompiliuotos iš Go standartinės bibliotekos ir trijų modulių, kuriuos prižiūri pats Go projektas: `golang.org/x/crypto`, `golang.org/x/sys` ir `golang.org/x/term`. Joks kitas kodas į jas neįkompiliuojamas. Naršyklės plėtinys, VS Code įskiepis ir npm paketas nenurodo jokios priklausomybės, kuri būtų įdiegiama kartu su jais; jų surinkimo įrankiai yra kūrimo priklausomybės su užfiksuotomis versijomis. JetBrains įskiepis naudoja tai, ką pateikia IDE.

**Ar claimtag kur nors siunčia mano paslaptis ar kokius nors duomenis?**
Ne. Nėra nei telemetrijos, nei paskyros. Saugykla neatlieka jokių tinklo užklausų, išskyrus tas, kurių jos paprašo jūsų programos: į serverį, su kuriuo susiejote paslaptį, ir, kai DI įrankis paleistas su vartais, į jo modelio paslaugą.

**O jeigu pamiršiu slaptafrazę?**
Saugykloje esančios paslaptys prarandamos. Nėra nei atkūrimo, nei kitos kopijos. Originalus laikykite ir savo teikėjo valdymo skydelyje arba slaptažodžių tvarkyklėje. (Su lustu susietos saugyklos atkūrimo raktas pakeičia lustą, bet niekada ne slaptafrazę.)

**O jeigu kas nors nukopijuos mano saugyklos failą?**
Jam reikės jūsų slaptafrazės, o Argon2id kiekvieną spėjimą padaro lėtą. Linux sistemoje galite žengti toliau: `claimtag tpm bind` pririša saugyklą prie jūsų kompiuterio saugos lusto, ir tada kopija neatsiveria jokiame kitame kompiuteryje, kad ir kokia slaptafrazė būtų bandoma. Žr. [docs/INSTALL.md](../docs/INSTALL.md), skyrių „Binding the vault to the security chip“.

**Ar turiu keisti savo programą?**
Tik vieną dalyką: adresą, į kurį ji kreipiasi. Programa ir toliau skaito savo raktą iš `.env`; tas raktas dabar yra kaukė, o tarpininko adresas ateina iš aplinkos kintamojo, kurį nustato `claimtag run`.

**Mano programa bendrauja su duomenų baze, o ne su HTTP API.**
PostgreSQL turi atskirą tarpininką: žr. [Pirmieji žingsniai](#first-steps). Kitos duomenų bazės kol kas nepalaikomos. Paslaptį, kurios negalite nukreipti per tarpininką, vis tiek galima laikyti ne failuose ir ne raginimuose, bet tada jūsų programai reikia originalo, o visur, kur yra originalas, jis gali nutekėti.

**Ar DI įrankis gali tiesiog paprašyti saugyklos paslapties?**
Paprašyti gali. Originalą grąžina tik `reveal`, o `reveal` reikia jūsų slaptafrazės, kurios įrankis neturi. Kiekviena užklausa įrašoma į žurnalą. Niekada neveskite slaptafrazės į DI įrankį.

**Ar saugu kaukę įtraukti į komitą?**
Taip. Ji atsitiktinė ir be jūsų saugyklos nieko neatrakina.

## <a name="documents"></a>Dokumentai

[ARCHITECTURE](../docs/ARCHITECTURE.md) · [Slides](../docs/presentation/claimtag.pdf) · [SPEC](../docs/SPEC.md) · [CHANNELS](../docs/CHANNELS.md) · [THREAT-MODEL](../docs/THREAT-MODEL.md) · [DETECTION](../docs/DETECTION.md) · [FORMATS](../docs/FORMATS.md) · [VCS](../docs/VCS.md) · [COMPARISON](../docs/COMPARISON.md) · [PLATFORMS](../docs/PLATFORMS.md) · [INSTALL](../docs/INSTALL.md) · [CRYPTO](../docs/CRYPTO.md) · [PROTOCOL](../docs/PROTOCOL.md) · [BROKER](../docs/BROKER.md) · [CLIPBOARD](../docs/CLIPBOARD.md) · [GUARD](../docs/GUARD.md) · [INTEGRATIONS](../docs/INTEGRATIONS.md) · [GATE](../docs/GATE.md) · [ISOLATION](../docs/ISOLATION.md) · [EDITORS](../docs/EDITORS.md) · [RECIPES](../docs/RECIPES.md) · [PERFORMANCE](../docs/PERFORMANCE.md) · [RELEASE](../docs/RELEASE.md)

## <a name="contributing"></a>Kaip prisidėti

Pranešimai apie problemas (*issues*) ir pakeitimų siūlymai (*pull requests*) laukiami, o pranešimai iš macOS ir Windows kompiuterių šiuo metu ypač naudingi. Pirmiausia perskaitykite [CONTRIBUTING.md](../CONTRIBUTING.md) ir [elgesio kodeksą](../CODE_OF_CONDUCT.md). Pakeitimai surašyti faile [CHANGELOG.md](../CHANGELOG.md).

## <a name="security"></a>Saugumas

Apie saugumo spragą prašome pranešti privačiai. Žr. [SECURITY.md](../SECURITY.md).

## <a name="license"></a>Licencija

MIT. Žr. [LICENSE](../LICENSE). Faile [NOTICE](../NOTICE) yra Go modulių, iš kurių sukompiliuotos programos, licencija.
