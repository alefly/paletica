# PostgreSQL для статистики Paletica

Используется существующий локальный PostgreSQL Ubuntu. Новые объекты: база paletica_stats, роль PostgreSQL paletica_stats и таблицы events / paletica_schema_migrations в этой базе. Пользователь ОС остаётся прежним root; ни сервер PostgreSQL, ни БД Novellea не переустанавливаются и не мигрируются.

## Установка на текущем сервере

Все команды выполняются как root. Если таймер автообновления уже включён, сначала остановите его и текущую проверку:

```bash
if systemctl cat paletica-update.timer >/dev/null 2>&1; then
  systemctl stop paletica-update.timer paletica-update.service
fi
cd /root/paletica
git pull --ff-only
psql --version
bash deploy/setup-postgres.sh
bash deploy/install.sh
bash deploy/stats.sh stats-check
```

setup-postgres.sh использует локальную административную учётную запись postgres через runuser, генерирует случайный пароль, создаёт базу/роль и применяет встроенные миграции. Пароль не выводится, передаётся PostgreSQL через stdin и сохраняется в игнорируемом Git файле paletica.env с правами 0600. Роль не получает SUPERUSER, CREATEDB или CREATEROLE. Уже существующие чужие учётные данные не перезаписываются. Повторный запуск с настроенным URL не создаёт БД повторно. При нестандартном порте: PALETICA_PGPORT=5433 bash deploy/setup-postgres.sh. Если команды psql или runuser отсутствуют, проверьте способ установки существующего PostgreSQL; не запускайте новый экземпляр поверх него.

Пустой PALETICA_DATABASE_URL оставляет прежний mock-режим 204 без хранения. После настройки URL реальные записи включаются перезапуском службы. Если PostgreSQL временно недоступен или миграция не выполнена, API статистики отвечает 503 без подтверждения пачки. Остальные страницы и каталог работают. Проверка /healthz относится к каталогу; готовность статистики проверяется отдельной командой stats-check.

## Разовая замена первой тестовой картинки

Владелец подтвердил отсутствие реальных игроков и разрешил сброс тестового прогресса. После установки нового бинарника при остановленном updater:

```bash
bash deploy/reset-test-catalog.sh --confirm-test-reset
curl -fsS 'https://paletica.novellea.ru/v1/levels?schema=1&limit=10'
```

Ожидается starlit_path_001. Скрипт сохраняет прежний каталог в data/content.before-starlit-* и возвращает его при ошибке запуска. Старый исходник moonrise_001 сохранён в authoring/legacy. Для нестандартной папки контента скрипт отказывается от автоматического переноса; нужен явный резервный путь. Эта операция не удаляет статистику PostgreSQL.

## Проверка записи, дублей и удаления

```bash
curl -i -X POST https://paletica.novellea.ru/v1/events -H 'Content-Type: application/json' --data-binary @examples/stats/batch.json
curl -i -X POST https://paletica.novellea.ru/v1/events -H 'Content-Type: application/json' --data-binary @examples/stats/batch.json
runuser -u postgres -- psql -d paletica_stats -c "SELECT count(*) FROM events WHERE player_id='0b8f6c1e-5d0a-4f0e-9a53-3c1d5a7e2f10';"
curl -i -X DELETE https://paletica.novellea.ru/v1/players/0b8f6c1e-5d0a-4f0e-9a53-3c1d5a7e2f10
```

POST дважды возвращает 204, в таблице остаются 5 событий. DELETE возвращает 204; повторная проверка count показывает 0. Используется тестовый playerId из исходного ТЗ. Подсчёты основаны только на реально полученных событиях; ранее отброшенные заглушками пачки восстановить нельзя.

SQL-отчёты:

```bash
runuser -u postgres -- psql -d paletica_stats -f reports/stats.sql
```

Дата в отчётах — UTC; время событий сохраняется по часам клиента, sent_at и received_at позволяют отдельно исследовать смещение. player_id имеет тип text, поскольку Android присылает хэш, а не UUID. IP-адрес в таблицу не добавляется. События сохраняются до удаления данных игрока; автоматического срока хранения пока нет. Политика на сайте обновлена под этот сбор; сведения об аналитике нужно также отразить в App Privacy / Google Play Data safety при публикации приложения.

## Возобновление автоматического обновления

```bash
bash deploy/enable-autoupdate.sh
systemctl start paletica-update.service
journalctl -u paletica-update -n 100 --no-pager
```

Установщик и обновляющий скрипт применяют миграции новым бинарником до переключения службы, если URL БД задан. Миграции должны только добавлять совместимые возможности. Публичные API уровней и опубликованные картинки не зависят от статистики.

Тесты: go test ./..., go vet ./...; настоящая PostgreSQL: PALETICA_TEST_DATABASE_URL=... go test ./internal/stats -run TestPostgresStatistics -v. Используйте отдельную тестовую БД: тест создаёт и удаляет свою временную схему и проверяет миграцию, точные результаты, конкурентные дубли, откат пачки, удаление, Android-хэш и добавочную колонку.
