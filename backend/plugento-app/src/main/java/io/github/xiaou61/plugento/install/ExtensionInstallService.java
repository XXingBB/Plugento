package io.github.xiaou61.plugento.install;

import io.github.xiaou61.plugento.common.util.AuditChanges;
import io.github.xiaou61.plugento.common.util.Json;
import io.github.xiaou61.plugento.builtin.mcp.McpToolProvider;
import io.github.xiaou61.plugento.builtin.mcp.StdioMcpHost;
import io.github.xiaou61.plugento.kernel.api.admin.ExtensionInstallApi;
import io.github.xiaou61.plugento.kernel.api.admin.ExtensionVersionView;
import io.github.xiaou61.plugento.kernel.api.admin.ExtensionView;
import io.github.xiaou61.plugento.kernel.api.chat.NotFoundException;
import io.github.xiaou61.plugento.kernel.api.extension.ExtensionConfigProvider;
import io.github.xiaou61.plugento.kernel.api.extension.ExtensionKind;
import io.github.xiaou61.plugento.kernel.api.extension.ExtensionManifest;
import io.github.xiaou61.plugento.kernel.api.extension.TrustLevel;
import io.github.xiaou61.plugento.kernel.api.mcp.McpGatewayClient;
import io.github.xiaou61.plugento.kernel.api.mcp.McpServerSpec;
import io.github.xiaou61.plugento.kernel.api.mcp.McpToolDefinition;
import io.github.xiaou61.plugento.kernel.extension.ExtensionManager;
import io.github.xiaou61.plugento.kernel.tool.GatewayMcpToolProvider;
import io.github.xiaou61.plugento.kernel.persistence.ExtensionConfigMapper;
import io.github.xiaou61.plugento.kernel.persistence.ExtensionInstallVersionMapper;
import io.github.xiaou61.plugento.kernel.persistence.ExtensionInstallVersionRow;
import io.github.xiaou61.plugento.kernel.persistence.ExtensionInstallationMapper;
import io.github.xiaou61.plugento.kernel.persistence.ExtensionInstallationRow;
import io.github.xiaou61.plugento.kernel.tool.ToolRegistry;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import java.time.Instant;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.stream.Collectors;
import java.util.zip.ZipEntry;
import java.util.zip.ZipInputStream;
import java.util.zip.ZipOutputStream;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;

/** 管理端 zip 安装：安全解压到 extensions.install-dir/<id>/，登记扩展并注册工具提供者。 */
@Service
public class ExtensionInstallService implements ExtensionInstallApi {

    private static final Logger log = LoggerFactory.getLogger(ExtensionInstallService.class);
    private static final long MAX_ZIP_SIZE = 20L * 1024 * 1024;

    private final ExtensionManager extensionManager;
    private final ExtensionInstallationMapper installationMapper;
    private final ExtensionInstallVersionMapper versionMapper;
    private final ExtensionConfigMapper configMapper;
    private final ToolRegistry toolRegistry;
    private final StdioMcpHost mcpHost;
    private final ExtensionConfigProvider extensionConfigProvider;
    private final ObjectProvider<McpGatewayClient> mcpGatewayClientProvider;
    private final Path artifactsRoot;

    public ExtensionInstallService(ExtensionManager extensionManager,
            ExtensionInstallationMapper installationMapper,
            ExtensionInstallVersionMapper versionMapper,
            ExtensionConfigMapper configMapper,
            ToolRegistry toolRegistry,
            StdioMcpHost mcpHost,
            ExtensionConfigProvider extensionConfigProvider,
            ObjectProvider<McpGatewayClient> mcpGatewayClientProvider,
            @Value("${plugento.files.artifacts-dir:data/artifacts}") String artifactsDir) {
        this.extensionManager = extensionManager;
        this.installationMapper = installationMapper;
        this.versionMapper = versionMapper;
        this.configMapper = configMapper;
        this.toolRegistry = toolRegistry;
        this.mcpHost = mcpHost;
        this.extensionConfigProvider = extensionConfigProvider;
        this.mcpGatewayClientProvider = mcpGatewayClientProvider;
        this.artifactsRoot = Path.of(artifactsDir).toAbsolutePath().normalize();
    }

