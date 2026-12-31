<!-- header:start -->
<p align="center"><img src=".github/assets/banner-ru.png" alt="BlackoutMode: Ноутбук доживает до конца отключения" width="100%"></p>

<p align="center">
<a href="https://github.com/vkardin/blackoutmode/releases/latest"><img src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/button-blackoutmode-download-ru.svg" height="46" alt="Скачать"></a>
<a href="https://vkardin.github.io/blackoutmode/ru/"><img src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/button-blackoutmode-site-ru.svg" height="46" alt="Сайт"></a>
</p>

<p align="center">Windows 10 и 11 · бесплатно · MIT<br>
<a href="README.md">English</a> · <b>Русский</b> · <a href="README.uk.md">Українська</a></p>
<!-- header:end -->

Небольшая программа в трее Windows. Я написал её, чтобы ноутбук доживал до конца отключения света. Когда пропадает розетка, она сжимает расход, а когда свет возвращается, ставит всё как было. Со временем появились профили для игр, кино и сборки, учёт павербанка, еженедельная уборка и окно, где видно, что происходит. Бесплатно, без регистрации, с ноутбука ничего не уходит.

<p align="center"><img src="docs/overview.png" width="760" alt="Окно BlackoutMode: расход, сколько осталось, батарея и павербанк, график отключений на сегодня"></p>

## Установка

1. Скачайте `BlackoutMode-x.y.z.exe` из [Releases](../../releases/latest) и запустите. С галочкой «Запускать с правами администратора» Windows спросит разрешение один раз, дальше программа запускается без вопросов.
2. В трее появится значок с молнией, а окно при первом запуске спросит, какой у вас павербанк и где вы живёте, чтобы брать график отключений.
3. Клик по значку, левый или правый, сразу открывает быструю панель: заряд, график, режим, профиль, павербанк, обновление и настройки. Shift + правый клик — классическое меню.

Без установки: `BlackoutMode-x.y.z-portable.zip`, всё лежит в одной папке.

Windows 10 или 11. Права администратора не обязательны: без них не ставятся на паузу службы, не переключается профиль охлаждения и пропускается часть уборки. Новые версии программа находит сама: сообщает, вы нажимаете **«Обновить»**.

## Что умеет

