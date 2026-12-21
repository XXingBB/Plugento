package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/xiaou61/plugento/mcp-gateway/internal/domain"
)

type rawArtifact struct {
	File        string `json:"file"`
	Name        string `json:"name"`
	ContentType string `json:"contentType"`
	DataBase64  string `json:"dataBase64"`
}

type structuredArtifacts struct {
	Artifacts []rawArtifact `json:"artifacts"`
}

// uploadArtifacts 解析 structuredContent.artifacts，收集文件内容并通过上传回调提交给 Plugento。
// 返回上传后的引用列表与改写 artifacts 字段后的 structuredContent；无产物时返回 (nil, raw, nil)。
func (g *Gateway) uploadArtifacts(ctx context.Context, server domain.Server, req callRequest,
	structured json.RawMessage) ([]artifactRef, json.RawMessage, error) {
	var payload structuredArtifacts
	if err := json.Unmarshal(structured, &payload); err != nil || len(payload.Artifacts) == 0 {
		return nil, structured, nil
	}
	if strings.TrimSpace(g.cfg.CallbackURL) == "" {
		return nil, nil, fmt.Errorf("产物上传回调未配置（PLUGENTO_MCP_GATEWAY_CALLBACK_URL）")
	}
	maxBytes := int64(g.cfg.MaxArtifactMB) << 20
	if maxBytes <= 0 {
		maxBytes = 20 << 20
	}
	refs := make([]artifactRef, 0, len(payload.Artifacts))
	for _, artifact := range payload.Artifacts {
		rawBytes, name, contentType, filePath, err := g.loadArtifactBytes(server, artifact, maxBytes)
		if err != nil {
			return nil, nil, err
		}
		ref, err := g.callbackUpload(ctx, server, req, name, contentType, rawBytes)
		if err != nil {
			return nil, nil, err
		}
		if filePath != "" {
			_ = os.Remove(filePath)
		}
		refs = append(refs, ref)
	}
	rewritten := rewriteArtifacts(structured, refs)
	return refs, rewritten, nil
}

func (g *Gateway) loadArtifactBytes(server domain.Server, artifact rawArtifact, maxBytes int64) ([]byte, string, string, string, error) {
	name := strings.TrimSpace(artifact.Name)
	contentType := strings.TrimSpace(artifact.ContentType)
	file := strings.TrimSpace(artifact.File)
	if strings.TrimSpace(artifact.DataBase64) != "" {
		raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(artifact.DataBase64))
		if err != nil {
			return nil, "", "", "", fmt.Errorf("产物 base64 解码失败：%w", err)
		}
		if int64(len(raw)) > maxBytes {
			return nil, "", "", "", fmt.Errorf("产物超过大小上限 %d MB", g.cfg.MaxArtifactMB)
		}
		if name == "" {
			name = "artifact.bin"
		}
		if contentType == "" {
			contentType = guessMime(name)
		}
		return raw, name, contentType, "", nil
	}
	if file == "" {
		return nil, "", "", "", fmt.Errorf("产物缺少 file 或 dataBase64")
	}
	if server.Transport != domain.TransportStdio {
		return nil, "", "", "", fmt.Errorf("远程 MCP 产物需通过 dataBase64 返回")
	}
	relative := filepath.ToSlash(strings.TrimSpace(file))
	if strings.HasPrefix(relative, "/") || strings.Contains(relative, "..") {
		return nil, "", "", "", fmt.Errorf("产物路径非法：%s", file)
	}
	artifactDir := g.serverArtifactDir(server.ID)
	resolved := filepath.Join(artifactDir, filepath.FromSlash(relative))
	cleanDir := filepath.Clean(artifactDir)
	if !strings.HasPrefix(filepath.Clean(resolved), cleanDir+string(os.PathSeparator)) &&
		filepath.Clean(resolved) != cleanDir {
		return nil, "", "", "", fmt.Errorf("产物路径越出允许目录：%s", file)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, "", "", "", fmt.Errorf("产物文件不存在：%s", file)
	}
	if info.Size() > maxBytes {
		return nil, "", "", "", fmt.Errorf("产物超过大小上限 %d MB", g.cfg.MaxArtifactMB)
	}
	raw, err := os.ReadFile(resolved)
	if err != nil {
		return nil, "", "", "", fmt.Errorf("读取产物失败：%w", err)
	}
	if name == "" {
		name = filepath.Base(resolved)
	}
	if contentType == "" {
		contentType = guessMime(name)
	}
	return raw, name, contentType, resolved, nil
}

func (g *Gateway) callbackUpload(ctx context.Context, server domain.Server, req callRequest,
	name, contentType string, content []byte) (artifactRef, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	fields := map[string]string{
		"workspaceId": strconv.FormatInt(req.WorkspaceID, 10),
		"sessionId":   req.SessionID,
		"runId":       req.RunID,
		"toolCallId":  req.ToolCallID,
		"serverRef":   server.Ref,
		"tool":        req.Tool,
		"name":        name,
		"contentType": contentType,
	}
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			return artifactRef{}, err
		}
	}
	partHeader := make(textproto.MIMEHeader)
	partHeader.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`,
		strings.ReplaceAll(name, `"`, "")))
	partHeader.Set("Content-Type", contentType)
	part, err := writer.CreatePart(partHeader)
	if err != nil {
		return artifactRef{}, err
	}
	if _, err := part.Write(content); err != nil {
		return artifactRef{}, err
	}
	if err := writer.Close(); err != nil {
		return artifactRef{}, err
	}
	uploadCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(uploadCtx, http.MethodPost, g.cfg.CallbackURL, &body)
	if err != nil {
		return artifactRef{}, err
	}
	httpReq.Header.Set("Content-Type", writer.FormDataContentType())
	if g.cfg.CallbackToken != "" {
		httpReq.Header.Set("Authorization", "Bearer "+g.cfg.CallbackToken)
	}
	resp, err := g.httpCli.Do(httpReq)
	if err != nil {
		return artifactRef{}, fmt.Errorf("回调上传失败：%w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return artifactRef{}, fmt.Errorf("回调上传返回 HTTP %d：%s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var ref artifactRef
	if err := json.Unmarshal(raw, &ref); err != nil {
		return artifactRef{}, fmt.Errorf("解析回调响应失败：%w", err)
	}
	if strings.TrimSpace(ref.File) == "" {
		return artifactRef{}, errors.New("回调响应缺少 file 引用")
	}
	if ref.Name == "" {
		ref.Name = name
	}
	return ref, nil
}

func rewriteArtifacts(structured json.RawMessage, refs []artifactRef) json.RawMessage {
	var payload map[string]any
	if err := json.Unmarshal(structured, &payload); err != nil {
		return structured
	}
	payload["artifacts"] = refs
	raw, err := json.Marshal(payload)
	if err != nil {
		return structured
	}
	return raw
}
