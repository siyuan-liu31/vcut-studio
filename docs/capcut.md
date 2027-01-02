# 用 VCut 连接 CapCut 国际版

`vcut capcut` 使用 [CapCut 官方云服务](https://www.capcut.com/mcp/chatgpt)。原有 `vcut project`、`vcut ai`、`vcut export` 和 `vcut mcp` 仍走国内剪映。两个账号和工程 ID 分开使用。云端接口不能遍历本机 CapCut 草稿目录或控制桌面导出窗口。

## 按需安装

只用 CapCut 时，安装 VCut 可执行文件即可。要给 Codex 增加操作指引，用 `vcut update --only skill --apply`，无需安装剪映连接器或注册额外 MCP。只用国内剪映时沿用原命令，无需登录 CapCut。通过 CLI 使用两者时，按任务选择一条命令，遇到错误时不自动切换。常规检查用 doctor，需要特定工具参数时查单个 schema，避免把整个目录放进对话。

## 连接和检查

```sh
vcut capcut doctor
vcut capcut tools
vcut capcut schema push_stdraft_snapshot
vcut capcut login
vcut capcut profile
```

前三条请求公开服务目录。工具数量以服务器返回为准。doctor 的 credentialsPresent 只表示本机有授权文件。login 打开浏览器，请在五分钟内完成 OAuth 授权。profile 读取账号，用来确认连接。授权信息保存在系统用户配置目录下的 vcut/capcut/oauth.json，采用私有文件权限，未使用系统钥匙串。不要分享或提交这个文件。过期后按需刷新。`vcut capcut logout` 只删除本机 VCut 凭据，不会退出其他客户端或撤销服务端授权。

## 从本地素材开始粗剪

```sh
vcut capcut upload-setup
vcut capcut upload-setup --execute
vcut deps capcut-upload
vcut capcut upload clip.mp4 photo.png
```

upload-setup 加 --execute 后从 CapCut 官方插件包提取并校验固定版本的上传脚本，只安装这一个文件。上传需要 Node.js 18+，其他 CapCut 命令不依赖 Node。upload 默认仅做本地文件检查。核对文件名、大小、账号及传送授权后，在原上传命令末尾添加 --execute。授权凭据通过内存管道交接。多文件上传如有部分失败，先检查各项结果，避免重传成功的文件。

把上传结果中视频或音频的 vid、图片的 uri 填到对应 resource_id，使用唯一原始文件名。将以下结构保存为 edit.json，替换示例占位值。

```json
{
  "query": "剪成 15 秒的竖屏预告，保留开场对白",
  "assets": [
    {"file_name":"clip.mp4","resource_id":"VIDEO_ID"},
    {"file_name":"photo.png","resource_id":"IMAGE_URI"}
  ]
}
```

```sh
vcut capcut edit --args @edit.json --project trailer-01
vcut capcut edit status SESSION_ID 0 --project trailer-01
```

第一条仅展示参数。核对后添加 --execute 发起粗剪。第二条用实际回执中的会话 ID 查询一次进度，后续用 next_event_id 替换 0。出现方案选择、订阅或积分确认时先交给用户决定。保持 project ID 不变，区分粗剪会话、草稿会话和渲染任务。

## 云草稿和渲染

```sh
vcut capcut draft start
vcut capcut draft push draft.json --new
vcut capcut draft get SESSION_ID
vcut capcut draft check SESSION_ID PACKAGE_ID
vcut capcut draft push draft.json --session SESSION_ID --base PACKAGE_ID
vcut capcut render draft.json --request-id trailer-01-v2
vcut capcut render status TASK_ID
```

start、push 和 render 提交前都要加 --execute。首次保存可用 --new 创建草稿，如已有空会话则加 --session SESSION_ID。更新前获取最新快照，保留原会话和版本号。若 check 表示云端有变化，重新获取并合并修改。push 和 render 读取完整的 STDraft JSON 对象，不能直接使用剪映本地草稿、接口返回的整个外层对象或增量补丁。预检默认以字节数和 SHA-256 摘要代替 stdraft_json 正文，需要展开时加 --raw。获取云草稿时可将命令输出重定向到新的私有文件，避免整条时间线进入对话。预检只验证文件是非空 JSON 对象及命令参数，内容有效性由服务端判断。渲染查询返回官方回执，不会自动下载视频。

## 其他官方工具

先用 `vcut capcut schema 工具名` 查询最新参数。通用调用 `vcut capcut call 工具名 --args @args.json` 按原样传参，也接受 JSON 字符串或 - 从标准输入读取。即使是查询工具，通用调用也需要 --execute 才会发送。上传授权工具仅由 upload 调用。部分交互卡片需要官方客户端完成。超时或响应不明确时先核对原任务，不重复提交。预检和回执可能包含工程内容、素材地址和账号信息，不应放进公开日志。
