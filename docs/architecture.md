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

# Architecture overview

In Apache Cloudberry, the client always connects to the **Coordinator** and sends queries to it. The queries execute mainly on **Segments**, where detailed execution statistics are produced.

Statistics inside Apache Cloudberry are collected by the **gp_stats_collector** extension, which runs on every Segment and on the Coordinator. It plugs into Apache Cloudberry’s query execution hooks and gathers the required execution telemetry.

The statistics collected via hooks are sent to a locally running **Apache Cloudberry Command Center** instance on each Segment and Coordinator host. Command Center listens on a **Unix Domain Socket (UDS)** and receives telemetry from gp_stats_collector over protobuf (**SetQueryInfo** / **SetMetricQuery**).

So statistics are produced and sent to the local Command Center as data arrives (e.g. by execution stage) and after the query finishes.

This design has some overhead and can add latency, because the query cannot complete until the hook has sent the statistics. To mitigate that, there are timeouts and safeguards (e.g. handling the case when Command Center is unavailable). In those failure cases statistics may be lost, but user queries continue to run.

Statistics from Segments are inherently partial: each Segment only handles part of the query.

To get a complete picture, data must be aggregated. That is done by **Command Center on the Coordinator host**. In short:

1. **Coordinator-host Command Center** connects to the Coordinator via the standard **libpq** protocol and gets the list of all Segment hosts and their addresses.
2. **Coordinator-host Command Center** periodically pulls from **Command Center on each Segment host** over gRPC (**GetQueryInfo** / **GetMetricQueries**) and gets up-to-date execution statistics.
3. **Coordinator-host Command Center** merges data from Segments with local statistics from the Coordinator, builds aggregates, and keeps them in memory.

The resulting aggregated statistics from Coordinator-host Command Center can be exposed to users in different ways (see [Real-time statistics](./real-time-stats-flow.md), [Historical statistics](./historical-stats-flow.md), and [Per-process resource statistics](./proc-stats-flow.md) for cluster-wide procfs aggregation and 5/15/30-minute top-style averages).

The diagram below shows this flow for a cluster with one Coordinator host and two Segment hosts, each with two Segments. Arrows show the flow of statistics data (which may differ from the actual call direction).

```mermaid
flowchart TB
    subgraph SegmentHostA[Segment Host 1]
        subgraph Segment01[Segment 1]
            Cloudberry01[Cloudberry]
            GpStatsCollector01[gp_stats_collector]

            Cloudberry01 --hooks magic--> GpStatsCollector01
        end

        subgraph Segment02[Segment 2]
            Cloudberry02[Cloudberry]
            GpStatsCollector02[gp_stats_collector]

            Cloudberry02 --hooks magic--> GpStatsCollector02
        end

        SegmentHostACommandCenter["Cloudberry Command Center"]

        GpStatsCollector01 --UDS GRPC<br>SetQueryInfo/SetMetricQuery--> SegmentHostACommandCenter
        GpStatsCollector02 --UDS GRPC<br>SetQueryInfo/SetMetricQuery--> SegmentHostACommandCenter
    end

    subgraph SegmentHostB[Segment Host 2]
        subgraph Segment03[Segment 3]
            Cloudberry03[Cloudberry]
            GpStatsCollector03[gp_stats_collector]

            Cloudberry03 --hooks magic--> GpStatsCollector03
        end

        subgraph Segment04[Segment 4]
            Cloudberry04[Cloudberry]
            GpStatsCollector04[gp_stats_collector]

            Cloudberry04 --hooks magic--> GpStatsCollector04
        end

        SegmentHostBCommandCenter["Cloudberry Command Center"]

        GpStatsCollector03 --UDS GRPC<br>SetQueryInfo/SetMetricQuery--> SegmentHostBCommandCenter
        GpStatsCollector04 --UDS GRPC<br>SetQueryInfo/SetMetricQuery--> SegmentHostBCommandCenter
    end

    subgraph CoordinatorHost[Coordinator Host]
        subgraph Coordinator
            Cloudberry[Cloudberry]
            GpStatsCollector[gp_stats_collector]

            Cloudberry --hooks magic--> GpStatsCollector
        end

        subgraph CommandCenter["Cloudberry Command Center"]
            direction TB

            CommandCenterSetQueryInfo[SetQueryInfo<br>GRPC<br>Service]
            CommandCenterStorage[Storage]
            CommandCenterSegmentPuller[Segments<br>Puller]
            CommandCenterGetQueryInfo[GetQueryInfo<br>GRPC<br>Service]

            CommandCenterSetQueryInfo --saves<br>received<br>metrics--> CommandCenterStorage
            CommandCenterSegmentPuller --saves<br>metrics<br>pulled<br>from<br>segments--> CommandCenterStorage
            CommandCenterStorage --> CommandCenterGetQueryInfo
        end

        GpStatsCollector --UDS GRPC<br>SetQueryInfo/SetMetricQuery--> CommandCenter
        Cloudberry --libpq<br>standard<br>query<br>protocol--> CommandCenter
    end

    SegmentHostACommandCenter --TCP GRPC<br>GetQueryInfo/GetMetricQueries--> CommandCenter
    SegmentHostBCommandCenter --TCP GRPC<br>GetQueryInfo/GetMetricQueries--> CommandCenter

    StatsConsumer(Various consumers of collected statistics)

    CommandCenter --> StatsConsumer
```
