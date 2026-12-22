<!-- header:start -->
<p align="center"><img src=".github/assets/banner-uk.png" alt="BlackoutMode: Ноутбук доживає до кінця відключення" width="100%"></p>

<p align="center">
<a href="https://github.com/vkardin/blackoutmode/releases/latest"><img src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/button-blackoutmode-download-uk.svg" height="46" alt="Завантажити"></a>
<a href="https://vkardin.github.io/blackoutmode/uk/"><img src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/button-blackoutmode-site-uk.svg" height="46" alt="Сайт"></a>
</p>

<p align="center">Windows 10 і 11 · безкоштовно · MIT<br>
<a href="README.md">English</a> · <a href="README.ru.md">Русский</a> · <b>Українська</b></p>
<!-- header:end -->

Невелика програма в треї Windows. Я написав її, щоб ноутбук доживав до кінця відключення світла. Коли зникає розетка, вона стискає споживання, а коли світло повертається, ставить усе як було. З часом з’явилися профілі для ігор, кіно і збирання, облік павербанка, щотижневе прибирання і вікно, де видно, що відбувається. Безкоштовно, без реєстрації, з ноутбука нічого не йде.

<p align="center"><img src="docs/overview.png" width="760" alt="Вікно BlackoutMode: споживання, скільки залишилося, батарея і павербанк, графік відключень на сьогодні"></p>

## Встановлення

1. Завантажте `BlackoutMode-x.y.z.exe` з [Releases](../../releases/latest) і покладіть куди зручно.
2. Запустіть. У треї з’явиться значок із блискавкою, а вікно під час першого запуску спитає три речі: який у вас павербанк і де ви живете, щоб брати графік відключень.
3. Клік по значку, лівий чи правий, одразу відкриває швидку панель: заряд, графік, режим, профіль, павербанк, оновлення й налаштування. Shift + правий клік — класичне меню.

Windows 10 або 11. Права адміністратора не обов’язкові: без них не ставляться на паузу служби, не перемикається профіль охолодження і пропускається частина прибирання. Нові версії програма знаходить сама: повідомляє, ви натискаєте **«Оновити»**.

## Що вміє