    @Override
    @org.springframework.transaction.annotation.Transactional
    public ExtensionView installZip(long workspaceId, String fileName, byte[] zipBytes) {
        if (zipBytes == null || zipBytes.length == 0) {
            throw new IllegalArgumentException("zip 文件为空");
        }
        if (zipBytes.length > MAX_ZIP_SIZE) {
            throw new IllegalArgumentException("zip 文件超过 20MB 上限");
        }
        if (fileName == null || !fileName.toLowerCase().endsWith(".zip")) {
            throw new IllegalArgumentException("只接受 .zip 插件包");
        }
        Path temp = null;
        try {
            temp = Files.createTempDirectory("plugento-ext-");
            unzipSafely(zipBytes, temp);
            Path pluginRoot = temp;
            if (!Files.isRegularFile(pluginRoot.resolve("plugin.json"))) {
                try (var dirs = Files.list(temp)) {
                    pluginRoot = dirs.filter(Files::isDirectory)
                            .filter(dir -> Files.isRegularFile(dir.resolve("plugin.json")))
                            .findFirst()
                            .orElseThrow(() -> new IllegalArgumentException("zip 根目录缺少 plugin.json"));
                }
            }
            ExtensionManager.LoadedPlugin candidate = extensionManager.loadPluginDirectory(pluginRoot);
            validateGatewayPlugin(candidate, workspaceId);
            String extensionId = candidate.manifest().id();
            String version = candidate.manifest().version();
            Path installRoot = Path.of(extensionManager.installDir()).toAbsolutePath().normalize();
            Path target = installRoot.resolve(extensionId).normalize();
            ExtensionInstallationRow row = installationMapper.find(workspaceId, extensionId).orElse(null);
            String previousVersion = row == null ? null : row.version;
            if (row == null) {
                row = new ExtensionInstallationRow();
                row.workspaceId = workspaceId;
                row.extensionId = extensionId;
                row.kind = candidate.manifest().kind().name();
                row.version = version;
                row.trustLevel = candidate.trustLevel().name().toLowerCase();
                row.enabled = true;
                row.runtimeState = "READY";
                row.createdAt = Instant.now();
                row.updatedAt = row.createdAt;
                installationMapper.insert(row);
            }
            // 先把新包归档为独立版本目录，再覆盖运行目录，保证回滚时旧版本仍可恢复
            Path archiveDir = installRoot.resolve(".versions").resolve(extensionId)
                    .resolve(safeVersion(version) + "-" + System.currentTimeMillis()).normalize();
            if (!archiveDir.startsWith(installRoot.resolve(".versions").normalize())) {
                throw new IllegalArgumentException("非法扩展版本目录");
            }
            copyDirectory(pluginRoot, archiveDir);
            String manifestJson = Files.readString(pluginRoot.resolve("plugin.json"), java.nio.charset.StandardCharsets.UTF_8);

            if (Files.exists(target)) {
                deleteRecursively(target);
            }
            copyDirectory(pluginRoot, target);
            ExtensionManager.LoadedPlugin plugin = extensionManager.loadPluginDirectory(target);
            registerToolProvider(plugin);
            Instant now = Instant.now();
            installationMapper.updateVersionAndState(row.id, version, plugin.manifest().kind().name(),
                    plugin.trustLevel().name().toLowerCase(), "READY", null, now);
            versionMapper.clearActive(row.id);
            ExtensionInstallVersionRow versionRow = new ExtensionInstallVersionRow();
            versionRow.installationId = row.id;
            versionRow.version = version;
            versionRow.manifestJson = manifestJson;
            versionRow.packagePath = archiveDir.toString();
            versionRow.active = true;
            versionRow.installedAt = now;
            versionMapper.insert(versionRow);
            Map<String, Object> before = new LinkedHashMap<>();
            before.put("extensionId", extensionId);
            before.put("version", previousVersion);
            Map<String, Object> after = new LinkedHashMap<>();
            after.put("extensionId", extensionId);
            after.put("version", version);
            AuditChanges.record("version", before, after);
            return new ExtensionView(extensionId, plugin.manifest().name(), version,
                    plugin.manifest().kind(), plugin.manifest().description(), plugin.trustLevel(),
                    true, "READY", false, plugin.mcp() == null ? null : plugin.mcp().serverRef(), true);
        } catch (IOException e) {
            throw new IllegalStateException("安装插件失败：" + e.getMessage(), e);
        } finally {
            if (temp != null) {
                deleteRecursively(temp);
            }
        }
    }

