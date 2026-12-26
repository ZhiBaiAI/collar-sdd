# 功能规格

用 `sh scripts/collar-status.sh` 实时查看索引、在途事项与缺口，支持 `--json`。按业务域和功能名称建立目录。负责人按协作需要填写。历史归档放在 _archived 下。

## 已确认的需求

`sh scripts/collar-new.sh feature docs/specs/chat history` 创建语义目录和主规格。可加 `--with-tests`。填写目标、影响范围、验收标准与待确认问题，把状态从草稿改为已确认。每个验收项单独一行，使用唯一 AC-N 编号并注明验证路径。独立 tests.md 存在时，验收编号须与全部生效变更应用后的结果一致。

稳定迭代直接维护经确认的主规格。小改无需额外文档。只有并行修改同一部分或新旧规则并存才建立 PATCH。按需启用 proposal 供审阅、sunset 记录下线与回滚。

## 并行变更

1. 执行 `sh scripts/collar-new.sh patch docs/specs/chat/history retry`。明确覆盖范围和生效日期，主规格按命令提示单独一行引用它。状态由草稿改为实施中，实际验证后标记已验证。
2. 每个三级标题仅出现一次。ADDED 新增、MODIFIED 替换全文、REMOVED 说明删除理由、RENAMED 使用相邻的 FROM 和 TO。每项一行，可用普通列表或复选框，可给编号加反引号。新增编号和改名目标采用 AC-P001-1 形式，001 为当前变更号。空小节删除。不同生效变更不能同时修改同一验收项。
3. 执行 `sh scripts/collar-converge.sh <PATCH路径>` 预览。核实主规格正文并整理相关测试映射，再加 `--apply` 合并验收项、移除独立指针并标记已收敛。历史文件保留。合并不解释业务正文，也不自动变更测试结论。
