# API статистики, версия 1

Игра копит события на телефоне и пачками отправляет их на сервер `https://paletica.novellea.ru`. Сервер складывает их в одну таблицу, все отчёты считаются из неё.

Серверу нужны два метода:

| Метод | Зачем |
|---|---|
| `POST /v1/events` | Приём событий, раздел 2. Обязателен |
| `DELETE /v1/players/<playerId>` | Удаление данных игрока, раздел 3. Нужен для кнопки «Удалить аккаунт» |

Пример пачки ниже проверяет тест `test/stats/stats_doc_test.dart`.

## 1. Что будет видно

| Вопрос | Как считается |
|---|---|
| Сколько пользователей | Разные `playerId`: всего, новых и активных за день |
| Сколько уровней решили | Обычный уровень решён, если пройден. Картина решена, если пройдены все её оттенки |
| С какими звёздами | Лучший результат игрока по каждому заданию |
| Сколько раз перерешивали | Начатые задания с `replay: true`, то есть уже пройденные раньше |
| Сколько попыток до прохождения | Неудачные проверки до первой удачной |
| Где бросают игру | Задание начато, но так и не пройдено |
| Ошибки рекламы и загрузки уровней | События `ad_error` и `level_error` |

Задание — это обычный уровень или один оттенок картины.

Пользователь здесь — один телефон. После переустановки игры человек обычно остаётся тем же пользователем, на другом телефоне или после сброса телефона считается новым.

## 2. Отправка событий

```
POST /v1/events
Content-Type: application/json; charset=utf-8
```

```json
{
  "schema": 1,
  "playerId": "0b8f6c1e-5d0a-4f0e-9a53-3c1d5a7e2f10",
  "platform": "ios",
  "appVersion": "1.0.0+1",
  "sentAt": "2026-12-22T18:05:00Z",
  "events": [
    { "id": "6f1c0f0a-93b5-4d57-8a5e-0d5a1f3b7c01", "type": "app_open", "at": "2026-12-22T18:00:00Z" },
    { "id": "6f1c0f0a-93b5-4d57-8a5e-0d5a1f3b7c02", "type": "level_start", "at": "2026-12-22T18:00:10Z",
      "level": 1, "levelId": "lvl_tulips_01", "partId": "s1", "parts": 5, "replay": false },
    { "id": "6f1c0f0a-93b5-4d57-8a5e-0d5a1f3b7c03", "type": "level_check", "at": "2026-12-22T18:01:02Z",
      "level": 1, "levelId": "lvl_tulips_01", "partId": "s1", "parts": 5, "replay": false,
      "score": 98.41, "stars": 2, "seconds": 52 },
    { "id": "6f1c0f0a-93b5-4d57-8a5e-0d5a1f3b7c04", "type": "ad_error", "at": "2026-12-22T18:02:00Z",
      "stage": "load", "code": 3, "message": "Network error" },
    { "id": "6f1c0f0a-93b5-4d57-8a5e-0d5a1f3b7c05", "type": "level_error", "at": "2026-12-22T18:03:00Z",
      "stage": "image", "level": 2, "levelId": "lvl_sunset_01", "message": "HTTP 404" }
  ]
}
```

### Пачка

| Поле | Тип | Описание |
|---|---|---|
| `schema` | целое | Версия формата, сейчас `1` |
| `playerId` | UUID | Номер игрока. На iPhone — случайный, хранится в Keychain. На Android — хэш системного ANDROID_ID, сам ANDROID_ID не отправляется. С рекламным идентификатором не связан |
| `platform` | строка | `ios` или `android` |
| `appVersion` | строка | Версия и номер сборки |
| `sentAt` | время UTC | Часы телефона в момент отправки. Если они сильно расходятся с временем сервера, время событий можно поправить на эту разницу |
| `events` | массив, 1–100 | События |

### События

