package io.github.xiaou61.plugento.web;

import io.github.xiaou61.plugento.account.api.AuthenticatedUser;
import io.github.xiaou61.plugento.kernel.api.admin.ScheduledTaskApi;
import io.github.xiaou61.plugento.kernel.api.common.PageQuery;
import io.github.xiaou61.plugento.kernel.api.common.PageResult;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/v1/admin/scheduled-tasks")
public class ScheduledTaskController {

    private final ScheduledTaskApi scheduledTaskApi;

    public ScheduledTaskController(ScheduledTaskApi scheduledTaskApi) {
        this.scheduledTaskApi = scheduledTaskApi;
    }

    @GetMapping
    public PageResult<ScheduledTaskApi.ScheduledTaskView> list(
            @RequestAttribute(AuthFilter.PRINCIPAL_ATTRIBUTE) AuthenticatedUser user,
            @RequestParam(defaultValue = "1") int page,
            @RequestParam(defaultValue = "10") int size) {
        return scheduledTaskApi.list(user.workspaceId(), new PageQuery(page, size));
    }

    @AuditAction(action = "scheduled-task.create", description = "新建定时触发器", targetType = "scheduled-task")
    @PostMapping
    public ScheduledTaskApi.ScheduledTaskView create(
            @RequestAttribute(AuthFilter.PRINCIPAL_ATTRIBUTE) AuthenticatedUser user,
            @RequestBody ScheduledTaskApi.ScheduledTaskInput input) {
        return scheduledTaskApi.create(user.workspaceId(), user.userId(), input);
    }

    @AuditAction(action = "scheduled-task.update", description = "修改定时触发器", targetType = "scheduled-task")
    @PatchMapping("/{id}")
    public ScheduledTaskApi.ScheduledTaskView update(
            @RequestAttribute(AuthFilter.PRINCIPAL_ATTRIBUTE) AuthenticatedUser user,
            @PathVariable long id,
            @RequestBody ScheduledTaskApi.ScheduledTaskInput input) {
        return scheduledTaskApi.update(user.workspaceId(), id, input);
    }

    @AuditAction(action = "scheduled-task.delete", description = "删除定时触发器", targetType = "scheduled-task")
    @DeleteMapping("/{id}")
    public ResponseEntity<Void> delete(
            @RequestAttribute(AuthFilter.PRINCIPAL_ATTRIBUTE) AuthenticatedUser user,
            @PathVariable long id) {
        scheduledTaskApi.delete(user.workspaceId(), id);
        return ResponseEntity.noContent().build();
    }
}
