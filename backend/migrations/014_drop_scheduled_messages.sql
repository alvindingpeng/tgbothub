-- 014_drop_scheduled_messages.sql — 下线已停用的旧表
-- 背景: 定时消息/提醒的实时存储已统一迁移到 command_instances（迁移 012 回填并接管）。
-- 经全仓 grep 确认：代码已无任何对 scheduled_messages 表的 live 读写（仅注释/迁移历史/配额键 max_scheduled_messages）。
-- 执行前已在预发环境演练，并对本表做了 pg_dump 备份。

-- 备份留在运维归档；确认 command_instances 功能正常后可删除备份。
DROP TABLE IF EXISTS scheduled_messages;