| `type` | Когда отправляется |
|---|---|
| `app_open` | Игра запущена или возвращена на экран после 30 минут в фоне |
| `level_start` | Открыт экран задания, в том числе по кнопке «Переиграть» |
| `level_check` | Нажата «Проверить», и игра посчитала сходство. Если краска плохо перемешана и процента нет, событие не отправляется |
| `ad_error` | Реклама не инициализировалась, не загрузилась или не показалась. Игра повторяет загрузку сама, поэтому одинаковые ошибки подряд отправляются один раз, до следующей удачной загрузки |
| `level_error` | Не получен или не прочитан список уровней или картинка уровня |

| Поле | Где есть | Описание |
|---|---|---|
| `id` | везде | UUID события. По нему сервер отбрасывает повторы |
| `at` | везде | Время события, UTC |
| `level` | `level_start`, `level_check`, `level_error` | Номер на карте |
| `levelId` | `level_start`, `level_check`, `level_error` | Для картины — её `id` из API уровней. Для обычного уровня — `gen<версия генератора>_<номер>`, чтобы уровни разных версий не смешивались |
| `partId` | `level_start`, `level_check` | `id` оттенка. У обычного уровня `null` |
| `parts` | `level_start`, `level_check` | Сколько заданий в уровне. У обычного уровня `1` |
| `replay` | `level_start`, `level_check` | `true`, если к моменту открытия экрана задание уже было пройдено |
| `score` | `level_check` | Сходство в процентах, два знака, округление вниз |
| `stars` | `level_check` | 0 — не пройдено (меньше 95%), 1 — от 95%, 2 — от 98%, 3 — ровно 100% |
| `seconds` | `level_check` | Секунды от открытия экрана до проверки, без времени в фоне |
| `stage` | `ad_error` | `init` — запуск рекламы, `load` — загрузка, `show` — показ |
| `stage` | `level_error` | `list` — список уровней, `image` — картинка. Для `list` поля `level` и `levelId` равны `null` |
| `code` | `ad_error` | Код ошибки Яндекс Рекламы при загрузке, иначе `null` |
| `message` | `ad_error`, `level_error` | Текст ошибки, до 200 символов |

### Ответы

| Код | Когда | Что делает игра |
|---|---|---|
| `204` | Принято, включая повторы. Подойдёт любой код 2xx | Удаляет пачку с телефона |
| `400`, `413`, `422` | Неверный формат или слишком большая пачка | Удаляет пачку, иначе она застрянет навсегда |
| Любой другой код, нет сети | Временный сбой или метод ещё не готов | Хранит пачку и пробует позже, не чаще раза в минуту |

Тело ошибки такое же, как в API уровней: `{ "error": { "code": "bad_event", "message": "…" } }`. Незнакомые поля и типы событий сервер должен пропускать, а не отвечать `400`: иначе после обновления игры потеряется вся пачка.

## 3. Удаление данных

```
DELETE /v1/players/<playerId>
```

Ответ `204`, даже если такого игрока нет. Игра отправляет запрос, когда игрок нажимает «Удалить аккаунт», и стирает неотправленные события. Без сети запрос ждёт и уходит раньше новых событий. `playerId` остаётся прежним: если игрок продолжит играть, статистика по нему начнётся заново.

На ответы `404`, `405` и `501` игра запрос не повторяет.

## 4. Как ведёт себя игра

- Отправляет накопленное при запуске, при сворачивании и когда набралось 20 событий.
- Без интернета играть можно как обычно. На телефоне хранится до 1000 событий, затем удаляются самые старые.
- Ошибки отправки игрок не видит, игра их не ждёт.
- Статистику отправляют только релизные сборки, чтобы отладка не портила цифры. Для проверки в отладочной сборке: `flutter run --dart-define=STATS_URL=https://paletica.novellea.ru`.

## 5. Что нужно на сервере

- HTTPS. Обычный HTTP iOS и Android по умолчанию блокируют.
- Проверка полей, тело до 128 КБ, ограничение частоты запросов с одного адреса. Пароль в игру не спрятать, поэтому подделать события технически можно.
- Не сохранять IP-адрес вместе с событиями: для этих отчётов он не нужен.

