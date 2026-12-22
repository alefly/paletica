# Развёртывание из Git под существующим пользователем

Репозиторий: https://github.com/alefly/paletica . На Ubuntu нужен Go >=1.25, Git, curl и Caddy либо nginx. Войдите на сервер тем же пользователем, под которым хотите запускать Paletica. Отдельная учётная запись не создаётся. Проект работает из своего checkout; бинарник лежит в bin/, опубликованные ресурсы — в data/content/.

## Первый запуск на Ubuntu

```sh
export PATH=/usr/local/go/bin:$PATH
go version
git clone https://github.com/alefly/paletica.git "$HOME/paletica"
cd "$HOME/paletica"
bash deploy/install.sh
```

`install.sh` запускается обычной командой bash, без sudo перед всей командой. Он использует текущие UID/GID, проверяет код, собирает bin/paletica.new, инициализирует каталог при первом запуске и заменяет бинарник через rename. Для установки systemd-unit и nginx-snippet и управления службой скрипт сам вызывает sudo, если текущий пользователь не root. При входе как root служба тоже работает как root.

Если используется nginx и nginx/curl ещё не установлены (при работающем Caddy устанавливать nginx не требуется):

```sh
sudo apt-get update
sudo apt-get install -y nginx curl
```

Проверка:

```sh
sudo systemctl status paletica --no-pager
systemctl show paletica -p User -p Group -p WorkingDirectory
curl -fsS http://127.0.0.1:8092/healthz
curl -fsS 'http://127.0.0.1:8092/v1/levels?schema=1&limit=10'
```

User/Group в unit задаются числовыми ID текущего пользователя и группы. Это существующая учётная запись, а не новый пользователь. Служба запускается при загрузке Ubuntu; закрытие SSH-сессии её не останавливает.

## Обновление кода

```sh
export PATH=/usr/local/go/bin:$PATH
cd "$HOME/paletica"
git pull --ff-only
bash deploy/install.sh
```

Существующий опубликованный каталог сохраняется. Изменение исходных resources в Git само по себе не меняет активные уровни; публикация контента выполняется отдельной командой ниже. Старый бинарник сохраняется в bin/paletica.previous. /version показывает короткий Git commit собранного кода.

## Ручная сборка и запуск

Для проверки без systemd:

```sh
cd "$HOME/paletica"
go test ./...
go vet ./...
CGO_ENABLED=0 go build -trimpath -o bin/paletica ./cmd/paletica
./bin/paletica publish --source resources --resources data/content
./bin/paletica serve --listen 127.0.0.1:8092 --resources data/content
```

Если служба уже занимает 8092, запускайте проверочный процесс на другом порту через --listen. Для замены работающей сборки используйте install.sh: он пишет новый файл и затем меняет имя, поэтому не перезаписывает исполняемый файл работающего процесса.

## Конфигурация и ресурсы

При первом запуске копируется deploy/paletica.env в локальный paletica.env. Файл paletica.env и папки bin/, data/, dist/ исключены из Git; git pull их сохраняет. Формат — простые KEY=value без кавычек и пробелов:

```text
PALETICA_LISTEN=127.0.0.1:8092
PALETICA_RESOURCES=data/content
```

Относительный путь ресурсов считается от папки checkout. При смене порта обновите proxy_pass в nginx. После правки env повторите bash deploy/install.sh.

Если предыдущая установка с отдельным пользователем уже была выполнена, install.sh автоматически копирует прежний /etc/paletica/paletica.env и сохраняет старое хранилище, вместо создания пустого. При необходимости передайте владельца этого хранилища текущему пользователю (команда относится к прежнему стандартному пути):

```sh
sudo chown -R "$(id -un):$(id -gn)" /var/lib/paletica/content
```

При другом прежнем пути используйте фактический PALETICA_RESOURCES из env. Миграции БД отсутствуют. Каталог не удаляется. Старая созданная учётная запись, если она уже была создана, не используется новой службой; удалять её автоматически скрипт не будет.

## Nginx: однократное переключение домена

Скрипт копирует snippet в /etc/nginx/snippets/paletica-proxy.conf. Найдите существующий конфиг домена:

```sh
sudo grep -RlnE 'server_name[[:space:]].*paletica\.novellea\.ru' \
  /etc/nginx/sites-enabled /etc/nginx/conf.d
read -r -p 'Путь к nginx-конфигу Paletica: ' PALETICA_NGINX
sudo install -d -m 0700 /var/backups/paletica
sudo cp -L "$PALETICA_NGINX" "/var/backups/paletica/nginx-$(date +%Y%m%d-%H%M%S).conf"
sudoedit "$PALETICA_NGINX"
```