- **Режим без світла.** Вмикається сам, коли зникла розетка: турбо-буст вимкнено, робота йде на енергоефективних ядрах, частота і яскравість екрана нижчі, Bluetooth вимкнено, фонові служби і VPN на паузі. Програми, що вантажать процесор у фоні, приглушуються, а браузери й Telegram не чіпаються. На моєму ноутбуці споживання падає з 30–60 Вт до 12–17 Вт
- **На скільки вистачить.** Споживання вимірюється від батареї і запам’ятовується окремо для роботи, кіно та ігор, тому час, що залишився, чесний і від павербанка, де його виміряти не можна
- **Павербанк.** Рахує, скільки в ньому залишилося. Клацніть по його відсотку і введіть те, що показує павербанк: оцінка виправиться, а програма зрозуміє, скільки він віддає насправді
- **Графік відключень.** Для України бере відкриті дані [«Коли Є»](https://vkardin.github.io/koly/uk/): попереджає заздалегідь, дозаряджає батарею перед відключенням і сама повертає звичайний режим, коли дали світло: по черзі й після паузи, щоб драйвери відеокарти встигли прокинутися
- **Чи вистачить до світла.** Порівнює залишок батареї й павербанка з тим, коли за графіком дадуть світло. Якщо не вистачає, попереджає заздалегідь і знижує яскравість
- **Навушники.** Без світла Bluetooth вимикається, але не поки підключені навушники. Їхній заряд видно в панелі
- **Профілі.** Гра (повна потужність на зарядці), гра без світла (вбудована графіка, щоб відеокарта спала), кіно, тиша, а для особливих випадків збірка й дзвінок. Відкрилася програма — увімкнувся профіль. Можна вибрати й вручну. В іграх тачпад затихає, поки підключена мишка
- **Повідомлення на телефон.** Через свого Telegram-бота: світло зникло й повернулося, скоро відключення, павербанк сідає, може не вистачити до світла
- **Скільки дає економія.** Одна кнопка порівнює три хвилини без економії і три з нею та показує різницю у ватах на вашому ноутбуці
- **Віджет на екрані.** Заряд, скільки залишилося, смужки батареї та павербанка, коли відключать або дадуть світло зі зворотним відліком і смуга графіка на 12 годин уперед. Текст лишається чітким навіть на майже прозорому тлі. Розмір і рядки налаштовуються
- **Прибирання.** Тимчасові файли, кеш браузерів та оновлень Windows, старе в кошику. Раз на тиждень, лише на зарядці і коли ноутбук простоює
- **Здоров’я.** Знос батареї, температура, диски і попередження, коли щось нове прописалося в автозавантаження
- **Статистика.** Графік споживання за останню роботу від батареї, споживання за режимами та історія відключень
- Світла і темна тема, English, Русский, Українська

| Міні-панель біля трея | Профілі | Прибирання |
|---|---|---|
| ![Міні-панель](docs/panel.png) | ![Профілі](docs/profiles.png) | ![Прибирання](docs/cleanup.png) |

## Що де працює

Під час першого запуску програма дивиться, що є на ноутбуці, і ховає те, чого немає.

| Можливість | Що потрібно |
|---|---|
| Режим без світла, профілі, графік, павербанк, прибирання, статистика | будь-який ноутбук |
| Профіль охолодження, ліміт заряджання, відрізнити зарядку від павербанка | Lenovo IdeaPad або Legion |
| Приспати дискретну відеокарту | вбудована графіка плюс NVIDIA |
| Знижена частота екрана | екран, який її підтримує |

Сам я користуюся нею щодня на своём Lenovo. Інші ноутбуки поки не перевірені. Будь ласка, [напишіть](../../issues/new/choose), що у вас вийшло.

## Збирання

Go 1.24 та інструменти LLVM для ресурсів. Три потрібні бібліотеки лежать у `third_party`, нічого не завантажується:

```
sh tools/build.sh
```

Вікно малює компонент WebView2, який є у Windows 11 (і в оновленій Windows 10). Де його немає, відкривається звичайне вікно браузера. Після закриття вікна в пам’яті від нього нічого не залишається.

## Репозиторій

| Тека | Що всередині |
|---|---|
| `*.go` | Програма. Файли із закінченням `_windows.go` працюють з Windows, решта — звичайна логіка, покрита тестами в `core_test.go` |
| [`ui/`](ui) | Вікно: один HTML-файл і шрифти |
| [`res/`](res) | Значок, маніфест і ресурс із версією |
| [`third_party/`](third_party) | go-webview2, go-winloader і частина golang.org/x/sys для Windows, у кожної своя ліцензія |
| [`tools/`](tools) | `build.sh` проганяє тести і збирає `dist/BlackoutMode-<версія>.exe` |
| [`.github/workflows/`](.github/workflows) | `test.yml` запускає тести і збирання під Windows; `release.yml` публікує реліз, коли в `main` приходить нова версія з `main_windows.go` |

## Приватність

BlackoutMode не збирає даних. Налаштування, журнал і статистика лежать поруч з exe (або в `%AppData%\BlackoutMode`, якщо в ту теку не можна писати). Завантажує програма лише графік відключень і раз на добу номер останньої версії. Повідомлення в Telegram ідуть, лише якщо ви налаштували свого бота.

## Зворотний зв’язок і підтримка

- Помилки та ідеї: [GitHub Issues](https://github.com/vkardin/blackoutmode/issues)
- Програма безкоштовна. Якщо вона вам допомагає, її можна підтримати на [Ko-fi](https://ko-fi.com/vkardin), [Donatello](https://donatello.to/vkardin) або [криптовалютою](https://vkardin.github.io/blackoutmode/uk/#donate). Зірка тут теж допомагає.

## Ліцензія

[MIT](LICENSE) © vkardin. Шрифти: Geologica та Onest, SIL Open Font License (див. `ui/f`).

<!-- project-family:start -->
## Інші програми

<p><a href="https://vkardin.github.io/video-glow/uk/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-video-glow-uk.svg" alt="Video Glow: М’яке світло навколо відео в колір кадру"></a><a href="https://vkardin.github.io/leveler/uk/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-leveler-uk.svg" alt="Leveler: Діалоги чути, вибухи не глушать"></a><a href="https://vkardin.github.io/snapt/uk/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-snapt-uk.svg" alt="Snapt: Скриншот однією клавішею, стрілки одразу поверх"></a><a href="https://vkardin.github.io/video-drift/uk/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-video-drift-uk.svg" alt="Video Drift: Відео у віконці поверх усього іншого"></a><a href="https://vkardin.github.io/koly/uk/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-koly-uk.svg" alt="Коли Є: Коли вимкнуть і коли ввімкнуть світло"></a><a href="https://vkardin.github.io/porih/uk/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-porih-uk.svg" alt="Поріг: Маршрут кур’єра до самих дверей, з кодом домофона"></a><a href="https://vkardin.github.io/tukk/uk/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-tukk-uk.svg" alt="Tukk: Струснув телефон, засвітився ліхтарик"></a><a href="https://vkardin.github.io/klokko/uk/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-klokko-uk.svg" alt="Klokko: Спокійний годинник, поки телефон заряджається"></a><a href="https://vkardin.github.io/uni-homebot/uk/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-uni-homebot-uk.svg" alt="UNI: Домашній сервер відповідає в Telegram"></a></p>

<p align="center"><a href="https://vkardin.github.io/uk/">Усі програми</a> · <a href="https://github.com/vkardin">github.com/vkardin</a></p>
<!-- project-family:end -->
