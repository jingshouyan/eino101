# Eino101 — 企业知识库 MVP

基于 [CloudWeGo Eino](https://github.com/cloudwego/eino) 框架构建的企业知识库问答系统。

## 技术栈

| 组件 | 选型 |
|------|------|
| 编排框架 | Eino (compose.Graph) |
| LLM | DeepSeek (deepseek-chat) |
| Embedding | OpenAI (text-embedding-3-small) |
| 向量存储 | Elasticsearch 8.x |
| 多租户 | ES term filter (tenant_id) |

## 快速开始

### 1. 启动 Elasticsearch

```bash
docker compose up -d
```

验证：`curl http://localhost:9200`

### 2. 配置环境变量

```bash
export DEEPSEEK_API_KEY=sk-your-deepseek-key
export OPENAI_API_KEY=sk-your-openai-key
export ES_PASSWORD=  # 未启用安全认证可留空
```

或直接在 `config.yaml` 中填入（环境变量会自动展开）。

### 3. 导入知识文档

```bash
# 导入 docs/ 目录下的所有文档
go run cmd/ingest/main.go -dir ./my-knowledge-docs

# 带租户隔离导入
go run cmd/ingest/main.go -dir ./docs -tenant team-a
```

### 4. 启动问答服务

```bash
# HTTP 服务
go run cmd/server/main.go

# 或交互式 CLI
go run cmd/query/main.go

# 单次问答
go run cmd/query/main.go -query "公司报销流程是什么"
```

## 项目结构

```
├── cmd/
│   ├── ingest/          # 知识入库 CLI
│   ├── query/           # 问答 CLI (交互/单次)
│   └── server/          # HTTP API 服务
├── internal/
│   ├── config/          # 配置加载
│   ├── pipeline/        # 核心流水线 (Ingest + RAG)
│   ├── loader/          # 文档加载
│   └── tenant/          # 多租户工具
├── config.yaml          # 运行配置
├── docker-compose.yaml  # ES + Kibana
└── go.mod
```

## API 接口

### POST /api/query

```json
{
  "query": "今年公司的安全政策有哪些更新？",
  "tenant_id": "team-a"
}
```

响应：

```json
{
  "answer": "根据知识库文档，今年安全政策更新包括...",
  "sources": 3,
  "usage": {
    "prompt_tokens": 1245,
    "completion_tokens": 328,
    "total_tokens": 1573
  }
}
```

## 多租户

文档入库时通过 `-tenant` 参数指定租户，检索时同样传入 `tenant_id`，系统自动应用 ES filter 实现数据隔离。

## 实施路线

### Phase 1 — MVP (当前)
- [x] 文件加载 (Markdown/代码/文本)
- [x] ES 向量存储 + 检索
- [x] DeepSeek + OpenAI Embedding
- [x] 多租户隔离
- [x] HTTP API

### Phase 2 — 增强
- [ ] 文档分块策略优化
- [ ] MultiQuery / ParentDoc 召回
- [ ] PDF/Word 解析支持
- [ ] 重排序 (Reranker)

### Phase 3 — 生产化
- [ ] Callbacks 监控
- [ ] 文档同步与版本管理
- [ ] 人工审核 (Interrupt/Resume)

### Phase 4 — 智能化
- [ ] DeepAgent 任务分解
- [ ] Multi-Agent 跨知识库协作