    @Override
    public List<ExtensionVersionView> listVersions(long workspaceId, String extensionId) {
        ExtensionInstallationRow row = installationMapper.find(workspaceId, extensionId)
                .orElseThrow(() -> new NotFoundException("扩展尚未安装：" + extensionId));
        return versionMapper.listByInstallation(row.id).stream()
                .map(version -> new ExtensionVersionView(
                        version.id,
                        version.version,
                        Boolean.TRUE.equals(version.active),
                        version.manifestJson,
                        version.packagePath,
                        version.installedAt))
                .toList();
    }

    @Override
    @org.springframework.transaction.annotation.Transactional
    public ExtensionView rollback(long workspaceId, String extensionId, String version) {
        ExtensionInstallationRow row = installationMapper.find(workspaceId, extensionId)
                .orElseThrow(() -> new NotFoundException("扩展尚未安装：" + extensionId));
        ExtensionInstallVersionRow versionRow = versionMapper.findByVersion(row.id, version)
                .orElseThrow(() -> new NotFoundException("扩展版本不存在：" + version));
        Path installRoot = Path.of(extensionManager.installDir()).toAbsolutePath().normalize();
        Path packageDir = Path.of(versionRow.packagePath).toAbsolutePath().normalize();
        Path versionsRoot = installRoot.resolve(".versions").normalize();
        if (!packageDir.startsWith(versionsRoot) || !Files.isRegularFile(packageDir.resolve("plugin.json"))) {
            throw new IllegalArgumentException("扩展版本包已不存在：" + version);
        }
        ExtensionManager.LoadedPlugin candidate = extensionManager.loadPluginDirectory(packageDir);
        if (!extensionId.equals(candidate.manifest().id())) {
            throw new IllegalArgumentException("扩展版本包与目标扩展不一致");
        }
        validateGatewayPlugin(candidate, workspaceId);
        Path target = installRoot.resolve(extensionId).normalize();
        if (Files.exists(target)) {
            deleteRecursively(target);
        }
        try {
            copyDirectory(packageDir, target);
        } catch (IOException e) {
            throw new IllegalStateException("回滚扩展失败：" + e.getMessage(), e);
        }
        ExtensionManager.LoadedPlugin plugin = extensionManager.loadPluginDirectory(target);
        registerToolProvider(plugin);
        Instant now = Instant.now();
        installationMapper.updateVersionAndState(row.id, plugin.manifest().version(),
                plugin.manifest().kind().name(), plugin.trustLevel().name().toLowerCase(),
                "READY", null, now);
        versionMapper.clearActive(row.id);
        versionMapper.activate(versionRow.id);
        Map<String, Object> before = new LinkedHashMap<>();
        before.put("extensionId", extensionId);
        before.put("version", row.version);
        Map<String, Object> after = new LinkedHashMap<>();
        after.put("extensionId", extensionId);
        after.put("version", plugin.manifest().version());
        AuditChanges.record("version", before, after);
        return new ExtensionView(extensionId, plugin.manifest().name(), plugin.manifest().version(),
                plugin.manifest().kind(), plugin.manifest().description(), plugin.trustLevel(),
                row.enabled == null || row.enabled, "READY", false,
                plugin.mcp() == null ? null : plugin.mcp().serverRef(), true);
    }

