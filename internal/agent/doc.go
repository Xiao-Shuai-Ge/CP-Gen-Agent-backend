// Package agent 预留 Eino 多 Agent 工作流编排（出题 / 审题 / 解题 / 验解 / 数据构造 / 评测）。
//
// 与仓库内文档对齐：
//   - 中断与恢复：参见仓库根目录 eino-doc/chapter_07_interrupt_resume.md
//   - 图与工具：eino-doc/chapter_08_graph_tool.md
//   - Agent / Runner：eino-doc/chapter_02_chatmodelagent_runner_agentevent.md
//
// 后续步骤建议：
//  1. 在 go.mod 中添加 cloudwego/eino 及与 eino-examples 一致的版本。
//  2. 在本包内实现 Graph 节点与边，将检查点状态写入 repository 层可序列化字段。
//  3. 代码执行一律通过 internal/sandbox.Sandbox，由工具节点调用。
//
// 首版 HTTP 层仅经 internal/service 驱动占位用例，不直接引用本包。
package agent
