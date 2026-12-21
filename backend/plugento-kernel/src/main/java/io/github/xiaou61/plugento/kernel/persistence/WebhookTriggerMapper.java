package io.github.xiaou61.plugento.kernel.persistence;

import java.time.Instant;
import java.util.List;
import java.util.Optional;
import org.apache.ibatis.annotations.Delete;
import org.apache.ibatis.annotations.Insert;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Options;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

@Mapper
public interface WebhookTriggerMapper {

    @Select("""
            SELECT id, workspace_id, name, token_hash, token_prefix, session_id, prompt, enabled,
                   created_by, last_triggered_at, last_error, created_at, updated_at
            FROM webhook_triggers WHERE workspace_id = #{workspaceId} ORDER BY id DESC
            """)
    List<WebhookTriggerRow> listByWorkspace(@Param("workspaceId") long workspaceId);

    @Select("""
            SELECT id, workspace_id, name, token_hash, token_prefix, session_id, prompt, enabled,
                   created_by, last_triggered_at, last_error, created_at, updated_at
            FROM webhook_triggers WHERE id = #{id} AND workspace_id = #{workspaceId}
            """)
    Optional<WebhookTriggerRow> find(@Param("id") long id, @Param("workspaceId") long workspaceId);

    @Select("""
            SELECT id, workspace_id, name, token_hash, token_prefix, session_id, prompt, enabled,
                   created_by, last_triggered_at, last_error, created_at, updated_at
            FROM webhook_triggers WHERE token_hash = #{tokenHash}
            """)
    Optional<WebhookTriggerRow> findByTokenHash(@Param("tokenHash") String tokenHash);

    @Insert("""
            INSERT INTO webhook_triggers (workspace_id, name, token_hash, token_prefix, session_id, prompt,
                                          enabled, created_by, created_at, updated_at)
            VALUES (#{workspaceId}, #{name}, #{tokenHash}, #{tokenPrefix}, #{sessionId}, #{prompt},
                    #{enabled}, #{createdBy}, #{createdAt}, #{updatedAt})
            """)
    @Options(useGeneratedKeys = true, keyProperty = "id")
    int insert(WebhookTriggerRow row);

    @Update("""
            UPDATE webhook_triggers SET name = #{name}, session_id = #{sessionId}, prompt = #{prompt},
                   enabled = #{enabled}, updated_at = #{updatedAt}
            WHERE id = #{id} AND workspace_id = #{workspaceId}
            """)
    int update(WebhookTriggerRow row);

    @Update("""
            UPDATE webhook_triggers SET last_triggered_at = #{lastTriggeredAt}, last_error = #{lastError},
                   updated_at = #{updatedAt}
            WHERE id = #{id}
            """)
    int markTriggered(@Param("id") long id, @Param("lastTriggeredAt") Instant lastTriggeredAt,
            @Param("lastError") String lastError, @Param("updatedAt") Instant updatedAt);

    @Delete("DELETE FROM webhook_triggers WHERE id = #{id} AND workspace_id = #{workspaceId}")
    int delete(@Param("id") long id, @Param("workspaceId") long workspaceId);
}