    @Override
    @org.springframework.transaction.annotation.Transactional
    public void uninstall(long workspaceId, String extensionId) {
        if (extensionManager.find(extensionId).isEmpty()) {
            throw new NotFoundException("扩展不存在：" + extensionId);
        }
        if (extensionManager.isBuiltin(extensionId)) {
            throw new IllegalArgumentException("内置扩展不支持卸载");
        }
        ExtensionManager.LoadedPlugin loaded = extensionManager.loadedPlugin(extensionId)
                .orElseThrow(() -> new NotFoundException("扩展不存在：" + extensionId));
        if (!extensionManager.isInstalled(extensionId)) {
            throw new IllegalArgumentException("目录加载的插件不支持卸载：" + extensionId);
        }
        // 扩展运行态与安装目录是进程级共享的：若其他 workspace 仍有安装记录，先拒绝卸载；
        // 否则会删掉其他 workspace 的配置/版本并把它全局下线。
        List<ExtensionInstallationRow> rows = installationMapper.listByExtensionId(extensionId);
        for (ExtensionInstallationRow row : rows) {
            if (row.workspaceId != null && row.workspaceId != workspaceId) {
                throw new IllegalArgumentException("其他工作区仍安装该扩展，无法卸载：" + extensionId);
            }
        }
        for (ExtensionInstallationRow row : rows) {
            configMapper.deleteByInstallation(row.id);
            versionMapper.deleteByInstallation(row.id);
            installationMapper.deleteById(row.id);
        }
        toolRegistry.unregister(extensionId);
        ExtensionManager.LoadedPlugin restoredDirectoryPlugin = extensionManager.unregisterPlugin(extensionId);
        Path installRoot = Path.of(extensionManager.installDir()).toAbsolutePath().normalize();
        deleteRecursively(installRoot.resolve(extensionId).normalize());
        deleteRecursively(installRoot.resolve(".versions").resolve(extensionId).normalize());
        if (restoredDirectoryPlugin != null) {
            // 同 id 的目录扫描插件在安装时被安装目录副本覆盖，卸载后恢复它的工具提供者
            try {
                registerToolProvider(restoredDirectoryPlugin);
            } catch (RuntimeException e) {
                // 网关客户端未启用时启动路径也跳过注册；不能让它回滚已完成的卸载事务
                log.warn("恢复目录插件工具提供者失败（下次启动会重新加载）：{}", e.getMessage());
            }
        }
        Map<String, Object> before = new LinkedHashMap<>();
        before.put("extensionId", extensionId);
        before.put("version", loaded.manifest().version());
        AuditChanges.record(before, null);
    }

    @Override
    @org.springframework.transaction.annotation.Transactional
    public ExtensionView installGatewayPlugin(long workspaceId, GatewayPluginInstallRequest request) {
        if (request == null || request.id() == null || request.id().isBlank()) {
            throw new IllegalArgumentException("插件 id 不能为空");
        }
        String id = request.id().trim();
        if (!id.matches("^[a-z0-9][a-z0-9-]*$") || id.length() > 64) {
            throw new IllegalArgumentException("插件 id 仅支持小写字母、数字和连字符");
        }
        if (request.name() == null || request.name().isBlank()) {
            throw new IllegalArgumentException("插件名称不能为空");
        }
        if (request.serverRef() == null || request.serverRef().isBlank()) {
            throw new IllegalArgumentException("请选择 MCP Server");
        }
        String trustLevel = request.trustLevel() == null || request.trustLevel().isBlank()
                ? "community" : request.trustLevel().trim().toLowerCase();
        if (!List.of("community", "verified").contains(trustLevel)) {
            throw new IllegalArgumentException("网关插件可信等级仅支持 community 或 verified");
        }
        if (extensionManager.find(id).isPresent()) {
            throw new IllegalArgumentException("插件 id 已存在：" + id);
        }
        Map<String, Object> mcp = new LinkedHashMap<>();
        mcp.put("transport", "gateway");
        mcp.put("serverRef", request.serverRef().trim());
        if (request.tools().isEmpty()) {
            mcp.put("tools", "*");
        } else {
            mcp.put("tools", request.tools());
        }
        Map<String, Object> manifest = new LinkedHashMap<>();
        manifest.put("apiVersion", "plugento/v1");
        manifest.put("id", id);
        manifest.put("name", request.name().trim());
        manifest.put("version", "0.1.0");
        manifest.put("kind", "tool-plugin");
        manifest.put("description", request.description() == null ? "" : request.description().trim());
        manifest.put("trustLevel", trustLevel);
        manifest.put("mcp", mcp);
        manifest.put("skills", List.of());
        try {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            try (ZipOutputStream zip = new ZipOutputStream(out)) {
                zip.putNextEntry(new ZipEntry("plugin.json"));
                zip.write(Json.stringify(manifest).getBytes(java.nio.charset.StandardCharsets.UTF_8));
                zip.closeEntry();
            }
            return installZip(workspaceId, id + ".zip", out.toByteArray());
        } catch (IOException e) {
            throw new IllegalStateException("生成网关插件包失败：" + e.getMessage(), e);
        }
    }

