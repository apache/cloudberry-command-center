<!--
  Licensed to the Apache Software Foundation (ASF) under one or more
  contributor license agreements. See the NOTICE file distributed
  with this work for additional information regarding copyright
  ownership. The ASF licenses this file to You under the Apache
  License, Version 2.0 (the "License"); you may not use this file
  except in compliance with the License. You may obtain a copy of the
  License at

     http://www.apache.org/licenses/LICENSE-2.0

  Unless required by applicable law or agreed to in writing, software
  distributed under the License is distributed on an "AS IS" BASIS,
  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
  implied. See the License for the specific language governing
  permissions and limitations under the License.
-->

# Общая схема работы

В Greenplum клиент всегда подключается к `Coordinator` и отправляет запросы ему.
Однако сами [запросы исполняются](https://techdocs.broadcom.com/us/en/vmware-tanzu/data-solutions/tanzu-greenplum/6/greenplum-database/admin_guide-query-topics-parallel-proc.html)
преимущественно на `Segment`-ах,
где и формируется подробная статистика их выполнения.

Для сбора статистики внутри `Greenplum` используется расширение `gp_stats_collector`,
которое работает как на каждом из `Segment`-ов, так и на `Coordinator`.
Этот компонент подключается к системе хуков выполнения запроса в `Greenplum`;
и собирает необходимую телеметрию о ходе исполнения запроса.

Собранная посредством хуков статистика отправляется в локально запущенный `yagpcc`
(на каждом `Segment` и `Coordinator` хостах).
`yagpcc` "слушает" Unix Domain Socket (UDS)
и принимает телеметрию от `gp_stats_collector` через protobuf `SetQueryInfo/SetMetricQuery`.

Таким образом, статистика генерируется и отправляется в локальный `yagpcc`
сразу по мере поступления данных (например, по этапам выполнения запроса),
а также после завершения запроса.

Такая реализация имеет накладные расходы и влияет на задержку обработки запросов,
так как завершение запроса возможно только после передачи статистики хуком.
Для решения такого рода проблем встроены различные таймауты
и механизмы защиты от зависания (например, обработка недоступности `yagpcc`) —
в случае таких сбоев статистика теряется, но пользовательские запросы продолжают работать.

Статистика, собранная с `Segment`-ов, по своей природе является неполной,
так как каждый `Segment` отвечает только за часть запроса.

Для получения полной картины все данные должны быть агрегированы.
Этим занимается `yagpcc`, запущенный на `Coordinator Host`.
Концептуально это выглядит следующим образом:

1. `yagpcc` на `Coordinator Host` подключается к `Coordinator` через стандартный протокол `libpq`
и получает список всех `Segment Host`-ов и их адреса;
2. `yagpcc` на `Coordinator Host` периодически опрашивает `yagpcc` на `Segment Host`-ах
через GRPC-интерфейсы `GetQueryInfo/GetMetricQueries` и получает актуальную статистику о выполнении запросов;
3. `yagpcc` на `Coordinator Host` объединяет полученные данные с `Segment`-ов
и сохраненную локальную статистику с `Coordinator`, формирует итоговые агрегаты и хранит их в своей памяти.

Итоговая агрегированная статистика, собранная `yagpcc` на `Coordinator Host`,
может быть предоставлена пользователю в различных формах
(см. разделы
[Статистика в реальном времени](./real-time-stats-flow.md)
и [Историческая статистика](./historical-stats-flow.md)).

На диаграмме ниже представлена общая схема работы
на примере кластера Greenplum, состоящего из одного `Coordinator Host`
и двух `Segment Host`, на каждом из которых расположено по 2 `Segment`.
Стрелками показан поток данных статистики,
который может отличаться от реального направления вызовов.

```mermaid
flowchart TB
    subgraph SegmentHostA[Segment Host 1]
        subgraph Segment01[Segment 1]
            Greenplum01[Greenplum]
            GpStatsCollector01[gp_stats_collector]

            Greenplum01 --hooks magic--> GpStatsCollector01
        end

        subgraph Segment02[Segment 2]
            Greenplum02[Greenplum]
            GpStatsCollector02[gp_stats_collector]

            Greenplum02 --hooks magic--> GpStatsCollector02
        end

        SegmentHostAYagpcc[yagpcc]

        GpStatsCollector01 --UDS GRPC<br>SetQueryInfo/SetMetricQuery--> SegmentHostAYagpcc
        GpStatsCollector02 --UDS GRPC<br>SetQueryInfo/SetMetricQuery--> SegmentHostAYagpcc
    end

    subgraph SegmentHostB[Segment Host 2]
        subgraph Segment03[Segment 3]
            Greenplum03[Greenplum]
            GpStatsCollector03[gp_stats_collector]

            Greenplum03 --hooks magic--> GpStatsCollector03
        end

        subgraph Segment04[Segment 4]
            Greenplum04[Greenplum]
            GpStatsCollector04[gp_stats_collector]

            Greenplum04 --hooks magic--> GpStatsCollector04
        end

        SegmentHostBYagpcc[yagpcc]

        GpStatsCollector03 --UDS GRPC<br>SetQueryInfo/SetMetricQuery--> SegmentHostBYagpcc
        GpStatsCollector04 --UDS GRPC<br>SetQueryInfo/SetMetricQuery--> SegmentHostBYagpcc
    end

    subgraph CoordinatorHost[Coordinator Host]
        subgraph Coordinator
            Greenplum[Greenplum]
            GpStatsCollector[gp_stats_collector]

            Greenplum --hooks magic--> GpStatsCollector
        end

        subgraph yagpcc
            direction TB

            YagpccSetQueryInfo[SetQueryInfo<br>GRPC<br>Service]
            YagpccStorage[Storage]
            YagpccSegmentPuller[Segments<br>Puller]
            YagpccGetQueryInfo[GetQueryInfo<br>GRPC<br>Service]

            YagpccSetQueryInfo --saves<br>received<br>metrics--> YagpccStorage
            YagpccSegmentPuller --saves<br>metrics<br>pulled<br>from<br>segments--> YagpccStorage
            YagpccStorage --> YagpccGetQueryInfo
        end

        GpStatsCollector --UDS GRPC<br>SetQueryInfo/SetMetricQuery--> yagpcc
        Greenplum --libpq<br>standard<br>query<br>protocol--> yagpcc
    end

    SegmentHostAYagpcc --TCP GRPC<br>GetQueryInfo/GetMetricQueries--> yagpcc
    SegmentHostBYagpcc --TCP GRPC<br>GetQueryInfo/GetMetricQueries--> yagpcc

    StatsConsumer(Various consumers of collected statistics)

    yagpcc --> StatsConsumer
```
