---
name: collar-verify
description: 为改动选择验证范围，复现问题、验收实际用户流程或诊断 Collar 检查失败。仅修改规格时使用 collar-specs。
---

从项目入口和 collar.yaml 确认可用命令、版本及副作用。按[验证指南](../../../docs/runbook/testing.md)选择能证明结果的最小范围。环境异常时用 `collar doctor` 诊断，不重复已有的有效验证。

按用户预期检查真实入口和最终状态。复验原失败输入，涉及[高风险行为](../../../docs/runbook/reliability.md)时验证可能破坏关键保证的反例。清理自己创建的测试资源。

区分阶段通过、命令实际执行和业务结果。说明观察值、模拟依赖及未覆盖条件。环境受限时继续能独立完成的检查。
