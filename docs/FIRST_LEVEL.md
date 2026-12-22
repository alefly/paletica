# Первый уровень: moonrise_001

Номер 1. Светлый серп строго слева, рожки сверху и снизу. Квадратный viewBox 1000×1000, шесть областей и шесть оттенков. Контуры и порядок наложения заданы в resources/images/moonrise_001.json; метки находятся в видимой части каждой области. Фон закрывает всё полотно. Фактуру мазков и рельеф рисует игра.

![Превью уровня](previews/moonrise_001.png)

## Палитра и рецепты

Референс — предоставленный владельцем скриншот. Готовые цвета и рецепты взяты из его CSV-файлов без изменения HEX, названий красок, порций или порядка. Точных HEX из скриншота в таблицах нет; выбраны ближайшие по CIEDE2000. Это соответствие готовым рецептам, без предположений о спектральных таблицах игры.

| Область | HEX референса | target в API | Порции красок | Источник, строка с учётом заголовка |
|---|---|---|---|---|
| sky | #7291BD | #7C9BC5 | white: 12, violet: 4, phthalo_green: 1 | colors_1722.csv:1281 |
| moon_lavender | #B09AC0 | #B698C4 | white: 11, violet: 3, black: 1 | colors_1722.csv:1448 |
| moon_shadow | #9A98BF | #9A92BE | white: 14, magenta: 2, phthalo_green: 1 | colors_167.csv:147 |
| rose_cloud | #E6BCCA | #EBA9B1 | white: 16, red: 1, violet: 1 | colors_1722.csv:7 |
| crescent_peach | #FCD5CE | #E4C8AF | white: 17, orange: 1, violet: 1 | colors_167.csv:40 |
| crescent_light | #FFF3E2 | #DFCCA8 | white: 14, lemon: 1, violet: 1 | colors_167.csv:62 |

Исходники сохранены в authoring/palettes/. Машиночитаемый отчёт подбора — authoring/moonrise_001_palette.json. Проверка точного совпадения каждой пары HEX/рецепт с CSV: `python scripts/palette_recipes.py`. Структурная проверка и хеши: `go run ./cmd/paletica validate --source resources`.

При обновлении уже работающего сервера с пустым каталогом:

```sh
cd "$HOME/paletica"
git pull --ff-only
./bin/paletica publish --source resources --resources data/content
```

При другом PALETICA_RESOURCES используйте его фактический путь. Для новой установки install.sh опубликует этот уровень при инициализации хранилища. Существующие опубликованные уровни не заменяются.
