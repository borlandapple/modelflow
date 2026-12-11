-- 修正 0017：user_id 不能同时 NOT NULL 与 FK ON DELETE SET NULL（删用户会违约）。
-- owner 必填语义由服务层在创建时强制；删除用户时服务层先级联吊销其 key，
-- 遗留 key 行 user_id 置 NULL（revoked 状态本就不再可能通过校验）。
ALTER TABLE iam_api_keys ALTER COLUMN user_id DROP NOT NULL;