- **Режим без света.** Включается сам, когда пропала розетка: турбо-буст выключен, работа идёт на энергоэффективных ядрах, частота и яркость экрана ниже, Bluetooth выключен, фоновые службы и VPN на паузе. Программы, которые грузят процессор в фоне, приглушаются, а браузеры и Telegram не трогаются. На моём ноутбуке расход падает с 30–60 Вт до 12–17 Вт
- **На сколько хватит.** Расход замеряется от батареи и запоминается отдельно для работы, кино и игр, поэтому оставшееся время честное и от павербанка, где его измерить нельзя
- **Павербанк.** Считает, сколько в нём осталось. Кликните по его проценту и введите то, что показывает павербанк: оценка поправится, а программа поймёт, сколько он отдаёт на самом деле
- **USB-хаб.** Видит подключённый хаб, показывает, сколько он тратит и на сколько дольше хватит заряда без него. Может замерить его на вашем ноутбуке, и прогноз от павербанка это учтёт
- **График отключений.** Для Украины берёт открытые данные [«Коли Є»](https://vkardin.github.io/koly/ru/): предупреждает заранее, дозаряжает батарею перед отключением и сама возвращает обычный режим, когда дали свет: по очереди и после паузы, чтобы драйверы видеокарты успели проснуться
- **Хватит ли до света.** Сравнивает остаток батареи и павербанка с тем, когда по графику дадут свет. Если не хватает, предупреждает заранее и снижает яркость
- **Наушники.** Без света Bluetooth выключается, но не пока подключены наушники. Их заряд виден в панели
- **Профили.** Игра (полная мощность на зарядке), игра без света (встроенная графика, чтобы видеокарта спала), кино, тишина, а для особых случаев сборка и созвон. Открылась программа — включился профиль. Можно выбрать и вручную. В играх тачпад затихает, пока подключена мышка
- **Сообщения на телефон.** Через своего Telegram-бота: свет пропал и вернулся, скоро отключение, павербанк садится, может не хватить до света
- **Сколько даёт экономия.** Одна кнопка сравнивает три минуты без экономии и три с ней и показывает разницу в ваттах на вашем ноутбуке
- **Виджет на экране.** Заряд, сколько осталось, полоски батареи и павербанка, когда отключат или дадут свет с обратным отсчётом и полоса графика на 12 часов вперёд. Текст остаётся чётким даже на почти прозрачном фоне. Размер и строки настраиваются
- **Уборка.** Временные файлы, кэш браузеров и обновлений Windows, старое в корзине. Раз в неделю, только на зарядке и когда ноутбук простаивает
- **Здоровье.** Износ батареи, температура, диски и предупреждение, когда что-то новое прописалось в автозагрузку
- **Статистика.** График расхода за последнюю работу от батареи, расход по режимам и история отключений
- Светлая и тёмная тема, English, Русский, Українська

| Мини-панель у трея | Профили | Уборка |
|---|---|---|
| ![Мини-панель](docs/panel.png) | ![Профили](docs/profiles.png) | ![Уборка](docs/cleanup.png) |

## Что где работает

При первом запуске программа смотрит, что есть на ноутбуке, и прячет то, чего нет.

| Возможность | Что нужно |
|---|---|
| Режим без света, профили, график, павербанк, уборка, статистика | любой ноутбук |
| Профиль охлаждения, лимит зарядки, отличить зарядку от павербанка | Lenovo IdeaPad или Legion |
| Усыпить дискретную видеокарту | встроенная графика плюс NVIDIA |
| Пониженная частота экрана | экран, который её поддерживает |

Сам я пользуюсь ею каждый день на своём Lenovo. Другие ноутбуки пока не проверены. Пожалуйста, [напишите](../../issues/new/choose), что у вас получилось.

## Сборка

Go 1.24 и инструменты LLVM для ресурсов. Три нужные библиотеки лежат в `third_party`, ничего не скачивается:

```
sh tools/build.sh
```

Окно рисует компонент WebView2, который есть в Windows 11 (и в обновлённой Windows 10). Где его нет, открывается обычное окно браузера. После закрытия окна в памяти от него ничего не остаётся.

## Репозиторий

| Папка | Что внутри |
|---|---|
| `*.go` | Программа. Файлы с окончанием `_windows.go` работают с Windows, остальное — обычная логика, покрытая тестами в `core_test.go` |
| [`ui/`](ui) | Окно: один HTML-файл и шрифты |
| [`res/`](res) | Значок, манифест и ресурс с версией |
| [`third_party/`](third_party) | go-webview2, go-winloader и часть golang.org/x/sys для Windows, у каждой своя лицензия |
| [`tools/`](tools) | `build.sh` прогоняет тесты и собирает `dist/BlackoutMode-<версия>.exe` и портативный архив |
| [`.github/workflows/`](.github/workflows) | `test.yml` запускает тесты и сборку под Windows; `release.yml` публикует релиз, когда в `main` приходит новая версия из `main_windows.go` |

## Приватность

BlackoutMode не собирает данных. Настройки и журналы лежат в `%AppData%\BlackoutMode`, таблицы с расходом и отключениями в «Документах», а у портативной версии всё в папке `data` рядом с программой. Скачивает программа только график отключений и раз в сутки номер последней версии. Сообщения в Telegram уходят, только если вы настроили своего бота.

## Обратная связь и поддержка

- Ошибки и идеи: [GitHub Issues](https://github.com/vkardin/blackoutmode/issues)
- Программа бесплатная. Если она вам помогает, её можно поддержать на [Ko-fi](https://ko-fi.com/vkardin), [Donatello](https://donatello.to/vkardin) или [криптовалютой](https://vkardin.github.io/blackoutmode/ru/#donate). Звезда здесь тоже помогает.

## Лицензия

[MIT](LICENSE) © vkardin. Шрифты: Geologica и Onest, SIL Open Font License (см. `ui/f`).

<!-- project-family:start -->
## Другие программы

<p><a href="https://vkardin.github.io/video-glow/ru/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-video-glow-ru.svg" alt="Video Glow: Мягкий свет вокруг видео в цвет кадра"></a><a href="https://vkardin.github.io/leveler/ru/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-leveler-ru.svg" alt="Leveler: Диалоги слышно, взрывы не оглушают"></a><a href="https://vkardin.github.io/snapt/ru/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-snapt-ru.svg" alt="Snapt: Скриншот одной клавишей, стрелки сразу поверх"></a><a href="https://vkardin.github.io/video-drift/ru/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-video-drift-ru.svg" alt="Video Drift: Видео в окошке поверх всего остального"></a><a href="https://vkardin.github.io/koly/ru/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-koly-ru.svg" alt="Коли Є: Когда выключат и когда включат свет"></a><a href="https://vkardin.github.io/porih/ru/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-porih-ru.svg" alt="Поріг: Маршрут курьера до самой двери, с кодом домофона"></a><a href="https://vkardin.github.io/tukk/ru/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-tukk-ru.svg" alt="Tukk: Встряхнул телефон, загорелся фонарик"></a><a href="https://vkardin.github.io/klokko/ru/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-klokko-ru.svg" alt="Klokko: Спокойные часы, пока телефон заряжается"></a><a href="https://vkardin.github.io/uni-homebot/ru/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-uni-homebot-ru.svg" alt="UNI: Домашний сервер отвечает в Telegram"></a></p>

<p align="center"><a href="https://vkardin.github.io/ru/">Все программы</a> · <a href="https://github.com/vkardin">github.com/vkardin</a></p>
<!-- project-family:end -->
