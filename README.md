# go-musthave-metrics-tpl

Шаблон репозитория для трека «Сервер сбора метрик и алертинга».

## Начало работы

1. Склонируйте репозиторий в любую подходящую директорию на вашем компьютере.
2. В корне репозитория выполните команду `go mod init <name>` (где `<name>` — адрес вашего репозитория на GitHub без префикса `https://`) для создания модуля.

## Обновление шаблона

Чтобы иметь возможность получать обновления автотестов и других частей шаблона, выполните команду:

```
git remote add -m v2 template https://github.com/Yandex-Practicum/go-musthave-metrics-tpl.git
```

Для обновления кода автотестов выполните команду:

```
git fetch template && git checkout template/v2 .github
```

Затем добавьте полученные изменения в свой репозиторий.

## Запуск автотестов

Для успешного запуска автотестов называйте ветки `iter<number>`, где `<number>` — порядковый номер инкремента. Например, в ветке с названием `iter4` запустятся автотесты для инкрементов с первого по четвёртый.

При мёрже ветки с инкрементом в основную ветку `main` будут запускаться все автотесты.

Подробнее про локальный и автоматический запуск читайте в [README автотестов](https://github.com/Yandex-Practicum/go-autotests).

## Структура проекта

Приведённая в этом репозитории структура проекта является рекомендуемой, но не обязательной.

Это лишь пример организации кода, который поможет вам в реализации сервиса.

При необходимости можно вносить изменения в структуру проекта, использовать любые библиотеки и предпочитаемые структурные паттерны организации кода приложения, например:
- **DDD** (Domain-Driven Design)
- **Clean Architecture**
- **Hexagonal Architecture**
- **Layered Architecture**

## Оптимизация памяти (инкремент 17)

Профиль снимал сразу после нагрузки: 20000 запросов на `/updates` в 50 потоков через `ab`, тело — сжатый батч из 39 метрик. Скрипт и данные лежат в `profiles/load`.

По профилю почти вся память уходила на gzip: на каждый запрос создавался новый `gzip.Writer` и `gzip.Reader`. Теперь они берутся из `sync.Pool` и используются повторно (`internal/middleware/gzip.go`).

Результат:

```
$ go tool pprof -top -diff_base=profiles/base.pprof profiles/result.pprof
File: mc-server
Type: alloc_space
Time: 2026-12-20 19:46:45 +05
Showing nodes accounting for -14468.71MB, 89.46% of 16172.72MB total
Dropped 186 nodes (cum <= 80.86MB)
      flat  flat%   sum%        cum   cum%
-7321.97MB 45.27% 45.27% -7321.97MB 45.27%  compress/flate.newFastEnc (inline)
-4992.78MB 30.87% 76.15% -13681.57MB 84.60%  compress/flate.NewWriter (inline)
-1176.53MB  7.27% 83.42% -8688.79MB 53.72%  compress/flate.(*compressor).init
 -615.85MB  3.81% 87.23%  -615.85MB  3.81%  compress/flate.(*dictDecoder).init (inline)
  233.33MB  1.44% 85.79%   233.33MB  1.44%  compress/flate.(*fastGen).reset
 -167.26MB  1.03% 86.82%  -167.26MB  1.03%  compress/flate.newHuffmanEncoder (inline)
 -164.32MB  1.02% 87.84%  -164.32MB  1.02%  sync.(*Pool).pinSlow
 -140.52MB  0.87% 88.70%  -756.37MB  4.68%  compress/flate.NewReader
  -80.77MB   0.5% 89.20%   -80.77MB   0.5%  bufio.NewWriterSize (inline)
```

Бенчмарк `BenchmarkGzipMiddleware`: было 1133862 B/op, стало 14943 B/op.
