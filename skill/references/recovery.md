# 恢复

展示本次 backup_id、rollback 和 restore_file。用户要求回退时先核对客户端和项目目录，关闭对应客户端，使用 subqcl rollback --id <backup_id> 或本次离线恢复文件。不要覆盖手工修改，不删除被其他配置引用的凭据。回退只还原本机文件，不会恢复服务端已停用的密钥。CC Switch 由本人切回原供应商。
