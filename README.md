go-tiny-claw/
├── cmd/
│   └── claw/
│       └── main.go          # 【修改】接入真实的 Registry 和 read_file 工具
├── internal/
│   ├── engine/              # 【核心引擎层】
│   │   └── loop.go          # 本讲核心：Main Loop 逻辑
│   ├── provider/            # 【模型适配层】
│   │   └── interface.go     # LLM Provider 接口定义
│   ├── schema/              # 【公共数据结构】
│   │   └── message.go       # 统一的消息与工具调用类型定义
│   └── tools/               # 【工具与执行层】
│       ├── registry.go      # 工具注册与分发接口
│       ├── read_file.go     # 【新增】真实的 read_file 工具实现
│       ├── write_file.go    # 【新增】写入文件工具
│       └── bash.go          # 【新增】执行命令工具：YOLO 哲学的核心
├── go.mod
└── README.md