В HTTPS server-блоке только домена paletica.novellea.ru сохраните listen, сертификаты, TLS и ACME-location. Замените прежние application-location одним включением:

```nginx
include /etc/nginx/snippets/paletica-proxy.conf;
```

Удалите старые location, которые перехватывают пути Paletica и отправляют их на NovelServer. Если server-блок общий с novellea.ru, сначала выделите Paletica в отдельный блок; маршрутизация Novellea сохраняется. Не создавайте два активных блока с одинаковыми server_name/listen.

```sh
sudo nginx -t && sudo systemctl reload nginx
curl -fsSI https://paletica.novellea.ru/
curl -fsSI https://paletica.novellea.ru/support
curl -fsSI https://paletica.novellea.ru/privacy-policy
curl -fsSI https://paletica.novellea.ru/app-ads.txt
curl -fsS 'https://paletica.novellea.ru/v1/levels?schema=1&limit=10'
curl -fsS https://paletica.novellea.ru/version
```

При обновлении nginx-snippet после git pull примените его проверкой nginx -t и reload. Справка Ubuntu: https://ubuntu.com/server/docs/how-to/web-services/configure-nginx/

## Публикация уровней из Git

Добавьте полный каталог levels.json + images/ в resources, закоммитьте и отправьте изменения, затем на сервере:

```sh
cd "$HOME/paletica"
git pull --ff-only
./bin/paletica validate --source resources --previous data/content
./bin/paletica publish --source resources --resources data/content
curl -fsS http://127.0.0.1:8092/healthz
```

Команды выполняются тем же текущим пользователем, без sudo -u. Если локальный env настроен на другую папку, укажите её в --previous/--resources. Перезапуск для публикации не нужен. Старые уровни сохраняются, новые добавляются. Подробности — CONTENT.md.

## Логи и откат бинарника

```sh
sudo journalctl -u paletica -n 100 --no-pager
sudo systemctl restart paletica
```

Откат сборки с сохранением контента:

```sh
cd "$HOME/paletica"
test -f bin/paletica.previous
install -m 0755 bin/paletica.previous bin/paletica.rollback
mv -f bin/paletica.rollback bin/paletica
sudo systemctl restart paletica
curl -fsS http://127.0.0.1:8092/healthz
```

Архивная сборка scripts/build_release.py остаётся необязательным способом упаковки. Основной процесс развёртывания — git clone/pull и bash deploy/install.sh на сервере.

## Проверка заглушек статистики

```sh
curl -i -X POST https://paletica.novellea.ru/v1/events \
  -H 'Content-Type: application/json' \
  --data '{"schema":1,"events":[{"type":"app_open"}]}'
curl -i -X DELETE https://paletica.novellea.ru/v1/players/0b8f6c1e-5d0a-4f0e-9a53-3c1d5a7e2f10
```

Оба ответа — 204 без тела. События пока отбрасываются; накопления и отчётов нет. Для добавления этих методов в уже работающий процесс выполните git pull и bash deploy/install.sh.

## Исправление ошибки bad unit file setting

В раннем шаблоне WorkingDirectory и EnvironmentFile ошибочно заключались в кавычки как аргументы команды. Для этих директив кавычки могли стать частью пути. Исправленный установщик генерирует скалярные пути без внешних кавычек и перед установкой проверяет unit через systemd-analyze verify.

```sh
cd "$HOME/paletica"
git pull --ff-only
bash deploy/install.sh
systemctl status paletica --no-pager
curl -fsS http://127.0.0.1:8092/healthz
```

Запускайте install.sh тем же пользователем. Повторная установка сохраняет опубликованные уровни и локальные настройки; заново создавать каталог не требуется. Для диагностики: `systemd-analyze verify /etc/systemd/system/paletica.service`.

## Caddy: текущая конфигурация сервера

На сервере уже используется Caddy. В /etc/caddy/Caddyfile только блок Paletica должен выглядеть так; остальные домены сохраняются:

```caddyfile
paletica.novellea.ru {
    respond /healthz 404
    reverse_proxy 127.0.0.1:8092
}
```

Сначала сохраните резервную копию Caddyfile, затем после правки выполните:

```sh
caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile && systemctl reload caddy
curl -fsS 'https://paletica.novellea.ru/v1/levels?schema=1&limit=10'
```

Локальную проверку /healthz выполняйте через http://127.0.0.1:8092/healthz. HTTPS обслуживает существующий Caddy. Установщик может оставить неиспользуемый nginx-snippet; он не запускает nginx и не меняет Caddy.

## Автообновление main

После обычной установки один раз выполните под тем же пользователем (для текущего сервера — root):

```sh
cd "$HOME/paletica"
git pull --ff-only
bash deploy/enable-autoupdate.sh
systemctl start paletica-update.service
journalctl -u paletica-update -n 100 --no-pager
systemctl list-timers paletica-update.timer
```

Первый автоматический запуск — примерно через 10 секунд после включения, следующие — через минуту после завершения предыдущего. Таймер включён при загрузке ОС. Проверяется origin/main указанного в checkout репозитория; GitHub должен быть доступен с сервера. Вебхуки, открытие нового порта и токен для публичного репозитория не нужны. Фоновый Git не запрашивает ввод; для закрытого репозитория заранее настройте доступ текущего пользователя.

Updater устанавливается в bin/.autoupdate-runner.sh через rename: git merge не переписывает выполняемый файл. После успешного обновления runner заменяется версией из main. Изменения самих timer/service автообновления применяйте повторным bash deploy/enable-autoupdate.sh. Основной unit Paletica обновляется вместе с кодом.

Перед fetch/merge проверяются ветка main и отсутствие локальных/неотслеживаемых файлов вне .gitignore. История обновляется только fast-forward; reset --hard и stash не используются. Нельзя переписывать main или редактировать отслеживаемые файлы на сервере. paletica.env, bin/ и data/ остаются локальными. Ошибка fetch, проверки, сборки или запуска видна в журнале; попытка повторяется на следующем срабатывании. Общая блокировка bin/.deploy.lock не даёт ручной и фоновой установкам выполняться одновременно.

Новые уровни автоматически публикуются из полного resources после проверки неизменности старых. Даже при обновлении кода установленный бинарник сначала проверяет кандидат, чтобы сохранить возможность возврата. При изменениях кода выполняются тесты и go vet, сборка, проверка действующего каталога новым бинарником и systemd-analyze verify, замена бинарника/unit, перезапуск и проверка healthz/version. Если запуск не удался, восстанавливаются прежние бинарник и unit. Каталог публикуется после успешного запуска. Ошибка публикации оставляет новый бинарник с прежним каталогом; следующий запуск повторит публикацию. Изменения только контента и документации не требуют сборки/перезапуска. /version показывает именно версию бинарника.

Фоновый updater работает под UID/GID, которые запускали enable-autoupdate.sh. Для root ничего настраивать не нужно. Для другого пользователя нужны заранее настроенные права sudo без пароля на установку основного unit и daemon-reload/restart paletica; sudo -n не использует интерактивный запрос. Caddy, его настройки и остальные приложения автообновление не меняет.

Управление (для обычного пользователя добавьте sudo к systemctl/journalctl при необходимости):

```sh
systemctl start paletica-update.service
journalctl -u paletica-update -n 100 --no-pager
cat bin/.autoupdate-applied
systemctl disable --now paletica-update.timer
```

Последняя команда отключает следующие проверки и даёт уже запущенному обновлению завершиться. Не редактируйте файлы во время текущего обновления; для ручной диагностики сначала отключите таймер и дождитесь завершения paletica-update.service. Основная служба Paletica продолжает работать.

Проверки разработки: go test ./..., go vet ./..., bash scripts/check_autoupdate.sh. Последняя проверка создаёт временные локальные Git-репозитории и использует подставные Go/systemd/HTTP; настоящие службы и сетевые порты не затрагиваются. Проверка настоящим парсером systemd на Ubuntu: bash scripts/check_systemd.sh. Она не устанавливает службы.

## PostgreSQL и новый тестовый каталог

Для подключения статистики, замены первой тестовой картинки с разрешённым сбросом и повторного включения автообновления следуйте docs/STATS.md. Установщик теперь применяет встроенные миграции только при PALETICA_DATABASE_URL. Не создавайте заново PostgreSQL и не используйте БД Novellea. Автообновление нового Git-каталога отклонит замену старой moonrise_001, пока не выполнен разовый reset-test-catalog.sh; это ожидаемая защита опубликованных уровней. Для последующих картинок соблюдайте docs/DIFFICULTY.md.
