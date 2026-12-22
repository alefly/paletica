# PaleticaServer

Перед изменениями прочитайте README.md и docs/api_levels.md.
Сохраняйте контракт schema=1, публичные URL и опубликованные уровни.
Paletica — отдельный Go-модуль; не добавляйте зависимости от NovelServer, его БД или конфигурации.
При изменении API, конфигурации и развёртывания обновляйте README.md и соответствующие документы.
Проверки: go test ./... и go vet ./.... Linux-пакет: python scripts/build_release.py.
