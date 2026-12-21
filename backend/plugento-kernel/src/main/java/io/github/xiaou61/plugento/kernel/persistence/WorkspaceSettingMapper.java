package io.github.xiaou61.plugento.kernel.persistence;

import java.time.Instant;
import java.util.List;
import org.apache.ibatis.annotations.Insert;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;

/** 通用工作区设置读写（workspace_id=0 表示全局系统设置）。 */
@Mapper
public interface WorkspaceSettingMapper {

    @Select("""
            SELECT value_json FROM workspace_settings
            WHERE workspace_id = #{workspaceId} AND setting_key = #{settingKey}
            LIMIT 1
            """)
    List<String> findValue(@Param("workspaceId") long workspaceId, @Param("settingKey") String settingKey);

    @Insert("""
            INSERT INTO workspace_settings (workspace_id, setting_key, value_json, updated_at)
            VALUES (#{workspaceId}, #{settingKey}, #{valueJson}, #{updatedAt})
            ON DUPLICATE KEY UPDATE value_json = VALUES(value_json), updated_at = VALUES(updated_at)
            """)
    int upsert(@Param("workspaceId") long workspaceId,
            @Param("settingKey") String settingKey,
            @Param("valueJson") String valueJson,
            @Param("updatedAt") Instant updatedAt);
}