    /** 安装/回滚网关插件前经网关校验 serverRef 存在且白名单工具齐全；失败则不落安装记录。 */
    private void validateGatewayPlugin(ExtensionManager.LoadedPlugin plugin, long workspaceId) {
        if (plugin.mcp() == null) {
            return;
        }
        McpGatewayClient client = mcpGatewayClientProvider.getIfAvailable();
        if (client == null) {
            throw new IllegalArgumentException("MCP 网关未启用，无法安装网关插件：" + plugin.manifest().id());
        }
        List<McpToolDefinition> tools;
        try {
            tools = client.listTools(plugin.mcp().serverRef(), workspaceId);
        } catch (RuntimeException e) {
            throw new IllegalArgumentException("校验 MCP Server 失败（" + plugin.mcp().serverRef() + "）："
                    + e.getMessage());
        }
        if (!plugin.mcp().tools().isEmpty()) {
            Set<String> available = tools.stream().map(McpToolDefinition::name).collect(Collectors.toSet());
            List<String> missing = plugin.mcp().tools().stream()
                    .filter(tool -> !available.contains(tool))
                    .toList();
            if (!missing.isEmpty()) {
                throw new IllegalArgumentException("MCP Server " + plugin.mcp().serverRef()
                        + " 缺少插件声明的工具：" + String.join(", ", missing));
            }
        }
    }

    private void registerToolProvider(ExtensionManager.LoadedPlugin plugin) {
        if (plugin.manifest().kind() != ExtensionKind.TOOL_PLUGIN) {
            return;
        }
        if (plugin.mcp() != null) {
            McpGatewayClient client = mcpGatewayClientProvider.getIfAvailable();
            if (client == null) {
                throw new IllegalStateException("MCP 网关未启用，无法注册网关插件工具：" + plugin.manifest().id());
            }
            toolRegistry.register(plugin.manifest().id(), plugin.trustLevel(),
                    new GatewayMcpToolProvider(client, plugin.manifest().id(),
                            plugin.mcp().serverRef(), plugin.mcp().tools()));
            return;
        }
        if (plugin.runtime() == null) {
            return;
        }
        ExtensionManager.PluginRuntime runtime = plugin.runtime();
        String command = runtime.command().get(0);
        var args = runtime.command().size() > 1
                ? runtime.command().subList(1, runtime.command().size())
                : java.util.List.<String>of();
        String cwd = plugin.directory().resolve(runtime.cwd()).normalize().toString();
        Map<String, String> env = new LinkedHashMap<>();
        env.put("PLUGENTO_ARTIFACT_DIR", artifactsRoot.toString());
        toolRegistry.register(plugin.manifest().id(), plugin.trustLevel(),
                new McpToolProvider(mcpHost,
                        new McpServerSpec(plugin.manifest().id(), command, args, cwd, env, runtime.timeoutSeconds()),
                        plugin.manifest().id(), extensionConfigProvider));
    }

    private static String safeVersion(String version) {
        String cleaned = version == null ? "unknown" : version.replaceAll("[^A-Za-z0-9._-]", "_");
        return cleaned.length() > 40 ? cleaned.substring(0, 40) : cleaned;
    }

    private static void unzipSafely(byte[] zipBytes, Path targetDir) throws IOException {
        try (ZipInputStream zip = new ZipInputStream(new ByteArrayInputStream(zipBytes))) {
            ZipEntry entry;
            while ((entry = zip.getNextEntry()) != null) {
                Path dest = targetDir.resolve(entry.getName()).normalize();
                if (!dest.startsWith(targetDir)) {
                    throw new IllegalArgumentException("zip 包含非法路径：" + entry.getName());
                }
                if (entry.isDirectory()) {
                    Files.createDirectories(dest);
                } else {
                    Files.createDirectories(dest.getParent());
                    Files.copy(zip, dest, StandardCopyOption.REPLACE_EXISTING);
                }
            }
        }
    }

    private static void copyDirectory(Path source, Path target) throws IOException {
        try (var walk = Files.walk(source)) {
            for (Path path : walk.toList()) {
                Path dest = target.resolve(source.relativize(path).toString());
                if (Files.isDirectory(path)) {
                    Files.createDirectories(dest);
                } else {
                    Files.createDirectories(dest.getParent());
                    Files.copy(path, dest, StandardCopyOption.REPLACE_EXISTING);
                }
            }
        }
    }

    private static void deleteRecursively(Path path) {
        if (!Files.exists(path)) {
            return;
        }
        try (var walk = Files.walk(path)) {
            walk.sorted(Comparator.reverseOrder()).forEach(p -> {
                try {
                    Files.deleteIfExists(p);
                } catch (IOException e) {
                    log.warn("清理扩展目录失败：{}（{}）", p, e.getMessage());
                }
            });
        } catch (IOException e) {
            log.warn("清理扩展目录失败：{}（{}）", path, e.getMessage());
        }
    }
}