Таблица для PostgreSQL:

```sql
CREATE TABLE events (
  id          uuid PRIMARY KEY,
  player_id   uuid NOT NULL,
  type        text NOT NULL,
  at          timestamptz NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  platform    text NOT NULL,
  app_version text NOT NULL,
  level       integer,
  level_id    text,
  part_id     text,
  parts       integer,
  replay      boolean,
  score       numeric(5,2),
  stars       smallint,
  seconds     integer,
  stage       text,
  code        integer,
  message     text
);
CREATE INDEX ON events (player_id);
CREATE INDEX ON events (type, at);
```

События вставляются с `ON CONFLICT (id) DO NOTHING`: повторная отправка ничего не удвоит.

## 6. Запросы для отчётов

Новые и активные пользователи по дням:

```sql
WITH firsts AS (
  SELECT player_id, min(at)::date AS first_day FROM events GROUP BY player_id
)
SELECT e.at::date AS day,
       count(DISTINCT e.player_id) AS active,
       count(DISTINCT e.player_id) FILTER (WHERE f.first_day = e.at::date) AS new
FROM events e JOIN firsts f USING (player_id)
GROUP BY 1 ORDER BY 1;
```

Сколько уровней решил каждый игрок:

```sql
WITH solved AS (
  SELECT player_id, level_id
  FROM events WHERE type = 'level_check' AND stars > 0
  GROUP BY player_id, level_id
  HAVING count(DISTINCT coalesce(part_id, '')) >= max(parts)
)
SELECT p.player_id, count(s.level_id) AS levels_solved
FROM (SELECT DISTINCT player_id FROM events) p
LEFT JOIN solved s USING (player_id)
GROUP BY 1 ORDER BY 2 DESC;
```

По каждому заданию: кто начал, кто прошёл, лучшие звёзды, неудачи и перерешивания:

```sql
WITH per_player AS (
  SELECT level, level_id, part_id, player_id,
         max(stars) AS best,
         count(*) FILTER (WHERE type = 'level_check' AND stars = 0 AND NOT replay) AS fails,
         count(*) FILTER (WHERE type = 'level_start' AND replay) AS replays
  FROM events WHERE type IN ('level_start', 'level_check')
  GROUP BY 1, 2, 3, 4
)
SELECT level, level_id, part_id,
       count(*) AS started,
       count(*) FILTER (WHERE best > 0) AS passed,
       count(*) FILTER (WHERE best = 1) AS stars_1,
       count(*) FILTER (WHERE best = 2) AS stars_2,
       count(*) FILTER (WHERE best = 3) AS stars_3,
       round(avg(fails), 2) AS avg_fails_before_pass,
       sum(replays) AS replays
FROM per_player
GROUP BY 1, 2, 3 ORDER BY 1, 3;
```

Разница между `started` и `passed` показывает, где игроки останавливаются.

Ошибки по дням:

```sql
SELECT at::date AS day, type, stage, code, message,
       count(*) AS errors, count(DISTINCT player_id) AS players
FROM events WHERE type IN ('ad_error', 'level_error')
GROUP BY 1, 2, 3, 4, 5 ORDER BY 1 DESC, 6 DESC;
```

## 7. Что нужно помнить

- Прогресс в игре остаётся локальным, с сервера он не восстанавливается.
- Прохождения до обновления в статистику не попадают.
- Пока уровни берутся из файлов внутри игры, `level_error` почти не появляется. Он заработает вместе с загрузкой уровней с сервера.
- В политике конфиденциальности, App Privacy (App Store) и Data safety (Google Play) нужно указать сбор игровых действий, ошибок и номера устройства или игрока для аналитики.
- Для этих данных запрос ATT на iOS не нужен, пока они не объединяются с чужими данными ради рекламы и не передаются брокерам данных. Запрос для рекламы Яндекса остаётся.
