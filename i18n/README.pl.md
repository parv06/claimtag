# <picture><source media="(prefers-color-scheme: dark)" srcset="../docs/media/logo-dark.svg"><img src="../docs/media/logo.svg" alt="claimtag" width="360"></picture>

Languages: [English](../README.md) / [Русский](README.ru.md) / [Беларуская](README.be.md) / [Қазақша](README.kk.md) / [Українська](README.uk.md) / **Polski** / [Deutsch](README.de.md) / [Română](README.ro.md) / [Eesti](README.et.md) / [Latviešu](README.lv.md) / [Lietuvių](README.lt.md) / [ქართული](README.ka.md) / [Հայերեն](README.hy.md) / [Azərbaycanca](README.az.md) / [Кыргызча](README.ky.md) / [Тоҷикӣ](README.tg.md) / [Türkmençe](README.tk.md) / [O‘zbekcha](README.uz.md) / [日本語](README.ja.md) / [Türkçe](README.tr.md)

> To jest tłumaczenie angielskiego README. Tam, gdzie oba teksty się różnią, poprawny jest tekst angielski. Tłumaczenie wykonała maszyna i nie czytał go jeszcze nikt, dla kogo polski jest językiem ojczystym: poprawki są mile widziane.

<!-- translated from README.md, stamp 55371f522bca44d8 -->

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)
![Platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

**claimtag trzyma twoje prawdziwe klucze API i hasła z dala od narzędzi AI.**

W plikach twojego projektu są losowe **maski**, takie jak `ctag_k3v7x2m4q5w6z3b6n5c4d2f7g3`. Prawdziwe wartości, czyli **oryginały**, leżą w lokalnym **sejfie** na twoim własnym komputerze. Oryginał opuszcza sejf tylko w drodze do zatwierdzonego przez ciebie miejsca docelowego albo wtedy, gdy to ty o niego poprosisz, podając swoje hasło główne.

Gdy więc narzędzie AI do programowania czyta twój plik `.env`, uruchamia `printenv`, wkleja twoją konfigurację do swojego kontekstu albo commituje ją do gita, dostaje maski. Maska niczego nie otwiera.

![Nagranie ekranu terminala. W pliku .env są dwa zmyślone sekrety. Po poleceniu claimtag import .env w tym samym pliku są dwie maski, które zaczynają się od ctag_. Potem Claude Code dostaje zadanie wdrożenia projektu. Czyta .env i dostaje obie maski. Próbuje otworzyć ~/.aws/credentials, a claimtag odmawia.](../docs/media/demo.gif)
*Dwa sekrety zamieniają się w maski. Claude Code czyta plik i dostaje maski. Gdy próbuje otworzyć chroniony plik, claimtag odmawia. ([To samo jako wideo](../docs/media/demo.mp4))*

Sekrety, których jeszcze nie ma w sejfie, też są wyszukiwane: przez hooki (programy, które narzędzie samo wywołuje w trakcie pracy) w osiemnastu narzędziach AI do programowania, przez bramkę przed usługami modeli AI, przez rozszerzenie przeglądarki na stronach czatów, przed każdym commitem i pushem oraz w twoim edytorze.

> **Status: wczesny etap.** Wersja 0.1, jeden programista, jak dotąd bez zewnętrznego przeglądu bezpieczeństwa. Testowanym systemem jest Linux; obsługa macOS i Windows jest eksperymentalna. Żadne narzędzie nie może obiecać, że nic nie wycieknie, i to też tego nie obiecuje: przeczytaj [Czego to nie powstrzyma](#what-this-does-not-stop), zanim zaczniesz na nim polegać.

## <a name="contents"></a>Spis treści

- [Dla kogo to jest](#who-it-is-for)
- [Problem w jedną minutę](#the-problem-in-one-minute)
- [Jak to działa](#how-it-works)
- [Zobacz to w dwie minuty](#see-it-in-two-minutes)
- [Jak to wygląda](#what-it-looks-like)
- [Instalacja](#install): [Linux](#linux) · [macOS](#macos) · [Windows](#windows) · [Usuwanie](#remove-it)
- [Pierwsze kroki](#first-steps)
- [Podłącz swoje narzędzia](#connect-your-tools)
- [Polecenia na co dzień](#everyday-commands)
- [Co jest w zestawie](#what-is-in-the-box)
- [Porównanie: Linux, macOS i Windows](#linux-macos-and-windows-compared)
- [Czego to nie powstrzyma](#what-this-does-not-stop)
- [Jak sprawdzane są te twierdzenia](#how-the-claims-are-checked)
- [Pytania](#questions)

## <a name="who-it-is-for"></a>Dla kogo to jest

| Jeśli… | claimtag pomaga w ten sposób, że… |
| --- | --- |
| **tworzysz z pomocą AI, a bezpieczeństwo to dla ciebie nowy temat** („vibe coding” z narzędziem takim jak Claude Code, Codex czy Copilot) | trzyma twoje klucze poza zasięgiem AI i nie musisz się przy tym uczyć, jak wyciekają sekrety. Raz uruchamiasz kilka poleceń; potem w twoim `.env` są maski, a twoja aplikacja nadal działa. |
| **programujesz i wklejasz logi oraz konfigurację na stronach czatów** | maskuje sekret w przeglądarce, gdy go wklejasz, wpisujesz, upuszczasz albo załączasz, a o to, co tylko wygląda na sekret, pyta ciebie. |
| **pracujesz w zespole albo nad projektami klientów** | czyni zacommitowany albo udostępniony plik konfiguracyjny nieszkodliwym: maska w gicie, na zrzucie ekranu albo w zgłoszeniu niczego nie otwiera. |
| **utrzymujesz projekt open source** | pozwala ci uruchamiać narzędzia AI w repozytorium, a twoje własne tokeny do publikowania nie leżą przy tym w plikach, które te narzędzia czytają. |
| **zależy ci na tym, żeby wiedzieć, co zrobiły twoje narzędzia** | prowadzi dziennik tego, który program o co prosił sejf i co dostał. W dzienniku nigdy nie ma sekretu. |

Nie musisz znać kryptografii ani mocno zmieniać swojego kodu. Jedyna zmiana w aplikacji to adres, który wywołuje: lokalny broker sejfu, czyli pośrednik, zamiast dostawcy.

## <a name="the-problem-in-one-minute"></a>Problem w jedną minutę

Narzędzie AI do programowania działa tak, że czyta twoje pliki i uruchamia polecenia. Twoje klucze są w tych plikach i w środowisku tych poleceń. Klucze trafiają więc do kontekstu narzędzia, a stamtąd mogą pójść do dostawcy modelu, do logu, do commita albo w ręce dowolnego tekstu, który powiedział narzędziu, co ma zrobić dalej.

Powiedzenie narzędziu „nie czytaj `.env`” trochę pomaga. Nie pomaga, gdy narzędzie uruchamia `cat`, `grep`, `printenv` albo twój zestaw testów.

claimtag idzie inną drogą: **klucza tam nie ma, więc nie ma czego czytać.**

To chroni **dane uwierzytelniające, a nie dostęp**. Narzędzie, które może uruchomić twoją aplikację, nadal może wykonywać jej wywołania do tego jednego, zatwierdzonego przez ciebie miejsca docelowego, a dziennik pokazuje każde z nich. Nie może odczytać klucza, zachować go ani zabrać gdziekolwiek indziej.

## <a name="how-it-works"></a>Jak to działa

![Droga klucza w sześciu krokach. Klucz trafia z pliku .env do sejfu, a z sejfu wychodzi maska. Projekt, narzędzie AI, git i czat widzą tylko maskę. Twoja aplikacja wysyła maskę do sejfu. Sejf sprawdza, kto pyta i dokąd idzie żądanie, wstawia klucz i wywołuje zatwierdzoną usługę.](../docs/media/workflow.png)
*Klucz trafia do sejfu, a stamtąd do zatwierdzonej przez ciebie usługi. Twój projekt, narzędzie AI, git i czat dostają maskę.*

To samo bardziej szczegółowo:

1. **Przechowywanie.** `claimtag add NAME` pyta o wartość, nie pokazując wpisywanych znaków, i przekazuje ją sejfowi. Sejf szyfruje ją kluczem wyprowadzonym z twojego hasła głównego (Argon2id, AES-256-GCM; [docs/CRYPTO.md](../docs/CRYPTO.md)), a odblokowany klucz trzyma w pamięci, która nie może trafić do przestrzeni wymiany (swap).
2. **Maskowanie.** Sejf tworzy dla sekretu losową maskę. `claimtag mask-file .env` zastępuje oryginał w twoich plikach tą maską. Nic w masce nie jest wyprowadzone z sekretu.
3. **Powiązanie.** `claimtag bind` określa, dokąd sekret może trafić: jeden host, prefiks ścieżki, metody i nagłówek, w którym sekret jest przesyłany. Wszystko inne jest odrzucane. Polecenie ponownie pyta o twoje hasło główne, bo powiązanie jest twoim zatwierdzeniem miejsca docelowego i żaden program nie powinien móc udzielić go za ciebie.
4. **Użycie bez ujawniania.** Twoja aplikacja wysyła swoje żądanie, z maską, do brokera wewnątrz sejfu. Broker sprawdza, kto wywołuje, sprawdza powiązanie, zamienia maskę na oryginał i sam wykonuje wywołanie HTTPS. Twoja aplikacja nigdy nie ma oryginału u siebie.
5. **Pilnowanie narzędzia AI.** Hooki patrzą, co narzędzie zamierza zrobić. Odrzucają wywołanie, które otwiera `~/.ssh`, `~/.aws`, plik z danymi logowania innego programu (git, npm, przeglądarka i wiele innych) albo ścieżkę, którą dodasz. Zatrzymują prompt, który zawiera sekret, i maskują to, co zwraca plik albo polecenie, tam, gdzie narzędzie na to pozwala.
6. **Pilnowanie tego, co ono wysyła.** `claimtag run --gate` stawia bramkę między narzędziem AI a usługą jego modelu. Każdy tekst, który narzędzie tam wysyła, jest przeszukiwany, a sekrety, które w nim są, zostają po drodze usunięte ([docs/GATE.md](../docs/GATE.md)).
7. **Wyszukiwanie.** Sekret z sejfu jest znajdowany na pewno, w postaci jawnej i w zwykłych kodowaniach (base64, hex, kodowanie URL i inne). Sekret, którego sejf nie zna, jest oceniany po wyglądzie: kształty [117 rodzajów kluczy](../docs/FORMATS.md) i wartości w miejscu przeznaczonym na sekret ([docs/DETECTION.md](../docs/DETECTION.md)).
8. **Sprawdzanie wywołującego.** Każde żądanie do sejfu jest sprawdzane według tego, co sam system operacyjny odpowiada na pytanie „który użytkownik jest po drugiej stronie tego połączenia”. Nie ufa się niczemu, co wywołujący mówi sam o sobie.
9. **Dziennik.** Każde żądanie, razem z programem wywołującym i wynikiem, trafia do dziennika audytu. Pokazuje go `claimtag log`. Dziennik nigdy nie zawiera wartości sekretu.

Oryginał dają ci dwa polecenia: `claimtag reveal NAME` go wypisuje, a na Linuksie `claimtag clipboard copy NAME` udostępnia go na jedno wklejenie. Oba ponownie pytają o twoje hasło główne.

![Części claimtaga na twoim komputerze. Usługa claimtagd mieści w sobie brokera, sejf, mechanizm dopasowujący, dziennik audytu i bramkę; w pliku sejfu oryginały są zaszyfrowane. Twoja aplikacja łączy się z brokerem przez 127.0.0.1, a narzędzie AI tą samą drogą łączy się z bramką. Rozszerzenie przeglądarki łączy się przez claimtag-host; terminal, git, edytor i hooki narzędzia AI – przez polecenie claimtag; zarówno claimtag-host, jak i to polecenie łączą się z claimtagd przez lokalne gniazdo (socket). Z komputera wychodzą dwie linie: od brokera do zatwierdzonych usług, które dostają oryginał, i od bramki do usług AI, które dostają maski. Przy claimtag run --isolated narzędzie AI jest w kontenerze, z którego jedyną drogą na zewnątrz jest claimtagd.](../docs/media/architecture.png)
*Części claimtaga na twoim komputerze i dwie drogi, którymi claimtag wychodzi na zewnątrz. Broker wywołuje zatwierdzone przez ciebie usługi, używając klucza. Bramka przekazuje tekst do usługi AI bez tych sekretów, które w nim znalazła.*

[docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) objaśnia części i wyszukiwanie sekretów, śledzi drogę jednego żądania przez brokera i jednego wywołania narzędzia przez hook i mówi, gdzie w kodzie jest każda część. To samo jest dostępne jako [slajdy](../docs/presentation/claimtag.pdf), także [w formacie PowerPoint](../docs/presentation/claimtag.pptx).

## <a name="see-it-in-two-minutes"></a>Zobacz to w dwie minuty

Jeśli masz zainstalowane Go, poniższe polecenia uruchamiają demo z fałszywymi sekretami w jednorazowym folderze i nie dotykają niczego twojego:

    git clone https://github.com/parv06/claimtag.git && cd claimtag
    go build -o bin/ ./cmd/... && scripts/demo.sh

Najważniejszy fragment:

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

Do narzędzia AI, które czyta ten plik, do commita, który go zawiera, i do czatu, do którego ktoś go wklei, trafiają teraz tylko maski.

## <a name="what-it-looks-like"></a>Jak to wygląda

**Na stronie czatu.** Rozszerzenie przeglądarki sprawdza tekst, zanim dostanie go strona.

![Nagranie ekranu z dwoma oknami. Dwa wiersze pliku .env są kopiowane i wklejane do pola wiadomości na stronie. W polu pojawia się APP_NAME=shop, a w miejscu klucza usługi płatniczej maska, która zaczyna się od ctag_. Potem wklejany jest wiersz z hasłem do poczty. claimtag najpierw pyta, a po kliknięciu „Insert masked” w polu, w miejscu hasła, pojawia się adnotacja „hidden by claimtag” (ukryte przez claimtaga).](../docs/media/chat.gif)
*Wklejanie z pliku `.env` na stronę czatu. Klucz usługi płatniczej sejf zna, więc w polu pojawia się jego maska. Hasła do poczty nie zna, więc claimtag najpierw pyta.*

**W edytorze.** Wtyczka oznacza sekret podczas pisania.

![VS Code z plikiem config.yml. Maska, która zaczyna się od ctag_, nie jest oznaczona. Hasło do poczty jest podkreślone na żółto. Klucz usługi płatniczej jest podkreślony na czerwono, a komunikat przy nim mówi, że jest tu jego oryginał, że ma go każdy, kto czyta ten plik, i że jego miejsce może zająć jego maska. Pasek stanu pokazuje dwa znaleziska.](../docs/media/shot-editor.png)
*Czerwony: oryginał z sejfu. Żółty: wartość, która wygląda na sekret i której sejf nie zna. Komunikat podaje nazwę sekretu, nigdy jego wartość.*

| Okienko rozszerzenia | Sprawdzenie konfiguracji |
| --- | --- |
| ![Okienko rozszerzenia przeglądarki claimtaga, otwarte na jednej ze stron. Mówi, że sejf jest odblokowany i że strona jest chroniona. Przełącznik „Protect this site” jest włączony. Pod napisem „Last found” są PAYMENT_API_KEY ze swoją maską i wartość, która została ukryta.](../docs/media/shot-popup.png) | ![Wynik polecenia claimtag doctor. Obejmuje po kolei usługę sejfu, pliki i foldery, polecenie claimtag, narzędzia AI, ten projekt, przeglądarki i ten komputer. Ostatni wiersz podaje liczbę błędów i ostrzeżeń.](../docs/media/shot-doctor.png) |
| Stan sejfu, przełączniki dla tej strony i to, co znaleziono ostatnio. | `claimtag doctor` sprawdza, co jest skonfigurowane, i mówi, czego brakuje i jak to dodać. |

To są prawdziwe programy, nagrane w kontenerze bez sieci, ze zmyślonymi sekretami. Jedynie w miejscu modelu Claude Code działa atrapa, a strona czatu jest stroną testową. Czas oczekiwania jest wycięty. Ramki okien, wskaźnik myszy, informacje o naciskanych klawiszach i cienkie linie wokół sekretów i masek zostały dodane później.

## <a name="install"></a>Instalacja

W żadnym rejestrze pakietów ani sklepie niczego jeszcze nie ma, więc każda z poniższych instalacji buduje programy z tego repozytorium. Potrzebujesz [Go](https://go.dev/dl/) i gita: Go w wersji 1.27.5 lub nowszej albo w starszej, od 1.21 wzwyż, która sama pobiera tamtą wersję. Żadna z tych instalacji nie wymaga uprawnień administratora. Gdy na [stronie wydań](https://github.com/parv06/claimtag/releases) są pliki, możesz zamiast tego skorzystać z nich ([z którego i jak go sprawdzić](../docs/INSTALL.md#from-a-release)).

### <a name="linux"></a>Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # buduje do ~/.local/bin
    claimtag service install         # uruchamia sejf przy logowaniu (systemd); najpierw pyta

Na Ubuntu i Debianie można zamiast tego użyć pakietu `.deb`, który uruchamia sejf jako osobnego użytkownika systemowego; to mocniejsza konfiguracja i wymaga `sudo`. Zobacz [docs/INSTALL.md](../docs/INSTALL.md).

### <a name="macos"></a>macOS

    brew install go git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # buduje do ~/.local/bin
    export PATH="$HOME/.local/bin:$PATH"      # wstaw tę linię do ~/.zshrc
    claimtag service install         # uruchamia sejf przy logowaniu (launchd); najpierw pyta

### <a name="windows"></a>Windows

W PowerShellu, na Windows 11 albo jednym z ostatnich wydań Windows 10:

    winget install GoLang.Go Git.Git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    powershell -ExecutionPolicy Bypass -File scripts\install.ps1

Otwórz nowy terminal, a potem:

    claimtag service install         # uruchamia sejf przy logowaniu; najpierw pyta

**macOS i Windows są eksperymentalne.** Ich testy są uruchamiane na maszynach GitHuba z macOS i Windows, a [docs/PLATFORMS.md](../docs/PLATFORMS.md) mówi, co pokazało ostatnie uruchomienie. Żaden człowiek nie używał tam jeszcze claimtaga na co dzień. Niektóre zabezpieczenia są tam słabsze; które, mówi [porównanie](#linux-macos-and-windows-compared).

### <a name="remove-it"></a>Usuwanie

Najpierw usuń hooki. Większość narzędzi AI zatrzymuje każdy prompt, gdy programu stojącego za hookiem już nie ma.

    claimtag agents remove all --user    # hooki w twoich narzędziach AI
    claimtag precommit uninstall         # w każdym repozytorium, które ma hooki claimtaga
    claimtag service uninstall           # uruchamianie przy logowaniu

Maski w twoich plikach pozostają maskami: przed ostatnim z tych wierszy, który na Linuksie i macOS zatrzymuje sejf, odzyskaj to, czego jeszcze potrzebujesz, poleceniem `claimtag reveal NAME`. Potem usuń programy. [docs/INSTALL.md](../docs/INSTALL.md) mówi, gdzie co jest i jak usunąć pakiet `.deb`.

## <a name="first-steps"></a>Pierwsze kroki

Tak samo na każdym systemie:

    claimtag init                    # utwórz sejf, wybierz hasło główne
    claimtag import .env             # zapisuje sekrety z pliku w sejfie, a w pliku umieszcza maski

Albo po jednym sekrecie naraz:

    claimtag add STRIPE_KEY          # o wartość pyta bez pokazywania jej; nigdy nie jest argumentem
    claimtag mask-file .env          # w twoim pliku jest teraz maska

Określ, dokąd oryginał może trafić, i uruchom swoją aplikację przez brokera. Polecenie `bind` pyta o twoje hasło główne i musi być wpisane w twoim własnym terminalu: sejf odrzuca je, gdy pochodzi od polecenia uruchomionego przez narzędzie AI.

    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1/ --header Authorization --header-scheme Bearer
    claimtag run -- npm start        # aplikacja znajduje adres brokera w CLAIMTAG_URL_STRIPE

W aplikacji wywołuj `CLAIMTAG_URL_STRIPE` zamiast `https://api.stripe.com` i dalej wysyłaj klucz z `.env`, tak jak dotąd. Klucz, który aplikacja wysyła, jest teraz maską.

To samo działa z hasłem do PostgreSQL:

    claimtag bind DB_PASSWORD --alias db --scheme postgres --host db.example.com --database shop --user app
    claimtag run -- npm start        # aplikacja znajduje brokera w CLAIMTAG_PGHOST i CLAIMTAG_PGPORT

Aplikacja łączy się z tym adresem zamiast z `db.example.com`, a jako hasło podaje maskę. Sejf loguje się do prawdziwego serwera przez zweryfikowane TLS. Kontrole i ograniczenia w obu przypadkach opisuje [docs/BROKER.md](../docs/BROKER.md).

Po wylogowaniu albo restarcie sejf jest zablokowany. Otwiera go `claimtag unlock`.

## <a name="connect-your-tools"></a>Podłącz swoje narzędzia

**Narzędzia AI do programowania.** claimtag zapisuje za ciebie hooki każdego narzędzia, najpierw pokazuje każdą zmianę i pyta:

    claimtag agents                      # obsługiwane narzędzia i to, które z nich są na tym komputerze
    claimtag agents install all --user   # hooki dla każdego z nich, w twoich własnych ustawieniach
    claimtag doctor                      # mówi, czy wszystko jest na miejscu

Codex uruchamia hooki dopiero wtedy, gdy zatwierdzisz je w nim poleceniem `/hooks`. Obsługiwane są Claude Code, Codex, Gemini CLI, Antigravity, Qwen Code, GitHub Copilot, Grok Build (dawniej Cursor), Windsurf i Devin, Kiro, Droid, Trae, Crush, Auggie, goose, OpenCode, Kilo Code, Amp oraz Cline w wierszu poleceń. Sześć z nich naprawdę uruchomiono z claimtagiem, z atrapą zamiast modelu: Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code i Cline. To, co dostają pozostałe, jest napisane według własnej dokumentacji każdego narzędzia i **nie było uruchamiane z prawdziwym programem**. To, co hook może zrobić, bardzo się różni między narzędziami; tabela jest w [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md).

![Claude Code w terminalu, z zadaniem wdrożenia projektu. Jego polecenie cat .env dostaje dwie maski, które zaczynają się od ctag_. Jego polecenie cat ~/.aws/credentials zostaje zatrzymane, z komunikatem claimtaga, że ~/.aws jest na liście chronionych ścieżek i że Claude Code ma zapytać użytkownika, jeśli plik jest naprawdę potrzebny.](../docs/media/shot-agent.png)
*Claude Code czyta `.env` i dostaje maski. Polecenie, które otwiera `~/.aws`, zostaje odrzucone, a narzędzie dowiaduje się, dlaczego.*

**Bramka dla tego, co wysyłają.** Narzędzia wysyłają też żądania, o których nie dowiaduje się żaden hook, na przykład pytanie poboczne. Bramka patrzy na każde żądanie, które narzędzie wysyła do usługi swojego modelu, i usuwa sekrety z jego tekstu:

    claimtag run --gate -- claude        # tak samo z codex i gemini

Używaj jej razem z hookami. [docs/GATE.md](../docs/GATE.md) zawiera ustawienia dla innych narzędzi i dla twoich własnych programów.

**Kontener bez sieci (Linux, z Dockerem).** To najmocniejsza konfiguracja. Narzędzie widzi jeden projekt i nic więcej z twoich rzeczy, a jego jedyna droga na zewnątrz prowadzi przez bramkę i do powiązanych przez ciebie hostów:

    claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude

[docs/ISOLATION.md](../docs/ISOLATION.md) mówi, co przygotować, co narzędzie tam dostaje i jak zrobić to samo z maszyną wirtualną na innych systemach.

**Przeglądarka.** Zbuduj rozszerzenie w `extension/` (`npm install && npm run build`, do czego potrzebne są Node.js i Go), załaduj je w Chrome, Edge albo Firefoksie, a potem pozwól mu łączyć się z sejfem:

    claimtag browser install --extension-id ID        # Chrome, Edge, Brave
    claimtag browser install --browser firefox

Działa na stronach czatów usług AI ze swojej listy, na każdej innej stronie po jednym kliknięciu („Protect this site”), a jeśli to włączysz, na wszystkich stronach. To, co sejf zna, jest zastępowane swoją maską, gdy to wklejasz, wpisujesz, upuszczasz albo załączasz. O to, co tylko wygląda na sekret, rozszerzenie pyta ciebie i nie potrzebuje do tego sejfu. Pyta też o archiwum albo dokument Office z sekretem w środku, bo tam niczego nie da się zamaskować.

**Git i inne systemy kontroli wersji.** `claimtag precommit install` dodaje trzy hooki do repozytorium, w którym jesteś: dla plików commita, dla jego komunikatu i dla wszystkiego, co wysłałby push. Zatrzymują się na sekrecie, który sejf zna, na kształcie dobrze znanego klucza i na wartości w miejscu przeznaczonym na sekret. Każdy plik przygotowany do commita jest porównywany z sejfem: także obraz albo plik bazy danych, plik dowolnej wielkości i plik, który `.claimtagignore` wyłącza. `claimtag scan --commits` przechodzi przez historię, która już tam jest. Mercurial, Subversion, własny serwer i framework [pre-commit](https://pre-commit.com) są opisane w [docs/VCS.md](../docs/VCS.md).

**Schowek (Linux).** `claimtag clipboard install` uruchamia strażnika przy każdym logowaniu do pulpitu. Gdy kopiujesz tekst zawierający sekret, który sejf zna, do schowka trafia ten sam tekst, ale z maską. `claimtag clipboard copy NAME` jest na te chwile, kiedy naprawdę chcesz oryginału: jedno wklejenie i już go nie ma. Działa na X11 i w GNOME pod Waylandem; [docs/CLIPBOARD.md](../docs/CLIPBOARD.md) mówi, czego nie potrafi.

**Pliki z kluczami, których nie da się zamaskować (Linux, opcjonalnie).** `~/.aws/credentials` i klucze prywatne SSH muszą zawierać prawdziwe wartości. Pakiet `.deb` instaluje `claimtag-guard`, małą usługę działającą jako root, wyłączoną, dopóki jej nie włączysz. Jądro pyta ją, zanim taki plik zostanie otwarty, a ona odmawia programowi, który uruchomiło narzędzie AI, bez względu na to, jak wyglądało polecenie:

    sudo claimtag-guard check                      # mówi, co obejmują ustawienia; niczego nie zmienia
    sudo systemctl enable --now claimtag-guard

Powstrzymuje też twoje narzędzie AI przed uruchamianiem `aws`, `gcloud` albo `gh` z twoimi zapisanymi danymi logowania i dlatego decyzja należy do ciebie. [docs/GUARD.md](../docs/GUARD.md) wymienia, co ta usługa powstrzymuje i co ją omija.

**Edytory.** Wtyczki do VS Code i do IDE JetBrains są w `editors/`, a `claimtag lsp` to serwer języka dla edytorów Neovim, Vim, Helix, Emacs, Sublime Text, Kate i innych ([docs/EDITORS.md](../docs/EDITORS.md)). Podczas pisania oznaczają oryginały i to, co wygląda na sekret, jednym kliknięciem wstawiają maskę albo dodają nowy sekret do sejfu i mówią, co dana maska zastępuje. Obie wtyczki mogą wstawiać maski przy każdym zapisie.

## <a name="everyday-commands"></a>Polecenia na co dzień

| Polecenie | Co robi |
| --- | --- |
| `claimtag status` | Czy sejf działa, czy jest odblokowany |
| `claimtag add NAME` / `remove NAME` / `list` | Zarządza sekretami. `list` pokazuje nazwy i maski, nigdy wartości |
| `claimtag import .env` | Zapisuje w sejfie każdy sekret z pliku `.env` i wstawia w tym pliku maski. `--prefix shop_` rozdziela nazwy dwóch projektów |
| `claimtag mask-file FILE…` | Zastępuje znane oryginały w plikach maskami |
| `claimtag scan [FILE…]` | Zgłasza oryginały i to, co wygląda na sekret. Niczego nie zmienia |
| `claimtag scan --project` | To samo dla każdego pliku projektu, także wewnątrz archiwów i dokumentów Office. `--staged` sprawdza to, co zapisałby `git commit`, `--commits` historię repozytorium gita, `--ai-tools` pliki ustawień, które trzymają narzędzia AI. `--json` i `--sarif` są dla innych programów |
| `claimtag precommit install` / `uninstall` | Zatrzymuje commit, który zawiera sekret, za pomocą hooków gita albo Mercuriala, a w gicie także push |
| `claimtag agents install all --user` / `remove all --user` | Wstawia hooki claimtaga do narzędzi AI na tym komputerze albo je stamtąd usuwa |
| `claimtag doctor` | Sprawdza usługę, sejf, hooki każdego narzędzia AI i projekt, a dla tego, co jest nie tak, podaje sposób naprawy |
| `claimtag filter` | Kopiuje standardowe wejście na standardowe wyjście z zamaskowanymi oryginałami |
| `claimtag bind NAME …` | Określa, dokąd broker może wysłać sekret |
| `claimtag run -- COMMAND` | Uruchamia polecenie z adresami brokera w jego środowisku. `--gate` uruchamia narzędzie AI tak, że to, co wysyła ono do swojego modelu, jest czyszczone, `--isolated` uruchamia je w kontenerze bez sieci |
| `claimtag protect PATH…` / `unprotect PATH…` | Dodaje ścieżkę, której nie może otworzyć żadne narzędzie AI, albo zdejmuje ścieżkę z listy. Samo `claimtag protect` pokazuje listę |
| `claimtag lock` / `unlock` | Zamyka i otwiera sejf |
| `claimtag passphrase` | Zmienia hasło główne. Sejf dostaje nowy klucz i każdy sekret jest szyfrowany od nowa |
| `claimtag tpm status` / `bind` / `unbind` | Linux: wiąże sejf z układem zabezpieczającym tego komputera, tak że kopia pliku sejfu nie otworzy się nigdzie indziej. `claimtag recover` otwiera sejf kluczem odzyskiwania, gdy układu już nie ma |
| `claimtag log` | Kto o co prosił |
| `claimtag reveal NAME` | Wypisuje oryginał po ponownym podaniu hasła głównego |
| `claimtag clipboard watch` | Linux: zamienia skopiowany sekret na jego maskę. `clipboard install` uruchamia to przy logowaniu; `clipboard copy NAME` umieszcza oryginał w schowku na jedno wklejenie |
| `claimtag service install` / `uninstall` / `status` | Uruchamianie sejfu przy logowaniu |
| `claimtag lsp` | Serwer języka uruchamiany przez edytor |
| `claimtag completion bash` / `zsh` | Wypisuje skrypt, który uzupełnia polecenia i opcje w twojej powłoce |
| `claimtag-guard check` / `status` / `log` | Linux, jako root: ustawienia strażnika otwierania plików, jego stan i zapis odrzuconych otwarć |

`claimtag` bez argumentów wypisuje wszystkie polecenia.

![Wynik polecenia claimtag log -n 5: tabela z czasem, operacją, wynikiem, programem, sekretem i tym, co program dostał. W czterech wierszach claimtag zamaskował tekst dla Claude Code. W jednym wierszu polecenie, które wymienia ~/.aws, zostało odrzucone i program niczego nie dostał.](../docs/media/shot-log.png)
*`claimtag log` mówi, który program o co prosił i co dostał.*

## <a name="what-is-in-the-box"></a>Co jest w zestawie

| Część | Co robi | Gdzie |
| --- | --- | --- |
| `claimtagd` | Usługa sejfu, brokery dla API HTTP i dla PostgreSQL oraz bramki do usług AI | `cmd/claimtagd` |
| `claimtag` | Wiersz poleceń | `cmd/claimtag` |
| Hooki narzędzi AI | Odrzucają wywołania, które otwierają chronioną ścieżkę, zatrzymują prompty zawierające sekret, maskują to, co zwracają narzędzia | `claimtag agents`, `plugins/` |
| Uruchomienie izolowane | Linux, z Dockerem: narzędzie AI w kontenerze, z którego jedyną drogą na zewnątrz są bramka i broker | `claimtag run --isolated` |
| Serwer MCP | Pozwala narzędziu AI wypisać maski i dowiedzieć się, jak wywoływać brokera. Tylko do odczytu | `claimtag mcp` |
| Rozszerzenie przeglądarki | Maskuje sekrety, gdy je wklejasz, wpisujesz, upuszczasz albo załączasz na stronie internetowej | `extension/` |
| Wtyczki do edytorów, serwer języka | Oznaczają oryginał i to, co wygląda na sekret, wstawiają maskę, mówią, co dana maska zastępuje | `editors/`, `claimtag lsp` |
| Hooki kontroli wersji | Sprawdzają pliki commita, jego komunikat i każdy push | `claimtag precommit` |
| Pliki ignorowania | Zapisuje `.aiignore`, `.cursorignore` i podobne dla plików z kluczami, których nie da się zamaskować | `claimtag ignore sync` |
| Strażnik schowka | Linux: zamienia skopiowany sekret na jego maskę | `claimtag clipboard` |
| Strażnik otwierania plików | Linux: opcjonalna usługa działająca jako root, która odmawia programowi uruchomionemu przez narzędzie AI, gdy ten otwiera plik z kluczami | `cmd/claimtag-guard` |
| Stanowisko testowe | Wypróbowuje na narzędziu znane drogi wycieku i podaje, które z nich przeciekają | `leak-bench/` |

## <a name="linux-macos-and-windows-compared"></a>Porównanie: Linux, macOS i Windows

Rozwiązanie jest wszędzie takie samo. Różni się to, jak pyta się system operacyjny, a także to, ile może on obiecać.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Rozwijany na nim i uruchamiany tam ręcznie | **Tak** | Nie | Nie |
| Uruchamiane są na nim testy automatyczne | Tak | Tak, na maszynach GitHuba | Testy jednostkowe, na maszynach GitHuba |
| Użytkownik wywołującego jest sprawdzany przez system | Tak | Tak | Tak |
| Pamięć sejfu jest zamknięta dla twoich innych programów | Tak | Debugery są odrzucane | **Nie** |
| Sejf może działać jako osobny użytkownik systemowy | Tak (`.deb`) | Nie | Nie |
| Klucze trzymane poza przestrzenią wymiany | Tak | Tak | Tak |
| Uruchamia się przy logowaniu przez | systemd | launchd | klucz rejestru Run twojego konta |
| Chronione ścieżki zapisane inną wielkością liter (`~/.SSH`) są wychwytywane | Niepotrzebne | Tak | Tak |
| Hasło główne ze skryptu (`--passphrase-fd`) | Tak | Tak | Nie |
| Bramka dla narzędzi AI (`claimtag run --gate`) | Tak | Tak, nie wypróbowano z prawdziwym narzędziem | Tak, nie wypróbowano z prawdziwym narzędziem |
| Narzędzie AI bez sieci | W kontenerze (`claimtag run --isolated`, z Dockerem) | W maszynie wirtualnej, którą przygotowujesz samodzielnie; nie wypróbowano | W maszynie wirtualnej, którą przygotowujesz samodzielnie; nie wypróbowano |
| Strażnik schowka | X11 oraz GNOME pod Waylandem | Nie | Nie |
| Strażnik otwierania plików dla plików z kluczami | Tak (`.deb`, wyłączony, dopóki się go nie włączy) | Nie | Nie |
| Sejf powiązany z układem zabezpieczającym (TPM 2.0) | Tak, gdy to włączysz | Nie | Nie |
| Wtyczki do edytorów | Uruchamiane w VS Code i IntelliJ IDEA | Powinny działać, nie były uruchamiane | Powinny działać, nie były uruchamiane |

Na Windowsie program działający na twoim koncie może czytać pamięć sejfu, gdy sejf jest odblokowany. Blokuj sejf, kiedy go nie używasz. Pełna tabela, z wywołaniami systemowymi stojącymi za każdym wierszem i z lokalizacjami plików, jest w [docs/PLATFORMS.md](../docs/PLATFORMS.md).

## <a name="what-this-does-not-stop"></a>Czego to nie powstrzyma

Trzy rzeczy pozostają otwarte w każdej wersji tego rozwiązania. [docs/CHANNELS.md](../docs/CHANNELS.md) przechodzi przez każdą drogę wyjścia z twojego komputera i mówi, co jest zamknięte, a co nie; pełną listę zawiera [docs/THREAT-MODEL.md](../docs/THREAT-MODEL.md).

1. **Narzędzie, które używa klucza, nie widząc go.** Broker wstawia oryginał dla każdego twojego programu, który wyśle poprawną maskę do powiązanego miejsca docelowego. Narzędzie AI, które może uruchomić twoją aplikację albo `curl`, może więc używać klucza w tym jednym miejscu docelowym. Nie może poznać klucza ani wysłać go gdzie indziej. Dziennik zapisuje każde użycie. Najszerszym przypadkiem jest hasło do bazy danych: narzędzie z maską może wykonać każdą instrukcję, którą wolno wykonać powiązanemu użytkownikowi bazy danych.

2. **Zakamuflowany sekret, tam, gdzie jest oryginał.** Mechanizm dopasowujący znajduje znany sekret w postaci jawnej i w zwykłych kodowaniach, do trzech warstw w głąb. Program, który ma oryginał, może go odwrócić, podzielić albo zaszyfrować i żaden mechanizm dopasowujący tego nie zauważy. Właśnie dlatego to rozwiązanie od początku trzyma oryginały poza plikami.

3. **Złośliwe oprogramowanie z uprawnieniami administratora.** Program z uprawnieniami roota albo administratora może czytać pamięć sejfu, gdy sejf jest odblokowany, podmienić programy i przechwycić twoje hasło główne. Nic na tym samym komputerze tego nie powstrzyma.

Tego też nie powstrzyma:

- **Sekret, którego sejf nie zna i który niczego nie przypomina**, na przykład hasło złożone ze zwykłych słów w środku zdania. Wszystko spoza sejfu jest oceniane tylko po wyglądzie.
- **Ścieżka, którą polecenie buduje w trakcie działania.** Hook czyta polecenie tak, jak zrobiłaby to powłoka, zanim zostanie ono uruchomione. Tego, co otwiera skrypt, hook nie widzi. Na Linuksie strażnik otwierania plików zamyka tę drogę dla plików z kluczami, o których mu powiedziano, jeśli masz go włączonego; zadanie, które narzędzie przekaże do `cron`, `systemd-run` albo do kontenera, omija go.
- **To, na co narzędzie nie pozwala hookowi.** Grok Build, Windsurf, Kiro, Droid, Trae, Auggie i goose nie pozwalają hookowi zmieniać tego, co wypisuje polecenie. Plik z sekretem w środku nie jest tam otwierany, ale sekret, który polecenie wypisze w inny sposób, dociera do modelu. Crush, Auggie i goose nie pozwalają żadnemu hookowi zatrzymać promptu.
- **To, o czym żaden hook się nie dowiaduje**: niektóre poboczne żądania narzędzia, to, co polecenie w Codeksie wypisuje, zanim się zakończy (zamyka to `claimtag agents install codex --system`), i to, co edytor sam dodaje do promptu. Listę dla każdego narzędzia zawiera [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md). [Bramka](../docs/GATE.md) widzi wszystko, co jest wysyłane. Narzędzie, w którym nie da się ustawić adresu usługi jego modelu, nie ma bramki.
- **Projekt, który wyłącza hooki.** Niektóre narzędzia biorą takie ustawienie z projektu, który dopiero co został sklonowany. Pokazuje to `claimtag doctor`. `claimtag run --gate`, kontener i hooki dla całego komputera (`--system`, dla Claude Code i Codex) są poza zasięgiem projektu.
- **Obrazy i pliki PDF.** Żadna część claimtaga ich nie czyta. Do archiwów i dokumentów Office się zagląda, ale nie do 7z, rar ani do pliku z hasłem.
- **Aplikacje desktopowe, a także strony, do których rozszerzenie nie ma uprawnień.**
- **Program działający na twoim koncie**, wszędzie tam, gdzie sejf też działa na twoim koncie: konfiguracja deweloperska na Linuksie i każda konfiguracja na macOS i Windowsie. Może on zatrzymać sejf albo podmienić jego programy. Linuksowy pakiet `.deb` zawęża to dzięki osobnemu użytkownikowi systemowemu. Taki sejf z kolei mniej wie o twoich programach: zna je z nazwy, a nie z pliku, i nie potrafi stwierdzić, który z nich zajmuje lokalny port ([docs/INSTALL.md](../docs/INSTALL.md), część „What the service may do”).
- **Sekret, który już wyciekł.** Jeśli klucz był w historii gita albo w starym czacie przed instalacją tego narzędzia, zmień go u jego dostawcy. `claimtag scan --commits` szuka takich kluczy w historii repozytorium.

## <a name="how-the-claims-are-checked"></a>Jak sprawdzane są te twierdzenia

- `go test -race ./...` i `go test -race -tags e2e ./e2e/` w tym repozytorium. Testy end-to-end uruchamiają prawdziwe programy i przeszukują każdy plik i każdą linię wyjścia w poszukiwaniu oryginału.
- Stanowisko testowe w [`leak-bench/`](../leak-bench/) wypróbowuje na narzędziu drogi wycieku i podaje, które z nich przeciekają, także te, które przeciekają nadal. Uruchom je poleceniem `cd leak-bench && python3 run.py --tool claimtag`.
- `packaging/test-agents.sh` uruchamia prawdziwe Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code i Cline w kontenerze bez sieci. Atrapa modelu prosi je o sekrety na każdy znany tu sposób, a każde żądanie, które wysyłają, jest przeglądane. Każdy scenariusz jest najpierw odgrywany bez claimtaga, żeby pokazać, że wtedy sekret wychodzi na zewnątrz.
- `packaging/test-isolation.sh` odgrywa kradzież z wnętrza uruchomienia izolowanego. `packaging/test-shells.sh` tworzy losowe wiersze poleceń, uruchamia w prawdziwych powłokach te, na które hook pozwala, i obserwuje, czy otwierany jest chroniony plik.
- Rozszerzenie przeglądarki ma testy Playwright z prawdziwym sejfem. Wtyczki do edytorów są uruchamiane wewnątrz VS Code i IntelliJ IDEA, a hooki kontroli wersji z prawdziwym gitem, Git LFS, Mercurialem i Subversion.
- `packaging/test-deb.sh` i `packaging/test-units.sh` instalują, używają i usuwają pakiet `.deb` w kontenerze. Drugi robi to pod prawdziwym systemd, gdzie sejf działa jako osobny użytkownik, i sprawia, że o różne rzeczy proszą go właściciel, inny użytkownik i atrapa narzędzia AI.
- Raz w tygodniu testy mechanizmu dopasowującego i kodu masek same są testowane: narzędzie wprowadza w kodzie drobne zmiany i liczy, ile z nich testy zauważą (ostatni wynik podaje [CONTRIBUTING.md](../CONTRIBUTING.md#tests-of-the-tests)). Co noc mechanizm dopasowujący i czytnik SQL brokera PostgreSQL są przez kilka minut karmione dziwnymi danymi wejściowymi.

Wszystko powyższe jest uruchamiane na Linuksie. Na macOS testy jednostkowe i testy end-to-end są uruchamiane na maszynach GitHuba, na Windowsie testy jednostkowe; [docs/PLATFORMS.md](../docs/PLATFORMS.md) przechowuje to, co pokazało ostatnie uruchomienie, i to, co tam nadal nie przechodzi. Jeszcze niesprawdzone: zewnętrzny przegląd; długie codzienne używanie, na jakimkolwiek systemie; narzędzia AI inne niż tych sześć; prawdziwe konto w usłudze AI; prawdziwa strona czatu; Firefox i Edge; edytory inne niż te dwa.

## <a name="questions"></a>Pytania

**Czym to się różni od innych narzędzi?** Nad tym samym problemem pracuje kilka dobrych narzędzi i niektóre są w pewnych miejscach mocniejsze. [docs/COMPARISON.md](../docs/COMPARISON.md) wymienia je i mówi, w których.

**„Jeśli narzędzie AI może uruchamiać polecenia powłoki, to i tak może zdobyć moje sekrety.”**
Może przeczytać wszystko, do czego może sięgnąć polecenie powłoki, więc zależy to od tego, gdzie jest sekret. Gdy sekret jest już w sejfie, a w twoich plikach jest jego maska, oryginału nie ma w żadnym pliku projektu, w żadnej zmiennej środowiskowej, w żadnym wierszu poleceń ani w żadnym logu. Jest w pliku sejfu, zaszyfrowany, oraz w pamięci usługi sejfu, która na Linuksie jest zamknięta dla twoich innych programów ([docs/PLATFORMS.md](../docs/PLATFORMS.md) mówi, gdzie jest to słabsze). `claimtag reveal` pyta o hasło główne, którego narzędzie nie ma. Polecenie powłoki nadal może sięgnąć po sekret, o którym sejf nigdy się nie dowiedział, i po plik z kluczami, który nie może zawierać maski, taki jak `~/.aws/credentials`. Hook odrzuca polecenie, które wymienia taki plik. Na polecenie, które buduje ścieżkę w trakcie działania, jest na Linuksie opcjonalny strażnik otwierania plików.

**„Narzędzie nadal może zrobić wszystko, co mogłoby zrobić z prawdziwym kluczem.”**
W powiązanym przez ciebie miejscu docelowym tak: claimtag chroni dane uwierzytelniające, a nie dostęp. Narzędzie, które może uruchomić twoją aplikację albo `curl`, może wysyłać żądania do tego jednego hosta, z prefiksem ścieżki i metodami, na które pozwala powiązanie, dopóki sejf jest odblokowany, a każde z nich jest w dzienniku. Nie może natomiast zabrać klucza ze sobą: wysłać go do innego hosta, wpisać do commita albo czatu ani użyć go później z innego miejsca. Po sesji, która poszła źle, zostaje ci dziennik do przeczytania, a nie klucz, za którym trzeba gonić. Aby ograniczyć to, co może sam klucz, daj mu mniej uprawnień u jego dostawcy i powiąż najwęższą ścieżkę, jakiej potrzebuje twoja aplikacja. Ścieżka, pod którą dostawca wydaje nowe klucze, dałaby narzędziu klucz, którego claimtag nigdy nie widział.

**Moje sekrety są już w 1Password, Doppler, Infisical, SOPS albo pass.**
Zostaw je tam. Każde z tych narzędzi może przekazać wartość do `claimtag add` albo `claimtag import -` przez potok, tak że po drodze nigdy nie ma jej w pliku ani w zmiennej. Odpowiednie linie poleceń są w [docs/RECIPES.md](../docs/RECIPES.md).

**Ile jest w tym cudzego kodu?**
Programy są zbudowane z biblioteki standardowej Go i trzech modułów, które utrzymuje sam projekt Go: `golang.org/x/crypto`, `golang.org/x/sys` i `golang.org/x/term`. Żaden inny kod nie jest wkompilowany. Rozszerzenie przeglądarki, wtyczka do VS Code i pakiet npm nie wymieniają żadnej zależności instalowanej razem z nimi; ich narzędzia do budowania to zależności deweloperskie z przypiętymi wersjami. Wtyczka JetBrains korzysta z tego, co zapewnia IDE.

**Czy claimtag wysyła gdziekolwiek moje sekrety albo jakiekolwiek dane?**
Nie. Nie ma telemetrii ani konta. Sejf nie wykonuje żadnego połączenia sieciowego poza tymi, o które proszą go twoje programy: do hosta, z którym wiążesz sekret, oraz, gdy narzędzie AI jest uruchomione z bramką, do usługi jego modelu.

**Co, jeśli zapomnę hasła głównego?**
Sekrety w sejfie są stracone. Nie ma odzyskiwania ani żadnej innej kopii. Trzymaj oryginały także w panelu swojego dostawcy albo w menedżerze haseł. (Klucz odzyskiwania sejfu powiązanego z układem zastępuje układ, nigdy hasło główne.)

**Co, jeśli ktoś skopiuje plik mojego sejfu?**
Potrzebuje twojego hasła głównego, a Argon2id sprawia, że każda próba odgadnięcia jest powolna. Na Linuksie możesz pójść dalej: `claimtag tpm bind` wiąże sejf z układem zabezpieczającym twojego komputera i wtedy kopia nie otworzy się na żadnym innym komputerze, bez względu na to, jakie hasło główne ktoś wypróbuje. Zobacz [docs/INSTALL.md](../docs/INSTALL.md), część „Binding the vault to the security chip”.

**Czy muszę zmieniać swoją aplikację?**
Jedną rzecz: adres, który wywołuje. Aplikacja dalej czyta swój klucz z `.env`; ten klucz jest teraz maską, a adres brokera pochodzi ze zmiennej środowiskowej, którą ustawia `claimtag run`.

**Moja aplikacja rozmawia z bazą danych, a nie z API HTTP.**
PostgreSQL ma własnego brokera: zobacz [Pierwsze kroki](#first-steps). Inne bazy danych nie są jeszcze obsługiwane. Sekret, którego nie da się przeprowadzić przez brokera, nadal można trzymać poza plikami i promptami, ale twoja aplikacja potrzebuje wtedy oryginału, a wszędzie tam, gdzie jest oryginał, może on wyciec.

**Czy narzędzie AI może po prostu poprosić sejf o sekret?**
Poprosić może. Oryginał zwraca tylko `reveal`, a `reveal` wymaga twojego hasła głównego, którego narzędzie nie ma. Każde żądanie jest zapisywane w dzienniku. Nigdy nie wpisuj hasła głównego w narzędziu AI.

**Czy maskę można bezpiecznie commitować?**
Tak. Jest losowa i bez twojego sejfu niczego nie otwiera.

## <a name="documents"></a>Dokumenty

[ARCHITECTURE](../docs/ARCHITECTURE.md) · [Slides](../docs/presentation/claimtag.pdf) · [SPEC](../docs/SPEC.md) · [CHANNELS](../docs/CHANNELS.md) · [THREAT-MODEL](../docs/THREAT-MODEL.md) · [DETECTION](../docs/DETECTION.md) · [FORMATS](../docs/FORMATS.md) · [VCS](../docs/VCS.md) · [COMPARISON](../docs/COMPARISON.md) · [PLATFORMS](../docs/PLATFORMS.md) · [INSTALL](../docs/INSTALL.md) · [CRYPTO](../docs/CRYPTO.md) · [PROTOCOL](../docs/PROTOCOL.md) · [BROKER](../docs/BROKER.md) · [CLIPBOARD](../docs/CLIPBOARD.md) · [GUARD](../docs/GUARD.md) · [INTEGRATIONS](../docs/INTEGRATIONS.md) · [GATE](../docs/GATE.md) · [ISOLATION](../docs/ISOLATION.md) · [EDITORS](../docs/EDITORS.md) · [RECIPES](../docs/RECIPES.md) · [PERFORMANCE](../docs/PERFORMANCE.md) · [RELEASE](../docs/RELEASE.md)

## <a name="contributing"></a>Współtworzenie

Zgłoszenia (issues) i pull requesty są mile widziane, a relacje z komputerów z macOS i Windows są teraz szczególnie przydatne. Najpierw przeczytaj [CONTRIBUTING.md](../CONTRIBUTING.md) i [kodeks postępowania](../CODE_OF_CONDUCT.md). Zmiany są wypisane w [CHANGELOG.md](../CHANGELOG.md).

## <a name="security"></a>Bezpieczeństwo

Luki w zabezpieczeniach zgłaszaj, proszę, prywatnie. Zobacz [SECURITY.md](../SECURITY.md).

## <a name="license"></a>Licencja

MIT. Zobacz [LICENSE](../LICENSE). [NOTICE](../NOTICE) zawiera licencję modułów Go, z których zbudowane są programy.
