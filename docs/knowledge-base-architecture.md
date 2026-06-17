# 用 Eino 构建企业知识库 — 架构探讨

> 本地仓库 `eino101` 当前为空脚手架（仅初始 commit），以下方案基于 Eino 框架 [cloudwego/eino](https://github.com/cloudwego/eino) 的能力设计。

---

## 一、整体架构

一个典型的企业知识库 = **知识入库 (Ingestion Pipeline)** + **知识检索 (RAG Pipeline)** + **管理面**。用 Eino 的 `compose.Graph` 可以串联所有环节：

```
┌──────────────────────────────────────────────────────┐
│                    知识入库管道                         │
│  DocumentLoader → Transformer → Embedding → Indexer   │
│  (文件/网页/API)  (分块/清洗)   (向量化)  (写入向量库)   │
└──────────────────────────────────────────────────────┘
                            ↓
┌──────────────────────────────────────────────────────┐
│                    RAG 查询管道                        │
│  UserQuery → Retriever → [多路召回/重排序] → ChatModel │
│                        ↑                  → Answer    │
│                     PromptTemplate                    │
└──────────────────────────────────────────────────────┘
                            ↓
┌──────────────────────────────────────────────────────┐
│                    Agent 层 (可选)                     │
│  ChatModelAgent / DeepAgent / Multi-Agent             │
│  多轮对话 · 工具调用 · 复杂任务分解                    │
└──────────────────────────────────────────────────────┘
```

---

## 二、核心组件选型

### 2.1 文档加载与处理 (Document Loader / Transformer)

| 数据源 | Eino 组件 | 说明 |
|--------|-----------|------|
| 本地文件 | `Document: Loader File` | 支持 PDF、Word、TXT 等 |
| S3/OSS | `Document: Loader S3` | 阿里云 OSS / AWS S3 |
| 网页 | `Document: Loader Web URL` | 定时抓取/按需抓取 |
| 数据库 | 自实现 Loader | 实现 `Loader` 接口即可 |

**文档变换：**
- **Splitter** — 按 token/字符/语义分块（`eino-ext` 已有）
- **HTML parser** — 提取结构化内容
- **Score Reranker** — 对召回结果二次排序

### 2.2 向量化 (Embedding)

| 方案 | 适用场景 |
|------|---------|
| OpenAI Embedding | 调用外部 API，成本随量 |
| Ark (火山引擎) | 国内部署，与火山生态整合 |
| Ollama 本地模型 | 数据不出域，适合敏感企业 |
| DashScope (阿里) | 通义千问系，国内合规 |

Eino 的 `Embedding` 接口是一个统一的抽象，切换只需改配置行。

### 2.3 向量存储 (Indexer / Retriever)

| 存储后端 | 类型 | 场景 |
|---------|------|------|
| **Elasticsearch** (7/8/9) | 稠密+稀疏向量 | 已有 ES 的企业，混合搜索 |
| **Milvus** (1/2) | 专用向量库 | 海量向量 (>千万级) |
| **Qdrant** | 专用向量库 | 高性能，过滤能力强 |
| **Redis** | 缓存级 | 小规模原型/PoC |
| **OpenSearch** (2/3) | 稠密+稀疏向量 | AWS 生态 |
| **Volc VikingDB** | 托管向量库 | 火山引擎用户 |
| **Dify Knowledge** | 知识库即服务 | 快速集成 |

**关键：Indexer 和 Retriever 共享同一套后端，确保文档写入和检索的一致性。**

### 2.4 LLM (ChatModel)

Eino 支持所有主流模型提供商，通过 `ChatModel` 接口统一抽象。选型要点：

| 方案 | 适用场景 |
|------|---------|
| OpenAI / Claude | 海外部署，效果最佳 |
| Ark (Doubao) | 字节跳动自家模型，低延迟 |
| DashScope (QWen) | 阿里系 |
| Ollama | 本地私有化部署（7B~70B） |

### 2.5 高级检索策略 (flow/retriever)

Eino 的 `flow/retriever` 包内置了几种模式：

| 模式 | 作用 |
|------|------|
| **MultiQuery** | 用户查询 → 拆成多个子查询 → 分别检索 → 合并结果 |
| **ParentDoc** | 检索子块 → 返回父级完整文档（保留上下文） |
| **Router** | 根据查询意图路由到不同的子检索器（分库） |

---

## 三、关键设计决策

### A. Graph vs Chain vs Agent — 用哪种编排？

```
                    ┌─ 简单 RAG ──→ compose.NewChain[In, Out]
                    │               (单路直连)
                    │
查询流程 ───────────┼─ 复杂 RAG ──→ compose.NewGraph[In, Out]
                    │               (多路召回、条件分支、并行)
                    │
                    └─ 智能 Agent ─→ adk.ChatModelAgent / DeepAgent
                                    (多轮对话、工具编排、人工介入)
```

**推荐方案：** Graph 为核心 + Agent 为上层界面。

- **Graph** 控制 RAG 数据流（多路召回 + 重排序 + 上下文注入）
- **Agent** 处理用户多轮对话、意图澄清、追问

### B. 多租户 (Multi-Tenant)

企业知识库几乎必然需要多租户隔离。Eino 的 `schema.Document` 支持 `MetaInfo` 字段，可以在入库时给文档打租户标签：

```go
doc := &schema.Document{
    Content:   "企业知识内容...",
    MetaInfo:  map[string]any{
        "tenant_id": "tenant_001",
        "doc_type":  "policy",
    },
}
```

检索时通过 `RetrieverOptions` 传入过滤条件（不同后端实现不同，ES/Milvus/Qdrant 都支持 filters）。

### C. 文档更新与同步

企业知识库需要增量更新。Eino 没有内置 cron/scheduler，但可以通过：

1. **Graph + 定时触发器** — 自己包装 crontab，定时跑 ingestion graph
2. **Webhook 接收** — 文档变更时回调到 ingestion endpoint
3. **文档版本管理** — 利用 `MetaInfo` 记录 version hash，Indexer 覆盖写入

### D. 可观测性

Eino 的 **Callbacks (Aspects)** 机制是现成的方案：

```go
type MyLoggerCallback struct{}
func (c *MyLoggerCallback) OnStart(ctx context.Context, info *callbacks.RunInfo, input callbacks.Input) error {
    log.Printf("[%s] 开始: %v", info.Name, input)
    return nil
}
// 绑定到 Graph/Component 即可
```

可以挂载到每个环节：文档处理耗时、向量化延迟、召回质量和 LLM 响应时间，形成完整的运维大盘。

### E. 人工介入 (Human-in-the-Loop)

对于企业场景（审核、审批、敏感查询），Eino 原生支持 **Interrupt/Resume**：

```
Agent → 遇到需审核的内容 → Interrupt(审批表单) → 暂停 → 人工审核 → Resume → 继续输出
```

---

## 四、知识库实施路线建议

```
Phase 1 ──  MVP 核心 RAG
  · 选一个文档源 (File Loader)
  · 选一个向量库 (Qdrant/Redis)
  · 选一个 Embedding (Ollama 本地)
  · 搭建基本 Graph：Retriever → ChatModel
  · 验证：回答质量是否满足基础需求

Phase 2 ── 增强
  · 添加文档分块策略优化
  · MultiQuery / ParentDoc 提升召回
  · 多路召回 + Reranker
  · 多源文档支持 (S3/Web/API)

Phase 3 ── 生产化
  · 多租户隔离
  · Callbacks 监控 + 告警
  · Interrupt 人工审核
  · 文档同步与版本管理
  · 单元/集成测试覆盖

Phase 4 ── 智能化
  · DeepAgent 复杂任务分解
  · Multi-Agent 不同领域知识库协作
  · GraphTool 将整个 RAG 作为工具暴露给 Agent
```

---

## 五、选型确认清单

> 请逐项勾选或填写，你的答案将决定后续代码结构和脚手架方案。

### 5.1 向量存储

- [ ] 已有 Elasticsearch（版本：\_\_\_\_）
- [ ] 已有 Milvus
- [ ] 现有 Qdrant
- [ ] 现有 Redis
- [x] 从头搭建，首选：elasticsearch
- [ ] 不确定，需要推荐

### 5.2 LLM 方案

- [ ] OpenAI API（GPT-4o / GPT-4o-mini）
- [ ] Claude API
- [ ] 火山引擎 Ark（Doubao 系列）
- [ ] 阿里云 DashScope（通义千问）
- [ ] Ollama 本地部署（模型：\_\_\_\_\_\_）
- [x] 其他：DeepSeek

### 5.3 部署环境

- [ ] 国内云
- [ ] 海外云
- [ ] 混合部署
- [ ] 完全本地 / 私有化
- [x] 无合规要求
- [ ] 数据不得出域

### 5.4 文档类型

- [x] PDF / Word / Excel 办公文档
- [x] 技术文档（Markdown / 网页）
- [ ] 数据库内容（MySQL / PostgreSQL 等）
- [x] 代码仓库 / 代码注释
- [ ] 多媒体附带文本
- [ ] 其他：\_\_\_\_\_\_\_\_\_\_

### 5.5 多租户

- [x] 需要按部门/租户隔离知识
- [ ] 外部客户也可访问
- [ ] 不需要，单租户即可
- [ ] 暂时不确定

### 5.6 起步规模与目标

- **文档数量级：** 10000 篇 / 1 GB
- **目标阶段：** [ ] PoC / [x] MVP / [ ] 直接上生产
- **时间预期：** 3 周出第一个可用版本
- **团队语言经验：** Go 经验 1 人，AI/RAG 经验 1 人

---

## 六、相关资料

| 资源 | 链接 |
|------|------|
| Eino 官方文档 | https://www.cloudwego.io/docs/eino/ |
| Eino GitHub | https://github.com/cloudwego/eino |
| Eino Ext (组件实现) | https://github.com/cloudwego/eino-ext |
| Eino 示例 | https://github.com/cloudwego/eino-examples |
| Eino 中文快速开始 | https://www.cloudwego.io/zh/docs/eino/quick_start/ |
