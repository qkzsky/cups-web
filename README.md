# CUPS Web - 网页打印工具

一个轻量级的网页版打印工具，通过浏览器即可远程打印文件。基于 CUPS 打印服务，支持多种文件格式，无需用户认证，开箱即用。

## 功能特点

### 核心功能
- **远程打印**：通过网页上传文件进行打印
- **多格式支持**：
  - PDF 文档（直接打印）
  - 图片文件（JPG、PNG、GIF、BMP）自动转换为 PDF
  - Office 文档（docx、xlsx、pptx、doc、xls、ppt）通过 LibreOffice 转换为 PDF
  - 文本文件（txt、md）自动转换为 PDF

### 打印选项
- **单面/双面打印**：支持自动双面打印（需打印机支持）和手动双面打印
- **黑白/彩色打印**：可选择打印颜色模式
- **手动双面打印**：支持奇数页/偶数页分批打印，方便手动翻页

### 记录管理
- **打印记录**：查看历史打印任务
- **状态追踪**：实时查看打印任务状态
- **文件管理**：可下载已上传的打印文件
- **自动清理**：支持设置数据保留天数，自动清理过期记录

## 技术栈

- **后端**：Go + Gin
- **前端**：服务端渲染 HTML 模板
- **数据库**：SQLite
- **打印协议**：IPP (Internet Printing Protocol)

## 快速开始

### 前置要求

- Go 1.25+（用于编译）
- CUPS 打印服务
- LibreOffice（可选，用于 Office 文档转换）

### 编译运行

```bash
# 克隆项目
git clone https://github.com/qkzsky/cups-web.git
cd cups-web

# 编译
go build -o cups-web .

# 运行
./cups-web
```

### 环境变量

| 变量名 | 说明 | 默认值 |
|--------|------|--------|
| `LISTEN_ADDR` | Web 服务监听地址 | `:8080` |
| `DB_PATH` | SQLite 数据库文件路径 | `data/cups-web.db` |
| `UPLOAD_DIR` | 上传文件存储目录 | `uploads` |
| `CUPS_HOST` | CUPS 服务地址 | `localhost` |

## 使用说明

### 配置打印机

1. 访问 CUPS 管理界面：`http://localhost:631`
2. 使用管理员账号登录
3. 添加打印机并安装驱动

### 打印文件

1. 访问 Web 界面：`http://localhost:1180`
2. 选择打印机
3. 上传文件（支持 PDF、图片、Office 文档、文本文件）
4. 选择打印选项（单面/双面、黑白/彩色）
5. 点击打印

### 手动双面打印

对于不支持自动双面打印的打印机：

1. 选择「手动双面打印」
2. 先逆序打印偶数页
3. 将打印好的纸张放回纸盒
4. 再打印奇数页

### 打印记录

- 点击「打印记录」标签查看历史打印任务
- 可查看文件名、页数、状态、时间等信息
- 支持下载已上传的文件
- 可删除不需要的打印记录

## API 接口

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/printers` | 获取打印机列表 |
| POST | `/api/print` | 提交打印任务 |
| POST | `/api/convert` | 转换文件为 PDF |
| POST | `/api/estimate` | 估算文件页数 |
| GET | `/api/print-records` | 获取打印记录列表 |
| GET | `/api/print-records/:id/file` | 下载打印文件 |
| GET | `/api/print-records/:id/status` | 获取打印任务状态 |
| DELETE | `/api/print-records/:id` | 删除打印记录 |

## 注意事项

### 打印机驱动
- 确保在 CUPS 中正确配置打印机驱动
- 部分打印机可能需要手动安装驱动

### LibreOffice 转换
- Office 文档转换需要安装 LibreOffice
- 转换超时时间为 60 秒
- 复杂文档可能需要较长转换时间

### 数据清理
- 设置 `retention_days` 可自动清理过期数据
- 设置为 0 表示不自动清理

## 许可证

MIT License