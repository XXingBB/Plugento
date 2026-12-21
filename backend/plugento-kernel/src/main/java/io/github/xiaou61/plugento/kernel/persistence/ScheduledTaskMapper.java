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
public interface ScheduledTaskMapper {

    @Select("""
            SELECT id, workspace_id, session_id, name, cron_expression, prompt, enabled,
                   created_by, last_run_at, last_error, created_at, updated_at
            FROM scheduled_tasks WHERE workspace_id = #{workspaceId} ORDER BY id DESC
            """)
    List<ScheduledTaskRow> listByWorkspace(@Param("workspaceId") long workspaceId);

    @Select("""
            SELECT id, workspace_id, session_id, name, cron_expression, prompt, enabled,
                   created_by, last_run_at, last_error, created_at, updated_at
            FROM scheduled_tasks WHERE enabled = 1 ORDER BY id ASC
            """)
    List<ScheduledTaskRow> listEnabled();

    @Select("""
            SELECT id, workspace_id, session_id, name, cron_expression, prompt, enabled,
                   created_by, last_run_at, last_error, created_at, updated_at
            FROM scheduled_tasks WHERE id = #{id} AND workspace_id = #{workspaceId}
            """)
    Optional<ScheduledTaskRow> find(@Param("id") long id, @Param("workspaceId") long workspaceId);

    @Insert("""
            INSERT INTO scheduled_tasks (workspace_id, session_id, name, cron_expression, prompt, enabled,
                                         created_by, created_at, updated_at)
            VALUES (#{workspaceId}, #{sessionId}, #{name}, #{cronExpression}, #{prompt}, #{enabled},
                    #{createdBy}, #{createdAt}, #{updatedAt})
            """)
    @Options(useGeneratedKeys = true, keyProperty = "id")
    int insert(ScheduledTaskRow row);

    @Update("""
            UPDATE scheduled_tasks SET name = #{name}, session_id = #{sessionId}, cron_expression = #{cronExpression},
                   prompt = #{prompt}, enabled = #{enabled}, updated_at = #{updatedAt}
            WHERE id = #{id} AND workspace_id = #{workspaceId}
            """)
    int update(ScheduledTaskRow row);

    /** 原子 claim：只有把 last_run_at 从 expected 改成 now 成功的一条（多副本只有一个）才可执行。 */
    @Update("""
            UPDATE scheduled_tasks SET last_run_at = #{lastRunAt}, last_error = NULL, updated_at = #{updatedAt}
            WHERE id = #{id} AND enabled = 1 AND last_run_at <=> #{expectedLastRunAt}
            """)
    int claimRun(@Param("id") long id, @Param("expectedLastRunAt") Instant expectedLastRunAt,
            @Param("lastRunAt") Instant lastRunAt, @Param("updatedAt") Instant updatedAt);

    @Update("UPDATE scheduled_tasks SET last_error = #{lastError}, updated_at = #{updatedAt} WHERE id = #{id}")
    int setLastError(@Param("id") long id, @Param("lastError") String lastError,
            @Param("updatedAt") Instant updatedAt);

    @Delete("DELETE FROM scheduled_tasks WHERE id = #{id} AND workspace_id = #{workspaceId}")
    int delete(@Param("id") long id, @Param("workspaceId") long workspaceId);
}
